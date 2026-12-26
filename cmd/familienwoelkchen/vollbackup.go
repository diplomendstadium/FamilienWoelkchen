package main

// Vollbackup als Stream (SPEC.md 17.2): eigener Root-Dienst
// familienwoelkchen-vollbackup.service, gestartet vom Broker. Er wartet auf
// die Verwaltung, sperrt erst dann die Schreibzugriffe der ausgewählten
// Komponenten, bestimmt die genaue Größe und streamt das verschlüsselte
// Archiv über einen Unix-Socket zur Verwaltung, die es an den Browser
// weiterreicht. Keine Kopie auf Platte, konstante Puffer.
//
// Sperren: Nextcloud im Wartungsmodus und Dovecot gestoppt bis zum letzten
// Byte; Etherpad nur kurz für seine Kopie. Für einen Umzug (umzug.go) bleiben
// alle Dienste mit Nutzerdaten danach angehalten. Eine Markierung auf Platte sorgt
// dafür, dass Sperren nach Absturz, Abbruch oder Neustart aufgehoben werden
// (ExecStopPost und Jobausführer).

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// basisManifest füllt Versionen und Domain der Installation.
func basisManifest(ctx context.Context, l *laufzeit) sicherung.Manifest {
	m := sicherung.Manifest{}
	if st, err := install.LoadState(); err == nil && st != nil {
		m.Programmversion, m.Domain = st.Version, st.Inputs.Domain
		m.Wahl = install.KomponentenText(aktuelleWahl(st))
	}
	if s, ok, _ := u1.LeseStand(ctx, l.db); ok {
		m.HoechsteFreigabe = s.Hoechste.String()
	}
	return m
}

func vollbackupCmd(args []string, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "nur als root")
		return 2
	}
	if len(args) == 1 && args[0] == "--aufraeumen" {
		if _, err := sperrenAufheben(context.Background(), sicherung.VollSperre); err != nil {
			fmt.Fprintln(os.Stderr, "Sperren des Vollbackups nicht aufgehoben:", err)
		}
		vollArbeitLeeren(context.Background())
		return 0
	}
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Aufruf: familienwoelkchen vollbackup [--aufraeumen] (nur über den Dienst)")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	b, err := os.ReadFile(sicherung.VollAuftrag)
	os.Remove(sicherung.VollAuftrag)
	var a sicherung.VollAuftragDaten
	if err != nil || json.Unmarshal(b, &a) != nil || a.Job <= 0 {
		fmt.Fprintln(stderr, "kein Auftrag")
		return 1
	}
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		fmt.Fprintln(stderr, "Betriebsspeicher:", err)
		return 1
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	if j, err := l.js.Holen(ctx, a.Job); err != nil || j.Art != sicherung.VollJob || j.Zustand != job.Queued {
		fmt.Fprintln(stderr, "Auftrag passt nicht zum Job")
		return 1
	}
	if time.Now().Unix()-a.Erstellt > sicherung.VollAuftragFrist {
		l.js.Abschluss(context.Background(), a.Job, job.Failed, "SICHERUNG_VOLL_ZEIT", "")
		return 1
	}
	l.js.Setze(ctx, a.Job, job.Preflight)
	l.js.Setze(ctx, a.Job, job.Running)
	// Herzschlag, solange der Dienst lebt.
	beat := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-beat:
				return
			case <-t.C:
				l.js.Herzschlag(context.Background(), a.Job)
			}
		}
	}()
	code := vollLauf(ctx, l, a)
	close(beat)
	if code != "" {
		// Ein abgebrochener Download ist kein Dienstfehler: Der Job hält das
		// Ergebnis fest, die Unit endet sauber (sonst stünde sie in
		// „systemctl --failed“ und der Selbsttest meldete ein Problem).
		l.js.Abschluss(context.Background(), a.Job, job.Failed, code, "")
		fmt.Fprintln(stderr, "Vollbackup nicht ausgeliefert:", code)
		return 0
	}
	l.js.Abschluss(context.Background(), a.Job, job.Succeeded, "", "")
	return 0
}

