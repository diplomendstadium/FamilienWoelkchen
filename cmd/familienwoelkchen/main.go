// Command familienwoelkchen ist das Programm auf dem Server: Versionsausgabe,
// Freigabeprüfer, Vorprüfung und Installer des Basishosts, Systembroker und
// Statusausgabe, Verwaltungsoberflächen, Root-Notfallbefehl, Überwachung,
// Jobausführer, vorangestellte Protokollauswertung, Selbsttest und
// Live-Diagnose.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/buildinfo"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, buildinfo.Describe())
		fmt.Fprintln(stdout, "Quellcommit:", buildinfo.SourceCommit())
		fmt.Fprintln(stdout, "Build-Art:", releasekey.BuildKind())
		fmt.Fprintln(stdout, "Vertrauensanker:", releasekey.Embedded().Fingerprint())
		return 0
	case "verify-release":
		return verifyRelease(args[1:], stdout, stderr)
	case "install":
		return installCmd(args[1:], stdout, stderr)
	case "broker":
		return brokerCmd(stderr)
	case "broker-anfrage":
		return brokerRequest(args[1:], stdout, stderr)
	case "netz-rollback":
		if os.Geteuid() != 0 {
			fmt.Fprintln(stderr, "nur als root")
			return 2
		}
		if err := install.NetRollback(context.Background()); err != nil {
			fmt.Fprintln(stderr, "Rücknahme unvollständig:", err)
			return 1
		}
		fmt.Fprintln(stdout, "Firewall- und SSH-Änderung zurückgenommen.")
		return 0
	case "status":
		return status(stdout, stderr)
	case "verwaltung":
		return verwaltungCmd(args[1:], stderr)
	case "verwaltung-konto":
		return verwaltungKontoCmd(args[1:], stdout)
	case "account-reset":
		return accountReset(args[1:], stdout, stderr)
	case "sicherungsschluessel":
		return sicherungsschluesselCmd(args[1:], stdout, stderr)
	case "nextcloud":
		return nextcloudCmd(args[1:], stdout, stderr)
	case "monitor":
		return monitorCmd(stderr)
	case "jobs-ausfuehren":
		return jobsCmd(stderr)
	case "protokoll":
		return protokollCmd(stderr)
	case "selbsttest":
		return selbsttestCmd(stdout, stderr)
	case "integritaet":
		return integritaetCmd(stdout, stderr)
	case "update":
		return updateCmd(args[1:], stdout, stderr)
	case "restore":
		return restoreCmd(args[1:], stdout, stderr)
	case "vollbackup":
		return vollbackupCmd(args[1:], stderr)
	case "diagnose":
		return diagnoseCmd(args[1:], stdout, stderr)
	case "vpn-dienst":
		return vpnDienstCmd(stderr)
	case "dns-filter":
		return dnsFilterCmd(stderr)
	case "mail-dienst":
		return mailDienstCmd(stderr)
	case "lernen-dienst":
		return lernenDienstCmd(stderr)
	case "torablage":
		return torablageCmd(stderr)
	case "ortung":
		return ortungCmd(stderr)
	case "toronion-abgleich":
		return toronionAbgleichCmd(args[1:], stderr)
	case "mail-zertifikat":
		return mailZertifikatCmd(stdout, stderr)
	case "mail-postfach":
		return mailPostfachCmd(args[1:], stdout, stderr)
	case "xmpp-daten":
		return xmppDatenCmd(args[1:], stdout, stderr)
	case "xmpp-pin-dienst":
		return xmppPinDienstCmd(stderr)
	case "xmpp-zertifikat":
		return xmppZertifikatCmd(stdout, stderr)
	default:
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, `Aufruf:
  familienwoelkchen version
  familienwoelkchen verify-release --dir VERZEICHNIS
  familienwoelkchen install [--check] [--domain DOMAIN] [--ipv6 ja|nein] [weitere Optionen, siehe install --hilfe]
  familienwoelkchen install --ssh-bestaetigen
  familienwoelkchen status
  sudo familienwoelkchen selbsttest
  sudo familienwoelkchen integritaet
  sudo familienwoelkchen update [--netz-bestaetigen]
  sudo familienwoelkchen restore --archiv DATEI.age
  sudo familienwoelkchen diagnose `+strings.Join(diagnoseNamen(), "|")+`
  sudo familienwoelkchen account-reset `+strings.Join(resetZugaenge, "|")+`
  sudo familienwoelkchen sicherungsschluessel zeigen|neu|eintragen age1pq1…
  sudo familienwoelkchen nextcloud faktor-zuruecksetzen KONTO
  sudo familienwoelkchen nextcloud volume-vergroessern`)
}

func installCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o install.Options
	check := fs.Bool("check", false, "nur die Vorprüfung ausführen (keine Änderungen)")
	confirm := fs.Bool("ssh-bestaetigen", false, "Firewall-/SSH-Änderung aus einer neuen SSH-Sitzung bestätigen")
	fs.StringVar(&o.Domain, "domain", "", "Hauptdomain der Instanz")
	fs.StringVar(&o.IPv4, "ipv4", "", "öffentliche IPv4, falls der Server mehrere hat")
	fs.StringVar(&o.IPv6, "ipv6", "", "IPv6 nutzen: ja oder nein (später umschalten: nur im Terminal, mit Bestätigung aus einer zweiten SSH-Verbindung)")
	fs.StringVar(&o.Komponenten, "komponenten", "", "Erstinstallation: wählbare Komponenten, „keine“ oder Liste aus "+install.KomponentenIDs()+" (ohne Angabe: Rückfrage je Komponente; ohne Terminal Pflicht)")
	fs.BoolVar(&o.MitEtherpad, "mit-etherpad", false, "früher abgewähltes Etherpad wieder wählen (mit Vorprüfung von pad.)")
	fs.BoolVar(&o.MitNextcloud, "mit-nextcloud", false, "Nextcloud nachträglich wählen (mit Vorprüfung von cloud.; Größe mit --nextcloud-gb)")
	// Bis v1.10 gab es Abwahlschalter; sie enden mit einem Hinweis.
	var veraltet []string
	for _, n := range []string{"ohne-etherpad", "ohne-dnsfilter", "ohne-tor", "ohne-lernspiele"} {
		fs.Var(veralteterSchalter{name: n, gesehen: &veraltet}, n, "entfallen; stattdessen --komponenten")
	}
	fs.IntVar(&o.SSHPort, "ssh-port", 0, "SSH-Port (Standard: der aktuelle Port)")
	fs.StringVar(&o.Contact, "zertifikatskontakt", "", "Mailadresse für Let's Encrypt (optional)")
	fs.StringVar(&o.ReleaseDir, "release-dir", "", "Verzeichnis der geprüften Freigabe (setzt das Startskript)")
	fs.BoolVar(&o.NonInteractive, "nicht-interaktiv", false, "keine Rückfragen; strukturierte Statusereignisse")
	frist := fs.Int("ssh-bestaetigungsfrist", 9, "Minuten für die Bestätigung einer Firewall-/SSH-Änderung (2 bis 30)")
	fs.StringVar(&o.FingerprintOK, "fingerprint-bestaetigt", "", "Fingerprint des Vertrauensankers nach eigenem Abgleich (nur mit --nicht-interaktiv)")
	fs.BoolVar(&o.Update, "aktualisieren", false, "höhere geprüfte Freigabe aus --release-dir übernehmen (Updateweg; dieselben Prüfungen)")
	fs.BoolVar(&o.NetzBestaetigen, "netz-bestaetigen", false, "mit --aktualisieren: Firewall-/SSH-Änderung zulassen und aus einer zweiten SSH-Sitzung bestätigen")
	fs.BoolVar(&o.OhneNetzaenderung, "ohne-netzaenderung", false, "vor jeder Änderung abbrechen, falls Firewall oder SSH geändert würden (Aufträge aus dem Adminbereich)")
	fs.BoolVar(&o.PlanUnterschreiten, "plattenplan-unterschreiten", false, "Komponente trotz zu wenig Platz für den Plattenplan wählen (nur Aufträge aus dem Adminbereich, mit --ohne-netzaenderung)")
	fs.IntVar(&o.NextcloudGB, "nextcloud-gb", 0, "Größe des Nextcloud-Volumes in GB (ohne Angabe: Rückfrage mit Empfehlung)")
	fs.IntVar(&o.ZugangsdatenFD, "zugangsdaten-fd", 0, "Dateideskriptor für die einmalige Ausgabe der Initialpasswörter ohne Terminal (etwa 3 mit 3>datei)")
	var laborFile string
	if labor.Available {
		fs.StringVar(&laborFile, "testlabor", "", "Laborprofil (nur Testbuild)")
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return install.ExitUsage
	}
	if len(veraltet) > 0 {
		fmt.Fprintf(stderr, "Die Option --%s gibt es seit v2.0 nicht mehr.\n"+
			"Bei der Erstinstallation fragt der Installer jede wählbare Komponente einzeln ab; ohne Rückfragen gilt\n"+
			"--komponenten LISTE (aus %s) oder --komponenten keine. Danach wählt der Adminbereich.\n", veraltet[0], install.KomponentenIDs())
		return install.ExitUsage
	}
	if *confirm {
		if err := install.ConfirmSSH(); err != nil {
			fmt.Fprintln(stderr, "Nicht bestätigt:", err)
			return 1
		}
		fmt.Fprintln(stdout, "Bestätigt: Die neue SSH-Verbindung funktioniert. Die Installation setzt fort.")
		return 0
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Installation und die Vorprüfung laufen nur als root (sudo -i).")
		return install.ExitUsage
	}
	if laborFile != "" {
		if err := labor.Load(laborFile); err != nil {
			fmt.Fprintln(stderr, err)
			return install.ExitUsage
		}
		abs, _ := filepath.Abs(laborFile)
		install.SetLaborSource(abs)
	}
	if *frist < 2 || *frist > 30 {
		fmt.Fprintln(stderr, "--ssh-bestaetigungsfrist erwartet 2 bis 30 Minuten.")
		return install.ExitUsage
	}
	o.ConfirmTimeout = time.Duration(*frist) * time.Minute
	o.CheckOnly = *check
	o.Out = stdout
	o.In = os.Stdin
	o.ForceStructured = o.NonInteractive
	if o.NextcloudGB < 0 {
		fmt.Fprintln(stderr, "--nextcloud-gb erwartet eine ganze Zahl von GB.")
		return install.ExitUsage
	}
	if o.ZugangsdatenFD != 0 && (o.ZugangsdatenFD < 3 || o.ZugangsdatenFD > 255) {
		fmt.Fprintln(stderr, "--zugangsdaten-fd erwartet einen Dateideskriptor ab 3.")
		return install.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return install.Run(ctx, o)
}

