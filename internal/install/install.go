// Package install ist der Installer des sicheren Basishosts (SPEC.md 9, Stufe S1).
//
// Ablauf: Vorprüfung (ohne dauerhafte Änderung) → nur bei Erfolg die Schritte
// unten. Jeder Schritt ist wiederholbar: unveränderte Dateien bleiben
// unverändert, Dienste werden nur bei Änderungen neu geladen. Der Zustand ist
// bis zum letzten Schritt persistent als unvollständig markiert (SPEC.md 9.5).
// Netzwerk- und SSH-Änderungen schützt ein Rücknahmetimer, der nur durch eine
// neue SSH-Anmeldung gestoppt wird (SPEC.md 9.4, T02).
package install

import (
	"archive/tar"
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sonstiges"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Exitcodes des Installers.
const (
	ExitOK            = 0
	ExitUsage         = 2
	ExitPreflight     = 10
	ExitStep          = 11
	ExitSSHNotConfirm = 12
	ExitCertificate   = 13
	// ExitUpdateNetz: Ein Update würde Firewall oder SSH ändern; das braucht
	// die Bestätigung aus einer zweiten SSH-Sitzung. Nichts wurde verändert.
	ExitUpdateNetz = 14
)

// Options steuert einen Aufruf.
type Options struct {
	Domain string
	IPv4   string
	IPv6   string
	// Komponenten ist die Wahl der Erstinstallation (--komponenten: „keine“
	// oder IDs mit Komma, SPEC.md 3.3.1); leer: im Terminal fragen.
	Komponenten string
	// NoNextcloud wählt Nextcloud bei der Erstinstallation ab (v2.1);
	// MitNextcloud wählt sie nachträglich (Auftrag aus dem Adminbereich).
	NoNextcloud  bool
	MitNextcloud bool
	NoEtherpad   bool
	// MitEtherpad wählt ein früher abgewähltes Etherpad wieder (SPEC.md 3.3.1);
	// die Vorprüfung prüft dann auch pad. erneut.
	MitEtherpad bool
	NoDNSFilter bool
	NoTor       bool
	// NoLernspiele wählt die Lernspiele bei der Erstinstallation ab (danach
	// im Adminbereich, SPEC.md 3.3.1).
	NoLernspiele bool
	// NoTorFreigaben wählt die Tor-Freigaben bei der Erstinstallation ab
	// (danach im Adminbereich, SPEC.md 3.3.1, 10.6).
	NoTorFreigaben bool
	// NoXMPP wählt XMPP bei der Erstinstallation ab (danach im Adminbereich,
	// SPEC.md 3.3.1, 10.7).
	NoXMPP bool
	// NoGPS wählt GPS bei der Erstinstallation ab (danach im Adminbereich,
	// SPEC.md 3.3.1, 10.8).
	NoGPS           bool
	SSHPort         int
	Contact         string
	ReleaseDir      string
	CheckOnly       bool
	NonInteractive  bool
	FingerprintOK   string
	ConfirmTimeout  time.Duration
	CertTimeout     time.Duration
	Out             io.Writer
	In              io.Reader
	ForceStructured bool
	// ZugangsdatenFD ist ein ausdrücklich übergebener Dateideskriptor für die
	// Initialpasswörter ohne interaktives Terminal (SPEC.md 7.1, 9.4).
	ZugangsdatenFD int
	// Update übernimmt eine höhere geprüfte Freigabe in eine bestehende
	// Installation (U1, SPEC.md 18.2). Dieselben Prüfungen wie sonst; ändert
	// sich die Firewall- oder SSH-Konfiguration, endet der Aufruf vor jeder
	// Änderung mit ExitUpdateNetz.
	Update bool
	// NetzBestaetigen erlaubt einem Update, Firewall oder SSH zu ändern; der
	// Schritt „Firewall und SSH“ verlangt dann wie bei der Installation die
	// Bestätigung aus einer zweiten SSH-Verbindung (B-S8-6).
	NetzBestaetigen bool
	// OhneNetzaenderung bricht vor jeder Änderung mit ExitUpdateNetz ab, wenn
	// der Aufruf Firewall oder SSH ändern würde. Der Jobausführer setzt es für
	// Änderungen aus dem Adminbereich (etwa Etherpad wieder wählen), weil dort
	// niemand eine zweite SSH-Verbindung öffnen kann (SPEC.md 3.3.1, 9.4).
	OhneNetzaenderung bool
	// NextcloudGB ist die Größe des Nextcloud-Volumes in GB; 0 = interaktiv
	// fragen (ohne Terminal: Empfehlung).
	NextcloudGB int
	// PlanUnterschreiten wählt eine Komponente, obwohl ihr Volume den
	// Plattenplan unterschreitet: nur aus dem Adminbereich nach Warnung,
	// Häkchen und frischer Bestätigung (SPEC.md 3.3.1), nur zusammen mit
	// OhneNetzaenderung. Die Sicherheitsreserve bleibt Pflicht.
	PlanUnterschreiten bool
}

type installer struct {
	opt   Options
	st    *State
	facts *preflight.Facts
	disp  *progress.Display
	out   io.Writer
	rel   *releaseverify.Result
	frame componentframe.Frame
	// ncWahl ist die in diesem Aufruf gewählte Größe des Nextcloud-Volumes.
	ncWahl uint64
	// ipv6Wechsel: Dieser Aufruf schaltet IPv6 um (SPEC.md 3.3.2).
	ipv6Wechsel bool
	// phpGeaendert: PHP-FPM-Konfiguration oder Unit wurden neu geschrieben;
	// der laufende Dienst wird neu gestartet.
	phpGeaendert bool
	// caddyNeustart: Caddy braucht neue Gruppen (Socketzugang) und startet neu.
	caddyNeustart bool
	// adminNeueGruppe: fw-admin ist neu in der Socketgruppe der Lernspiele.
	adminNeueGruppe bool
	// leser liest die Antworten im Terminal (ein Puffer für alle Fragen).
	leser *bufio.Reader
}

// Run führt Vorprüfung und Installation aus und liefert den Exitcode.
// UpdateSpeichergrenze ist die weiche Go-Speichergrenze des Installers im
// Updateweg, deutlich unter MemoryHigh des Jobausführers (448M, bis v1.4 192M), der selbst
// etwa 35 MB belegt.
const UpdateSpeichergrenze = 96 << 20

func Run(ctx context.Context, opt Options) int {
	if opt.Out == nil {
		opt.Out = os.Stdout
	}
	if opt.In == nil {
		opt.In = os.Stdin
	}
	if opt.ConfirmTimeout == 0 {
		opt.ConfirmTimeout = BestaetigungsFrist
	}
	if opt.CertTimeout == 0 {
		opt.CertTimeout = 6 * time.Minute
	}
	// Das Startskript arbeitet mit umask 077 für seinen privaten Stagingbereich.
	// Installierte Programme und Konfigurationsverzeichnisse brauchen dagegen
	// lesbare Standardrechte; Geheimnisse setzen ihre Rechte ausdrücklich.
	syscall.Umask(0o022)
	in := &installer{opt: opt, out: opt.Out}
	if labor.Active() == nil && labor.Available {
		if _, err := os.Stat(LaborFile); err == nil {
			if err := labor.Load(LaborFile); err != nil {
				fmt.Fprintln(in.out, "Laborprofil der Installation unlesbar:", err)
				return ExitUsage
			}
		}
	}
	if !opt.CheckOnly {
		// Vor dem Lesen des Zustands: Ein laufendes Update ändert ihn noch.
		frei, code := sperren(ctx, in.out, betriebdb.Path)
		if code != 0 {
			return code
		}
		defer frei()
	}
	st, err := LoadState()
	if err != nil {
		fmt.Fprintln(in.out, err)
		return ExitStep
	}
	in.st = st
	if opt.Update && (st == nil || st.Steps["zugaenge"] != "erledigt" || opt.ReleaseDir == "") {
		fmt.Fprintln(in.out, "--aktualisieren setzt eine vollständige Installation und --release-dir voraus.")
		return ExitUsage
	}
	if opt.Update || opt.OhneNetzaenderung {
		// Updates und Aufträge aus dem Adminbereich laufen im Jobausführer
		// (MemoryHigh 448M, bis v1.4 192M; kein Swap). Ohne
		// eigene Grenze räumt Go erst beim doppelten Heap auf; über MemoryHigh
		// drosselt der Kernel den Prozess dann bis zum Stillstand.
		debug.SetMemoryLimit(UpdateSpeichergrenze)
	}
	if code := in.resolveInputs(); code != 0 {
		return code
	}
	if releasekey.IsTestBuild() {
		fmt.Fprintln(in.out, "*** TESTBUILD – nur für Testinstanzen, nie für den Produktivbetrieb ***")
	}
	if !opt.CheckOnly && (in.st == nil || in.st.Steps["zugaenge"] != "erledigt") && !in.zugangsdatenKanal() {
		fmt.Fprintln(in.out, `Die Installation gibt am Ende einmalig die Initialpasswörter der Verwaltung aus.
Dafür braucht sie ein interaktives Terminal (ohne --nicht-interaktiv) oder ausdrücklich
einen Dateideskriptor: --zugangsdaten-fd 3 3>/root/zugangsdaten.txt
Es wurde nichts verändert.`)
		return ExitUsage
	}
	if !opt.CheckOnly && opt.ZugangsdatenFD > 0 {
		if err := zugangsdatenFDPruefen(opt.ZugangsdatenFD); err != nil {
			fmt.Fprintln(in.out, err.Error()+". Es wurde nichts verändert.")
			return ExitUsage
		}
	}
	if !opt.CheckOnly && in.st == nil {
		if code := in.confirmFingerprint(); code != 0 {
			return code
		}
	}
	pin := preflight.Inputs{
		Domain: in.opt.Domain, IPv4: in.opt.IPv4, IPv6: in.opt.IPv6, Etherpad: !in.opt.NoEtherpad, Nextcloud: !in.opt.NoNextcloud,
		Lernen: lernenPflicht(in.st, in.opt), TorFreigaben: torDateienPflicht(in.st, in.opt), XMPP: xmppPflicht(in.st, in.opt), GPS: gpsPflicht(in.st, in.opt), SSHPort: in.opt.SSHPort, ReleaseDir: in.opt.ReleaseDir,
		Installed: in.st != nil && in.st.Steps["zeit"] == "erledigt", Update: opt.Update,
		EigeneMail: in.st != nil && in.st.Steps["mail"] == "erledigt",
		Wahl:       in.volumeWahl(), VolumesVorhanden: VolumesVorhanden(),
		PlanUnterschreiten: opt.PlanUnterschreiten && opt.OhneNetzaenderung && in.st != nil,
		Ruecknahme:         ruecknahme() && in.st != nil,
	}
	if padNeu(in.st, in.opt) {
		pin.NeueNamen = []string{"pad." + in.opt.Domain}
	}
	if cloudNeu(in.st, in.opt) {
		pin.NeueNamen = append(pin.NeueNamen, "cloud."+in.opt.Domain)
	}
	if in.st != nil && in.st.Version != "" {
		v, err := version.Parse(in.st.Version)
		if err != nil {
			fmt.Fprintln(in.out, "Installationszustand: Version unlesbar")
			return ExitStep
		}
		pin.Known = &releaseverify.State{InstalledVersion: v, InstalledManifestSHA256: in.st.ManifestSHA256,
			HighestVersion: v, HighestManifestSHA256: in.st.ManifestSHA256}
		if opt.Update {
			// Auch beim Aufruf von Hand nie unter die höchste je geprüfte
			// Freigabe (Audit v2.3, M-8).
			h, sha, err := hoechsteFreigabe(ctx, betriebdb.Path)
			if err != nil {
				fmt.Fprintln(in.out, "Gespeicherter Freigabestand nicht lesbar:", err)
				return ExitStep
			}
			if version.Less(v, h) {
				pin.Known.HighestVersion, pin.Known.HighestManifestSHA256 = h, sha
			}
		}
	}
	pdisp := progress.New("Vorprüfung", preflight.Steps, progress.Options{Out: in.out, ForceNonInteractive: opt.ForceStructured})
	pdisp.Start()
	rep, facts := preflight.Run(ctx, pin, pdisp)
	pdisp.Finish(!rep.Failed(), rep.Zaehler())
	rep.RecheckCommand = in.recheckCommand()
	rep.Print(in.out)
	if rep.Failed() {
		return ExitPreflight
	}
	if opt.CheckOnly {
		return ExitOK
	}
	in.facts = facts
	in.rel = facts.Release
	if code := in.waehleNextcloud(); code != 0 {
		return code
	}
	if opt.Update || opt.OhneNetzaenderung {
		// Vor jeder Änderung: Ein Update, das Firewall oder SSH ändert, braucht
		// die Bestätigung aus einer zweiten SSH-Sitzung und läuft daher nicht
		// unbeaufsichtigt (SPEC.md 9.4, 18.4); ebenso Änderungen aus dem
		// Adminbereich.
		if aendert, err := in.netzAenderung(ctx); err != nil || aendert && !opt.NetzBestaetigen {
			if !opt.Update {
				fmt.Fprintln(in.out, "Diese Änderung würde Firewall oder SSH ändern und läuft deshalb nicht aus dem Adminbereich. Im Terminal „sudo familienwoelkchen install“ ausführen.")
				return ExitUpdateNetz
			}
			fmt.Fprintln(in.out, "Dieses Update ändert Firewall oder SSH und wird deshalb nicht automatisch installiert.")
			fmt.Fprintln(in.out, "Im Terminal „sudo familienwoelkchen update --netz-bestaetigen“ ausführen und die Änderung aus einer zweiten SSH-Verbindung bestätigen.")
			return ExitUpdateNetz
		}
	}
	return in.install(ctx)
}

func (in *installer) recheckCommand() string {
	if in.st != nil && in.st.Steps["freigabe"] == "erledigt" {
		if in.ipv6Wechsel {
			return "familienwoelkchen install --check --ipv6 " + in.opt.IPv6
		}
		return "familienwoelkchen install --check"
	}
	args := []string{"sh familienwoelkchen-install.sh --vorpruefung --domain " + in.opt.Domain}
	if in.opt.IPv6 != "" {
		args = append(args, "--ipv6 "+in.opt.IPv6)
	}
	args = append(args, "--komponenten "+KomponentenText(in.opt.wahlAusOptionen()))
	return strings.Join(args, " ")
}

// resolveInputs übernimmt gespeicherte Eingaben und verhindert stille Änderungen.
func (in *installer) resolveInputs() int {
	o := &in.opt
	if s := in.st; s != nil {
		if o.Komponenten != "" {
			// Eine abgebrochene Erstinstallation setzt mit demselben Aufruf
			// fort (SPEC.md 9.3); erst eine eingerichtete Installation wählt
			// im Adminbereich (SPEC.md 3.3.1).
			if s.Steps["zugaenge"] == "erledigt" {
				fmt.Fprintln(in.out, "Die Komponenten dieser Installation werden im Adminbereich gewählt und abgewählt, nicht über --komponenten.")
				return ExitUsage
			}
			wahl, err := LiesKomponenten(o.Komponenten)
			if err != nil {
				fmt.Fprintln(in.out, err)
				return ExitUsage
			}
			o.setzeWahl(wahl)
		}
		si := s.Inputs
		mism := func(what, old, nw string) int {
			fmt.Fprintf(in.out, "Die %s dieser Installation ist %q; angegeben wurde %q.\n"+
				"Eine Änderung ist in dieser Version nicht vorgesehen. Ohne die Option aufrufen, um die bestehende Einstellung zu verwenden.\n", what, old, nw)
			return ExitUsage
		}
		if o.Domain == "" {
			o.Domain = si.Domain
		} else if o.Domain != si.Domain {
			return mism("Hauptdomain", si.Domain, o.Domain)
		}
		want6 := "nein"
		if si.UseIPv6 {
			want6 = "ja"
		}
		if o.IPv6 == "" {
			o.IPv6 = want6
		} else if o.IPv6 != want6 {
			if code := in.ipv6Umschalten(want6); code != 0 {
				return code
			}
		}
		if o.IPv4 == "" {
			o.IPv4 = si.IPv4
		}
		if o.SSHPort == 0 {
			o.SSHPort = si.SSHPort
		}
		if o.Contact == "" {
			o.Contact = si.Contact
		}
		// Nextcloud (v2.1): wie Etherpad; ein Zustand ohne das Feld stammt aus
		// einer Version, in der Nextcloud Pflicht war, und behält sie.
		o.NoNextcloud = o.NoNextcloud || (si.OhneNextcloud && !o.MitNextcloud)
		if o.NoNextcloud && !si.OhneNextcloud {
			fmt.Fprintln(in.out, "Nextcloud wird im Adminbereich unter „Nextcloud“ abgewählt (mit Löschung aller Dateien).")
			return ExitUsage
		}
		o.NoEtherpad = o.NoEtherpad || (!si.Etherpad && !o.MitEtherpad)
		if o.NoEtherpad && si.Etherpad {
			fmt.Fprintln(in.out, "Etherpad wird im Adminbereich unter „Etherpad“ abgewählt (mit Löschung aller Pads).")
			return ExitUsage
		}
		if o.NoLernspiele && s.Steps["https"] == "erledigt" && lernen.LiesWahl(LernenWahlPfad) {
			fmt.Fprintln(in.out, "Die Lernspiele werden im Adminbereich unter „Lernspiele“ abgewählt (mit Löschung aller Konten und Spielstände).")
			return ExitUsage
		}
		o.NoDNSFilter = o.NoDNSFilter || !si.DNSFilter
		// Nach der Erstinstallation wird Tor im Adminbereich gewählt oder
		// abgewählt (SPEC.md 3.3.1); eine Wiederholung übernimmt diese Wahl.
		torAktuell := TorWahlAktuell(si.Tor)
		if o.NoTor && torAktuell {
			fmt.Fprintln(in.out, "Der Tor-Modus wird im Adminbereich auf der Übersicht abgewählt.")
			return ExitUsage
		}
		o.NoTor = !torAktuell
		if o.ReleaseDir == "" && s.Version != "" {
			o.ReleaseDir = filepath.Join(ReleasesDir, s.Version)
		}
	}
	o.Domain = strings.ToLower(strings.TrimSpace(o.Domain))
	if o.Domain == "" && !o.NonInteractive {
		o.Domain = in.ask("Hauptdomain der Instanz (etwa familie-beispiel.de): ")
	}
	if o.Domain == "" {
		fmt.Fprintln(in.out, "Die Hauptdomain fehlt. Aufruf mit --domain DEINEDOMAIN.de")
		return ExitUsage
	}
	if in.st == nil {
		// Erstinstallation: Komponenten wählen (SPEC.md 3.3.1).
		if code := in.waehleKomponenten(); code != 0 {
			return code
		}
	}
	if o.IPv6 != "" && o.IPv6 != "ja" && o.IPv6 != "nein" {
		fmt.Fprintln(in.out, "--ipv6 erwartet ja oder nein.")
		return ExitUsage
	}
	if o.SSHPort == 0 {
		o.SSHPort = currentSSHPort()
	}
	if o.Contact != "" && (!strings.Contains(o.Contact, "@") || strings.ContainsAny(o.Contact, " \t\n{}\"'")) {
		fmt.Fprintln(in.out, "--zertifikatskontakt erwartet eine Mailadresse.")
		return ExitUsage
	}
	return 0
}

// ipv6Umschalten erlaubt, IPv6 nach der Erstinstallation ein- oder
// auszuschalten (SPEC.md 3.3.2): nur im Terminal mit Rückfragen, weil sich
// Firewall und SSH ändern und die Änderung aus einer zweiten SSH-Verbindung
// bestätigt wird. Die Vorprüfung verlangt danach die passenden DNS-Einträge.
func (in *installer) ipv6Umschalten(alt string) int {
	o := &in.opt
	if o.IPv6 != "ja" && o.IPv6 != "nein" {
		fmt.Fprintln(in.out, "--ipv6 erwartet ja oder nein.")
		return ExitUsage
	}
	if o.Update || o.OhneNetzaenderung || (o.NonInteractive && !o.CheckOnly) {
		fmt.Fprintf(in.out, "Die IPv6-Einstellung dieser Installation ist %q; angegeben wurde %q.\n"+
			"IPv6 wird nur im Terminal umgeschaltet: sudo familienwoelkchen install --ipv6 %s (ohne --nicht-interaktiv), weil Firewall und SSH sich ändern.\n", alt, o.IPv6, o.IPv6)
		return ExitUsage
	}
	in.ipv6Wechsel = true
	d := o.Domain
	if o.IPv6 == "ja" {
		fmt.Fprintf(in.out, `
IPv6 nachträglich einschalten
  Vorher beim Domainanbieter für %[1]s, www, cloud, pad (falls gewählt), mail, vpn und
  admin je einen AAAA-Eintrag auf die IPv6 dieses Servers setzen, dazu v6check.%[1]s
  (nur AAAA) und beim Serveranbieter den PTR der IPv6 auf mail.%[1]s.
  Die Vorprüfung prüft das zuerst und ändert nichts, wenn etwas fehlt.
  Danach ändern sich Firewall und SSH; du bestätigst das aus einer zweiten SSH-Verbindung.
`, d)
	} else {
		fmt.Fprintf(in.out, `
IPv6 nachträglich ausschalten
  Vorher beim Domainanbieter alle AAAA-Einträge für %[1]s und seine Namen entfernen,
  auch v6check.%[1]s. Die Vorprüfung prüft das zuerst und ändert nichts, solange
  noch AAAA-Einträge bestehen. Danach lauschen die Dienste nur noch auf IPv4;
  Firewall und SSH ändern sich, du bestätigst das aus einer zweiten SSH-Verbindung.
`, d)
	}
	if o.CheckOnly {
		return 0
	}
	if a := strings.ToLower(in.ask("IPv6 jetzt umschalten? [ja/nein] ")); a != "ja" {
		fmt.Fprintln(in.out, "Abgebrochen. Es wurde nichts verändert.")
		return ExitUsage
	}
	return 0
}

func currentSSHPort() int {
	out, err := sysx.Output(context.Background(), sysx.Cmd{Prog: "sshd", Args: []string{"-T"}, Timeout: 10 * time.Second})
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if v, ok := strings.CutPrefix(l, "port "); ok {
				if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					return p
				}
			}
		}
	}
	return 22
}