// vollLauf führt das Vollbackup aus und liefert einen sicheren Fehlercode.
func vollLauf(ctx context.Context, l *laufzeit, a sicherung.VollAuftragDaten) string {
	empf, err := sicherung.ParseEmpfaenger(betriebdb.Einstellung(ctx, l.db, keyEmpfaenger, ""))
	if err != nil {
		return "SICHERUNG_KEIN_EMPFAENGER"
	}
	adm, err := user.Lookup("fw-admin")
	if err != nil {
		return "SICHERUNG_KONTO"
	}
	admUID, _ := strconv.Atoi(adm.Uid)
	os.Remove(sicherung.VollSocket)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sicherung.VollSocket, Net: "unix"})
	if err != nil {
		return "SICHERUNG_VOLL_SOCKET"
	}
	defer ln.Close()
	if os.Chown(sicherung.VollSocket, admUID, -1) != nil || os.Chmod(sicherung.VollSocket, 0o600) != nil {
		return "SICHERUNG_VOLL_SOCKET"
	}
	c, err := vollVerbindung(ln, a, admUID)
	if err != nil {
		return "SICHERUNG_VOLL_KEIN_BROWSER"
	}
	defer c.Close()
	// Beim Stoppen des Dienstes sofort abbrechen; die Sperren hebt freigeben
	// (oder ExecStopPost) auf.
	go func() {
		<-ctx.Done()
		c.Close()
	}()
	ln.Close()
	os.Remove(sicherung.VollSocket)
	r := bufio.NewReader(c)
	melde := func(f string) string {
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		sicherung.SchreibeKopf(c, sicherung.VollKopf{Fehler: f})
		return f
	}

	// Konsistenzpunkt: erst sperren, dann alle Komponenten sichern.
	l.js.Fortschritt(ctx, a.Job, 1, 0)
	nc := a.Nextcloud && nextcloud.Installiert()
	ml := a.Mail && mail.Installiert()
	// Ein schon angehaltener Server bleibt es, auch wenn dieses Vollbackup
	// scheitert: Es ändert nichts daran, dass das vorige gilt.
	vorher, warUmzug := sicherung.LeseUmzug()
	umzug := a.Umzug || warUmzug
	if err := schreibeSperre(sicherung.VollSperre, sicherung.VollSperreDaten{Nextcloud: nc && !umzug, Mail: ml && !umzug,
		Umzug: umzug && !warUmzug, Seit: time.Now().Unix()}); err != nil {
		return melde("SICHERUNG_VOLL_SPERRE")
	}
	var freigaben []func()
	gesperrt := true
	freigeben := func() {
		if !gesperrt {
			return
		}
		gesperrt = false
		for i := len(freigaben) - 1; i >= 0; i-- {
			freigaben[i]()
		}
	}
	// Im Umzugsmodus endet die Sperre erst, wenn feststeht, ob das Archiv
	// vollständig beim Browser ist.
	ausgeliefert := false
	defer func() {
		freigeben()
		if umzug && !warUmzug && !ausgeliefert {
			if err := umzugFreigeben(context.Background()); err != nil {
				log.Printf("Dienste nach abgebrochenem Umzugsbackup nicht vollständig gestartet, nächster Versuch folgt: %v", err)
				return // VollSperre bleibt; der Jobausführer wiederholt es
			}
		}
		os.Remove(sicherung.VollSperre)
	}()
	if umzug && !warUmzug {
		if err := umzugBeginnen(ctx); err != nil {
			log.Printf("Umzug nicht begonnen: %v", err)
			return melde("SICHERUNG_VOLL_UMZUG")
		}
		vorher, _ = sicherung.LeseUmzug()
	}
	m := basisManifest(ctx, l)
	jetzt := time.Now().UTC().Format(time.RFC3339)
	m.Erstellt, m.Konsistenz = jetzt, jetzt
	m.Fristen = map[string]string{"archiv": "Heruntergeladenes Archiv: liegt außerhalb der automatischen Löschung des Servers"}
	adapter, aus := adapterListe(l, nc, ml, umzug, false)
	m.Ausschluesse = append(append([]string{}, sicherung.Ausschluesse...), aus...)
	klein := map[string][]sicherung.Datei{}
	gross := map[string][]sicherung.Quelle{}
	for _, ad := range adapter {
		var err error
		if sa, ok := ad.(sicherung.StromAdapter); ok {
			var frei func()
			klein[ad.Name()], gross[ad.Name()], frei, err = sa.StromSichern(ctx)
			freigaben = append(freigaben, frei)
		} else {
			klein[ad.Name()], err = ad.Sichern(ctx)
		}
		if err != nil {
			log.Printf("Vollbackup: %s nicht gesichert: %v", ad.Name(), err)
			return melde("SICHERUNG_VOLL_" + strings.ToUpper(ad.Name()))
		}
		m.Komponenten = append(m.Komponenten, sicherung.Komponente{Name: ad.Name(), Schema: ad.Schema()})
	}

	l.js.Fortschritt(ctx, a.Job, 2, 0)
	s, err := sicherung.VorbereitenStrom(empf, m, klein, gross)
	if err != nil {
		return melde("SICHERUNG_VOLL_GROESSE")
	}
	c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	if sicherung.SchreibeKopf(c, sicherung.VollKopf{Laenge: s.Laenge}) != nil {
		return "SICHERUNG_VOLL_ABGEBROCHEN"
	}
	l.js.Fortschritt(ctx, a.Job, 3, 0)
	// Ohne Fortschritt des Browsers (volle Puffer) bricht der Stream nach
	// zehn Minuten ab, damit die Sperren nicht unbegrenzt bestehen.
	fw := &fortschrittSchreiber{w: c, gesamt: s.Laenge}
	stopp := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		var zuletzt int64 = -1
		for {
			select {
			case <-stopp:
				return
			case <-t.C:
				if n := fw.n.Load(); n != zuletzt {
					zuletzt = n
					c.SetWriteDeadline(time.Now().Add(10 * time.Minute))
					l.js.Fortschritt(context.Background(), a.Job, 3, int(n*1000/s.Laenge))
				}
			}
		}
	}()
	c.SetWriteDeadline(time.Now().Add(10 * time.Minute))
	err = s.Schreiben(fw)
	close(stopp)
	freigeben()
	if err != nil {
		if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET) {
			return "SICHERUNG_VOLL_ABGEBROCHEN"
		}
		return "SICHERUNG_VOLL_FEHLER"
	}
	// Erst die Meldung der Verwaltung zählt: alle Bytes beim Browser.
	c.SetReadDeadline(time.Now().Add(15 * time.Minute))
	n, err := sicherung.LeseFertig(r)
	if err != nil || n != s.Laenge {
		return "SICHERUNG_VOLL_ABGEBROCHEN"
	}
	if umzug {
		vorher.Fertig = true
		if err := sicherung.SchreibeUmzug(vorher); err != nil {
			return "SICHERUNG_VOLL_UMZUG"
		}
	}
	ausgeliefert = true
	now := time.Now()
	betriebdb.SetzeEinstellung(context.Background(), l.db, keyLetztesVoll, strconv.FormatInt(now.Unix(), 10), now)
	l.ev.ResolveParam(context.Background(), "BACKUP_ERINNERUNG", "system", "")
	return ""
}

