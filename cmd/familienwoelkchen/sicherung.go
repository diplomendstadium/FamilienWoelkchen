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
	"log"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	lernensicherung "github.com/diplomendstadium/FamilienWoelkchen/internal/lernen/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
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
	if lernensicherung.Installiert() {
		a = append(a, lernensicherung.Adapter{})
		aus = append(aus, lernensicherung.AusschlussSchluessel)
	}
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
	return []sicherung.Adapter{sicherung.Betrieb{DB: l.db, NachImpressum: install.SchreibeImpressum, NachAbkuerzungen: func() error {
		// Die Prüfung läuft nach der Wiederherstellung als eigener Auftrag.
		if _, err := l.js.Anlegen(context.Background(), "abkuerzungen", "root"); err != nil && !errors.Is(err, job.ErrBelegt) {
			return err
		}
		return nil
	}}, nextcloud.Adapter{}, etherpad.Adapter{},
		vpn.Adapter{ULAUebernehmen: ulaUebernehmen, Mitsichern: []string{install.StateFile}}, dnsfilter.Adapter{}, mailAdapter(), lernensicherung.Adapter{}}
}

// lernenGewaehltWiederherstellung meldet, ob die Lernspiele gewählt sind
// (im Test ersetzbar).
var lernenGewaehltWiederherstellung = lernen.Gewaehlt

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
	gid, _ := strconv.Atoi(adm.Gid)
	res := &platte.Reservierungen{DB: l.db, Messen: func() (platte.Messung, error) { return platte.Messen(platte.Pfad) }}
	id, err := res.Reservieren(ctx, "sicherung-klein", sicherung.MaxKleinesArchiv*2, time.Hour)
	if err != nil {
		return job.Failed, "SICHERUNG_KEIN_PLATZ", ""
	}
	defer res.Freigeben(context.Background(), id)
	l.js.Fortschritt(ctx, j.ID, 1, 333)
	m := basisManifest(ctx, l)
	m.Fristen = map[string]string{"archiv": "Lokales Archiv: Zugriff und Löschung 48 Stunden nach Erstellung"}
	adapter, aus := adapterListe(l)
	m.Ausschluesse = aus
	// Die Adapter halten Dienste an und starten sie selbst wieder. Der Vermerk
	// sorgt dafür, dass das auch nach einem Absturz geschieht (Audit v2.3, M-16).
	sp, _ := json.Marshal(sicherung.VollSperreDaten{Nextcloud: nextcloud.Installiert(), Mail: mail.Installiert(), Seit: time.Now().Unix()})
	if err := os.WriteFile(sicherung.KleinSperre, sp, 0o600); err != nil {
		return job.Failed, "SICHERUNG_FEHLER", ""
	}
	defer func() {
		if _, err := sperrenAufheben(context.Background(), sicherung.KleinSperre); err != nil {
			log.Printf("Dienste nach der Sicherung nicht vollständig gestartet, nächster Versuch folgt: %v", err)
		}
	}()
	a, err := sicherung.Erstellen(ctx, l.db, sicherung.ArchivDir, gid, empf, m, adapter, time.Now())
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
	if adm, err := user.Lookup("fw-admin"); err == nil {
		gid, _ := strconv.Atoi(adm.Gid)
		if err := sicherung.AltbestandUebernehmen(ctx, l.db, sicherung.ArchivDirAlt, sicherung.ArchivDir, gid, now); err != nil {
			log.Printf("Frühere Sicherungsablage nicht übernommen: %v", err)
		}
	}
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

// restoreHilfe beschreibt den Befehl.
const restoreHilfe = `Aufruf:
  sudo familienwoelkchen restore --archiv DATEI.age [--pruefen]
      fragt verdeckt nach dem privaten Schlüssel (Terminal)
  cat schluessel.txt DATEI.age | ssh root@SERVER familienwoelkchen restore --archiv - [--pruefen | --ja]
      liest Schlüssel und Archiv aus der Eingabe (großes Vollbackup ohne Kopie auf dem Server)
--pruefen prüft nur und ändert nichts. Ohne Terminal bestätigt --ja die Wiederherstellung nach erfolgreicher Prüfung.`

