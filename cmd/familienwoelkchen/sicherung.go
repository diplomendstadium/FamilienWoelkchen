package main

// Sicherung und Wiederherstellung (SPEC.md 17): kleine lokale Archive als
// Auftrag, Bereinigung nach 48 Stunden, Vollbackup-Erinnerung und der
// Root-Befehl restore für kleine Archive.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"os/user"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	lernensicherung "github.com/diplomendstadium/FamilienWoelkchen/internal/lernen/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/wartungsplan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Einstellungsschlüssel der Sicherung.
const (
	keyEmpfaenger      = "sicherung.empfaenger"
	keyErinnerungTage  = "sicherung.erinnerung_tage"
	keyLetztesVoll     = "sicherung.letztes_voll"
	keyErinnertTag     = "sicherung.erinnert_tag"
	StandardErinnerung = 30
)

// adapterListe sind die Komponenten einer Sicherung (SPEC.md 17.1) samt der
// sichtbaren Ausschlüsse. umzug lässt Nextcloud danach im Wartungsmodus; klein
// nennt, was nur im Vollbackup steht.
func adapterListe(l *laufzeit, nc, ml, umzug, klein bool) ([]sicherung.Adapter, []string) {
	var a []sicherung.Adapter
	var aus []string
	switch {
	case !nextcloud.Installiert():
	case nc:
		a = append(a, nextcloud.Adapter{Angehalten: umzug})
		aus = append(aus, sicherung.AusschlussNextcloudTeile)
	default:
		aus = append(aus, sicherung.AusschlussNextcloudAbgewaehlt)
	}
	switch {
	case !mail.Installiert():
	case ml:
		a = append(a, mailAdapter())
	default:
		aus = append(aus, sicherung.AusschlussMailAbgewaehlt)
	}
	a = append(a, betriebAdapter(l))
	if etherpad.Installiert() {
		a = append(a, etherpad.Adapter{})
	}
	if vpn.Installiert() {
		a = append(a, vpn.Adapter{})
	}
	if dnsfilter.Installiert() {
		a = append(a, dnsfilter.Adapter{})
	}
	if lernen.Gewaehlt() {
		a = append(a, lernensicherung.Adapter{})
		aus = append(aus, lernensicherung.AusschlussAnmeldungen)
	}
	if xmpp.Gewaehlt() {
		a = append(a, xmppAdapter())
		if klein {
			aus = append(aus, xmpp.AusschlussUploads)
		}
	}
	if gps.Installiert() {
		a = append(a, gps.SicherungAdapter{})
	}
	return a, aus
}

// adapterAlle sind alle Komponenten, die diese Version wiederherstellen kann.
func adapterAlle(l *laufzeit) []sicherung.Adapter {
	return []sicherung.Adapter{betriebAdapter(l), nextcloud.Adapter{}, etherpad.Adapter{},
		vpn.Adapter{ULAUebernehmen: ulaUebernehmen, Mitsichern: []string{install.StateFile}}, dnsfilter.Adapter{}, mailAdapter(),
		lernensicherung.Adapter{}, xmppAdapter(), gps.SicherungAdapter{}}
}

func betriebAdapter(l *laufzeit) sicherung.Betrieb {
	return sicherung.Betrieb{DB: l.db, NachImpressum: install.SchreibeImpressum, NachAbkuerzungen: func() error {
		// Die Prüfung läuft nach der Wiederherstellung als eigener Auftrag.
		if _, err := l.js.Anlegen(context.Background(), "abkuerzungen", "root"); err != nil && !errors.Is(err, job.ErrBelegt) {
			return err
		}
		return nil
	}, NachErscheinungsbild: func() error {
		if _, err := l.js.Anlegen(context.Background(), "erscheinungsbild", "root"); err != nil && !errors.Is(err, job.ErrBelegt) {
			return err
		}
		return nil
	}, ProxySchluessel: install.PodcastSchluesselDatei, NachProxySchluessel: func() error {
		_, err := sysx.Output(context.Background(), sysx.Cmd{Prog: "systemctl", Args: []string{"try-restart", install.PodcastUnit}, Timeout: time.Minute})
		return err
	}}
}

