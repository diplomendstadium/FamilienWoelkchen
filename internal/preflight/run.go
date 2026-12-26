package preflight

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
)

// Inputs sind die Einrichtungseingaben (SPEC.md 2.2).
type Inputs struct {
	Domain   string
	IPv4     string // optional, nur bei mehreren öffentlichen IPv4
	IPv6     string // "ja", "nein" oder "" (nur ohne öffentliche IPv6 zulässig)
	Etherpad bool
	// Nextcloud ist gewählt (seit v2.1 wählbar): cloud. wird geprüft.
	Nextcloud bool
	// Lernen: Erstinstallation mit Lernspielen (lernen.DOMAIN wird geprüft).
	Lernen bool
	// TorFreigaben: Erstinstallation mit Tor-Freigaben (tor.DOMAIN wird
	// geprüft).
	TorFreigaben bool
	// XMPP: Erstinstallation mit XMPP (xmpp.DOMAIN und gruppen.xmpp.DOMAIN
	// werden geprüft).
	XMPP bool
	// GPS: Erstinstallation mit GPS (gps.DOMAIN wird geprüft).
	GPS        bool
	SSHPort    int
	ReleaseDir string // geprüfte Freigabe (Startskript) oder installierte Freigabe
	// Installed: Prüfung einer bestehenden Installation (familienwoelkchen
	// install --check nach der Installation).
	Installed bool
	// Known ist der gespeicherte Freigabezustand einer bestehenden
	// Installation; eine Wiederholung akzeptiert nur genau diese Freigabe.
	Known *releaseverify.State
	// Update: höhere Freigabe für eine bestehende Installation (Prüfung im
	// Updatemodus statt „genau die installierte Freigabe“).
	Update bool
	// NeueNamen sind Namen einer bestehenden Installation, die erst jetzt
	// hinzukommen (Wiederwahl von Etherpad): DNS wird geprüft, ein Zertifikat
	// gibt es noch nicht; es stellt danach der HTTPS-Schritt aus.
	NeueNamen []string
	// SSHKonten ersetzt die Konten der Schlüsselprüfung (root und SUDO_USER),
	// etwa im Selbsttest, der ohne aufrufende Person läuft.
	SSHKonten []string
	// EigeneMail: Postfix und Dovecot dieser Installation laufen schon
	// (Wiederholung oder Update nach dem Schritt „Mailserver“); ihre Ports
	// gelten nicht als fremd belegt.
	EigeneMail bool
	// Wahl ist die Wahl der Komponenten (IDs aus internal/bedarf); daraus
	// folgt der Plattenplan. VolumesVorhanden meldet je ID, ob das Volume
	// der Komponente schon besteht.
	Wahl, VolumesVorhanden map[string]bool
	// PlanUnterschreiten: Der Betreiber hat im Adminbereich bestätigt, eine
	// Komponente trotz zu wenig Platz für den Plan zu wählen (SPEC.md
	// 3.3.1). Die Sicherheitsreserve bleibt Pflicht.
	PlanUnterschreiten bool
	// Ruecknahme: Der alte Installer stellt nach einem gescheiterten Update
	// seinen Stand wieder her; zu wenig Platz ist dann nur eine Warnung.
	Ruecknahme bool
}

// Facts sind die sicher ermittelten Werte für die Installation.
type Facts struct {
	Profil    Profil
	IPv4      netip.Addr
	IPv6      netip.Addr
	AdminKeys []string
	SMTP      SMTPState
	PTROK     []netip.Addr
	Release   *releaseverify.Result
}

type runner struct {
	in    Inputs
	facts Facts
	rep   *Report
	env   Umgebung
	res   *Resolver
	disp  *progress.Display
	root  string
}

func (p *runner) ok(bereich, vor, obs string) {
	p.rep.add(Result{Status: OK, Bereich: bereich, Voraussetzung: vor, Beobachtet: obs})
}
func (p *runner) hint(bereich, vor, obs string) {
	p.rep.add(Result{Status: Hinweis, Bereich: bereich, Voraussetzung: vor, Beobachtet: obs})
}
func (p *runner) fail(r Result) { r.Status = Fehler; p.rep.add(r) }
func (p *runner) warn(r Result) { r.Status = Warnung; p.rep.add(r) }
func (p *runner) skip(bereich, vor, why string) {
	p.rep.add(Result{Status: NichtGeprueft, Code: "PF_NICHT_GEPRUEFT", Bereich: bereich, Voraussetzung: vor,
		Beobachtet: "nicht prüfbar: " + why, Abhilfe: []string{"Zuerst die oben genannten Fehler beheben."}})
}
func (p *runner) beat() {
	if p.disp != nil {
		p.disp.Heartbeat()
	}
}
func (p *runner) activity(s string) {
	if p.disp != nil {
		p.disp.Activity(s)
	}
}

