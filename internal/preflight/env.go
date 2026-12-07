package preflight

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// NTSServers sind die NTS-Zeitquellen aus SPEC.md 6.1.
var NTSServers = []string{"ptbtime1.ptb.de", "ptbtime2.ptb.de", "nts.netnod.se", "time.cloudflare.com"}

// maxClockOffset ist die größte zulässige Abweichung der Systemuhr von der
// NTS-Zeit vor der Installation.
const maxClockOffset = 1.0

// MaxClockOffset macht die Grenze für Aufrufer außerhalb der Vorprüfung
// sichtbar (Updates prüfen die Uhr, bevor sie Dienste anhalten).
const MaxClockOffset = maxClockOffset

// Umgebung liefert Resolver und Zeitmessung für die Prüfungen. Vor der
// Installation ist das die temporäre Prüfumgebung, danach der installierte
// unbound und chrony.
type Umgebung interface {
	// ResolverAddr ist die Adresse des validierenden Resolvers (IP:53).
	ResolverAddr() string
	// ClockOffset misst die Abweichung der Systemuhr gegenüber NTS in Sekunden.
	ClockOffset(ctx context.Context, beat sysx.Beat) (float64, error)
	// Close entfernt alle temporären Bestandteile.
	Close()
	// Art beschreibt die Umgebung für die Ausgabe.
	Art() string
}

// UnboundExtraConfig liefert zusätzliche unbound-Zeilen für das Laborprofil
// (Stubzonen und Vertrauensanker der Test-DNS-Zone). Im Releasebuild leer.
func UnboundExtraConfig() string {
	c := labor.Active()
	if c == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# Laborprofil (nur Testbuild)\nserver:\n")
	for _, ta := range c.DNSVertrauensanker {
		fmt.Fprintf(&b, "  trust-anchor: %q\n", ta)
	}
	for _, z := range c.DNSStubzonen {
		// unbound beantwortet Sonder-TLDs wie test. (RFC 6761) sonst lokal.
		if strings.HasSuffix(z.Zone, ".test") {
			b.WriteString("  local-zone: \"test.\" nodefault\n")
		}
		fmt.Fprintf(&b, "stub-zone:\n  name: %q\n", z.Zone)
		for _, s := range z.Server {
			fmt.Fprintf(&b, "  stub-addr: %s\n", s)
		}
		b.WriteString("server:\n")
	}
	return b.String()
}

// tempUmgebung ist die Prüfumgebung vor der Installation: unbound und chrony
// aus den signierten Debian-Paketen, nur entpackt (nicht installiert), in
// einem privaten Verzeichnis unter /run. unbound lauscht auf einer eigenen
// Loopback-Adresse; chronyd misst im Prüfmodus (-Q) nur die Abweichung und
// stellt die Uhr nicht.
type tempUmgebung struct {
	dir     string
	addr    string
	unbound *os.Process
	done    chan struct{}
}

// TempResolverIP ist die Loopback-Adresse des temporären unbound. Linux leitet
// das ganze Netz 127.0.0.0/8 an die Loopback-Schnittstelle; die Adresse ist ohne
// Änderung der Netzwerkkonfiguration nutzbar und kollidiert nicht mit
// systemd-resolved (127.0.0.53/54) oder einem späteren unbound (127.0.0.1).
const TempResolverIP = "127.77.0.1"

var tempPackages = []string{"unbound", "libevent-2.1-7t64", "libhiredis1.1.0", "libpython3.13", "chrony", "dns-root-data"}