func (in *installer) ask(prompt string) string {
	fmt.Fprint(in.out, prompt)
	if in.leser == nil {
		in.leser = bufio.NewReader(in.opt.In)
	}
	line, _ := in.leser.ReadString('\n')
	return strings.TrimSpace(line)
}

// frage liest eine Antwort klein geschrieben; ende meldet das Ende der
// Eingabe ohne Antwort.
func (in *installer) frage(prompt string) (antwort string, ende bool) {
	fmt.Fprint(in.out, prompt)
	if in.leser == nil {
		in.leser = bufio.NewReader(in.opt.In)
	}
	line, err := in.leser.ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line)), err != nil && strings.TrimSpace(line) == ""
}

// confirmFingerprint zeigt den eingebauten Vertrauensanker zur Bestätigung
// (SPEC.md 2.2). Die Anzeige ist kein Echtheitsnachweis; das ist die Prüfung
// des Startskripts vor dem ersten Ausführen (SPEC.md 5.8).
func (in *installer) confirmFingerprint() int {
	fp := releasekey.Embedded().Fingerprint()
	fmt.Fprintf(in.out, "\nVertrauensanker dieser Installation (Release-Schlüssel des Herausgebers):\n  %s\n", fp)
	fmt.Fprintln(in.out, "Diese Anzeige beweist nichts; maßgeblich ist dein unabhängiger Abgleich und die Prüfung des Startskripts (README Teil 2).")
	if in.opt.NonInteractive {
		if in.opt.FingerprintOK != fp {
			fmt.Fprintln(in.out, "Ohne Rückfrage nur mit --fingerprint-bestaetigt "+fp+" (nach eigenem Abgleich).")
			return ExitUsage
		}
		return 0
	}
	if a := strings.ToLower(in.ask("Stimmt der Fingerprint mit dem unabhängig geprüften Wert überein? [ja/nein] ")); a != "ja" {
		fmt.Fprintln(in.out, "Abgebrochen. Es wurde nichts verändert.")
		return ExitUsage
	}
	return 0
}