func brokerCmd(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := broker.Listen(broker.SocketPath)
	if err != nil {
		fmt.Fprintln(stderr, "Broker-Socket nicht anlegbar:", err)
		return 1
	}
	broker.ImpressumSchreiben = install.SchreibeImpressum
	// Mit eingerichtetem Mailserver gehen Benachrichtigungen ins
	// Sammelpostfach (SPEC.md 16.4).
	if b, err := os.ReadFile(mail.KonfigPfad); err == nil {
		var k mail.Konfig
		if json.Unmarshal(b, &k) == nil && k.Domain != "" {
			broker.Zustellweg = broker.MailZustellweg{Domain: k.Domain}
		}
	}
	if err := s.Serve(ctx); err != nil {
		fmt.Fprintln(stderr, "Broker beendet:", err)
		return 1
	}
	return 0
}

// brokerRequest sendet eine Operation ohne Argumente (Prüf- und Testhilfe).
// Mit --roh wird die Zeile unverändert gesendet.
func brokerRequest(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 && !(len(args) == 2 && args[0] == "--roh") {
		fmt.Fprintln(stderr, "Aufruf: familienwoelkchen broker-anfrage OPERATION | --roh ZEILE")
		return 2
	}
	var resp broker.Response
	var err error
	if args[0] == "--roh" {
		resp, err = broker.CallRaw(context.Background(), []byte(args[1]+"\n"))
	} else {
		resp, err = broker.Call(context.Background(), args[0], nil)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	b, _ := json.Marshal(resp)
	fmt.Fprintln(stdout, string(b))
	if !resp.OK {
		return 1
	}
	return 0
}

func status(stdout, stderr io.Writer) int {
	st, err := install.LoadState()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if st == nil {
		fmt.Fprintln(stdout, "FamilienWölkchen ist auf diesem Server nicht installiert.")
		return 1
	}
	fmt.Fprintln(stdout, buildinfo.Describe())
	fmt.Fprintf(stdout, "Installierte Freigabe: %s (%s)\n", st.Version, st.BuildKind)
	if st.Phase == install.PhaseComplete {
		fmt.Fprintln(stdout, "Installation: vollständig")
	} else {
		fmt.Fprintln(stdout, "Installation: UNVOLLSTÄNDIG – bitte „familienwoelkchen install“ erneut ausführen; die Vorprüfung läuft dabei erneut.")
	}
	fmt.Fprintf(stdout, "Domain: %s, IPv6: %v, SSH-Port: %d\n", st.Inputs.Domain, st.Inputs.UseIPv6, st.Inputs.SSHPort)
	for _, k := range []string{"freigabe", "paketquellen", "pakete", "rohlogs", "resolver", "zeit", "dienstkonten", "broker", "verwaltung", "betrieb", "netz", "https", "zugaenge", "abschluss"} {
		v := st.Steps[k]
		if v == "" {
			v = "offen"
		}
		fmt.Fprintf(stdout, "  %-13s %s\n", k, v)
	}
	if resp, err := broker.Call(context.Background(), "status.dienste", nil); err == nil && resp.OK {
		b, _ := json.Marshal(resp.Daten)
		fmt.Fprintln(stdout, "Dienste:", string(b))
	} else if os.Geteuid() == 0 {
		fmt.Fprintln(stdout, "Dienste: Broker nicht erreichbar")
	}
	if st.Phase != install.PhaseComplete {
		return 3
	}
	return 0
}

// verifyRelease prüft eine lokal bereitgestellte Freigabe mit dem eingebauten
// Vertrauensanker, ohne etwas zu installieren oder zu speichern.
func verifyRelease(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify-release", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "Verzeichnis mit release.json, release.json.sig und den Nutzlastdateien")
	if err := fs.Parse(args); err != nil || *dir == "" || fs.NArg() != 0 {
		usage(stderr)
		return 2
	}
	man, err := readLimited(filepath.Join(*dir, manifest.EigenesManifest()), manifest.MaxBytes)
	if err != nil {
		fmt.Fprintln(stderr, "Manifest nicht lesbar:", err)
		return 1
	}
	sig, err := readLimited(filepath.Join(*dir, manifest.EigeneSignatur()), sshsig.MaxSignatureBytes)
	if err != nil {
		fmt.Fprintln(stderr, "Signatur nicht lesbar:", err)
		return 1
	}
	res, err := releaseverify.New().Verify(context.Background(),
		releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: *dir},
		releaseverify.State{}, releaseverify.ModeInstall)
	if err != nil {
		fmt.Fprintf(stderr, "Freigabe abgelehnt (%s): %v\n", releaseverify.CodeOf(err), err)
		return 1
	}
	fmt.Fprintf(stdout, "Freigabe %s gültig signiert (%s), Quellcommit %s, veröffentlicht %s UTC.\n",
		res.Manifest.Version, releaseverify.New().Anchor().Fingerprint(), res.Manifest.SourceCommit,
		res.Published.Format("2006-01-02 15:04"))
	if res.OldReleaseHint {
		fmt.Fprintln(stdout, "Hinweis: Diese Freigabe ist älter als 180 Tage. Bitte die Freigabelage beim Herausgeber prüfen.")
	}
	return 0
}

func readLimited(p string, max int) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("Datei überschreitet die Größengrenze")
	}
	return b, nil
}

// veralteterSchalter nimmt einen entfallenen Schalter ohne Wert an, damit
// der Aufruf mit einem Hinweis statt mit einem Parserfehler endet.
type veralteterSchalter struct {
	name    string
	gesehen *[]string
}

func (v veralteterSchalter) String() string   { return "" }
func (v veralteterSchalter) IsBoolFlag() bool { return true }
func (v veralteterSchalter) Set(string) error {
	*v.gesehen = append(*v.gesehen, v.name)
	return nil
}