// restoreOptionen sind die Argumente von restore.
type restoreOptionen struct {
	archiv      string
	pruefen, ja bool
}

func restoreArgs(args []string) (restoreOptionen, bool) {
	var o restoreOptionen
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--archiv":
			if i+1 >= len(args) || o.archiv != "" {
				return o, false
			}
			i++
			o.archiv = args[i]
		case "--pruefen":
			o.pruefen = true
		case "--ja":
			o.ja = true
		default:
			return o, false
		}
	}
	return o, o.archiv != "" && !(o.pruefen && o.ja)
}

// schluesselVorspann liest einen age-Schlüssel vom Anfang der Eingabe
// (Kommentarzeilen wie in age-keygen-Dateien sind erlaubt); danach folgt das
// Archiv im selben Strom.
func schluesselVorspann(r *bufio.Reader) (string, error) {
	gelesen := 0
	for gelesen < 4096 {
		z, err := r.ReadString('\n')
		gelesen += len(z)
		s := strings.TrimSpace(z)
		switch {
		case strings.HasPrefix(s, "AGE-SECRET-KEY-1"):
			return s, nil
		case s == "" || strings.HasPrefix(s, "#"):
		default:
			return "", errors.New("vor dem Archiv steht kein privater age-Schlüssel")
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("Schlüssel nicht gefunden")
}

func istTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

func restoreCmd(args []string, stdout, stderr io.Writer) int {
	o, ok := restoreArgs(args)
	if !ok {
		fmt.Fprintln(stderr, restoreHilfe)
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Wiederherstellung ist nur für root (sudo).")
		return 2
	}
	st, err := install.LoadState()
	if err != nil || st == nil || st.Phase != install.PhaseComplete {
		fmt.Fprintln(stderr, "Zuerst FamilienWölkchen vollständig installieren (README), dann wiederherstellen.")
		return 1
	}
	ein := bufio.NewReaderSize(os.Stdin, 64<<10)
	var quelle io.Reader
	var key string
	if o.archiv == "-" {
		if istTerminal(os.Stdin) {
			fmt.Fprintln(stderr, "Mit --archiv - kommen Schlüssel und Archiv aus der Eingabe, nicht aus dem Terminal.\n"+restoreHilfe)
			return 2
		}
		if key, err = schluesselVorspann(ein); err != nil {
			fmt.Fprintln(stderr, "Vor dem Archiv fehlt der private Sicherungsschlüssel (Zeile AGE-SECRET-KEY-1…, etwa „cat schluessel.txt ARCHIV.age | …“). Es wurde nichts verändert.")
			return 1
		}
		quelle = ein
	} else {
		f, err := os.Open(o.archiv)
		if err != nil {
			fmt.Fprintln(stderr, "Archiv nicht lesbar.")
			return 1
		}
		defer f.Close()
		if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
			fmt.Fprintln(stderr, "Das Archiv muss eine reguläre Datei sein.")
			return 1
		}
		quelle = bufio.NewReaderSize(f, 64<<10)
		if istTerminal(os.Stdin) {
			fmt.Fprint(stdout, "Privater Sicherungsschlüssel (AGE-SECRET-KEY-1…, Eingabe unsichtbar): ")
			key, err = verdecktLesen(os.Stdin)
			fmt.Fprintln(stdout)
		} else {
			key, err = schluesselVorspann(ein)
		}
		if err != nil {
			fmt.Fprintln(stderr, "Eingabe abgebrochen.")
			return 1
		}
	}
	id, err := sicherung.ParseSchluessel(key)
	key = ""
	if err != nil {
		fmt.Fprintln(stderr, "Das ist kein privater age-Schlüssel.")
		return 1
	}
	// Bestätigung: im Terminal per Eingabe, sonst nur mit --ja.
	var tty *os.File
	if !o.pruefen && !o.ja {
		if istTerminal(os.Stdin) {
			tty = os.Stdin
		} else if t, err := os.Open("/dev/tty"); err == nil && istTerminal(t) {
			tty = t
			defer t.Close()
		} else {
			fmt.Fprintln(stderr, "Ohne Terminal zuerst mit --pruefen prüfen und dann mit --ja wiederherstellen.")
			return 2
		}
	}
	_, frm, _, err := installierteFreigabe(context.Background())
	if err != nil {
		fmt.Fprintln(stderr, "Die installierte Freigabe ist nicht lesbar. Zuerst „sudo familienwoelkchen install“ ausführen, dann wiederherstellen.")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if o.pruefen {
		fmt.Fprintln(stdout, "Prüfe das Archiv vollständig, ohne etwas zu ändern …")
	} else {
		fmt.Fprintln(stdout, "Prüfe das Archiv und stelle es neben dem Bestand bereit; noch wird nichts ersetzt …")
	}
	leser := sicherung.Leser{Adapter: ad, NurPruefen: o.pruefen, Manifest: func(m sicherung.Manifest) error {
		return sicherung.PruefeManifest(m, ad, st.Version, frm.Paths.RestoreFromMinimumVersion, vergl)
	}}
	in, err := leser.Lesen(ctx, quelle, id)
	if err != nil {
		fmt.Fprintf(stderr, "Archiv abgelehnt: %v. Es wurde nichts verändert.\n", err)
		if errors.Is(err, sicherung.ErrFormat) || errors.Is(err, sicherung.ErrInhalt) {
			fmt.Fprintln(stderr, "Ist der Download vollständig? Ein abgebrochenes oder abgeschnittenes Archiv lässt sich nicht lesen.")
		}
		return 1
	}
	verwerfen := func() {
		for _, a := range ad {
			if sa, ok := a.(sicherung.StromAdapter); ok {
				sa.Verwerfen()
			}
		}
	}
	m := in.Manifest
	art := "kleine Sicherung"
	if m.Art == "voll" {
		art = "Vollbackup"
	}
	fmt.Fprintf(stdout, "Sicherung vom %s (%s, Programmversion %s, Domain %s)\n", m.Erstellt, art, m.Programmversion, m.Domain)
	for _, k := range m.Komponenten {
		fmt.Fprintf(stdout, "  Komponente: %s\n", ad[k.Name].Titel())
	}
	fmt.Fprintln(stdout, "Nicht enthalten:")
	for _, a := range m.Ausschluesse {
		fmt.Fprintf(stdout, "  – %s\n", a)
	}
	if o.pruefen {
		b, _ := json.Marshal(sicherung.Geprueft{Zeit: time.Now().Unix(), Erstellt: m.Erstellt, Art: art})
		betriebdb.SetzeEinstellung(ctx, l.db, sicherung.SchluesselGeprueft, string(b), time.Now())
		fmt.Fprintln(stdout, "Prüfung bestanden: Das Archiv ist vollständig und mit deinem Schlüssel lesbar. Es wurde nichts verändert; das Datum der Prüfung steht jetzt unter „Sicherung“.")
		return 0
	}
	for _, k := range m.Komponenten {
		if k.Name == "lernen" && !lernenGewaehltWiederherstellung() {
			verwerfen()
			fmt.Fprintln(stderr, "Die Sicherung enthält die Lernspiele, die auf diesem Server nicht gewählt sind. Erst im Adminbereich unter „Lernspiele“ wählen, dann erneut wiederherstellen. Es wurde nichts verändert.")
			return 1
		}
	}
	fmt.Fprintln(stdout, "Die Zugänge admin, mail und vpn dieser Installation bleiben unverändert. Eine Sicherung kann ältere Einstellungen zurückbringen.")
	if tty != nil {
		fmt.Fprint(stdout, "Zum Wiederherstellen „wiederherstellen“ eintippen: ")
		line, _ := bufio.NewReader(tty).ReadString('\n')
		if strings.TrimSpace(line) != "wiederherstellen" {
			verwerfen()
			fmt.Fprintln(stdout, "Abgebrochen; es wurde nichts verändert.")
			return 1
		}
	}
	// Kein Installer neben einer Wiederherstellung (Prüfung v2.6, E-1).
	freiInst, ok, err := install.Sperren()
	if err != nil || !ok {
		verwerfen()
		fmt.Fprintln(stderr, "Gerade läuft eine Installation oder ein Update. Bitte warten, bis sie fertig ist, und dann erneut wiederherstellen. Es wurde nichts verändert.")
		return 1
	}
	defer freiInst()
	// Als Auftrag „restore“ angemeldet: Updates und Sicherungen warten, und
	// das Anhalten der Dienste gilt nicht als Ausfall (SPEC.md 16.4, 17.5).
	jid, err := restoreAnmelden(ctx, l)
	if err != nil {
		verwerfen()
		if errors.Is(err, job.ErrBelegt) {
			fmt.Fprintln(stderr, "Gerade läuft ein anderer Auftrag (etwa ein Update oder eine Sicherung). Bitte warten, bis er fertig ist (Adminbereich, Aufträge), und dann erneut wiederherstellen. Es wurde nichts verändert.")
		} else {
			fmt.Fprintln(stderr, "Betriebsspeicher nicht nutzbar. Es wurde nichts verändert.")
		}
		return 1
	}
	frei, ok, err := sysx.Sperren(sicherung.RueckwegSperre)
	if err != nil || !ok {
		verwerfen()
		l.js.Abschluss(context.Background(), jid, job.Failed, "", "")
		fmt.Fprintln(stderr, "Eine frühere Wiederherstellung wird gerade zurückgenommen. Bitte in einigen Minuten erneut versuchen. Es wurde nichts verändert.")
		return 1
	}
	defer frei()
	herzStop := restoreHerzschlag(l, jid)
	ergebnis := job.Failed
	defer func() {
		herzStop()
		l.js.Abschluss(context.Background(), jid, ergebnis, "", "")
	}()
	komponenten := map[string]sicherung.Komponente{}
	var namen []string
	for _, k := range m.Komponenten {
		komponenten[k.Name] = k
		namen = append(namen, k.Name)
	}
	fmt.Fprintln(stdout, "Sichere den jetzigen Stand als Rückweg und ersetze dann die Komponenten …")
	err = sicherung.Wiederherstellung{Dir: sicherung.RueckwegDir, Adapter: ad}.Ausfuehren(ctx, namen, func(n string) error {
		fmt.Fprintf(stdout, "  %s\n", ad[n].Titel())
		if sa, ok := ad[n].(sicherung.StromAdapter); ok && hatGrosse(komponenten[n], sa) {
			return sa.WiederherstellenBereit(ctx, in.Dateien[n])
		}
		return ad[n].Wiederherstellen(ctx, in.Dateien[n])
	})
	verwerfen()
	if err != nil {
		fmt.Fprintf(stderr, "Wiederherstellung fehlgeschlagen: %v\n", err)
		if errors.Is(err, sicherung.ErrRuecknahmeOffen) {
			l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "offen")
			fmt.Fprintln(stderr, "Auch die Rücknahme gelang nicht vollständig; der Server versucht sie in den nächsten Minuten erneut. Der Stand davor liegt unter "+sicherung.RueckwegDir+".")
			return 1
		}
		l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "zurueckgenommen")
		fmt.Fprintln(stderr, "Alle Komponenten sind wieder auf dem Stand vor der Wiederherstellung.")
		return 1
	}
	ergebnis = job.Succeeded
	l.ev.RecordParam(ctx, "SICHERUNG_WIEDERHERGESTELLT", "system", "")
	fmt.Fprintln(stdout, "Wiederhergestellt. Bitte die Einstellungen im Adminbereich prüfen.")
	for _, k := range m.Komponenten {
		if k.Name == "vpn" {
			fmt.Fprintln(stdout, "VPN: Die wiederhergestellten Geräte bleiben gesperrt. Unter vpn. die Geräteliste prüfen (Unbekanntes widerrufen oder löschen) und sie dann freigeben.")
		}
		if k.Name == "lernen" {
			fmt.Fprintln(stdout, "Lernspiele: Alle Anmeldungen sind beendet. Einladungscodes aus der Sicherung gelten nur, wenn sie auf diesem Server erzeugt wurden.")
		}
		if k.Name == "mail" {
			fmt.Fprintln(stdout, "Mail: Der Bestand ist im Prüfzustand und nimmt nichts an, bis du ihn unter mail. freigibst. Der Port-25-Nachweis gehört zur Server-IP; erbringe ihn dort neu.")
		}
	}
	if netzUebernommen {
		fmt.Fprintln(stdout, "VPN: Die Sicherung nutzt ein anderes Gerätenetz. Damit die Geräte ihre Adressen behalten, jetzt „sudo familienwoelkchen install“ ausführen; erst danach lassen sich die Geräte freigeben.")
	}
	return 0
}