// installSteps sind die Schritte der Einrichtung.
var installSteps = []progress.Step{
	{Name: "Freigabe übernehmen", Max: time.Minute},
	{Name: "Paketquellen festlegen", Max: time.Minute},
	{Name: "Pakete installieren", Max: PaketMax, WaitHint: "Die Dauer hängt von den Debian-Spiegeln ab; Abwarten ist sinnvoll, solange sich die Anzeige bewegt."},
	{Name: "Rohlogs abschalten", Max: time.Minute},
	{Name: "Lokaler Resolver", Max: time.Minute},
	{Name: "Zeit über NTS", Max: 3 * time.Minute},
	{Name: "Dienstkonten", Max: 30 * time.Second},
	{Name: "Systembroker", Max: 30 * time.Second},
	{Name: "Verwaltungsoberflächen", Max: time.Minute},
	{Name: "Betrieb und Überwachung", Max: time.Minute},
	{Name: "Nextcloud", Max: 15 * time.Minute, WaitHint: "Download, Signaturprüfung, die vorab belegten Speicherbereiche aller gewählten Komponenten und die Einrichtung von Nextcloud dauern einige Minuten."},
	{Name: "Etherpad", Max: 5 * time.Minute, WaitHint: "Entpacken, Datenvolume und erster Start von Etherpad dauern einige Minuten."},
	{Name: "Lernspiele", Max: 2 * time.Minute},
	{Name: "Tor-Freigaben", Max: 3 * time.Minute, WaitHint: "Dienste und Onion-Adressen der Tor-Freigaben werden eingerichtet; ein alter Speicherbereich wird beim Update gegebenenfalls verkleinert."},
	{Name: "XMPP", Max: 3 * time.Minute, WaitHint: "Prosody und die PIN-Seite werden eingerichtet; ein alter Speicherbereich wird beim Update gegebenenfalls verkleinert."},
	{Name: "GPS", Max: 2 * time.Minute},
	{Name: "Firewall und SSH", Max: 10 * time.Minute, WaitHint: "Hier wartet der Installer auf deine Bestätigung aus einer zweiten SSH-Verbindung."},
	{Name: "VPN und DNS-Filter", Max: 2 * time.Minute},
	{Name: "HTTPS-Zertifikate", Max: 7 * time.Minute, WaitHint: "Let's Encrypt stellt die Zertifikate nacheinander aus; Abwarten ist sinnvoll."},
	{Name: "Mailserver", Max: 3 * time.Minute},
	{Name: "Verwaltungszugänge", Max: 10 * time.Minute, WaitHint: "Hier wartet der Installer, bis du die Initialpasswörter notiert hast."},
	{Name: "Autostart und Abschluss", Max: time.Minute},
}

type stepFunc func(context.Context) error

// stepError trägt einen Exitcode und verständliche Hilfe.
type stepError struct {
	code  int
	msg   string
	hilfe []string
}

func (e *stepError) Error() string { return e.msg }

func failStep(code int, msg string, hilfe ...string) error {
	return &stepError{code: code, msg: msg, hilfe: hilfe}
}

func (in *installer) install(ctx context.Context) int {
	if err := in.initState(); err != nil {
		fmt.Fprintln(in.out, "Installationszustand nicht schreibbar:", err)
		return ExitStep
	}
	in.disp = progress.New("Installation", installSteps, progress.Options{Out: in.out, ForceNonInteractive: in.opt.ForceStructured})
	in.disp.Start()
	steps := []struct {
		key string
		fn  stepFunc
	}{
		{"freigabe", in.stepRelease}, {"paketquellen", in.stepSources}, {"pakete", in.stepPackages},
		{"rohlogs", in.stepLogs}, {"resolver", in.stepResolver}, {"zeit", in.stepTime},
		{"dienstkonten", in.stepAccounts}, {"broker", in.stepBroker}, {"verwaltung", in.stepVerwaltung},
		{"betrieb", in.stepBetrieb}, {"nextcloud", in.stepNextcloud}, {"etherpad", in.stepEtherpad}, {"lernen", in.stepLernen}, {"tordateien", in.stepTorDateien}, {"xmpp", in.stepXMPP}, {"gps", in.stepGPS}, {"netz", in.stepNetwork}, {"vpn", in.stepVPN}, {"https", in.stepHTTPS}, {"mail", in.stepMail}, {"zugaenge", in.stepZugaenge}, {"abschluss", in.stepFinish},
	}
	for i, s := range steps {
		in.disp.Begin(i, installSteps[i].Name)
		if err := s.fn(ctx); err != nil {
			in.st.Steps[s.key] = "fehlgeschlagen"
			in.st.Phase = PhaseIncomplete
			in.st.Save()
			in.disp.Finish(false, "Schritt „"+installSteps[i].Name+"“ fehlgeschlagen")
			return in.report(err, installSteps[i].Name)
		}
		in.st.Steps[s.key] = "erledigt"
		if err := in.st.Save(); err != nil {
			in.disp.Finish(false, "Zustand nicht speicherbar")
			fmt.Fprintln(in.out, err)
			return ExitStep
		}
	}
	in.disp.Finish(true, "Alle Schritte abgeschlossen")
	in.summary()
	return ExitOK
}