// Steps sind die Schritte der Vorprüfung für die Fortschrittsanzeige.
var Steps = []progress.Step{
	{Name: "System und Kernel", Max: time.Minute},
	{Name: "Ressourcen", Max: 30 * time.Second},
	{Name: "Werkzeuge, Zertifikate und Paketquellen", Max: 30 * time.Second},
	{Name: "Freigabe und Vertrauensanker", Max: time.Minute},
	{Name: "Administrativer Zugang und Ports", Max: 30 * time.Second},
	{Name: "Öffentliche Adressen", Max: 10 * time.Second},
	{Name: "Prüfumgebung bereitstellen", Max: 5 * time.Minute, WaitHint: "Das Laden der Paketlisten hängt von der Verbindung zu den Debian-Spiegeln ab; Abwarten ist sinnvoll."},
	{Name: "Resolver und NTS-Zeit", Max: 90 * time.Second},
	{Name: "DNS-Einträge", Max: 2 * time.Minute},
	{Name: "HTTPS-Nachweis über Port 443", Max: 4 * time.Minute, WaitHint: "Let's Encrypt prüft jeden Namen einzeln; Abwarten ist sinnvoll."},
	{Name: "Port 25 und Reverse-DNS", Max: 2 * time.Minute},
}

// Run führt die Vorprüfung aus. disp darf nil sein. Die Prüfumgebung wird in
// jedem Fall wieder entfernt.
func Run(ctx context.Context, in Inputs, disp *progress.Display) (*Report, *Facts) {
	p := &runner{in: in, rep: &Report{}, disp: disp}
	step := func(i int) {
		if disp != nil {
			disp.Begin(i, Steps[i].Name)
		}
	}
	if !ValidDomain(in.Domain) {
		p.fail(Result{Code: "PF_EINGABE_DOMAIN", Bereich: bDomain, Voraussetzung: "Hauptdomain",
			Beobachtet: fmt.Sprintf("%q ist kein gültiger Domainname", in.Domain),
			Soll:       "Domain in Kleinbuchstaben ohne Schema und ohne Punkt am Ende, etwa familie-beispiel.de",
			Abhilfe:    []string{"Mit --domain DEINEDOMAIN.de aufrufen."}})
	}
	if in.SSHPort <= 0 || in.SSHPort > 65535 {
		p.in.SSHPort = 22
	}
	step(0)
	p.checkSystem(ctx)
	step(1)
	p.checkResources()
	step(2)
	p.checkTools()
	p.checkCA(ctx)
	p.checkAptSources()
	step(3)
	p.checkTrust(ctx)
	step(4)
	p.checkSSHKey(ctx)
	p.checkPorts()
	step(5)
	p.checkAddresses()

	basic := []string{"PF_SYS_OS", "PF_SYS_ROOT", "PF_SYS_SYSTEMD", "PF_TOOLS_FEHLEN", "PF_NET_IPV4", "PF_NET_IPV4_MEHRDEUTIG", "PF_EINGABE_DOMAIN",
		"PF_NET_IPV6_ENTSCHEIDUNG", "PF_NET_IPV6_FEHLT"}
	blocked := ""
	for _, c := range basic {
		if r, found := p.rep.Find(c); found && r.Status == Fehler {
			blocked = r.Voraussetzung
			break
		}
	}
	netSteps := []struct{ b, v string }{
		{bDomain, "Lokaler validierender Resolver"}, {bDomain, "NTS-gesicherte Zeit"},
		{bDomain, "DNS-Einträge"}, {bPfade, "Externer Nachweis für TCP 443"}, {bMail, "Port 25"},
	}
	if blocked != "" {
		for _, s := range netSteps {
			p.skip(s.b, s.v, "Voraussetzung „"+blocked+"“ fehlt")
		}
		return p.rep, &p.facts
	}
	step(6)
	var err error
	if in.Installed {
		p.env = NewInstalledUmgebung()
	} else {
		p.env, err = NewTempUmgebung(ctx, p.beat, p.activity)
	}
	if err != nil {
		p.fail(Result{Code: "PF_PRUEFUMGEBUNG", Bereich: bDomain, Voraussetzung: "Prüfumgebung (Resolver und Zeit)",
			Beobachtet: err.Error(),
			Soll:       "die Debian-Pakete unbound und chrony lassen sich aus den signierten Debian-Quellen laden",
			Abhilfe: []string{
				"Ausgehende Verbindungen zu den Debian-Spiegeln (HTTPS bzw. HTTP mit signierten Paketlisten) erlauben.",
				"„apt-get update“ von Hand ausführen und dessen Fehlermeldung beheben.",
			}})
		for _, s := range netSteps {
			p.skip(s.b, s.v, "Prüfumgebung fehlt")
		}
		return p.rep, &p.facts
	}
	defer p.env.Close()
	p.res = NewResolver(p.env.ResolverAddr())
	step(7)
	resolverOK := p.checkResolver(ctx)
	p.checkTime(ctx)
	if !resolverOK {
		for _, s := range netSteps[2:] {
			p.skip(s.b, s.v, "lokaler Resolver fehlt")
		}
		return p.rep, &p.facts
	}
	step(8)
	dnsOK := p.checkDomain(ctx)
	step(9)
	switch {
	case !dnsOK:
		p.skip(bPfade, "Externer Nachweis für TCP 443", "DNS-Einträge sind noch nicht korrekt")
	case in.Installed && ownsPort443():
		p.checkInstalledCerts(ctx)
	default:
		p.checkHTTPS(ctx)
	}
	step(10)
	p.checkSMTP(ctx)
	if dnsOK {
		p.checkPTR(ctx)
	}
	return p.rep, &p.facts
}