// vollVerbindung wartet auf die Verwaltung (Peer fw-admin, passendes Token).
func vollVerbindung(ln *net.UnixListener, a sicherung.VollAuftragDaten, uid int) (*net.UnixConn, error) {
	frist := time.Unix(a.Erstellt, 0).Add(sicherung.VollAuftragFrist * time.Second)
	for versuch := 0; versuch < 5; versuch++ {
		ln.SetDeadline(frist)
		c, err := ln.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if p, err := mail.PeerUID(c); err != nil || p != uid {
			c.Close()
			continue
		}
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		t, err := sicherung.LeseToken(bufio.NewReaderSize(c, 16))
		if err != nil || !a.TokenPasst(t) {
			c.Close()
			continue
		}
		c.SetReadDeadline(time.Time{})
		return c, nil
	}
	return nil, errors.New("keine gültige Verbindung")
}

type fortschrittSchreiber struct {
	w      io.Writer
	gesamt int64
	n      atomic.Int64
}

func (f *fortschrittSchreiber) Write(b []byte) (int, error) {
	n, err := f.w.Write(b)
	f.n.Add(int64(n))
	return n, err
}

// schreibeSperre vermerkt die Sperren einer Sicherung. Der Vermerk muss vor der
// ersten Sperre sicher auf der Platte liegen, sonst hebt sie nach einem
// Stromausfall niemand auf.
func schreibeSperre(pfad string, d sicherung.VollSperreDaten) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(pfad, b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// sperrenAufheben hebt die Sperren einer Sicherung auf (Vollbackup:
// ExecStopPost des Dienstes; Jobausführer nach Abbruch oder Neustart; kleine
// Sicherung nach jedem Lauf). Scheitert ein Teil, bleibt der Vermerk für den
// nächsten Versuch liegen. war meldet, ob es eine Sperre gab.
func sperrenAufheben(ctx context.Context, pfad string) (war bool, err error) {
	sp, ok := sicherung.LeseSperre(pfad)
	if !ok {
		if _, err := os.Stat(pfad); err != nil {
			return false, nil
		}
		// Unlesbar: vorsichtshalber alles aufheben.
		sp = sicherung.VollSperreDaten{Nextcloud: true, Mail: true}
	}
	if u, offen := sicherung.LeseUmzug(); offen && u.Fertig {
		// Für einen Umzug angehalten: Nichts wird freigegeben.
		return true, os.Remove(pfad)
	}
	if sp.Umzug {
		if err := umzugFreigeben(ctx); err != nil {
			return true, err
		}
		return true, os.Remove(pfad)
	}
	var fehler []error
	starten := func(unit string) {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"start", unit}, Timeout: 2 * time.Minute})
		if err == nil && r.ExitCode != 0 {
			err = fmt.Errorf("%s startet nicht", unit)
		}
		fehler = append(fehler, err)
	}
	if sp.Nextcloud && nextcloud.Installiert() {
		_, err := nextcloud.Adapter{}.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
		fehler = append(fehler, err)
	}
	if sp.Mail && mail.Installiert() {
		starten("dovecot.service")
	}
	if etherpad.Installiert() {
		starten(etherpad.Unit)
	}
	if err := errors.Join(fehler...); err != nil {
		return true, err
	}
	return true, os.Remove(pfad)
}