func (in *installer) report(err error, step string) int {
	var se *stepError
	code, msg, hilfe := ExitStep, err.Error(), []string(nil)
	if errors.As(err, &se) {
		code, msg, hilfe = se.code, se.msg, se.hilfe
	}
	fmt.Fprintf(in.out, "\nDie Einrichtung wurde im Schritt „%s“ beendet.\n  Ursache: %s\n", step, msg)
	if len(hilfe) == 0 {
		// Keine Ursache ohne Abhilfe (SPEC.md 9.3; Prüfung v2.6, H01).
		hilfe = []string{"Freien Platz (df -h /) und die Internetverbindung des Servers prüfen.",
			"Denselben Aufruf wiederholen.",
			"Bleibt der Fehler, zeigt „sudo familienwoelkchen diagnose system“ die Meldungen der Dienste."}
	}
	for i, h := range hilfe {
		if i == 0 {
			fmt.Fprintln(in.out, "  So behebst du das:")
		}
		fmt.Fprintf(in.out, "    %d. %s\n", i+1, h)
	}
	fmt.Fprintln(in.out, "Die Installation ist als unvollständig markiert. Nach der Korrektur denselben Aufruf wiederholen;")
	fmt.Fprintln(in.out, "er beginnt wieder mit der Vorprüfung und setzt fort, ohne vorhandene Schlüssel oder Daten zu überschreiben.")
	return code
}

func (in *installer) initState() error {
	if in.st == nil {
		in.st = &State{Schema: 1, Steps: map[string]string{}}
	}
	s := in.st
	s.Phase = PhaseIncomplete
	s.pruefeULA()
	s.Version = in.rel.Manifest.Version.String()
	s.ManifestSHA256 = in.rel.ManifestSHA256
	s.BuildKind = in.rel.Manifest.BuildKind
	ncBytes := s.Inputs.NextcloudBytes
	if in.ncWahl != 0 {
		ncBytes = in.ncWahl
	}
	if in.opt.NoNextcloud {
		ncBytes = 0
	}
	s.Inputs = StoredInputs{
		NextcloudBytes: ncBytes, OhneNextcloud: in.opt.NoNextcloud,
		Domain: in.opt.Domain, IPv4: in.facts.IPv4.String(), UseIPv6: in.opt.IPv6 == "ja",
		Etherpad: !in.opt.NoEtherpad, DNSFilter: !in.opt.NoDNSFilter, Tor: !in.opt.NoTor,
		SSHPort: in.opt.SSHPort, Contact: in.opt.Contact, Profil: string(in.facts.Profil),
	}
	if s.Inputs.UseIPv6 {
		s.Inputs.IPv6 = in.facts.IPv6.String()
	}
	s.SMTPOutV4, s.SMTPOutV6 = in.facts.SMTP.OutV4, in.facts.SMTP.OutV6
	s.PTROK = len(in.facts.PTROK) > 0
	for _, d := range []string{EtcDir, StateDir, BackupDir, ReleasesDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	os.Chmod(EtcDir, 0o755)
	return s.Save()
}

func (in *installer) run(ctx context.Context, prog string, args ...string) error {
	return in.runMax(ctx, 10*time.Minute, prog, args...)
}

func (in *installer) runMax(ctx context.Context, max time.Duration, prog string, args ...string) error {
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: prog, Args: args, Timeout: max, Beat: in.disp.Heartbeat})
	return err
}

// PaketMax begrenzt dpkg und die Paketinstallation. Ein abgebrochenes dpkg
// hinterlässt halb installierte Pakete; das ist schlimmer als Warten auf
// eine langsame Platte (Laborbefund v1.5: Node.js entpackte auf einer
// ausgelasteten virtuellen Platte länger als zehn Minuten).
const PaketMax = 40 * time.Minute

// --- Schritt 1: Freigabe übernehmen ------------------------------------

func (in *installer) stepRelease(ctx context.Context) error {
	ver := in.st.Version
	dst := filepath.Join(ReleasesDir, ver)
	src := in.opt.ReleaseDir
	if filepath.Clean(src) != filepath.Clean(dst) {
		in.disp.Activity("geprüfte Freigabedateien sichern")
		if err := os.MkdirAll(dst, 0o700); err != nil {
			return err
		}
		names := []string{manifest.EigenesManifest(), manifest.EigeneSignatur()}
		for _, p := range in.rel.Manifest.Payload {
			names = append(names, p.Name)
		}
		for _, n := range names {
			if err := copyNoFollow(filepath.Join(src, n), filepath.Join(dst, n)); err != nil {
				return fmt.Errorf("Freigabedatei %s: %w", n, err)
			}
		}
	}
	// Die Kopie erneut vollständig prüfen, bevor daraus etwas installiert wird.
	man, err := os.ReadFile(filepath.Join(dst, manifest.EigenesManifest()))
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(filepath.Join(dst, manifest.EigeneSignatur()))
	if err != nil || len(sig) > sshsig.MaxSignatureBytes {
		return errors.New("Signatur der gesicherten Freigabe fehlt")
	}
	res, err := releaseverify.New().Verify(ctx, releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: dst},
		releaseverify.State{}, releaseverify.ModeInstall)
	if err != nil {
		return failStep(ExitStep, "die gesicherte Freigabe ist ungültig ("+releaseverify.CodeOf(err)+")",
			"Die Freigabedateien erneut beziehen und das Startskript nach README prüfen.")
	}
	if res.ManifestSHA256 != in.rel.ManifestSHA256 {
		return failStep(ExitStep, "die gesicherte Freigabe ist nicht die geprüfte",
			"Während der Installation keine Freigabedateien austauschen und den Aufruf wiederholen.")
	}
	in.frame = res.Manifest.ComponentFrame
	in.disp.Activity("Programm installieren")
	var prog manifest.File
	for _, p := range res.Manifest.Payload {
		if p.Role == manifest.RoleProgram {
			prog = p
		}
	}
	verDir := filepath.Join(OptDir, ver)
	if err := extractProgram(filepath.Join(dst, prog.Name), verDir, ver); err != nil {
		return fmt.Errorf("Programmarchiv: %w", err)
	}
	tmp := BinLink + ".fw-neu"
	os.Remove(tmp)
	if err := os.Symlink(filepath.Join(verDir, "bin", "familienwoelkchen"), tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, BinLink); err != nil {
		return err
	}
	if c := labor.Active(); c != nil {
		// Testbuild: Laborprofil für Wiederholungen und Folgeaufrufe ablegen.
		if b, err := os.ReadFile(laborSource()); err == nil {
			if _, err := sysx.WriteFileAtomic(LaborFile, b, 0o600, 0, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

var laborPath string

// SetLaborSource merkt sich den Pfad des geladenen Laborprofils (nur Testbuild).
func SetLaborSource(p string) { laborPath = p }

func laborSource() string {
	if laborPath != "" {
		return laborPath
	}
	return LaborFile
}

func copyNoFollow(src, dst string) error { return kopiereOhneSymlink(src, dst, 0, 0) }

func kopiereOhneSymlink(src, dst string, uid, gid int) error {
	f, err := os.OpenFile(src, os.O_RDONLY|syscallONOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return errors.New("keine reguläre Datei")
	}
	// Gestreamt: Das Etherpad-Bündel allein hat über 60 MB, und Updates laufen
	// im Jobausführer, bis v1.4 mit MemoryHigh=192M ohne Swap.
	_, err = sysx.WriteReaderAtomic(dst, io.LimitReader(f, 512<<20), 0o600, uid, gid)
	return err
}

// ExtractProgram entpackt das Programmarchiv einer bereits vollständig
// geprüften Freigabe (Updateweg).
func ExtractProgram(archive, dir, ver string) error { return extractProgram(archive, dir, ver) }

// extractProgram entpackt genau die erwarteten Dateien des Programmarchivs.
func extractProgram(archive, dir, ver string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := artifactscan.OeffneGzip(f)
	if err != nil {
		return err
	}
	prefix := "familienwoelkchen-" + ver + "/"
	allowed := map[string]os.FileMode{"bin/familienwoelkchen": 0o755, "BUILDINFO.json": 0o644, "LICENSE": 0o644, "THIRD_PARTY_NOTICES.txt": 0o644}
	tr := tar.NewReader(gz)
	for _, d := range []string{OptDir, dir, filepath.Join(dir, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(d, 0o755); err != nil {
			return err
		}
	}
	gelesen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		rel, ok := strings.CutPrefix(h.Name, prefix)
		if h.Typeflag == tar.TypeDir {
			continue
		}
		mode, known := allowed[rel]
		if !ok || !known || gelesen[rel] || h.Typeflag != tar.TypeReg || h.Size > 256<<20 {
			return fmt.Errorf("unerwarteter Eintrag %q", h.Name)
		}
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		n, err := sysx.WriteReaderAtomic(p, io.LimitReader(tr, h.Size), mode, 0, 0)
		if err != nil {
			return err
		}
		if n != h.Size {
			return fmt.Errorf("Eintrag %q unvollständig", h.Name)
		}
		gelesen[rel] = true
	}
	if len(gelesen) != len(allowed) {
		return errors.New("Programmarchiv unvollständig")
	}
	if err := gz.Abschluss(); err != nil {
		return fmt.Errorf("Programmarchiv: %w", err)
	}
	return nil
}

// --- Schritt 2: Paketquellen ---------------------------------------------

func (in *installer) stepSources(ctx context.Context) error {
	files, _ := filepath.Glob("/etc/apt/sources.list.d/*.sources")
	files = append(files, "/etc/apt/sources.list")
	files, _ = appendGlob(files, "/etc/apt/sources.list.d/*.list")
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), "familienwoelkchen-") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		nb := dropBackports(filepath.Base(f), b)
		if string(nb) == string(b) {
			continue
		}
		st, _ := os.Stat(f)
		if _, err := put(f, nb, st.Mode().Perm()); err != nil {
			return err
		}
	}
	if _, err := put("/etc/apt/keyrings/familienwoelkchen-caddy.asc", file("caddy-archive-keyring.asc"), 0o644); err != nil {
		return err
	}
	for z, q := range map[string]string{
		"/etc/apt/keyrings/familienwoelkchen-nodesource.asc":           "nodesource-archive-keyring.asc",
		"/etc/apt/sources.list.d/familienwoelkchen-nodesource.sources": "nodesource.sources",
		"/etc/apt/preferences.d/familienwoelkchen-nodesource.pref":     "nodesource.pref",
		"/etc/apt/keyrings/familienwoelkchen-prosody.asc":              "prosody-archive-keyring.asc",
		"/etc/apt/sources.list.d/familienwoelkchen-prosody.sources":    "prosody.sources",
		"/etc/apt/preferences.d/familienwoelkchen-prosody.pref":        "prosody.pref",
	} {
		if _, err := put(z, file(q), 0o644); err != nil {
			return err
		}
	}
	if _, err := put("/etc/apt/sources.list.d/familienwoelkchen-caddy.sources", file("caddy.sources"), 0o644); err != nil {
		return err
	}
	_, err := put("/etc/apt/preferences.d/familienwoelkchen-caddy.pref", file("caddy.pref"), 0o644)
	return err
}