// NewTempUmgebung lädt die Pakete über APT (signierte Quellen) in ein privates
// Verzeichnis, entpackt sie und startet unbound.
func NewTempUmgebung(ctx context.Context, beat sysx.Beat, status func(string)) (Umgebung, error) {
	// /tmp ist unter Debian 13 ein tmpfs im RAM (nach einem Absturz spätestens
	// mit dem Neustart leer); /run ist noexec.
	dir, err := os.MkdirTemp("/tmp", "familienwoelkchen-pruefung-")
	if err != nil {
		return nil, err
	}
	// Lesbar für APTs Sandbox-Benutzer _apt und für nobody (temporärer unbound);
	// das Verzeichnis enthält nur öffentliche Paketinhalte.
	if err := os.Chmod(dir, 0o755); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	t := &tempUmgebung{dir: dir, addr: TempResolverIP + ":53"}
	ok := false
	defer func() {
		if !ok {
			t.Close()
		}
	}()
	debs := filepath.Join(dir, "debs")
	if err := os.Mkdir(debs, 0o755); err != nil {
		return nil, err
	}
	if apt, err := user.Lookup("_apt"); err == nil {
		uid, _ := strconv.Atoi(apt.Uid)
		os.Chown(debs, uid, 0)
	}
	status("Paketlisten aktualisieren (nur Listen, keine Paketänderung)")
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "apt-get", Args: []string{"-q", "update"}, Timeout: 5 * time.Minute, Beat: beat}); err != nil {
		return nil, fmt.Errorf("Paketlisten nicht ladbar: %w", err)
	}
	status("Prüfwerkzeuge unbound und chrony laden (nur entpacken, nicht installieren)")
	pkgs := tempPackages
	if out, err := sysx.Output(ctx, sysx.Cmd{Prog: "dpkg-query", Args: []string{"-W", "-f", "${Package} ${db:Status-Abbrev}\n"}, Timeout: time.Minute}); err == nil {
		installed := map[string]bool{}
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if len(f) == 2 && strings.HasPrefix(f[1], "ii") {
				installed[f[0]] = true
			}
		}
		pkgs = nil
		for _, x := range tempPackages {
			if !installed[x] || x == "unbound" || x == "chrony" || x == "dns-root-data" {
				pkgs = append(pkgs, x)
			}
		}
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "apt-get", Args: append([]string{"-q", "download"}, pkgs...), Dir: debs, Timeout: 5 * time.Minute, Beat: beat}); err != nil {
		return nil, fmt.Errorf("Prüfwerkzeuge nicht ladbar: %w", err)
	}
	root := filepath.Join(dir, "root")
	files, _ := filepath.Glob(filepath.Join(debs, "*.deb"))
	for _, f := range files {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "dpkg-deb", Args: []string{"-x", f, root}, Timeout: time.Minute, Beat: beat}); err != nil {
			return nil, fmt.Errorf("Paket nicht entpackbar: %w", err)
		}
	}
	os.RemoveAll(debs)
	if err := os.Chmod(dir, 0o755); err != nil {
		return nil, err
	}
	conf := fmt.Sprintf(`server:
  interface: %s
  port: 53
  do-ip6: %s
  username: "nobody"
  chroot: ""
  directory: "%s"
  pidfile: ""
  use-syslog: no
  logfile: ""
  verbosity: 0
  log-queries: no
  log-replies: no
  log-servfail: no
  qname-minimisation: yes
  harden-glue: yes
  harden-dnssec-stripped: yes
  trust-anchor-file: "%s/usr/share/dns/root.key"
  root-hints: "%s/usr/share/dns/root.hints"
  module-config: "validator iterator"
  msg-cache-size: 4m
  rrset-cache-size: 8m
  so-sndbuf: 0
remote-control:
  control-enable: no
%s`, TempResolverIP, yesNo(hasDefaultRoute6()), dir, root, root, UnboundExtraConfig())
	if _, err := sysx.WriteFileAtomic(filepath.Join(dir, "unbound.conf"), []byte(conf), 0o644, 0, 0); err != nil {
		return nil, err
	}
	status("temporären validierenden Resolver starten")
	if err := t.startUnbound(root); err != nil {
		return nil, err
	}
	ok = true
	return t, nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (t *tempUmgebung) startUnbound(root string) error {
	lib := filepath.Join(root, "usr/lib/x86_64-linux-gnu")
	bin := filepath.Join(root, "usr/sbin/unbound")
	null, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	defer null.Close()
	proc, err := os.StartProcess(bin, []string{"unbound", "-d", "-c", filepath.Join(t.dir, "unbound.conf")}, &os.ProcAttr{
		Env:   []string{"PATH=" + sysx.SafePath, "LD_LIBRARY_PATH=" + lib},
		Files: []*os.File{null, null, null},
		Sys:   &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM},
	})
	if err != nil {
		return fmt.Errorf("temporärer unbound startet nicht: %w", err)
	}
	t.unbound = proc
	t.done = make(chan struct{})
	go func() { proc.Wait(); close(t.done) }()
	// Warten, bis der Port antwortet.
	for i := 0; i < 50; i++ {
		select {
		case <-t.done:
			return errors.New("temporärer unbound hat sich sofort beendet")
		case <-time.After(100 * time.Millisecond):
		}
		if r := NewResolver(t.addr); r.Ping() {
			return nil
		}
	}
	return errors.New("temporärer unbound antwortet nicht")
}

func (t *tempUmgebung) ResolverAddr() string { return t.addr }
func (t *tempUmgebung) Art() string {
	return "temporäre Prüfumgebung (unbound und chrony nur entpackt, nicht installiert)"
}

var clockRe = regexp.MustCompile(`System clock wrong by (-?[0-9.]+) seconds`)