// vollArbeitLeeren löscht Datenbankauszüge und Schnappschüsse eines
// abgebrochenen Vollbackups.
func vollArbeitLeeren(ctx context.Context) {
	if _, err := os.Stat(sicherung.VollArbeit); err != nil {
		return
	}
	if xmpp.Gewaehlt() {
		if st, err := install.LoadState(); err == nil && st != nil {
			broker.XMPPDaten(ctx, "schnappschuss-weg", st.Inputs.Domain)
		}
	}
	if err := os.RemoveAll(sicherung.VollArbeit); err != nil {
		log.Printf("Arbeitsordner des Vollbackups nicht gelöscht: %v", err)
	}
}

// verwaisteSperren hebt Sperren ohne laufendes Vollbackup auf. umzug: Der Server
// ist für einen Umzug angehalten, dessen Archiv nie ankam; das zählt auch dann,
// wenn der Vermerk fehlt.
func verwaisteSperren(ctx context.Context, pfad string, umzug bool) (war bool, err error) {
	if war, err = sperrenAufheben(ctx, pfad); err != nil || war || !umzug {
		return war, err
	}
	return true, umzugFreigeben(ctx)
}

// vollVerwaist beendet Vollbackup-Jobs, deren Dienst nicht mehr läuft, und
// hebt liegengebliebene Sperren auf (Jobausführer, auch nach dem Booten).
func vollVerwaist(ctx context.Context, l *laufzeit) {
	// Erst den Umzug lesen, dann den Dienst fragen: Ein gerade beginnendes
	// Vollbackup gilt so nie als verwaist.
	umzug, offen := sicherung.LeseUmzug()
	aktiv := unitAktiv(ctx, sicherung.VollUnit)
	war := false
	if !aktiv {
		var err error
		if war, err = verwaisteSperren(ctx, sicherung.VollSperre, offen && !umzug.Fertig); err != nil {
			log.Printf("Sperren des Vollbackups nicht aufgehoben, nächster Versuch folgt: %v", err)
			return
		}
	}
	if war {
		vollArbeitLeeren(ctx)
		l.ev.RecordParam(ctx, "JOB_UNTERBROCHEN", "system", sicherung.VollJob)
		// Nach Absturz oder Abbruch ist alles aufgeräumt; der Fehlerzustand
		// der Unit hat keine weitere Bedeutung.
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", sicherung.VollUnit}, Timeout: 10 * time.Second})
	}
	if aktiv {
		return
	}
	j, err := l.js.Letzter(ctx, sicherung.VollJob)
	if err != nil || job.IsFinal(j.Zustand) {
		return
	}
	// Ein wartender Auftrag bekommt Zeit, bis der Dienst gestartet ist.
	if j.Zustand == job.Queued && time.Now().Unix()-j.Erstellt < 2*sicherung.VollAuftragFrist {
		return
	}
	l.js.Abschluss(ctx, j.ID, job.Failed, "JOB_UNTERBROCHEN", "")
}

func unitAktiv(ctx context.Context, u string) bool {
	b, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"show", "--property=ActiveState", "--value", u}, Timeout: 10 * time.Second})
	z := string(b)
	return z == "active\n" || z == "activating\n" || z == "deactivating\n" || z == "reloading\n"
}
