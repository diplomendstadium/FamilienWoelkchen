package main

// Sicherung und Wiederherstellung (SPEC.md 17): kleine lokale Archive als
// Auftrag, Bereinigung nach 48 Stunden, Vollbackup-Erinnerung und der
// Root-Befehl restore für kleine Archive.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// Einstellungsschlüssel der Sicherung.
const (
	keyEmpfaenger      = "sicherung.empfaenger"
	keyErinnerungTage  = "sicherung.erinnerung_tage"
	keyLetztesVoll     = "sicherung.letztes_voll"
	keyErinnertTag     = "sicherung.erinnert_tag"
	StandardErinnerung = 30
)

// adapterListe sind die für eine kleine Sicherung ausgewählten Komponenten
// (SPEC.md 17.1) samt der sichtbaren Ausschlüsse.
func adapterListe(l *laufzeit) ([]sicherung.Adapter, []string) {
	a := []sicherung.Adapter{sicherung.Betrieb{DB: l.db}}
	if etherpad.Installiert() {
		a = append(a, etherpad.Adapter{})
	}
	if vpn.Installiert() {
		a = append(a, vpn.Adapter{})
	}
	if dnsfilter.Installiert() {
		a = append(a, dnsfilter.Adapter{})
	}
	var aus []string
	ctx := context.Background()
	switch {
	case !mail.Installiert():
	case betriebdb.Einstellung(ctx, l.db, sicherung.SchluesselMail, "an") == "an":
		a = append(a, mailAdapter())
	default:
		aus = append(aus, sicherung.AusschlussMailAbgewaehlt)
	}
	switch {
	case !nextcloud.Installiert():
	case betriebdb.Einstellung(ctx, l.db, sicherung.SchluesselNextcloud, "an") == "an":
		a = append(a, nextcloud.Adapter{})
		aus = append(aus, sicherung.AusschlussNextcloudTeile)
	default:
		aus = append(aus, sicherung.AusschlussNextcloudAbgewaehlt)
	}
	return a, aus
}

// adapterAlle sind alle Komponenten, die diese Version wiederherstellen kann.
func adapterAlle(l *laufzeit) []sicherung.Adapter {
	return []sicherung.Adapter{sicherung.Betrieb{DB: l.db}, nextcloud.Adapter{}, etherpad.Adapter{},
		vpn.Adapter{ULAUebernehmen: ulaUebernehmen}, dnsfilter.Adapter{}, mailAdapter()}
}

// mailAdapter prüft bei der Wiederherstellung die Hauptdomain der
// Installation: Postfachnamen und DKIM gehören zu ihr.
func mailAdapter() mail.SicherungAdapter {
	a := mail.SicherungAdapter{}
	if st, err := install.LoadState(); err == nil && st != nil {
		a.Haupt = st.Inputs.Domain
	}
	return a
}

// netzUebernommen meldet, dass die Wiederherstellung das Gerätenetz der
// Sicherung in den Installationszustand übernommen hat.
var netzUebernommen bool

// ulaUebernehmen übernimmt das ULA-Präfix der Sicherung: Die Geräte tragen
// ihre Tunneladressen in ihren Konfigurationen. Firewall, VPN und DNS-Filter
// werden mit der nächsten Installation („sudo familienwoelkchen install“)
// angeglichen; bis dahin lehnt der Adapter die Freigabe der Geräte ab.
func ulaUebernehmen(ula string) error {
	st, err := install.LoadState()
	if err != nil || st == nil {
		return errors.New("Installationszustand nicht lesbar")
	}
	if st.VPNULA == ula {
		return nil
	}
	st.VPNULA = ula
	if err := st.Save(); err != nil {
		return err
	}
	netzUebernommen = true
	return nil
}

func sicherungAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	empf, err := sicherung.ParseEmpfaenger(betriebdb.Einstellung(ctx, l.db, keyEmpfaenger, ""))
	if err != nil {
		return job.Failed, "SICHERUNG_KEIN_EMPFAENGER", ""
	}
	adm, err := user.Lookup("fw-admin")
	if err != nil {
		return job.Failed, "SICHERUNG_KONTO", ""
	}
	uid, _ := strconv.Atoi(adm.Uid)
	gid, _ := strconv.Atoi(adm.Gid)
	res := &platte.Reservierungen{DB: l.db, Messen: func() (platte.Messung, error) { return platte.Messen(platte.Pfad) }}
	id, err := res.Reservieren(ctx, "sicherung-klein", sicherung.MaxKleinesArchiv*2, time.Hour)
	if err != nil {
		return job.Failed, "SICHERUNG_KEIN_PLATZ", ""
	}
	defer res.Freigeben(context.Background(), id)
	l.js.Fortschritt(ctx, j.ID, 1, 333)
	m := sicherung.Manifest{}
	if st, err := install.LoadState(); err == nil && st != nil {
		m.Programmversion, m.Domain = st.Version, st.Inputs.Domain
	}
	if s, ok, _ := u1.LeseStand(ctx, l.db); ok {
		m.HoechsteFreigabe = s.Hoechste.String()
	}
	m.Fristen = map[string]string{"archiv": "Lokales Archiv: Zugriff und Löschung 48 Stunden nach Erstellung"}
	adapter, aus := adapterListe(l)
	m.Ausschluesse = aus
	a, err := sicherung.Erstellen(ctx, l.db, sicherung.ArchivDir, uid, gid, empf, m, adapter, time.Now())
	if err != nil {
		code := sicherung.Code(err)
		if !strings.HasPrefix(code, "SICHERUNG_") {
			code = "SICHERUNG_FEHLER"
		}
		return job.Failed, code, ""
	}
	l.js.Fortschritt(ctx, j.ID, 2, 666)
	b, _ := json.Marshal(a)
	return job.Succeeded, "", string(b)
}

// sicherungZeitplan bereinigt abgelaufene Archive (bei jedem Start des
// Ausführers, also mindestens minütlich) und erinnert an das Vollbackup.
func sicherungZeitplan(ctx context.Context, l *laufzeit, now time.Time) {
	if _, fehler, err := sicherung.Bereinigen(ctx, l.db, sicherung.ArchivDir, now); err == nil {
		if fehler > 0 {
			l.ev.RecordParam(ctx, "SICHERUNG_LOESCHFEHLER", "system", "")
		} else {
			l.ev.ResolveParam(ctx, "SICHERUNG_LOESCHFEHLER", "system", "")
		}
	}
	if st, err := install.LoadState(); err != nil || st == nil || st.Phase != install.PhaseComplete {
		return
	}
	tag := now.Format("2006-01-02")
	if betriebdb.Einstellung(ctx, l.db, keyErinnertTag, "") == tag {
		return
	}
	tage, _ := strconv.Atoi(betriebdb.Einstellung(ctx, l.db, keyErinnerungTage, strconv.Itoa(StandardErinnerung)))
	if tage < 7 || tage > 90 {
		tage = StandardErinnerung
	}
	letzte, _ := strconv.ParseInt(betriebdb.Einstellung(ctx, l.db, keyLetztesVoll, "0"), 10, 64)
	if letzte == 0 || now.Sub(time.Unix(letzte, 0)) > time.Duration(tage)*24*time.Hour {
		l.ev.RecordParam(ctx, "BACKUP_ERINNERUNG", "system", "")
	} else {
		l.ev.ResolveParam(ctx, "BACKUP_ERINNERUNG", "system", "")
	}
	betriebdb.SetzeEinstellung(ctx, l.db, keyErinnertTag, tag, now)
}

// --- Wiederherstellung (root, Terminal) --------------------------------------

func restoreCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "--archiv" {
		fmt.Fprintln(stderr, "Aufruf: sudo familienwoelkchen restore --archiv DATEI.age")
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Wiederherstellung ist nur für root (sudo).")
		return 2
	}
	if _, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS); err != nil {
		fmt.Fprintln(stderr, "Die Wiederherstellung braucht ein Terminal: Der private Sicherungsschlüssel wird verdeckt eingegeben und nirgends gespeichert.")
		return 2
	}
	f, err := os.Open(args[1])
	if err != nil {
		fmt.Fprintln(stderr, "Archiv nicht lesbar.")
		return 1
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > sicherung.MaxKleinesArchiv {
		fmt.Fprintln(stderr, "Kein reguläres Archiv bis 256 MiB. Große Vollbackups stellt der eingeschränkte Einrichtungsmodus wieder her (folgt).")
		return 1
	}
	fmt.Fprint(stdout, "Privater Sicherungsschlüssel (AGE-SECRET-KEY-1…, Eingabe unsichtbar): ")
	key, err := verdecktLesen(os.Stdin)
	fmt.Fprintln(stdout)
	if err != nil {
		fmt.Fprintln(stderr, "Eingabe abgebrochen.")
		return 1
	}
	id, err := sicherung.ParseSchluessel(key)
	key = ""
	if err != nil {
		fmt.Fprintln(stderr, "Das ist kein privater age-Schlüssel.")
		return 1
	}
	in, err := sicherung.Lesen(f, id)
	if err != nil {
		fmt.Fprintf(stderr, "Archiv abgelehnt (%s). Es wurde nichts verändert.\n", sicherung.Code(err))
		return 1
	}
	st, err := install.LoadState()
	if err != nil || st == nil || st.Phase != install.PhaseComplete {
		fmt.Fprintln(stderr, "Zuerst FamilienWölkchen vollständig installieren (README), dann wiederherstellen.")
		return 1
	}
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		fmt.Fprintln(stderr, "Betriebsspeicher nicht nutzbar.")
		return 1
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ad := map[string]sicherung.Adapter{}
	for _, a := range adapterAlle(l) {
		ad[a.Name()] = a
	}
	vergl := func(a, b string) int {
		va, e1 := version.Parse(a)
		vb, e2 := version.Parse(b)
		if e1 != nil || e2 != nil {
			return -1
		}
		return version.Compare(va, vb)
	}
	if err := sicherung.PruefeWiederherstellung(in, ad, st.Version, vergl); err != nil {
		fmt.Fprintf(stderr, "Wiederherstellung nicht möglich: %v. Es wurde nichts verändert.\n", err)
		return 1
	}
	m := in.Manifest
	fmt.Fprintf(stdout, "Sicherung vom %s (Programmversion %s, Domain %s)\n", m.Erstellt, m.Programmversion, m.Domain)
	for _, k := range m.Komponenten {
		fmt.Fprintf(stdout, "  Komponente: %s\n", ad[k.Name].Titel())
	}
	fmt.Fprintln(stdout, "Nicht enthalten:")
	for _, a := range m.Ausschluesse {
		fmt.Fprintf(stdout, "  – %s\n", a)
	}
	fmt.Fprintln(stdout, "Die Zugänge admin, mail und vpn dieser Installation bleiben unverändert. Eine Sicherung kann ältere Einstellungen zurückbringen.")
	fmt.Fprint(stdout, "Zum Wiederherstellen „wiederherstellen“ eintippen: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != "wiederherstellen" {
		fmt.Fprintln(stdout, "Abgebrochen; es wurde nichts verändert.")
		return 1
	}
	ctx := context.Background()
	for _, k := range m.Komponenten {
		if err := ad[k.Name].Wiederherstellen(ctx, in.Dateien[k.Name]); err != nil {
			fmt.Fprintf(stderr, "Komponente %s: Wiederherstellung fehlgeschlagen.\n", k.Name)
			return 1
		}
	}
	l.ev.RecordParam(ctx, "SICHERUNG_WIEDERHERGESTELLT", "system", "")
	fmt.Fprintln(stdout, "Wiederhergestellt. Bitte die Einstellungen im Adminbereich prüfen.")
	for _, k := range m.Komponenten {
		if k.Name == "vpn" {
			fmt.Fprintln(stdout, "VPN: Die wiederhergestellten Geräte bleiben gesperrt. Unter vpn. die Geräteliste prüfen (Unbekanntes widerrufen oder löschen) und sie dann freigeben.")
		}
	}
	if netzUebernommen {
		fmt.Fprintln(stdout, "VPN: Die Sicherung nutzt ein anderes Gerätenetz. Damit die Geräte ihre Adressen behalten, jetzt „sudo familienwoelkchen install“ ausführen; erst danach lassen sich die Geräte freigeben.")
	}
	return 0
}

// verdecktLesen liest eine Zeile ohne Echo.
func verdecktLesen(f *os.File) (string, error) {
	fd := int(f.Fd())
	alt, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", err
	}
	neu := *alt
	neu.Lflag &^= unix.ECHO
	neu.Lflag |= unix.ICANON | unix.ISIG
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &neu); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, alt)
	var b []byte
	buf := make([]byte, 1)
	for len(b) < 256 {
		n, err := f.Read(buf)
		if err != nil || n == 0 {
			return "", errors.New("abgebrochen")
		}
		if buf[0] == '\n' || buf[0] == '\r' {
			return string(b), nil
		}
		b = append(b, buf[0])
	}
	return "", errors.New("zu lang")
}