func appendGlob(list []string, pattern string) ([]string, error) {
	m, err := filepath.Glob(pattern)
	return append(list, m...), err
}

// dropBackports entfernt trixie-backports (SPEC.md 5.4: nur trixie,
// trixie-updates und trixie-security).
func dropBackports(name string, b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasSuffix(name, ".sources") {
			if v, ok := strings.CutPrefix(l, "Suites:"); ok {
				var keep []string
				for _, s := range strings.Fields(v) {
					if s != "trixie-backports" {
						keep = append(keep, s)
					}
				}
				lines[i] = "Suites: " + strings.Join(keep, " ")
			}
			continue
		}
		f := strings.Fields(l)
		if len(f) >= 3 && (f[0] == "deb" || f[0] == "deb-src") && contains(f, "trixie-backports") {
			lines[i] = "# FamilienWölkchen: entfernt (nur trixie, trixie-updates, trixie-security): " + l
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// --- Schritt 3: Pakete ---------------------------------------------------

var basePackages = append(append(append(append([]string{"nftables", "unbound", "dns-root-data", "chrony", "caddy", "apparmor"}, vpnPakete...), nextcloud.Pakete...), mail.Pakete...), xmppPakete...)

func installedPackages(ctx context.Context) map[string]bool {
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "dpkg-query", Args: []string{"-W", "-f", "${Package} ${db:Status-Abbrev}\n"}, Timeout: time.Minute})
	m := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && strings.HasPrefix(f[1], "ii") {
			m[f[0]] = true
		}
	}
	return m
}

// etherpadEingerichtet ist austauschbar für Tests.
var etherpadEingerichtet = etherpad.Installiert

// padNeu: pad. hat noch kein Zertifikat, solange Etherpad nicht eingerichtet
// ist (Markierung des Etherpad-Schritts) oder der spätere HTTPS-Schritt, der
// das Zertifikat holt, nicht erledigt ist – etwa nach einer abgebrochenen
// Wiederwahl. Der Schrittstatus „etherpad“ allein genügt nicht, weil eine
// Installation ohne Etherpad ihn ebenfalls als erledigt führt.
func padNeu(st *State, opt Options) bool {
	if st == nil || opt.NoEtherpad {
		return false
	}
	return !st.Inputs.Etherpad || !etherpadEingerichtet() || st.Steps["https"] != "erledigt"
}

// cloudNeu: wie padNeu für cloud. bei einer nachträglichen Wahl von
// Nextcloud (v2.1).
func cloudNeu(st *State, opt Options) bool {
	if st == nil || opt.NoNextcloud {
		return false
	}
	return !st.Inputs.Nextcloud() || !nextcloud.Installiert() || st.Steps["https"] != "erledigt"
}

func (in *installer) stepPackages(ctx context.Context) error {
	// Debians eigene Tor-Instanz (mit SOCKS-Port) darf nie laufen; maskiert,
	// bevor das Paket sie bei Installation oder Update starten kann.
	if err := in.run(ctx, "systemctl", append([]string{"mask"}, strings.Fields(tor.DebianUnits)...)...); err != nil {
		return err
	}
	if err := in.hosterSchutz(ctx); err != nil {
		return err
	}
	before := installedPackages(ctx)
	// Node.js gehört nur mit Etherpad dazu; wird Etherpad nachträglich gewählt,
	// fehlt es, obwohl alle Grundpakete schon da sind.
	pakete := append([]string{}, basePackages...)
	if in.st.Inputs.Etherpad {
		pakete = append(pakete, "nodejs")
	}
	missing := false
	for _, p := range pakete {
		missing = missing || !before[p]
	}
	if !missing {
		return nil
	}
	// Dienste beim Paketinstallieren nicht mit Paketvorgaben starten (etwa
	// chrony mit unauthentisiertem Pool oder Caddy auf Port 80).
	const prc = "/usr/sbin/policy-rc.d"
	created := false
	if _, err := os.Lstat(prc); errors.Is(err, os.ErrNotExist) {
		if _, err := sysx.WriteFileAtomic(prc, []byte("#!/bin/sh\n# FamilienWölkchen: Dienste während der Installation nicht starten\nexit 101\n"), 0o755, 0, 0); err != nil {
			return err
		}
		created = true
	}
	defer func() {
		if created {
			os.Remove(prc)
		}
	}()
	in.disp.Activity("Paketlisten aktualisieren")
	if err := in.run(ctx, "apt-get", "-q", "update"); err != nil {
		return failStep(ExitStep, "Paketlisten nicht ladbar", "Verbindung zu den Debian-Spiegeln und zu dl.cloudsmith.io (Caddy) und deb.nodesource.com (Node.js) prüfen und erneut aufrufen.")
	}
	// Postfix ohne eigene Grundkonfiguration installieren (main.cf schreibt stepMail).
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "debconf-set-selections", Stdin: strings.NewReader(mailDebconf), Timeout: time.Minute}); err != nil {
		return err
	}
	// Eine unterbrochene Paketinstallation (Stromausfall, Zeitgrenze) zuerst
	// abschließen; sonst verweigert apt jede weitere Installation mit „dpkg was
	// interrupted“. Ohne offene Arbeit tut dpkg hier nichts.
	in.disp.Activity("Unterbrochene Paketinstallation abschließen")
	if err := in.runMax(ctx, PaketMax, "dpkg", "--configure", "-a", "--force-confold"); err != nil {
		return failStep(ExitStep, "Unterbrochene Paketinstallation nicht abschließbar: "+err.Error(),
			"Den Aufruf wiederholen; bleibt der Fehler, „sudo dpkg --configure -a“ von Hand ausführen und die Meldung ansehen.")
	}
	in.disp.Activity("Pakete installieren: " + strings.Join(pakete, ", "))
	args := append([]string{"-q", "-y", "--no-install-recommends", "-o", "Dpkg::Options::=--force-confold", "install"}, pakete...)
	if err := in.runMax(ctx, PaketMax, "apt-get", args...); err != nil {
		return failStep(ExitStep, "Paketinstallation fehlgeschlagen: "+err.Error(),
			"Den Aufruf wiederholen; der Installer schließt eine unterbrochene Paketinstallation dabei selbst ab.")
	}
	after := installedPackages(ctx)
	for p := range after {
		if !before[p] && !contains(in.st.NewPackages, p) {
			in.st.NewPackages = append(in.st.NewPackages, p)
		}
	}
	// Paketvorgaben, die nicht laufen dürfen, bis die eigene Konfiguration steht.
	for _, u := range []string{"caddy.service", "chrony.service", "unbound.service", "mariadb.service", "valkey-server.service", "php8.4-fpm.service"} {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"stop", u}, Timeout: time.Minute})
	}
	return nil
}

// --- Schritt 4: Rohlogs --------------------------------------------------

func (in *installer) stepLogs(ctx context.Context) error {
	changed, err := put("/etc/systemd/journald.conf.d/familienwoelkchen.conf", file("journald.conf"), 0o644)
	if err != nil {
		return err
	}
	if changed {
		in.disp.Activity("journald auf Storage=none umstellen")
		if err := in.run(ctx, "systemctl", "restart", "systemd-journald.service"); err != nil {
			return err
		}
	}
	// Vorhandene Rohlogs des Abbilds entfernen: Journal, Anmeldehistorien,
	// cloud-init- und klassische Syslog-Dateien.
	os.RemoveAll("/var/log/journal")
	if ents, err := os.ReadDir("/run/log/journal"); err == nil {
		for _, e := range ents {
			os.RemoveAll(filepath.Join("/run/log/journal", e.Name()))
		}
	}
	for _, f := range []string{"/var/log/cloud-init.log", "/var/log/cloud-init-output.log", "/var/log/auth.log",
		"/var/log/syslog", "/var/log/messages", "/var/log/daemon.log", "/var/log/kern.log", "/var/log/user.log"} {
		os.Remove(f)
	}
	if _, err := put("/etc/tmpfiles.d/familienwoelkchen-logs.conf", file("tmpfiles-logs.conf"), 0o644); err != nil {
		return err
	}
	for _, f := range []string{"/var/log/wtmp", "/var/log/btmp", "/var/log/lastlog"} {
		if t, err := os.Readlink(f); err == nil && t == "/dev/null" {
			continue
		}
		os.Remove(f)
		if err := os.Symlink("/dev/null", f); err != nil {
			return err
		}
	}
	if _, err := os.Stat("/etc/cloud/cloud.cfg.d"); err == nil {
		if _, err := put("/etc/cloud/cloud.cfg.d/99-familienwoelkchen-logging.cfg", file("cloud-init-logging.cfg"), 0o644); err != nil {
			return err
		}
	}
	// Klassische Syslog-Daemons dürfen keine Dateien schreiben.
	for _, u := range []string{"rsyslog.service", "syslog-ng.service"} {
		if r, _ := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"cat", u}, Timeout: 10 * time.Second}); r.ExitCode == 0 {
			if err := in.run(ctx, "systemctl", "disable", "--now", u); err != nil {
				return err
			}
			if err := in.run(ctx, "systemctl", "mask", u); err != nil {
				return err
			}
		}
	}
	// Keine Core-Dumps, keine Hibernation, kein Swap auf Platte.
	if ch, err := put("/etc/sysctl.d/90-familienwoelkchen.conf", file("sysctl.conf"), 0o644); err != nil {
		return err
	} else if ch {
		if err := in.run(ctx, "sysctl", "-q", "-p", "/etc/sysctl.d/90-familienwoelkchen.conf"); err != nil {
			return err
		}
	}
	if _, err := put("/etc/security/limits.d/90-familienwoelkchen.conf", file("limits.conf"), 0o644); err != nil {
		return err
	}
	if ch, err := put("/etc/systemd/system.conf.d/90-familienwoelkchen.conf", file("systemd-system.conf"), 0o644); err != nil {
		return err
	} else if ch {
		in.run(ctx, "systemctl", "daemon-reexec")
	}
	if err := in.run(ctx, "systemctl", "mask", "sleep.target", "suspend.target", "hibernate.target", "hybrid-sleep.target", "suspend-then-hibernate.target"); err != nil {
		return err
	}
	return in.disableDiskSwap(ctx)
}