// restoreAnmelden legt den Auftrag „restore“ an und setzt ihn auf laufend.
func restoreAnmelden(ctx context.Context, l *laufzeit) (int64, error) {
	id, err := l.js.Anlegen(ctx, "restore", "root")
	if err != nil {
		return 0, err
	}
	for _, z := range []string{job.Preflight, job.Running} {
		if err := l.js.Setze(ctx, id, z); err != nil {
			l.js.Abschluss(ctx, id, job.Failed, "", "")
			return 0, err
		}
	}
	return id, nil
}

// restoreHerzTakt: so oft bestätigt restore, dass es noch läuft (weit unter
// job.HerzschlagFrist).
var restoreHerzTakt = 30 * time.Second

// restoreHerzschlag schreibt den Herzschlag des Auftrags, bis die
// zurückgegebene Funktion aufgerufen wird.
func restoreHerzschlag(l *laufzeit, id int64) func() {
	fertig := make(chan struct{})
	beendet := make(chan struct{})
	go func() {
		defer close(beendet)
		t := time.NewTicker(restoreHerzTakt)
		defer t.Stop()
		for {
			select {
			case <-fertig:
				return
			case <-t.C:
				l.js.Herzschlag(context.Background(), id)
			}
		}
	}()
	return func() { close(fertig); <-beendet }
}