// xmppAdapter schreibt nach einer Wiederherstellung Konfiguration und Ports
// zum Föderationsschalter der Sicherung.
func xmppAdapter() xmpp.SicherungAdapter {
	a := xmpp.SicherungAdapter{Daten: broker.XMPPDaten}
	st, err := install.LoadState()
	if err != nil || st == nil {
		return a
	}
	a.Haupt = st.Inputs.Domain
	a.Anpassen = func(ctx context.Context) error {
		return install.XMPPEinstellungenAnwenden(ctx, st, xmpp.LiesEinstellungen(xmpp.EinstellungenPfad).Foederation, func(int) {})
	}
	return a
}

// mailAdapter prüft bei der Wiederherstellung die Hauptdomain der
// Installation: Postfachnamen und DKIM gehören zu ihr.
func mailAdapter() mail.SicherungAdapter {
	a := mail.SicherungAdapter{}
	if st, err := install.LoadState(); err == nil && st != nil {
		a.Haupt, a.IPv4 = st.Inputs.Domain, st.Inputs.IPv4
	}
	return a
}

// netzUebernommen ist das Gerätenetz der Sicherung, wenn es ein anderes ist
// als das dieser Installation.
var netzUebernommen string

// ulaUebernehmen merkt sich das ULA-Präfix der Sicherung im
// Installationszustand: Die Geräte tragen ihre Tunneladressen in ihren
// Konfigurationen. Firewall, VPN und DNS-Filter folgen, sobald alle
// Komponenten ersetzt sind (install.GeraetenetzUebernehmen).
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
	netzUebernommen = ula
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
	an := func(k string) bool { return betriebdb.Einstellung(ctx, l.db, k, "an") == "an" }
	adapter, aus := adapterListe(l, an(sicherung.SchluesselNextcloud), an(sicherung.SchluesselMail), false, true)
	m.Ausschluesse = aus
	// Die Adapter halten Dienste an und starten sie selbst wieder. Der Vermerk
	// sorgt dafür, dass das auch nach einem Absturz geschieht (Audit v2.3, M-16).
	if err := schreibeSperre(sicherung.KleinSperre, sicherung.VollSperreDaten{Nextcloud: nextcloud.Installiert(), Mail: mail.Installiert(), Seit: time.Now().Unix()}); err != nil {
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
  cat schluessel.txt DATEI.age | ssh root@SERVER familienwoelkchen restore --archiv - [--pruefen | --ja]
      vom eigenen Rechner aus: liest Schlüssel und Archiv aus der Eingabe, ohne Kopie auf dem Server
  sudo familienwoelkchen restore --archiv DATEI.age [--pruefen]
      auf dem Server: fragt verdeckt nach dem privaten Schlüssel
--pruefen liest alles und ändert nichts. --ja spielt die Sicherung ohne Rückfrage ein.`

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

var privaterSchluessel = regexp.MustCompile(`AGE-SECRET-KEY-(?:PQ-)?1[0-9A-Z]+`)

// schluesselVorspann liest einen age-Schlüssel vom Anfang der Eingabe; danach
// folgt das Archiv im selben Strom. Was sonst vor dem Archiv steht, stört nicht:
// Editoren lassen den letzten Zeilenumbruch weg, hängen Leerzeilen an oder
// speichern mit Kennung oder als UTF-16, und age-keygen schreibt Kommentare.
func schluesselVorspann(r *bufio.Reader) (string, error) {
	b, err := r.Peek(8 << 10)
	if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
		return "", err
	}
	vor := b
	if i := bytes.Index(b, []byte("age-encryption.org/")); i >= 0 {
		vor = b[:i]
	}
	n := len(vor)
	key := string(privaterSchluessel.Find(bytes.ReplaceAll(vor, []byte{0}, nil)))
	if key == "" {
		return "", errors.New("vor dem Archiv steht kein privater age-Schlüssel")
	}
	_, err = r.Discard(n)
	return key, err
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
			fmt.Fprintln(stderr, "Vor dem Archiv fehlt der private Sicherungsschlüssel (Zeile AGE-SECRET-KEY-…, etwa „cat schluessel.txt ARCHIV.age | …“). Es wurde nichts verändert.")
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
			fmt.Fprint(stdout, "Privater Sicherungsschlüssel (AGE-SECRET-KEY-…, Eingabe unsichtbar): ")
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
	if _, offen := sicherung.LeseUmzug(); offen && !o.pruefen {
		fmt.Fprintln(stderr, "Dieser Server ist selbst für einen Umzug angehalten. Zuerst im Adminbereich unter „Sicherung“ den Umzug abbrechen. Es wurde nichts verändert.")
		return 1
	}
	lauf := &restoreLauf{l: l, st: st, ad: ad, tty: tty, pruefen: o.pruefen, out: stdout, fehler: stderr, empfaenger: sicherung.EmpfaengerVon(id)}
	defer lauf.ende()
	anzeige := &anzeigeLeser{r: quelle, w: stdout}
	in, err := sicherung.Leser{Adapter: ad, NurPruefen: o.pruefen, Manifest: func(m sicherung.Manifest) error {
		if err := sicherung.PruefeManifest(m, ad, st.Version, frm.Paths.RestoreFromMinimumVersion, vergl); err != nil {
			return err
		}
		anzeige.gesamt = restoreUmfang(m)
		return lauf.beginnen(ctx, m)
	}}.Lesen(ctx, anzeige, id)
	switch {
	case errors.Is(err, errNichtBestaetigt):
		fmt.Fprintln(stdout, "Abgebrochen; es wurde nichts verändert.")
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "Nicht eingespielt: %v.\nAn deinen Daten wurde nichts verändert.\n", err)
		if errors.Is(err, sicherung.ErrFormat) || errors.Is(err, sicherung.ErrInhalt) {
			fmt.Fprintln(stderr, "Ist der Download vollständig? Ein abgebrochenes oder abgeschnittenes Archiv lässt sich nicht lesen.")
		}
		return 1
	}
	m := in.Manifest
	if o.pruefen {
		b, _ := json.Marshal(sicherung.Geprueft{Zeit: time.Now().Unix(), Erstellt: m.Erstellt, Art: archivArt(m)})
		betriebdb.SetzeEinstellung(ctx, l.db, sicherung.SchluesselGeprueft, string(b), time.Now())
		fmt.Fprintln(stdout, "Prüfung bestanden: Das Archiv ist vollständig und mit deinem Schlüssel lesbar. Es wurde nichts verändert.")
		return 0
	}
	return lauf.einspielen(ctx, in)
}

func archivArt(m sicherung.Manifest) string {
	if m.Art == "voll" {
		return "Vollbackup"
	}
	return "kleine Sicherung"
}

// restoreLauf ist eine Wiederherstellung vom gelesenen Manifest bis zum Ende.
type restoreLauf struct {
	l           *laufzeit
	st          *install.State
	ad          map[string]sicherung.Adapter
	tty         *os.File // Bestätigung im Terminal; nil: --ja
	pruefen     bool
	out, fehler io.Writer
	// empfaenger ist der öffentliche Teil des verwendeten Schlüssels.
	empfaenger string
	jid        int64
	gesperrt   bool
	erfolg     bool
	aufraeumen []func()
}

// ende verwirft Bereitgestelltes, beendet den Auftrag und gibt Sperren frei.
func (r *restoreLauf) ende() {
	// Nur wer die Sperren hält, räumt auf: Das Bereitgestellte könnte sonst zu
	// einer anderen, laufenden Wiederherstellung gehören.
	if r.gesperrt {
		for _, a := range r.ad {
			if sa, ok := a.(sicherung.StromAdapter); ok {
				sa.Verwerfen()
			}
		}
		os.Remove(sicherung.BereitOrdner)
	}
	for i := len(r.aufraeumen) - 1; i >= 0; i-- {
		r.aufraeumen[i]()
	}
}

// beginnen läuft nach dem Manifest und vor allen Daten: Passt der Server, ist
// Platz, stimmt der Betreiber zu? Danach läuft alles ohne weitere Fragen.
func (r *restoreLauf) beginnen(ctx context.Context, m sicherung.Manifest) error {
	fmt.Fprintf(r.out, "%s vom %s (Domain %s, Programmversion %s, %s)\n", archivArt(m), zeitText(m.Erstellt), m.Domain, m.Programmversion, bedarf.GBText(uint64(max(restoreUmfang(m), 0))))
	for _, k := range m.Komponenten {
		fmt.Fprintf(r.out, "  %s\n", r.ad[k.Name].Titel())
	}
	fmt.Fprintln(r.out, "Nicht enthalten:")
	for _, a := range m.Ausschluesse {
		fmt.Fprintf(r.out, "  – %s\n", a)
	}
	passt := restorePasst(m, r.st)
	var klein []vergroesserung
	if passt == nil {
		klein, passt = restorePlatz(m, r.ad)
	}
	if r.pruefen {
		if passt != nil {
			fmt.Fprintf(r.out, "Hinweis: Auf diesem Server ließe sich das Archiv so nicht einspielen. %v.\n", passt)
		}
		fmt.Fprintln(r.out, "Lese das ganze Archiv, ohne etwas zu ändern …")
		return nil
	}
	if passt != nil {
		return passt
	}
	for _, v := range klein {
		fmt.Fprintf(r.out, "Der Speicherbereich von %s ist zu klein und wird um %s vergrößert (später nicht verkleinerbar).\n", restoreBereiche[v.name].titel, bedarf.GBText(v.um))
	}
	if r.tty != nil {
		fmt.Fprint(r.out, "Der jetzige Stand dieser Komponenten wird ersetzt. Zum Einspielen „wiederherstellen“ eintippen: ")
		line, _ := bufio.NewReader(r.tty).ReadString('\n')
		if strings.TrimSpace(line) != "wiederherstellen" {
			return errNichtBestaetigt
		}
	}
	if err := r.sperren(ctx); err != nil {
		return err
	}
	if err := restoreVergroessern(ctx, r.out, klein); err != nil {
		return err
	}
	if len(klein) > 0 {
		// Prosodys Gesamtgrenze für Uploads folgt der Größe.
		if _, err := install.XMPPKonfigSchreiben(r.st.Inputs.Domain, r.st.Inputs.UseIPv6); err != nil && xmpp.Gewaehlt() {
			return err
		}
	}
	fmt.Fprintln(r.out, "Lese das Archiv und lege es neben den Bestand; ersetzt wird erst, wenn alles geprüft ist …")
	return nil
}

func zeitText(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.In(wartungsplan.Berlin).Format("02.01.2006, 15:04 Uhr")
}

// sperren schließt Installer, Updates und Sicherungen aus. Als Auftrag
// „restore“ angemeldet, gilt das Anhalten der Dienste nicht als Ausfall
// (SPEC.md 16.4, 17.5).
func (r *restoreLauf) sperren(ctx context.Context) error {
	frei, ok, err := install.Sperren()
	if err != nil || !ok {
		return errors.New("Gerade läuft eine Installation oder ein Update. Warte, bis sie fertig ist, und wiederhole den Befehl")
	}
	r.aufraeumen = append(r.aufraeumen, frei)
	if r.jid, err = restoreAnmelden(ctx, r.l); errors.Is(err, job.ErrBelegt) {
		return errors.New("Gerade läuft ein anderer Auftrag, etwa ein Update oder eine Sicherung. Warte, bis er fertig ist, und wiederhole den Befehl")
	} else if err != nil {
		return errors.New("Betriebsspeicher nicht nutzbar")
	}
	r.aufraeumen = append(r.aufraeumen, func() {
		z := job.Failed
		if r.erfolg {
			z = job.Succeeded
		}
		r.l.js.Abschluss(context.Background(), r.jid, z, "", "")
	})
	frei2, ok, err := sysx.Sperren(sicherung.RueckwegSperre)
	if err != nil || !ok {
		return errors.New("Eine frühere Wiederherstellung wird gerade zurückgenommen. Wiederhole den Befehl in einigen Minuten")
	}
	r.aufraeumen = append(r.aufraeumen, frei2, restoreHerzschlag(r.l, r.jid))
	r.gesperrt = true
	return nil
}

// einspielen ersetzt alle Komponenten als Ganzes und nimmt den Server wieder
// in Betrieb.
func (r *restoreLauf) einspielen(ctx context.Context, in *sicherung.Inhalt) int {
	var namen []string
	for _, k := range in.Manifest.Komponenten {
		namen = append(namen, k.Name)
	}
	fmt.Fprintln(r.out, "Alles geprüft. Sichere den jetzigen Stand als Rückweg und ersetze dann:")
	err := sicherung.Wiederherstellung{Dir: sicherung.RueckwegDir, Adapter: r.ad}.Ausfuehren(ctx, namen, func(n string) error {
		fmt.Fprintf(r.out, "  %s\n", r.ad[n].Titel())
		return sicherung.Einspielen(ctx, r.ad[n], in.Dateien[n])
	})
	if err != nil {
		fmt.Fprintf(r.fehler, "Wiederherstellung fehlgeschlagen: %v\n", err)
		if errors.Is(err, sicherung.ErrRuecknahmeOffen) {
			r.l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "offen")
			fmt.Fprintln(r.fehler, "Auch die Rücknahme gelang nicht vollständig; der Server versucht sie in den nächsten Minuten erneut. Der Stand davor liegt unter "+sicherung.RueckwegDir+".")
			return 1
		}
		r.l.ev.RecordParam(ctx, "WIEDERHERSTELLUNG_ABGEBROCHEN", "system", "zurueckgenommen")
		fmt.Fprintln(r.fehler, "Alle Komponenten sind wieder auf dem Stand vor der Wiederherstellung.")
		return 1
	}
	r.erfolg = true
	r.l.ev.RecordParam(ctx, "SICHERUNG_WIEDERHERGESTELLT", "system", "")
	code := 0
	if netzUebernommen != "" {
		fmt.Fprintln(r.out, "Übernehme das Gerätenetz der VPN-Geräte …")
		if err := install.GeraetenetzUebernehmen(ctx, netzUebernommen); err != nil {
			fmt.Fprintf(r.fehler, "Gerätenetz nicht übernommen: %v\nBitte jetzt „sudo familienwoelkchen install“ ausführen; bis dahin haben die VPN-Geräte keine Verbindung.\n", err)
			code = 1
		}
	}
	r.empfaengerHinterlegen(ctx)
	fmt.Fprintln(r.out, "\nFertig. Alle wiederhergestellten Dienste laufen wieder, niemand muss an seinen Geräten etwas ändern.")
	fmt.Fprintln(r.out, "Die Passwörter der Verwaltungsbereiche sind die dieser Installation. Mit „sudo familienwoelkchen selbsttest“ prüfst du alles auf einmal.")
	for _, n := range namen {
		switch {
		case n == "nextcloud":
			fmt.Fprintln(r.out, "Nextcloud: Es gelten wieder die Konten der Sicherung, auch für hausmeister; das bei der Installation gezeigte Nextcloud-Passwort gilt nicht mehr.")
		case n == "mail" && !mailNachgewiesen(ctx):
			fmt.Fprintln(r.out, "Mail: Für die IP-Adresse dieses Servers fehlt noch der Port-25-Nachweis. Erbringe ihn unter mail.; bis dahin nimmt er keine Mails von außen an.")
		}
	}
	return code
}

// empfaengerHinterlegen trägt den Sicherungsschlüssel wieder ein, wenn auf
// diesem Server noch keiner steht: Sonst gäbe es nach einer Neuinstallation
// unbemerkt keine Sicherungen mehr. Einen vorhandenen ändert es nie.
func (r *restoreLauf) empfaengerHinterlegen(ctx context.Context) {
	if betriebdb.Einstellung(ctx, r.l.db, keyEmpfaenger, "") != "" {
		return
	}
	if err := betriebdb.SetzeEinstellung(ctx, r.l.db, keyEmpfaenger, r.empfaenger, time.Now()); err != nil {
		fmt.Fprintln(r.fehler, "Sicherungsschlüssel nicht hinterlegt; bitte mit „sudo familienwoelkchen sicherungsschluessel eintragen "+r.empfaenger+"“ nachholen.")
		return
	}
	r.l.ev.RecordParam(ctx, "SICHERUNG_SCHLUESSEL_GEAENDERT", "system", "")
	fmt.Fprintln(r.out, "Neue Sicherungen werden wieder für deinen Sicherungsschlüssel verschlüsselt.")
}

// mailNachgewiesen meldet, ob der wiederhergestellte Mailserver den
// Port-25-Nachweis hat. Der Maildienst startet gerade erst.
func mailNachgewiesen(ctx context.Context) bool {
	for range 20 {
		var u mail.Uebersicht
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := lokalrpc.Aufruf(c, mail.Socket, "uebersicht", nil, &u)
		cancel()
		if err == nil {
			return u.Port25Info.Nachgewiesen
		}
		time.Sleep(time.Second)
	}
	return false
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