func (in *installer) disableDiskSwap(ctx context.Context) error {
	b, _ := os.ReadFile("/proc/swaps")
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "/dev/zram") {
			continue
		}
		in.disp.Println("Hinweis: Auslagerung auf Platte (" + f[0] + ") wird abgeschaltet (SPEC.md 8.2).")
		if err := in.run(ctx, "swapoff", f[0]); err != nil {
			return err
		}
	}
	// swap.target maskieren verhindert, dass fstab-Einträge beim Start aktiv werden.
	return in.run(ctx, "systemctl", "mask", "swap.target")
}

// dienstGrenzen legt für Debians Dienste die Speichergrenze und den Neustart
// nach einem Absturz als Drop-in an (SPEC.md 20.1, T03); die Vorlage heißt
// grenzen-NAME.conf. Grenzen wirken nach daemon-reload auch für einen
// laufenden Dienst.
func (in *installer) dienstGrenzen(ctx context.Context, units ...string) error {
	var geaendert bool
	for _, u := range units {
		name := strings.TrimSuffix(strings.TrimSuffix(u, ".service"), "-server")
		ch, err := put("/etc/systemd/system/"+u+".d/familienwoelkchen-grenzen.conf", file("grenzen-"+name+".conf"), 0o644)
		if err != nil {
			return err
		}
		geaendert = geaendert || ch
	}
	if geaendert {
		return in.run(ctx, "systemctl", "daemon-reload")
	}
	return nil
}

// --- Schritt 5: Resolver -------------------------------------------------

func (in *installer) stepResolver(ctx context.Context) error {
	conf, err := render("unbound.conf.tmpl", map[string]any{"IPv6": in.st.Inputs.UseIPv6})
	if err != nil {
		return err
	}
	ch1, err := put("/etc/unbound/unbound.conf.d/familienwoelkchen.conf", conf, 0o644)
	if err != nil {
		return err
	}
	ch2, err := put("/etc/unbound/unbound.conf.d/familienwoelkchen-testlabor.conf", []byte(preflight.UnboundExtraConfig()), 0o644)
	if err != nil {
		return err
	}
	// Den Vertrauensanker legt Debians Helfer sonst erst beim ersten Dienststart
	// aus dns-root-data an; die Konfigurationsprüfung braucht ihn vorher.
	if err := in.run(ctx, "/usr/libexec/unbound-helper", "root_trust_anchor_update"); err != nil {
		return fmt.Errorf("DNSSEC-Vertrauensanker nicht anlegbar: %w", err)
	}
	if err := in.run(ctx, "unbound-checkconf"); err != nil {
		return fmt.Errorf("unbound-Konfiguration ungültig: %w", err)
	}
	if err := in.dienstGrenzen(ctx, "unbound.service"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", "enable", "unbound.service"); err != nil {
		return err
	}
	verb := "start"
	if ch1 || ch2 {
		verb = "restart"
	}
	if err := in.run(ctx, "systemctl", verb, "unbound.service"); err != nil {
		return err
	}
	if err := waitFor(ctx, 30*time.Second, func() bool { return preflight.NewResolver("127.0.0.1:53").Ping() }, in.disp.Heartbeat); err != nil {
		return failStep(ExitStep, "unbound antwortet nicht", "Den Aufruf wiederholen; bleibt der Fehler, mit „familienwoelkchen install --check“ prüfen.")
	}
	// systemd-resolved abschalten; die Namensauflösung des Hosts geht ab jetzt
	// ausschließlich über unbound (kein Ausweichweg, SPEC.md 6.1).
	in.disp.Activity("systemd-resolved durch unbound ersetzen")
	if r, _ := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"cat", "systemd-resolved.service"}, Timeout: 10 * time.Second}); r.ExitCode == 0 {
		in.run(ctx, "systemctl", "disable", "--now", "systemd-resolved.service")
		if err := in.run(ctx, "systemctl", "mask", "systemd-resolved.service"); err != nil {
			return err
		}
	}
	rc := "nameserver 127.0.0.1\n"
	if in.st.Inputs.UseIPv6 {
		rc += "nameserver ::1\n"
	}
	rc = "# FamilienWölkchen: nur der lokale validierende Resolver (SPEC.md 6.1)\n" + rc + "options edns0 trust-ad\n"
	if err := sysx.BackupOnce("/etc/resolv.conf", BackupDir); err != nil {
		return err
	}
	if fi, err := os.Lstat("/etc/resolv.conf"); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		os.Remove("/etc/resolv.conf")
	}
	if _, err := sysx.WriteFileAtomic("/etc/resolv.conf", []byte(rc), 0o644, 0, 0); err != nil {
		return err
	}
	nss, err := os.ReadFile("/etc/nsswitch.conf")
	if err != nil {
		return err
	}
	if nn := fixNSSHosts(nss); string(nn) != string(nss) {
		if _, err := put("/etc/nsswitch.conf", nn, 0o644); err != nil {
			return err
		}
	}
	resp, err := preflight.NewResolver("127.0.0.1:53").Query(ctx, ".", 6, false)
	if err != nil || !resp.AuthenticatedData {
		return failStep(ExitStep, "unbound validiert nicht mit DNSSEC",
			"Ausgehend UDP und TCP 53 zu beliebigen Nameservern erlauben und erneut aufrufen.")
	}
	return nil
}

// fixNSSHosts entfernt systemd-resolved aus der hosts-Zeile.
func fixNSSHosts(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if !strings.HasPrefix(l, "hosts:") {
			continue
		}
		var keep []string
		for _, f := range strings.Fields(strings.TrimPrefix(l, "hosts:")) {
			if f == "resolve" || strings.HasPrefix(f, "[") || f == "mdns4_minimal" || f == "mdns4" || f == "mdns" {
				continue
			}
			keep = append(keep, f)
		}
		if !contains(keep, "dns") {
			keep = append(keep, "dns")
		}
		lines[i] = "hosts:          " + strings.Join(keep, " ")
	}
	return []byte(strings.Join(lines, "\n"))
}

func waitFor(ctx context.Context, max time.Duration, cond func() bool, beat func()) error {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if cond() {
			return nil
		}
		beat()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("Zeitgrenze überschritten")
}

// --- Schritt 6: Zeit -----------------------------------------------------

func (in *installer) stepTime(ctx context.Context) error {
	conf, err := render("chrony.conf.tmpl", map[string]any{"NTS": preflight.NTSServers})
	if err != nil {
		return err
	}
	ch, err := put("/etc/chrony/chrony.conf", conf, 0o644)
	if err != nil {
		return err
	}
	// Debians Zusatzverzeichnisse (etwa per DHCP gelieferte Server) bleiben ungenutzt,
	// weil chrony.conf sie nicht einbindet.
	if err := in.run(ctx, "systemctl", "enable", "chrony.service"); err != nil {
		return err
	}
	verb := "start"
	if ch {
		verb = "restart"
	}
	if err := in.run(ctx, "systemctl", verb, "chrony.service"); err != nil {
		return err
	}
	// chrony verdrängt systemd-timesyncd; Debian entfernt es im laufenden
	// Betrieb. Der Prozess liefe weiter, bis der Watchdog ihn Minuten später
	// beendet und einen Fehlerzustand hinterlässt, der bis zum Neustart in
	// „systemctl --failed“ stünde. Fehlt er, ist nichts zu tun.
	_ = in.run(ctx, "systemctl", "stop", "systemd-timesyncd.service")
	_ = in.run(ctx, "systemctl", "reset-failed", "systemd-timesyncd.service")
	in.disp.Activity("auf NTS-authentisierte Synchronisierung warten")
	var lastErr error
	err = waitFor(ctx, 150*time.Second, func() bool {
		_, lastErr = preflight.InstalledClock(ctx)
		return lastErr == nil
	}, in.disp.Heartbeat)
	if err != nil {
		msg := "chrony synchronisiert nicht über NTS"
		if lastErr != nil {
			msg += ": " + lastErr.Error()
		}
		return failStep(ExitStep, msg, "Ausgehend TCP 4460 und UDP 123 erlauben und erneut aufrufen.")
	}
	return nil
}

// --- Schritt 7: Dienstkonten ---------------------------------------------

// Account beschreibt ein Dienstkonto (SPEC.md 5.2).
type Account struct {
	Name, Zweck string
	Broker      bool // Mitglied der Gruppe fw-broker
}

// Accounts sind die eigenen Dienstkonten; docs/s1/dienstkonten.md beschreibt
// Identität, Dateirechte und Berechtigungen.
var Accounts = []Account{
	{"fw-admin", "Adminoberfläche (ab S2)", true},
	{"fw-mail", "Mailoberfläche (ab S2)", true},
	{"fw-vpn", "VPN-Oberfläche (ab S2)", true},
	{"fw-monitor", "Überwachung (ab S3)", true},
	{"fw-protokoll", "Vorangestellte Protokollauswertung (ab S3)", true},
	{"fw-nextcloud", "Nextcloud/PHP (ab S4)", false},
	{PodcastKonto, "Podcast-Proxy der Werkzeuge (ab v1.1)", false},
}