func ownsPort443() bool {
	for _, l := range readListeners() {
		if l.proto == "tcp" && l.addr.Port() == 443 && haeltSocket(prozesseFuerInode(l.inode), map[string]bool{"caddy": true}) {
			return true
		}
	}
	return false
}

// checkTrust prüft die eingebettete Schlüsselkonstante und die Freigabe.
func (p *runner) checkTrust(ctx context.Context) {
	anchor := releasekey.Embedded()
	if releasekey.IsTestBuild() {
		p.hint("Freigabe", "Vertrauensanker", "TESTBUILD mit Testschlüssel "+anchor.Fingerprint()+" – nie für den Produktivbetrieb")
	} else if anchor.Fingerprint() == releasekey.ReleaseFingerprint {
		p.ok("Freigabe", "Vertrauensanker", "Release-Schlüssel "+releasekey.ReleaseFingerprint)
	} else {
		p.fail(Result{Code: "PF_TRUST_SCHLUESSEL", Bereich: "Freigabe", Voraussetzung: "Vertrauensanker",
			Beobachtet: "eingebauter Schlüssel " + anchor.Fingerprint(),
			Soll:       "Release-Schlüssel " + releasekey.ReleaseFingerprint,
			Abhilfe:    []string{"Dieses Programm nicht verwenden; die Freigabe neu beziehen und das Startskript nach README prüfen."}})
		return
	}
	if p.in.ReleaseDir == "" {
		p.fail(Result{Code: "PF_TRUST_FREIGABE", Bereich: "Freigabe", Voraussetzung: "Geprüfte Freigabe",
			Beobachtet: "keine Freigabedateien angegeben",
			Soll:       "Aufruf über das signierte Startskript oder mit --release-dir",
			Abhilfe:    []string{"Die Installation über familienwoelkchen-install.sh starten (README Teil 2)."}})
		return
	}
	man, err1 := readLimited(filepath.Join(p.in.ReleaseDir, manifest.EigenesManifest()), manifest.MaxBytes)
	sig, err2 := readLimited(filepath.Join(p.in.ReleaseDir, manifest.EigeneSignatur()), sshsig.MaxSignatureBytes)
	if err1 != nil || err2 != nil {
		p.fail(Result{Code: "PF_TRUST_SIGNATUR_FEHLT", Bereich: "Freigabe", Voraussetzung: "Geprüfte Freigabe",
			Beobachtet: "release.json oder release.json.sig fehlt oder ist zu groß",
			Soll:       "vollständige Freigabedateien neben dem Startskript",
			Abhilfe:    []string{"Alle Dateien der Freigabe erneut herunterladen und das Startskript nach README prüfen."}})
		return
	}
	known := releaseverify.State{}
	if p.in.Known != nil {
		known = *p.in.Known
	}
	mode := releaseverify.ModeInstall
	if p.in.Update {
		mode = releaseverify.ModeUpdate
	}
	res, err := releaseverify.New().Verify(ctx, releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: p.in.ReleaseDir},
		known, mode)
	if err == nil && p.in.Known != nil && !p.in.Update && !res.SameAsHighest {
		p.fail(Result{Code: "PF_TRUST_ANDERE_FREIGABE", Bereich: "Freigabe", Voraussetzung: "Geprüfte Freigabe",
			Beobachtet: fmt.Sprintf("installiert ist %s, angegeben wurde %s", p.in.Known.InstalledVersion, res.Manifest.Version),
			Soll:       "eine Wiederholung oder Reparatur verwendet genau die installierte Freigabe",
			Abhilfe: []string{
				"Ohne Angabe von Freigabedateien „familienwoelkchen install“ aufrufen; dann wird die installierte Freigabe verwendet.",
				"Neuere Freigaben installiert die tägliche Updatepipeline nach Herausgebersignatur und Wartezeit.",
			}})
		return
	}
	if err != nil {
		code := releaseverify.CodeOf(err)
		obs := map[string]string{
			releaseverify.CodeSignature:   "die Signatur fehlt, ist ungültig oder stammt von einem anderen Schlüssel",
			releaseverify.CodePayload:     "eine Freigabedatei wurde verändert oder fehlt",
			releaseverify.CodeDowngrade:   "unzulässige Rückstufung",
			releaseverify.CodeSameVersion: "gleiche Version wie installiert, aber mit anderem Inhalt",
			releaseverify.CodeBuildKind:   "Build-Art der Freigabe passt nicht zu diesem Programm (Testbuild/Release)",
			releaseverify.CodeTrustAnchor: "die Freigabe enthält einen anderen Vertrauensanker",
		}[code]
		if obs == "" {
			obs = "die Freigabe ist ungültig (" + code + ")"
		}
		if code == releaseverify.CodePayload {
			obs += " – " + err.Error()
		}
		p.fail(Result{Code: "PF_TRUST_" + strings.TrimPrefix(code, "RELEASE_"), Bereich: "Freigabe", Voraussetzung: "Geprüfte Freigabe",
			Beobachtet: obs,
			Soll:       "gültige SSHSIG-Signatur des Release-Schlüssels und unveränderte Freigabedateien",
			Abhilfe: []string{
				"Alle Freigabedateien erneut von der offiziellen Quelle laden und das Startskript nach README prüfen.",
				"Es gibt bewusst keinen Weg, diese Prüfung zu umgehen.",
			}})
		return
	}
	p.facts.Release = res
	p.ok("Freigabe", "Geprüfte Freigabe", fmt.Sprintf("%s gültig signiert, veröffentlicht %s UTC", res.Manifest.Version, res.Published.Format("2006-01-02")))
}

