package main

// Befehle des Betriebs (S3): Überwachungsdienst, Jobausführer, vorangestellte
// Protokollauswertung, Selbsttest und Live-Diagnose.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/aktualisierung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/metrik"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/protokoll"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/selbsttest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

func brokerOp(ctx context.Context, op string, args any) error {
	r, err := broker.Call(ctx, op, args)
	if err != nil {
		return err
	}
	if !r.OK {
		return errors.New(r.Code)
	}
	return nil
}

// --- Überwachung (fw-monitor) ---------------------------------------------

// monitorCmd misst alle fünf Sekunden CPU, RAM und Platte, meldet
// Minutenwerte, prüft jede Minute die Dienste und alle zehn Minuten fällige
// Benachrichtigungen. Ein Ausfall der Überwachung blockiert keine
// Datenverarbeitung (SPEC.md 5.3).
func monitorCmd(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var s metrik.Sammler
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	letzteDienste, letzteBenachr := time.Time{}, time.Now().Add(-9*time.Minute)
	// Erste Volume-Kontrolle eine Minute nach dem Start, danach stündlich (SPEC.md 10.3).
	letztesVolume := time.Now().Add(-59 * time.Minute)
	call := func(op string, args any) {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := brokerOp(c, op, args); err != nil && ctx.Err() == nil {
			fmt.Fprintf(stderr, "%s: %v\n", op, err)
		}
	}
	for {
		now := time.Now()
		cpu, err1 := metrik.LeseCPU("/proc/stat")
		ram, err2 := metrik.LeseRAM("/proc/meminfo")
		if err1 == nil && err2 == nil {
			if w, ok := s.Stichprobe(now, cpu, ram); ok {
				call("metrik.melden", w)
			}
		}
		call("platte.pruefen", nil)
		if now.Sub(letzteDienste) >= time.Minute {
			letzteDienste = now
			call("dienste.pruefen", nil)
		}
		if now.Sub(letztesVolume) >= time.Hour {
			letztesVolume = now
			call("nextcloud.volume", nil)
			call("etherpad.volume", nil)
		}
		if now.Sub(letzteBenachr) >= 10*time.Minute {
			letzteBenachr = now
			call("benachrichtigung.pruefen", nil)
		}
		select {
		case <-ctx.Done():
			return 0
		case <-tick.C:
		}
	}
}

// --- Jobausführer (root, bei Bedarf gestartet) ------------------------------