func (in *installer) stepAccounts(ctx context.Context) error {
	if _, err := user.LookupGroup("fw-broker"); err != nil {
		if err := in.run(ctx, "groupadd", "--system", "fw-broker"); err != nil {
			return err
		}
	}
	for _, a := range Accounts {
		if _, err := user.Lookup(a.Name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+a.Zweck, a.Name); err != nil {
				return err
			}
		}
		if a.Broker {
			if err := in.run(ctx, "usermod", "--append", "--groups", "fw-broker", a.Name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", a.Name); err != nil {
			return err
		}
	}
	if err := in.vpnKonten(ctx); err != nil {
		return err
	}
	// Etherpad-Konto und Socketgruppe immer anlegen: Der Broker startet mit
	// dieser Gruppe, auch wenn Etherpad erst später gewählt wird.
	if err := in.epKonto(ctx); err != nil {
		return err
	}
	// Schutzprofile der Dienstkonten vor deren Units laden (SPEC.md 5.2).
	return in.stepAppArmor(ctx)
}

// --- Schritt 8: Broker ---------------------------------------------------

// brokerSchreibpfade sind die ReadWritePaths aus broker.service. Sie müssen
// vor dem Start des Brokers bestehen, sonst bleiben sie in seinem Namensraum
// bis zum nächsten Neustart schreibgeschützt (ein „-“-Pfad, der beim Start
// fehlt, wird übersprungen).
var brokerSchreibpfade = []string{nextcloud.SperreDir, nextcloud.StateDir, etherpad.StateDir, tor.WahlDir, tordateien.OnionKonfigDir, xmpp.RegisterDir, mail.AutoconfigHostsDir, filepath.Dir(ImpressumDatei)}

func (in *installer) stepBroker(ctx context.Context) error {
	for _, d := range brokerSchreibpfade {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	ch, err := put("/etc/systemd/system/familienwoelkchen-broker.service", file("broker.service"), 0o644)
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "systemctl", "enable", "familienwoelkchen-broker.service"); err != nil {
		return err
	}
	// Neu starten nur bei geänderter Unit, geändertem Programm oder wenn der
	// Dienst nicht läuft; ein früherer Fehlstart darf die Wiederholung nicht am
	// Startlimit scheitern lassen.
	if ch || !runsCurrent(ctx, "familienwoelkchen-broker.service") {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", "familienwoelkchen-broker.service"}, Timeout: 30 * time.Second})
		if err := in.run(ctx, "systemctl", "restart", "familienwoelkchen-broker.service"); err != nil {
			return err
		}
	}
	return waitFor(ctx, 20*time.Second, func() bool {
		_, err := os.Stat("/run/familienwoelkchen/broker.sock")
		return err == nil
	}, in.disp.Heartbeat)
}

// --- Schritt 10: HTTPS ---------------------------------------------------

func (in *installer) caddyfile(hsts bool) ([]byte, error) {
	d := in.st.Inputs.Domain
	type vw struct{ Host, Dienst string }
	var verw []vw
	for _, x := range verwaltung.Dienste {
		verw = append(verw, vw{x + "." + d, x})
	}
	bind := in.st.Inputs.IPv4
	if in.st.Inputs.UseIPv6 {
		bind += " " + in.st.Inputs.IPv6
	}
	data := map[string]any{
		"BindAddrs": bind, "Contact": in.st.Inputs.Contact, "ACMEDir": preflight.ACMEProduction, "ACMERoot": "",
		"Startseite": "https://" + d + ", https://www." + d, "StartseiteDir": StartseiteDir,
		"Verwaltung": verw, "HSTS": hsts,
		"Cloud": "", "CloudSperre": nextcloud.SperreDatei, "CloudApps": nextcloud.AppsDir,
		"CloudCode": nextcloud.CodeLink, "CloudSocket": nextcloud.PHPSocket,
		"Pad": "", "PadStart": PadStartDir, "PadSocket": etherpad.Socket, "PadSperre": etherpad.CaddySperre,
		"AutoconfigDir": mail.AutoconfigDir, "AutoconfigDatei": mail.AutoconfigDatei, "AutoconfigHosts": mail.AutoconfigHosts,
		"Abkuerzungen": AbkuerzungenDatei,
		"LernenHost":   LernenCaddyHost, "LernenUmleitung": LernenCaddyUmleitung,
		"TorDateienHost": TorDateienCaddyHost, "XMPPHost": XMPPCaddyHost, "GPSHost": GPSCaddyHost,
	}
	if in.st.Inputs.Nextcloud() {
		data["Cloud"] = "cloud." + d
	}
	if in.st.Inputs.Etherpad {
		data["Pad"] = "pad." + d
	}
	// Werkzeuge der Seite „Sonstiges“ (SPEC.md 10.1): Der Podcast-Proxy
	// antwortet nur Quelladressen aus dem Tunnelnetz.
	netze := vpn.Netz4.String()
	if n6, err := (vpn.Konfig{ULA: in.st.VPNULA}).Netz6(); err == nil {
		netze += " " + n6.String()
	}
	data["WerkzeugePfad"], data["ProxyDatei"], data["ServiceWorker"] = sonstiges.Pfad, sonstiges.ProxyDatei, sonstiges.ServiceWorker
	data["VPNNetze"], data["ProxySocket"], data["VPNSeite"] = netze, PodcastSocket, VPNSeite
	data["WartungDir"] = job.WartungsseiteDir
	if c := labor.Active(); c != nil {
		data["ACMEDir"] = c.ACMEVerzeichnis
		data["ACMERoot"] = "/etc/caddy/familienwoelkchen-labor-acme-ca.pem"
	}
	return render("Caddyfile.tmpl", data)
}