// checkInstalledCerts prüft bei einer bestehenden Installation, dass jeder
// Name ein gültiges Zertifikat ausliefert (Nachweis über die Ausstellung).
func (p *runner) checkInstalledCerts(ctx context.Context) {
	names := Hostnames(p.in.Domain, p.in.Nextcloud, p.in.Etherpad, p.in.Lernen, p.in.zusatz()...)
	var bad []string
	for _, n := range names {
		if slices.Contains(p.in.NeueNamen, n) {
			continue
		}
		if err := VerifyServedCert(ctx, p.facts.IPv4, n); err != nil {
			bad = append(bad, n+": "+err.Error())
		}
	}
	if len(bad) == 0 {
		p.ok(bPfade, "Externer Nachweis für TCP 443", "alle Namen liefern ein gültiges Zertifikat aus")
		return
	}
	p.fail(Result{Code: "PF_HTTPS_ZERTIFIKAT", Bereich: bPfade, Voraussetzung: "Externer Nachweis für TCP 443",
		Beobachtet: strings.Join(bad, "; "), Soll: "gültige Zertifikate für alle Namen",
		Abhilfe: []string{"Die Installation erneut ausführen; sie fordert fehlende Zertifikate an."}})
}

// CertPool liefert die Wurzeln für die Prüfung ausgestellter Zertifikate.
func CertPool() (*x509.CertPool, error) {
	if c := labor.Active(); c != nil {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(c.ZertifikatCA)) {
			return nil, errors.New("Labor-CA unlesbar")
		}
		return pool, nil
	}
	return x509.SystemCertPool()
}

// VerifyServedCert baut eine TLS-Verbindung zu addr:443 mit SNI name auf und
// prüft Kette und Hostnamen.
func VerifyServedCert(ctx context.Context, addr netip.Addr, name string) error {
	pool, err := CertPool()
	if err != nil {
		return err
	}
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second},
		Config: &tls.Config{ServerName: name, RootCAs: pool, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}}
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, 443).String())
	if err != nil {
		var ce *tls.CertificateVerificationError
		if errors.As(err, &ce) {
			return errors.New("Zertifikat ungültig")
		}
		return errors.New("keine TLS-Verbindung")
	}
	c.Close()
	return nil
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
		return nil, errors.New("zu groß")
	}
	return b, nil
}

// zusatz sind die DNS-Namen gewählter Komponenten über Etherpad und
// Lernspiele hinaus.
func (in Inputs) zusatz() []string {
	var z []string
	if in.TorFreigaben {
		z = append(z, "tor."+in.Domain)
	}
	if in.XMPP {
		z = append(z, "xmpp."+in.Domain, "gruppen.xmpp."+in.Domain)
	}
	if in.GPS {
		z = append(z, "gps."+in.Domain)
	}
	return z
}