// restoreVerwaist beendet einen Auftrag „restore“, dessen Befehl ohne
// Abschluss endete (abgeschossen, Absturz, Neustart): Sein Herzschlag ist
// älter als job.HerzschlagFrist. Sonst blockierte er Updates und Sicherungen.
func restoreVerwaist(ctx context.Context, l *laufzeit, jetzt time.Time) {
	// Hält niemand die Sperre, lebt kein Befehl mehr: sofort zurücknehmen.
	abgebrochen := false
	if _, err := os.Stat(sicherung.RueckwegDir); err == nil {
		frei, ok, err := sysx.Sperren(sicherung.RueckwegSperre)
		if err != nil || !ok {
			return
		}
		defer frei()
		ad := map[string]sicherung.Adapter{}
		for _, a := range adapterAlle(l) {
			ad[a.Name()] = a
		}
		war, err := sicherung.Wiederherstellung{Dir: sicherung.RueckwegDir, Adapter: ad}.Fortsetzen(ctx)
		switch {
		case err != nil:
			log.Printf("Abgebrochene Wiederherstellung noch nicht zurückgenommen: %v", err)
			l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "offen")
			return // der Auftrag bleibt offen und hält andere zurück, bis es gelingt
		case war:
			l.ev.ResolveParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "offen")
			l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "zurueckgenommen")
			abgebrochen = true
		}
	}
	j, err := l.js.Letzter(ctx, "restore")
	if err != nil || job.IsFinal(j.Zustand) {
		return
	}
	if abgebrochen {
		l.js.Abschluss(ctx, j.ID, job.Failed, "JOB_UNTERBROCHEN", "")
		return
	}
	letztes := j.Herzschlag
	if letztes == 0 {
		letztes = j.Erstellt
	}
	if jetzt.Unix()-letztes <= int64(job.HerzschlagFrist/time.Second) {
		return
	}
	l.js.Abschluss(ctx, j.ID, job.Failed, "JOB_UNTERBROCHEN", "")
	l.ev.RecordParam(ctx, "JOB_UNTERBROCHEN", "system", "restore")
}

// hatGrosse meldet, ob die Komponente große Dateien im Archiv hat (diese
// sind dann bereitgestellt).
func hatGrosse(k sicherung.Komponente, sa sicherung.StromAdapter) bool {
	for _, d := range k.Dateien {
		if sa.Gross(d.Name) {
			return true
		}
	}
	return false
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