func jobsCmd(stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "nur als root")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Testbuild: dasselbe Laborprofil wie der Installer (öffentliche
	// Labornetze, Labor-CA, Testzone); Releasebuilds kennen kein Profil.
	if labor.Available && labor.Active() == nil {
		if _, err := os.Stat(install.LaborFile); err == nil {
			if err := labor.Load(install.LaborFile); err != nil {
				fmt.Fprintln(stderr, "Laborprofil unlesbar:", err)
				return 1
			}
		}
	}
	// Nie neben einem Installer arbeiten: Aufräumen, Zeitplan und Aufträge
	// kämen ihm in die Quere (Prüfung v2.6, H01). Der Timer versucht es in der
	// nächsten Minute erneut.
	frei, ok, err := install.JobsSperren()
	if err != nil {
		fmt.Fprintln(stderr, "Sperre des Jobausführers:", err)
		return 1
	}
	if !ok {
		return 0
	}
	defer frei()
	// Ein unterbrochenes Update zuerst zu Ende bringen, bevor der
	// Betriebsspeicher geöffnet (und dabei migriert) wird.
	if code, weiter := updateFortsetzen(ctx, stderr); !weiter {
		return code
	}
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		fmt.Fprintln(stderr, "Betriebsspeicher:", err)
		return 1
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	defer func() { l.db.Close() }()
	if err := platte.Verwerfen(ctx, db); err != nil {
		fmt.Fprintln(stderr, "Reservierungen:", err)
	}
	// Verwaiste Jobs (Absturz, Neustart) anhand ihres Checkpoints beenden.
	verwaist, err := l.js.Verwaist(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, j := range verwaist {
		if j.Checkpoint != "u1-installation" {
			continue
		}
		if ok, err := aktualisierung.AltbestandMarkieren(j.ID); ok || err != nil {
			// Checkpoint einer Version vor v2.4: Der nächste Start (Timer,
			// spätestens in einer Minute) nimmt das Update zurück.
			fmt.Fprintln(stderr, "Unterbrochenes Update gefunden; Rücknahme beim nächsten Start.", errText(err))
			return 1
		}
	}
	for _, j := range verwaist {
		if job.Arten[j.Art].EigenerDienst {
			continue // vollVerwaist prüft den eigenen Dienst
		}
		if j.Zustand == job.RollingBack || j.Checkpoint == "u1-installation" {
			phase, ziel := aktualisierung.LaufErgebnis(j.ID)
			switch phase {
			case aktualisierung.PhaseFertig:
				// Installer war fertig, nur der Rest des Laufs fehlt.
				l.ev.Resolve(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system")
			case aktualisierung.PhaseZurueckgenommen:
				l.ev.RecordParam(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system", "zurueckgenommen")
				betriebdb.SetzeEinstellung(ctx, l.db, keyFehlgeschl, ziel, time.Now())
				if err := l.js.Abschluss(ctx, j.ID, job.RolledBack, "U1_UPDATE_ZURUECKGENOMMEN", ""); err == nil {
					continue
				}
				// Unten als fehlgeschlagen beenden: Ein offener Auftrag blockierte
				// jedes weitere Update.
			case aktualisierung.PhaseOffen:
				l.ev.RecordParam(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system", "offen")
				betriebdb.SetzeEinstellung(ctx, l.db, keyFehlgeschl, ziel, time.Now())
			}
		}
		if j.Checkpoint == "u2-installation" {
			// Mitten in einer Paketinstallation unterbrochen: kein Erfolg behaupten.
			l.ev.RecordParam(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system", "apt")
		}
		if err := l.js.Abschluss(ctx, j.ID, job.Failed, "JOB_UNTERBROCHEN", ""); err != nil {
			log.Printf("Verwaister Auftrag %d nicht beendet: %v", j.ID, err)
		}
		l.ev.RecordParam(ctx, "JOB_UNTERBROCHEN", "system", j.Art)
	}
	vollVerwaist(ctx, l)
	restoreVerwaist(ctx, l, time.Now())
	if _, err := sperrenAufheben(ctx, sicherung.KleinSperre); err != nil {
		log.Printf("Dienste nach einer Sicherung nicht vollständig gestartet, nächster Versuch folgt: %v", err)
	}
	if nextcloud.Installiert() {
		if war, err := (nextcloud.Updater{}).Fortsetzen(ctx); err != nil {
			log.Printf("Unterbrochenes Nextcloud-Update noch nicht zurückgenommen: %v", err)
			l.ev.RecordParam(ctx, "NC_UPDATE_FEHLGESCHLAGEN", "nextcloud", "offen")
		} else if war {
			l.ev.Resolve(ctx, "NC_UPDATE_FEHLGESCHLAGEN", "nextcloud")
		}
	}
	// Checkpoints enthalten Kopien geheimer Daten: bei jedem Start prüfen, nicht
	// erst nach einem erfolgreichen Wartungslauf (Audit v2.3, M-6).
	aktualisierung.CheckpointsAufraeumen(time.Now())
	nextcloud.Aufraeumen(time.Now())
	// Eine Wartungsseite ohne laufenden Job stammt von einem Abbruch.
	job.WartungsseiteEntfernen()
	if !umzugOffen() {
		zeitplan(ctx, l, time.Now())
	}
	sicherungZeitplan(ctx, l, time.Now())
	neustart := false
	for ctx.Err() == nil {
		j, err := l.js.Naechster(ctx)
		if errors.Is(err, job.ErrNichtDa) {
			break
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		neustart = ausfuehren(ctx, l, j) || neustart
	}
	if neustart {
		// Einmal kontrolliert neu starten (SPEC.md 18.4), mit einer Minute
		// Vorlauf, damit Anzeigen den Abschluss noch zeigen. Der Start danach
		// gilt nicht als unerwartet (SPEC.md 16.5).
		neustartVormerken(context.Background(), l)
		sysx.Run(context.Background(), sysx.Cmd{Prog: "systemd-run", Args: []string{"--on-active=60", "--unit=familienwoelkchen-neustart",
			"--description=FamilienWölkchen: Neustart nach Updates", "systemctl", "reboot"}, Timeout: 30 * time.Second})
	}
	return 0
}

// updateFortsetzen bringt ein unterbrochenes Update zu Ende. weiter meldet, ob
// der Jobausführer danach normal arbeiten darf.
func updateFortsetzen(ctx context.Context, stderr io.Writer) (code int, weiter bool) {
	cp, ok := aktualisierung.Unterbrochen()
	if !ok {
		return 0, true
	}
	if install.Laeuft() {
		fmt.Fprintln(stderr, "Unterbrochenes Update: warte, bis der laufende Installer fertig ist.")
		return 0, false
	}
	fmt.Fprintln(stderr, "Unterbrochenes Update: Lauf wird beendet.")
	zurueck, err := aktualisierung.Fortsetzen(ctx, cp, preflight.InstalledClock)
	if err != nil {
		fmt.Fprintln(stderr, "Unterbrochenes Update nicht beendet:", err)
		return 1, false
	}
	if zurueck {
		// Mit dem Programm der alten Version weitermachen.
		err := syscall.Exec(install.BinLink, []string{install.BinLink, "jobs-ausfuehren"}, os.Environ())
		fmt.Fprintln(stderr, "Neustart mit der alten Version:", err)
		return 1, false
	}
	return 0, true
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type jobFortschritt struct {
	ctx context.Context
	js  *job.Store
	id  int64
	n   int
}

func (f *jobFortschritt) Schritt(i int) { f.js.Fortschritt(f.ctx, f.id, i, i*1000/f.n) }
func (f *jobFortschritt) Herzschlag()   { f.js.Herzschlag(f.ctx, f.id) }
func (f *jobFortschritt) Abbruch() bool { return f.js.AbbruchGewuenscht(f.ctx, f.id) }

// wartungsseiteFuehren hält die Wartungsseite für Caddy während eines
// Wartungsjobs aktuell (alle fünf Sekunden, SPEC.md 18.4). Die Rückgabe
// beendet das Schreiben und wartet darauf.
func wartungsseiteFuehren(l *laufzeit, id int64) func() {
	stop, fertig := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(fertig)
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			if j, err := l.js.Holen(context.Background(), id); err == nil {
				job.WartungsseiteSchreiben(j, false)
			}
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
	return func() {
		close(stop)
		<-fertig
	}
}

// ausfuehren führt einen Auftrag aus und meldet, ob danach ein Neustart nötig ist.
func ausfuehren(ctx context.Context, l *laufzeit, j job.Job) bool {
	art := job.Arten[j.Art]
	limit := 10 * time.Minute
	if art.Exklusiv {
		limit = 3 * time.Hour
	}
	jctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// Herzschlag alle zwei Sekunden, solange der Ausführer lebt.
	stopBeat := make(chan struct{})
	defer close(stopBeat)
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stopBeat:
				return
			case <-t.C:
				l.js.Herzschlag(context.Background(), j.ID)
			}
		}
	}()
	beat := func() { l.js.Herzschlag(context.Background(), j.ID) }
	abschluss := func(zustand, code, ergebnis string) {
		bg := context.Background()
		if cur, err := l.js.Holen(bg, j.ID); err == nil && cur.Zustand == job.CancelRequested && zustand == job.Succeeded {
			zustand = job.Succeeded // abgeschlossen, bevor der Abbruchwunsch wirken konnte
		}
		if err := l.js.Abschluss(bg, j.ID, zustand, code, ergebnis); err != nil {
			log.Printf("Auftrag %d nicht abgeschlossen: %v", j.ID, err)
		}
		switch zustand {
		case job.Failed:
			l.ev.RecordParam(bg, "JOB_FEHLGESCHLAGEN", "system", j.Art)
		case job.Succeeded:
			// Was jetzt gelang, steht nicht länger als Problem im Adminbereich.
			for _, a := range gleicherZweck(j.Art) {
				l.ev.ResolveParam(bg, "JOB_FEHLGESCHLAGEN", "system", a)
			}
		}
	}
	if err := l.js.Setze(jctx, j.ID, job.Running); err != nil {
		abschluss(job.Failed, "JOB_ZUSTAND", "")
		return false
	}
	if art.Exklusiv && j.Art != sicherung.UmzugEndeJob && umzugOffen() {
		// Für einen Umzug angehalten (SPEC.md 17.6): Der gesicherte Stand gilt,
		// Dienste starten nicht.
		abschluss(job.Failed, "UMZUG_AKTIV", "")
		return false
	}
	switch j.Art {
	case "selbsttest":
		abschluss(selbsttestAusfuehren(jctx, l, j))
	case "wartung", "update-sofort", "update-netz":
		seiteStoppen := wartungsseiteFuehren(l, j.ID)
		z, c, e := wartungAusfuehren(jctx, l, j, j.Art != "wartung", beat)
		seiteStoppen()
		abschluss(z, c, e)
		neustart := z == job.Succeeded && strings.Contains(e, `"neustart":true`)
		if neustart {
			// Hinweis für die Verwaltungsdomains bis zum Neustart.
			job.WartungsseiteSchreiben(j, true)
		} else {
			job.WartungsseiteEntfernen()
		}
		return neustart
	case "lueckenabgleich":
		abschluss(lueckenabgleichAusfuehren(jctx, l, j))
	case "reputation":
		abschluss(reputationAusfuehren(jctx, l, j))
	case "integritaet":
		abschluss(integritaetAusfuehren(jctx, l, j))
	case "sicherung-klein":
		abschluss(sicherungAusfuehren(jctx, l, j))
	case sicherung.UmzugEndeJob:
		abschluss(umzugEndeAusfuehren(jctx, l, j))
	case "etherpad-abwahl":
		abschluss(etherpadAbwahlAusfuehren(jctx, l, j))
	case "erscheinungsbild":
		abschluss(erscheinungsbildAusfuehren(jctx, l, j))
	case "etherpad-anwahl":
		abschluss(etherpadAnwahlAusfuehren(jctx, l, j, beat))
	case "etherpad-vergroessern":
		abschluss(etherpadVergroessernAusfuehren(jctx, l, j))
	case "nextcloud-vergroessern":
		abschluss(nextcloudVergroessernAusfuehren(jctx, l, j))
	case "nextcloud-anwahl":
		abschluss(nextcloudAnwahlAusfuehren(jctx, l, j, beat))
	case "nextcloud-abwahl":
		abschluss(nextcloudAbwahlAusfuehren(jctx, l, j))
	case "abkuerzungen":
		abschluss(abkuerzungenAusfuehren(jctx, l, j))
	case "lernen-pruefen":
		abschluss(lernenPruefenAusfuehren(jctx, l, j))
	case "lernen-anwahl":
		abschluss(lernenAnwahlAusfuehren(jctx, l, j))
	case "lernen-abwahl":
		abschluss(lernenAbwahlAusfuehren(jctx, l, j))
	case "tordateien-pruefen":
		abschluss(torDateienPruefenAusfuehren(jctx, l, j))
	case "tordateien-anwahl":
		abschluss(torDateienAnwahlAusfuehren(jctx, l, j))
	case "tordateien-abwahl":
		abschluss(torDateienAbwahlAusfuehren(jctx, l, j))
	case "tordateien-vergroessern":
		abschluss(torDateienVergroessernAusfuehren(jctx, l, j))
	case "xmpp-pruefen":
		abschluss(xmppPruefenAusfuehren(jctx, l, j))
	case "xmpp-anwahl":
		abschluss(xmppAnwahlAusfuehren(jctx, l, j))
	case "xmpp-abwahl":
		abschluss(xmppAbwahlAusfuehren(jctx, l, j))
	case "xmpp-einstellungen":
		abschluss(xmppEinstellungenAusfuehren(jctx, l, j))
	case "xmpp-vergroessern":
		abschluss(xmppVergroessernAusfuehren(jctx, l, j))
	case "gps-pruefen":
		abschluss(gpsPruefenAusfuehren(jctx, l, j))
	case "gps-anwahl":
		abschluss(gpsAnwahlAusfuehren(jctx, l, j))
	case "gps-abwahl":
		abschluss(gpsAbwahlAusfuehren(jctx, l, j))
	case "gps-karte":
		abschluss(gpsKarteAusfuehren(jctx, l, j))
	default:
		abschluss(job.Failed, "JOB_ART_UNBEKANNT", "")
	}
	return false
}

func selbsttestAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	fp := &jobFortschritt{ctx: ctx, js: l.js, id: j.ID, n: len(job.Arten[j.Art].Schritte)}
	erg, err := selbsttest.Ausfuehren(ctx, fp, l.db)
	if errors.Is(err, context.Canceled) && fp.Abbruch() {
		return job.Cancelled, "", ""
	}
	if err != nil {
		return job.Failed, "SELBSTTEST_FEHLER", ""
	}
	if cur, _ := l.js.Holen(ctx, j.ID); cur.Zustand == job.CancelRequested {
		return job.Cancelled, "", ""
	}
	l.js.Setze(ctx, j.ID, job.Verifying)
	b, err := json.Marshal(erg)
	if err != nil || len(b) > 65536 {
		return job.Failed, "SELBSTTEST_ERGEBNIS_ZU_GROSS", ""
	}
	if erg.Anzahl(selbsttest.Problem) > 0 {
		l.ev.RecordParam(ctx, "SELBSTTEST_PROBLEME", "system", "")
	} else {
		l.ev.ResolveParam(ctx, "SELBSTTEST_PROBLEME", "system", "")
	}
	if erg.Nextcloud != nil {
		// Ereignisse je Regelgruppe setzt der Broker (SPEC.md 10.4: täglich, Abweichung als Fehler).
		if err := brokerOp(ctx, "nextcloud.pruefung", erg.Nextcloud); err != nil {
			l.ev.RecordParam(ctx, "SELBSTTEST_PROBLEME", "system", "")
		}
	}
	if erg.ZertifikatTage >= 0 && erg.ZertifikatTage < 14 {
		l.ev.RecordParam(ctx, "ZERTIFIKAT_LAEUFT_AB", "system", "")
	} else if erg.ZertifikatTage >= 14 {
		l.ev.ResolveParam(ctx, "ZERTIFIKAT_LAEUFT_AB", "system", "")
	}
	return job.Succeeded, "", string(b)
}

// --- Selbsttest im Terminal (root) ------------------------------------------

func selbsttestCmd(stdout, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Der Selbsttest im Terminal läuft nur als root (sudo). Im Adminbereich gibt es dafür einen Knopf.")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := broker.Call(ctx, "job.starten", map[string]string{"art": "selbsttest"})
	if err != nil || !r.OK {
		fmt.Fprintln(stderr, "Der Selbsttest konnte nicht gestartet werden: Systembroker nicht erreichbar.")
		return 1
	}
	var start struct {
		ID int64 `json:"id"`
	}
	b, _ := json.Marshal(r.Daten)
	json.Unmarshal(b, &start)
	j, ok := folgeJob(ctx, stdout, start.ID)
	if !ok {
		return 1
	}
	if j.Zustand != job.Succeeded {
		fmt.Fprintf(stdout, "Selbsttest %s (%s).\n", job.ZustandText[j.Zustand], j.Fehlercode)
		return 1
	}
	var erg selbsttest.Ergebnis
	json.Unmarshal([]byte(j.Ergebnis), &erg)
	for _, p := range erg.Pruefungen {
		fmt.Fprintf(stdout, "[%s] %s – %s\n    %s\n", selbsttest.StatusText[p.Status], p.Bereich, p.Titel, p.Text)
		if p.Schritt != "" {
			fmt.Fprintf(stdout, "    Nächster Schritt: %s\n", p.Schritt)
		}
	}
	fmt.Fprintf(stdout, "\n%d in Ordnung, %d Hinweise, %d Probleme, %d nicht prüfbar.\n",
		erg.Anzahl(selbsttest.OK), erg.Anzahl(selbsttest.Hinweis), erg.Anzahl(selbsttest.Problem), erg.Anzahl(selbsttest.NichtPruefbar))
	if erg.Anzahl(selbsttest.Problem) > 0 {
		return 3
	}
	return 0
}

// updateCmd prüft sofort auf neue Freigaben, installiert die höchste gültige
// ohne Wartezeit und danach die Debian-Updates (derselbe Ablauf wie der
// tägliche Wartungslauf, SPEC.md 18.4), mit Fortschrittsanzeige.
func updateCmd(args []string, stdout, stderr io.Writer) int {
	art := "update-sofort"
	switch {
	case len(args) == 1 && args[0] == "--netz-bestaetigen":
		art = "update-netz"
	case len(args) != 0:
		fmt.Fprintln(stderr, "Aufruf: sudo familienwoelkchen update [--netz-bestaetigen]")
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Das Update im Terminal läuft nur als root (sudo).")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if art == "update-netz" {
		fmt.Fprint(stdout, netzVorabText)
	}
	r, err := broker.Call(ctx, "job.starten", map[string]string{"art": art})
	if err != nil || !r.OK {
		fmt.Fprintln(stderr, "Das Update konnte nicht gestartet werden: Systembroker nicht erreichbar.")
		return 1
	}
	var start struct {
		ID             int64 `json:"id"`
		BereitsLaufend bool  `json:"bereits_laufend"`
	}
	b, _ := json.Marshal(r.Daten)
	json.Unmarshal(b, &start)
	if start.BereitsLaufend {
		fmt.Fprintln(stdout, "Es läuft bereits ein Update; dessen Fortschritt wird angezeigt.")
	}
	j, ok := folgeJob(ctx, stdout, start.ID)
	if !ok {
		return 1
	}
	var e struct {
		U1 updateErgebnis
		U2 struct {
			Zustand string
			Pakete  int
			Grund   string
		}
		Nextcloud nextcloud.UpdateErgebnis
		Neustart  bool
	}
	json.Unmarshal([]byte(j.Ergebnis), &e)
	fmt.Fprintln(stdout, "FamilienWölkchen: "+e.U1.Text())
	if e.U2.Zustand == "" {
		fmt.Fprintln(stdout, "Debian-Updates: in diesem Lauf nicht installiert; der nächste Lauf holt sie nach.")
	} else {
		z := map[string]string{"zurueckgestellt": "zurückgestellt", "fehler": "fehlgeschlagen"}[e.U2.Zustand]
		if z == "" {
			z = e.U2.Zustand
		}
		if g := ereignis.UpdateGrund[e.U2.Grund]; g != "" {
			z += ", " + g
		}
		fmt.Fprintf(stdout, "Debian-Updates: %s (%d Pakete)\n", z, e.U2.Pakete)
	}
	if z := e.Nextcloud.Zustand; z != "" {
		fmt.Fprintf(stdout, "Nextcloud: %s\n", nextcloudZeile(e.Nextcloud))
	}
	if e.Neustart {
		fmt.Fprintln(stdout, "Der Server startet in einer Minute einmal neu, damit die Updates wirksam werden.")
	}
	if j.Zustand != job.Succeeded {
		fmt.Fprintf(stdout, "Auftrag %s (%s).\n", job.ZustandText[j.Zustand], j.Fehlercode)
		return 1
	}
	return 0
}

// updateErgebnis ist der Teil des Wartungsergebnisses zur eigenen Freigabe.
type updateErgebnis struct {
	Zustand, Version, Grund string
	Frei, Noetig            uint64
	Befunde                 []string
}

// Text sagt, was mit der Freigabe geschah und was fehlt.
func (u updateErgebnis) Text() string {
	t := map[string]string{"keine": "keine neue Freigabe", "geplant": "geplant", "installiert": "installiert", "zurueckgestellt": "zurückgestellt",
		"zurueckgenommen": "fehlgeschlagen, auf den vorherigen Stand zurückgenommen", "offen": "fehlgeschlagen, Rücknahme nicht vollständig", "fehler": "fehlgeschlagen",
		"": "nicht geprüft"}[u.Zustand]
	if u.Version != "" {
		t += " (" + u.Version + ")"
	}
	if u.Zustand != "zurueckgestellt" {
		return t
	}
	if g := ereignis.UpdateGrund[u.Grund]; g != "" {
		t += ": " + g
	}
	if u.Noetig > 0 {
		t += ", frei " + bedarf.GBText(u.Frei) + ", nötig " + bedarf.GBText(u.Noetig)
	}
	if len(u.Befunde) > 0 {
		t += " – " + strings.Join(u.Befunde, "; ")
	}
	return t + ". Die installierte Version läuft weiter."
}

// folgeJob zeigt den Fortschritt eines Jobs mit der Terminalanzeige (SPEC.md
// 9.6): Die Animation bewegt sich nur, solange der Ausführer Herzschläge
// schreibt; bleiben sie aus, erscheint der Hinweis ohne Rückmeldung.
func folgeJob(ctx context.Context, stdout io.Writer, id int64) (job.Job, bool) {
	var j job.Job
	if id <= 0 {
		return j, false
	}
	hole := func() bool {
		r, err := broker.Call(ctx, "job.status", map[string]int64{"id": id})
		if err != nil || !r.OK {
			return false
		}
		b, _ := json.Marshal(r.Daten)
		return json.Unmarshal(b, &j) == nil
	}
	if !hole() {
		fmt.Fprintln(stdout, "Auftrag nicht abrufbar.")
		return j, false
	}
	art := job.Arten[j.Art]
	steps := make([]progress.Step, len(art.Schritte))
	for i, s := range art.Schritte {
		steps[i] = progress.Step{Name: s, Max: 3 * time.Minute}
	}
	disp := progress.New(art.Name, steps, progress.Options{Out: stdout})
	disp.Start()
	schritt, beat := -1, int64(0)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var brokerWeg time.Time
	gewartet := ""
	netz := netzAnsage{lesen: install.LeseNetzWarten, jetzt: time.Now, zeile: disp.Println, taetigkeit: disp.Activity, terminal: disp.Interactive()}
	for {
		// Vor dem Abruf des Auftrags: Die Aufforderung muss auch erscheinen,
		// während das Update den Broker neu startet.
		if j.Art == "update-netz" && netz.takt() {
			brokerWeg = time.Time{}
		}
		if j.Zustand == job.Queued {
			// Warten sichtbar machen, statt minutenlang zu schweigen.
			disp.Heartbeat()
			if t := warteText(j, install.Laeuft); t != "" && t != gewartet {
				gewartet = t
				disp.Println(t)
			}
		}
		if j.Schritt != schritt && j.Schritt < len(steps) && j.Zustand != job.Queued {
			schritt = j.Schritt
			disp.Begin(schritt, steps[schritt].Name)
		}
		if j.Herzschlag != beat {
			beat = j.Herzschlag
			disp.Heartbeat()
		}
		if job.IsFinal(j.Zustand) {
			disp.Finish(j.Zustand == job.Succeeded, job.ZustandText[j.Zustand])
			return j, true
		}
		select {
		case <-ctx.Done():
			broker.Call(context.Background(), "job.abbrechen", map[string]int64{"id": id})
			disp.Finish(false, "Abbruch angefordert")
			return j, false
		case <-t.C:
		}
		if !hole() {
			// Updates starten den Broker planmäßig neu: kurze Ausfälle abwarten.
			if brokerWeg.IsZero() {
				brokerWeg = time.Now()
				disp.Println("Der Systembroker startet gerade neu (Teil der Wartung); die Anzeige wartet.")
			}
			if time.Since(brokerWeg) > 5*time.Minute {
				disp.Finish(false, "Systembroker nicht erreichbar")
				return j, false
			}
			continue
		}
		brokerWeg = time.Time{}
	}
}

// warteText sagt, worauf ein wartender Auftrag wartet; leer kurz nach dem
// Start, solange noch nichts zu erkennen ist.
func warteText(j job.Job, installer func() bool) string {
	switch {
	case j.WartetAuf != "":
		return "Der Auftrag wartet, bis „" + j.WartetAuf + "“ fertig ist, und beginnt dann von selbst."
	case installer():
		return "Der Auftrag wartet, bis die laufende Installation fertig ist, und beginnt dann von selbst."
	}
	return ""
}

// --- Vorangestellte Protokollauswertung (fw-protokoll) ----------------------

func protokollCmd(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pid, _ := strconv.Atoi(os.Getenv("LISTEN_PID"))
	n, _ := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	os.Unsetenv("LISTEN_PID")
	os.Unsetenv("LISTEN_FDS")
	os.Unsetenv("LISTEN_FDNAMES")
	if pid != os.Getpid() || n != 1 {
		fmt.Fprintln(stderr, "kein Syslog-Socket von systemd übergeben (nur über familienwoelkchen-protokoll.socket startbar)")
		return 2
	}
	f := os.NewFile(3, "syslog")
	pc, err := net.FilePacketConn(f)
	f.Close()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	uc, ok := pc.(*net.UnixConn)
	if !ok {
		fmt.Fprintln(stderr, "übergebener Socket ist kein Unix-Datagramm-Socket")
		return 1
	}
	ln, err := protokoll.ListenDiagnose(protokoll.DiagnoseSocket)
	if err != nil {
		fmt.Fprintln(stderr, "Diagnosesocket:", err)
		return 1
	}
	d := &protokoll.Dienst{Broker: brokerOp}
	if _, err := os.Stat(mail.KonfigPfad); err == nil {
		// Mailserver eingerichtet: Zustellsummen an den Maildienst (SPEC.md 15.4).
		d.Zaehler = &protokoll.Zustellzaehler{}
		go d.Zaehler.Weitergeben(ctx, protokoll.MeldeIntervall, func(c context.Context, s protokoll.Summen) error {
			return lokalrpc.Aufruf(c, mail.Socket, "zustellungen", s, nil)
		})
	}
	go d.BedieneDiagnose(ctx, ln)
	if err := d.EmpfangeSyslog(ctx, uc); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// --- Live-Diagnose (root, Terminal) -----------------------------------------

// diagnoseNamen sind die Dienste der Live-Diagnose in fester Reihenfolge
// (eine Quelle: ereignis.DiagnoseDienste).
func diagnoseNamen() []string {
	n := make([]string, 0, len(ereignis.DiagnoseDienste))
	for k := range ereignis.DiagnoseDienste {
		n = append(n, k)
	}
	slices.Sort(n)
	return n
}

func diagnoseCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "Aufruf: sudo familienwoelkchen diagnose DIENST")
		fmt.Fprintln(stderr, "Dienste: "+strings.Join(diagnoseNamen(), ", "))
		return 2
	}
	if _, ok := ereignis.DiagnoseDienste[args[0]]; !ok {
		fmt.Fprintln(stderr, "Unbekannter Dienst. Möglich: "+strings.Join(diagnoseNamen(), ", "))
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Live-Diagnose ist nur für root (sudo).")
		return 2
	}
	if _, err := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS); err != nil {
		fmt.Fprintln(stderr, "Die Live-Diagnose erscheint nur auf dem Bildschirm; eine Umleitung in Dateien oder Programme ist nicht vorgesehen, weil die Rohausgabe Adressen von Besuchern enthalten kann.")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	var dl net.Dialer
	c, err := dl.DialContext(ctx, "unix", protokoll.DiagnoseSocket)
	if err != nil {
		fmt.Fprintln(stderr, "Die vorangestellte Auswertung ist nicht erreichbar („systemctl status familienwoelkchen-protokoll“).")
		return 1
	}
	defer c.Close()
	req, _ := json.Marshal(protokoll.Anfrage{Dienst: args[0]})
	c.Write(append(req, '\n'))
	rd := bufio.NewReader(c)
	first, err := rd.ReadString('\n')
	if err != nil || first != "OK\n" {
		fmt.Fprintln(stderr, "Abgelehnt:", first)
		return 1
	}
	fmt.Fprintf(stdout, "Live-Diagnose für %s. Beenden mit Strg+C; endet spätestens nach 60 Minuten.\n", ereignis.DiagnoseDienste[args[0]])
	fmt.Fprintln(stdout, "Die Ausgabe kann Adressen von Besuchern enthalten. Gespeichert wird nichts; der Adminbereich zeigt den laufenden Abgriff an.")
	go func() { <-ctx.Done(); c.Close() }()
	io.Copy(stdout, rd)
	fmt.Fprintln(stdout, "\nLive-Diagnose beendet.")
	return 0
}

// etherpadAbwahlAusfuehren löscht alle Pads aus dem Livebestand, bevor der
// Dienst stoppt, und entfernt Etherpad aus der Konfiguration (SPEC.md 3.3.1).
// erscheinungsbildAusfuehren stellt Stylesheet und Nextcloud auf das
// gespeicherte Erscheinungsbild um (SPEC.md 10.1).
func erscheinungsbildAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	if err := install.ErscheinungsbildAnwenden(ctx, schritt); err != nil {
		return job.Failed, "ERSCHEINUNGSBILD_FEHLER", ""
	}
	return job.Succeeded, "", ""
}

func etherpadAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	schritt(0)
	st, err := install.LoadState()
	if err != nil || st == nil || !st.Inputs.Etherpad {
		return job.Failed, "ETHERPAD_NICHT_GEWAEHLT", ""
	}
	if etherpad.Installiert() {
		c, err := etherpad.NeuerClient()
		if err != nil {
			return job.Failed, "ETHERPAD_NICHT_ERREICHBAR", ""
		}
		if _, err := c.AlleLoeschen(ctx); err != nil {
			// Ohne bestätigte Löschung wird nichts weiter abgebaut.
			return job.Failed, "ETHERPAD_NICHT_ERREICHBAR", ""
		}
	}
	if err := install.EtherpadAbwaehlen(ctx, schritt); err != nil {
		return job.Failed, "ETHERPAD_ABWAHL_FEHLER", ""
	}
	l.ev.Record(ctx, "ETHERPAD_ABGEWAEHLT", "etherpad")
	return job.Succeeded, "", ""
}

// nextcloudZeile fasst ein Nextcloud-Update für das Terminal zusammen.
func nextcloudZeile(n nextcloud.UpdateErgebnis) string {
	t := n.Zustand
	if n.Nach != "" && n.Zustand != "keine" {
		t += " " + n.Von + " → " + n.Nach
	} else if n.Von != "" {
		t += " " + n.Von
	}
	if n.Notizen != "" && n.Zustand != "keine" {
		t += ", Notizen " + n.Notizen
	}
	if g := n.Schritt; g != "" {
		t += " – " + ereignis.NCGrund[g]
	} else if g := n.Grund; g != "" {
		t += " – " + ereignis.NCGrund[g]
	}
	return t
}

// gleicherZweck nennt die Auftragsarten, deren früherer Fehlschlag mit dem
// Erfolg dieser Art erledigt ist: Alle Update-Aufträge bringen den Server auf
// denselben Stand.
func gleicherZweck(art string) []string {
	updates := []string{"wartung", "update-sofort", "update-netz"}
	if slices.Contains(updates, art) {
		return updates
	}
	return []string{art}
}