func (in *installer) stepHTTPS(ctx context.Context) error {
	if err := in.podcastProxy(ctx); err != nil {
		return err
	}
	if c := labor.Active(); c != nil {
		if _, err := put("/etc/caddy/familienwoelkchen-labor-acme-ca.pem", []byte(c.ACMEAPICA), 0o644); err != nil {
			return err
		}
	}
	ch1, err := put("/etc/systemd/system/caddy.service.d/familienwoelkchen.conf", file("caddy-override.conf"), 0o644)
	if err != nil {
		return err
	}
	if ch1 {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	// Autoconfig für Thunderbird (SPEC.md 15.2): die Datei folgt der
	// Hauptdomain; die Hostliste weiterer Domains schreibt danach der Broker.
	if _, err := put(filepath.Join(mail.AutoconfigDir, mail.AutoconfigDatei), mail.AutoconfigXML(in.st.Inputs.Domain), 0o644); err != nil {
		return err
	}
	if _, err := os.Stat(mail.AutoconfigHosts); errors.Is(err, os.ErrNotExist) {
		if _, err := put(mail.AutoconfigHosts, []byte(mail.AutoconfigLeer), 0o644); err != nil {
			return err
		}
	}
	if err := abkuerzungenAnlegen(); err != nil {
		return err
	}
	if err := lernenDateienAnlegen(); err != nil {
		return err
	}
	if err := torDateienDateienAnlegen(); err != nil {
		return err
	}
	if err := xmppDateienAnlegen(); err != nil {
		return err
	}
	if err := gpsDateienAnlegen(); err != nil {
		return err
	}
	cf, err := in.caddyfile(in.st.HSTS)
	if err != nil {
		return err
	}
	ch2, err := put("/etc/caddy/Caddyfile", cf, 0o644)
	if err != nil {
		return err
	}
	if err := in.run(ctx, "caddy", "validate", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"); err != nil {
		return fmt.Errorf("Caddy-Konfiguration ungültig: %w", err)
	}
	verb := "start"
	if ch1 || ch2 || in.caddyNeustart {
		verb = "restart"
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", "caddy.service"}, Timeout: 30 * time.Second})
	if err := in.run(ctx, "systemctl", "enable", "caddy.service"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", verb, "caddy.service"); err != nil {
		return err
	}
	lernenNoetig := lernenPflicht(in.st, in.opt)
	var weitere []string
	if torDateienPflicht(in.st, in.opt) {
		weitere = append(weitere, tordateien.Host(in.st.Inputs.Domain))
	}
	xmppNoetig := xmppPflicht(in.st, in.opt)
	if xmppNoetig {
		weitere = append(weitere, xmpp.Namen(in.st.Inputs.Domain)...)
	}
	gpsNoetig := gpsPflicht(in.st, in.opt)
	if gpsNoetig {
		weitere = append(weitere, gps.Host(in.st.Inputs.Domain))
	}
	names := preflight.Hostnames(in.st.Inputs.Domain, in.st.Inputs.Nextcloud(), in.st.Inputs.Etherpad, lernenNoetig, weitere...)
	addr, _ := netip.ParseAddr(in.st.Inputs.IPv4)
	in.disp.Activity("Zertifikate über TLS-ALPN-01 anfordern")
	deadline := time.Now().Add(in.opt.CertTimeout)
	done := map[string]bool{}
	for len(done) < len(names) && time.Now().Before(deadline) {
		for _, n := range names {
			if !done[n] && preflight.VerifyServedCert(ctx, addr, n) == nil {
				done[n] = true
			}
		}
		in.disp.Sub(int64(len(done)), int64(len(names)), "Zertifikate")
		if len(done) < len(names) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
	if len(done) < len(names) {
		var miss []string
		for _, n := range names {
			if !done[n] {
				miss = append(miss, n)
			}
		}
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", "caddy.service"}, Timeout: time.Minute})
		return failStep(ExitCertificate, "keine gültigen Zertifikate für: "+strings.Join(miss, ", ")+" (HTTPS wurde wieder abgeschaltet)",
			"Mit „familienwoelkchen install --check“ DNS und Port 443 erneut prüfen; die Vorprüfung nennt die Ursache.",
			"Let's Encrypt begrenzt fehlgeschlagene Prüfungen auf 5 je Stunde und Konto; nach mehreren Fehlversuchen eine Stunde warten.",
			"Danach die Installation erneut aufrufen.")
	}
	if !in.st.HSTS {
		// HSTS erst nach erfolgreicher Erstprüfung (SPEC.md 6).
		in.st.HSTS = true
		cf, err := in.caddyfile(true)
		if err != nil {
			return err
		}
		if _, err := put("/etc/caddy/Caddyfile", cf, 0o644); err != nil {
			return err
		}
		if err := in.run(ctx, "systemctl", "reload", "caddy.service"); err != nil {
			return err
		}
	}
	// Lernspiele nach einem Update: Ihr Zertifikat hält das Update nie auf;
	// fehlt es, zeigt der Adminbereich den Befund.
	if lernen.LiesPruefung(LernenPruefungPfad).Aktiv {
		frist := time.Minute
		if lernenNoetig {
			frist = 0
		}
		in.disp.Activity("Zertifikat der Lernspiele prüfen")
		LernenZertifikatPruefen(ctx, in.st, frist)
	}
	if tordateien.LiesPruefung(TorDateienPruefungPfad).Aktiv {
		frist := time.Minute
		if len(weitere) > 0 {
			frist = 0
		}
		in.disp.Activity("Zertifikat der Tor-Freigaben prüfen")
		TorDateienZertifikatPruefen(ctx, in.st, frist)
	}
	if xmpp.LiesPruefung(XMPPPruefungPfad).Aktiv {
		frist := time.Minute
		if xmppNoetig {
			frist = 0
		}
		in.disp.Activity("Zertifikate von XMPP prüfen")
		XMPPZertifikatPruefen(ctx, in.st, frist)
	}
	if gps.LiesPruefung(GPSPruefungPfad).Aktiv {
		frist := time.Minute
		if gpsNoetig {
			frist = 0
		}
		in.disp.Activity("Zertifikat von GPS prüfen")
		GPSZertifikatPruefen(ctx, in.st, frist)
	}
	return in.verifyHTTPS(ctx, addr, names)
}

// verifyHTTPS prüft Antwort und Sicherheitskopfzeilen jedes Namens.
func (in *installer) verifyHTTPS(ctx context.Context, addr netip.Addr, names []string) error {
	pool, err := preflight.CertPool()
	if err != nil {
		return err
	}
	return waitFor(ctx, 30*time.Second, func() bool {
		for _, n := range names {
			if err := checkHSTS(ctx, pool, addr, n); err != nil {
				return false
			}
		}
		return true
	}, in.disp.Heartbeat)
}

// --- Schritt 11: Abschluss -----------------------------------------------

// LaeuftNach meldet, ob eine Unit läuft. „reloading“ zählt als laufend: Der
// Broker lädt Caddy nach Änderungen der Mail-Autoconfig asynchron neu, und
// systemctl is-active gibt dann für einen Moment „reloading“ aus. Startet die
// Unit gerade (auch nach einem automatischen Neustart), wird bis zu warte
// gewartet.
func LaeuftNach(ctx context.Context, unit string, zustand func(string) string, warte, takt time.Duration) bool {
	ende := time.Now().Add(warte)
	for {
		switch zustand(unit) {
		case "active", "reloading":
			return true
		case "activating", "deactivating", "refreshing":
		default:
			return false
		}
		if !time.Now().Before(ende) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(takt):
		}
	}
}

// autostartUnits sind die Units, die der Abschluss einschaltet und als
// laufend verlangt. Die Nextcloud-Units nur mit gewählter Nextcloud: Ohne sie
// sind MariaDB und Valkey maskiert, und „systemctl enable“ schlüge fehl
// (gefunden in der Laborabnahme v2.1, Teil B).
func autostartUnits(mitNextcloud bool) []string {
	units := []string{"nftables.service", "unbound.service", "chrony.service", "caddy.service", "familienwoelkchen-broker.service", "ssh.service"}
	sockets, services := verwaltungUnits()
	units = append(append(units, sockets...), services...)
	units = append(units, betriebUnitsAktiv...)
	if mitNextcloud {
		units = append(units, nextcloud.Units...)
	}
	return append(units, vpnUnits...)
}

func (in *installer) stepFinish(ctx context.Context) error {
	units := autostartUnits(in.st.Inputs.Nextcloud())
	if err := in.run(ctx, "systemctl", append([]string{"enable"}, units...)...); err != nil {
		return err
	}
	zustand := func(u string) string {
		out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", u}, Timeout: 10 * time.Second})
		return strings.TrimSpace(string(out))
	}
	for _, u := range units {
		if !LaeuftNach(ctx, u, zustand, 30*time.Second, time.Second) {
			return failStep(ExitStep, u+" läuft nicht", "Den Aufruf wiederholen; bleibt der Fehler, mit „sudo familienwoelkchen diagnose system“ die Ursache ansehen.")
		}
	}
	// Ausgangslage der Integritätsprüfung (SPEC.md 16.5): Was Installation
	// oder Update eben geschrieben haben, gilt nicht als Änderung.
	if err := (&integritaet.Pruefer{}).NeueBasis(time.Now()); err != nil {
		in.disp.Activity("Hinweis: Ausgangslage der Integritätsprüfung nicht geschrieben: " + err.Error())
	}
	in.st.Phase = PhaseComplete
	return nil
}

func (in *installer) summary() {
	s := in.st
	w := in.out
	fmt.Fprintln(w)
	fmt.Fprintf(w, "FamilienWölkchen %s ist eingerichtet.\n", s.Version)
	fmt.Fprintf(w, "Startseite: https://%s/\n", s.Inputs.Domain)
	if s.Inputs.Nextcloud() {
		fmt.Fprintf(w, "Nextcloud: https://cloud.%s/ (Benutzer hausmeister; bei der ersten Anmeldung TOTP einrichten)\n", s.Inputs.Domain)
	} else {
		fmt.Fprintln(w, "Nextcloud: nicht gewählt (im Adminbereich unter „Nextcloud“ nachträglich wählbar)")
	}
	fmt.Fprintln(w, "Verwaltung (Benutzer hausmeister, je eigenes Passwort und eigener zweiter Faktor):")
	for _, x := range verwaltung.Dienste {
		fmt.Fprintf(w, "  %-15s https://%s.%s/\n", verwaltung.DienstTitel[x], x, s.Inputs.Domain)
	}
	if tordateien.LiesWahl(TorDateienWahlPfad) {
		fmt.Fprintf(w, "  %-15s https://%s/\n", verwaltung.DienstTitel[verwaltung.DienstTorDateien], tordateien.Host(s.Inputs.Domain))
	}
	if gps.LiesWahl(GPSWahlPfad) {
		karte := ""
		if !gps.KarteAktuell(gpsSollKarte(), gpsKartePfad, gpsKarteStand) {
			karte = " (die Karte von Deutschland lädt der Server jetzt im Hintergrund)"
		}
		fmt.Fprintf(w, "  %-15s https://%s/%s\n", verwaltung.DienstTitel[verwaltung.DienstGPS], gps.Host(s.Inputs.Domain), karte)
	}
	if xmpp.LiesWahl(XMPPWahlPfad) {
		fmt.Fprintf(w, "XMPP: Adressen name@%s; Konten im Adminbereich unter „XMPP“. Öffentliche Seite: https://%s/\n", xmpp.Host(s.Inputs.Domain), xmpp.Host(s.Inputs.Domain))
	}
	fmt.Fprintln(w, "Zugang verloren? Nur als root auf dem Server: sudo familienwoelkchen account-reset admin|mail|vpn|tor|gps|nextcloud-hausmeister")
	fmt.Fprintln(w, firewallText(s.Inputs.SSHPort, KomponentenPorts()))
	// Zwingend ist ausgehend nur IPv4; der Versand bevorzugt IPv4 (V-S8-1).
	if !port25Nachgewiesen() {
		fmt.Fprintln(w, "Hinweis: Port 25 ist noch nicht in beide Richtungen nachgewiesen; Mailempfang und -versand bleiben bis dahin inaktiv.")
	}
	if !s.PTROK {
		fmt.Fprintln(w, "Hinweis: Reverse-DNS fehlt oder passt nicht (siehe Vorprüfung).")
	}
	fmt.Fprintln(w, "Zustand prüfen: familienwoelkchen status   Selbsttest: sudo familienwoelkchen selbsttest")
}

// firewallText nennt genau die von außen offenen Ports; dieselbe Liste gehört
// in eine Firewall des Serveranbieters. ports sind die der gewählten
// Komponenten (dieselbe Quelle wie die nftables-Regel; Prüfung v2.6, M03).
func firewallText(ssh int, ports []int) string {
	t := fmt.Sprintf("SSH: nur mit Schlüssel auf Port %d. Firewall: eingehend offen sind nur TCP %d (SSH), 443 (HTTPS), 25, 465 und 993 (Mail)", ssh, ssh)
	if len(ports) > 0 {
		var l []string
		for _, p := range ports {
			l = append(l, strconv.Itoa(p))
		}
		t += ", " + strings.Join(l, ", ") + " (XMPP)"
	}
	return t + " sowie UDP 51820 (WireGuard)."
}

// port25Nachgewiesen fragt den Maildienst nach dem Nachweis in beide
// Richtungen; die Vorprüfung allein kann eingehend nichts nachweisen.
var port25Nachgewiesen = func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var u mail.Uebersicht
	return lokalrpc.Aufruf(ctx, mail.Socket, "uebersicht", nil, &u) == nil && u.Port25Info.Nachgewiesen
}

// checkHSTS ruft die Startseite von name auf addr auf und verlangt 200 und
// HSTS; die Verwaltungsoberflächen prüft sie über ihre Anmeldeseite.
func checkHSTS(ctx context.Context, pool *x509.CertPool, addr netip.Addr, name string) error {
	cl := hstsClient(pool, addr)
	path := "/"
	for _, x := range append([]string{verwaltung.Unterdomain(verwaltung.DienstTorDateien), verwaltung.DienstGPS}, verwaltung.Dienste...) {
		if strings.HasPrefix(name, x+".") {
			path = "/anmelden"
		}
	}
	if strings.HasPrefix(name, "cloud.") {
		path = "/status.php"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+name+path, nil)
	resp, err := cl.Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Strict-Transport-Security") == "" || resp.Header.Get("Server") != "" {
		return fmt.Errorf("unerwartete Antwort %d", resp.StatusCode)
	}
	return nil
}