// ClockOffset führt chronyd -Q mit ausschließlich NTS-Quellen in einem
// privaten Mount-Namensraum aus, in dem die Namensauflösung über den
// temporären unbound läuft. Die Uhr wird nicht gestellt.
func (t *tempUmgebung) ClockOffset(ctx context.Context, beat sysx.Beat) (float64, error) {
	root := filepath.Join(t.dir, "root")
	resolv := filepath.Join(t.dir, "resolv.conf")
	nss := filepath.Join(t.dir, "nsswitch.conf")
	if _, err := sysx.WriteFileAtomic(resolv, []byte("nameserver "+TempResolverIP+"\n"), 0o644, 0, 0); err != nil {
		return 0, err
	}
	if _, err := sysx.WriteFileAtomic(nss, []byte("passwd: files\ngroup: files\nhosts: files dns\n"), 0o644, 0, 0); err != nil {
		return 0, err
	}
	args := []string{"-m", "--propagation", "private", "--", "/bin/sh", "-c",
		`mount --bind "$1" /etc/resolv.conf && mount --bind "$2" /etc/nsswitch.conf && shift 2 && exec "$@"`,
		"sh", resolv, nss, filepath.Join(root, "usr/sbin/chronyd"), "-Q", "-u", "nobody", "-t", "50", "-f", "/dev/null"}
	for _, s := range NTSServers {
		args = append(args, "server "+s+" iburst nts maxsamples 4")
	}
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "unshare", Args: args, Timeout: 70 * time.Second, Beat: beat,
		Env: []string{"LD_LIBRARY_PATH=" + filepath.Join(root, "usr/lib/x86_64-linux-gnu")}})
	if err != nil {
		return 0, err
	}
	m := clockRe.FindSubmatch(append(r.Stdout, r.Stderr...))
	if m == nil {
		return 0, errors.New("keine NTS-gesicherte Zeitquelle erreichbar")
	}
	return strconv.ParseFloat(string(m[1]), 64)
}

func (t *tempUmgebung) Close() {
	if t.unbound != nil {
		t.unbound.Signal(syscall.SIGTERM)
		select {
		case <-t.done:
		case <-time.After(3 * time.Second):
			t.unbound.Kill()
			<-t.done
		}
	}
	if t.dir != "" {
		os.RemoveAll(t.dir)
	}
}

// installedUmgebung nutzt den installierten unbound und chrony.
type installedUmgebung struct{}

// NewInstalledUmgebung liefert die Umgebung einer bestehenden Installation.
func NewInstalledUmgebung() Umgebung { return installedUmgebung{} }

func (installedUmgebung) ResolverAddr() string { return "127.0.0.1:53" }
func (installedUmgebung) Close()               {}
func (installedUmgebung) Art() string          { return "installierter unbound und chrony" }

// Wartezeit der Vorprüfung auf den installierten chrony. Kurz nach einem
// Neustart ist chrony noch nicht über NTS synchronisiert. Der Updater von v1.0
// startet den Installer der neuen Freigabe ohne zu warten; scheiterte dessen
// Vorprüfung, scheiterte auch die Rücknahme mit dem alten Installer an derselben
// Prüfung (Laborabnahme v1.2, Update direkt nach einem Neustart). Die Wartezeit
// entspricht dem Installationsschritt „Zeit“.
var (
	InstalledUhrWartezeit = 150 * time.Second
	InstalledUhrTakt      = 2 * time.Second
)

// ClockOffset liest den Zustand von chrony: synchronisiert, Quelle mit NTS.
// Ist chrony noch nicht so weit, wartet es bis InstalledUhrWartezeit.
func (installedUmgebung) ClockOffset(ctx context.Context, beat sysx.Beat) (float64, error) {
	return uhrAbwarten(ctx, InstalledClock, InstalledUhrWartezeit, InstalledUhrTakt, beat)
}

// uhrAbwarten fragt uhr, bis sie ohne Fehler antwortet oder warte abgelaufen
// ist, und liefert die letzte Antwort.
func uhrAbwarten(ctx context.Context, uhr func(context.Context) (float64, error), warte, takt time.Duration, beat sysx.Beat) (float64, error) {
	ende := time.Now().Add(warte)
	for {
		off, err := uhr(ctx)
		if err == nil || !time.Now().Before(ende) {
			return off, err
		}
		if beat != nil {
			beat()
		}
		select {
		case <-ctx.Done():
			return off, err
		case <-time.After(takt):
		}
	}
}

// InstalledClock prüft chrony: Leap-Status normal, ausgewählte Quelle mit
// NTS authentisiert; liefert die aktuelle Abweichung in Sekunden.
func InstalledClock(ctx context.Context) (float64, error) {
	tr, err := sysx.Output(ctx, sysx.Cmd{Prog: "chronyc", Args: []string{"-n", "-c", "tracking"}, Timeout: 10 * time.Second})
	if err != nil {
		return 0, fmt.Errorf("chrony antwortet nicht: %w", err)
	}
	f := strings.Split(strings.TrimSpace(string(tr)), ",")
	if len(f) < 14 || f[13] != "Normal" || f[1] == "0.0.0.0" || f[1] == "" {
		return 0, errors.New("chrony ist nicht synchronisiert")
	}
	refIP := f[1]
	off, _ := strconv.ParseFloat(f[4], 64)
	ad, err := sysx.Output(ctx, sysx.Cmd{Prog: "chronyc", Args: []string{"-n", "-c", "authdata"}, Timeout: 10 * time.Second})
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(ad)), "\n") {
		g := strings.Split(line, ",")
		if len(g) >= 3 && g[0] == refIP && g[1] == "NTS" {
			return math.Abs(off), nil
		}
	}
	return 0, errors.New("die ausgewählte Zeitquelle ist nicht mit NTS authentisiert")
}
