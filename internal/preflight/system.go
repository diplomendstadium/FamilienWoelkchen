package preflight

import (
	"bufio"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const bSystem = "System und Kernel"

// osRelease liest /etc/os-release.
func osRelease(path string) map[string]string {
	m := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		m[k] = strings.Trim(v, `"'`)
	}
	return m
}

func (p *runner) checkSystem(ctx context.Context) {
	osr := osRelease(p.root + "/etc/os-release")
	if osr["ID"] == "debian" && osr["VERSION_ID"] == "13" {
		p.ok(bSystem, "Betriebssystem", "Debian 13 (trixie)")
	} else {
		name := osr["PRETTY_NAME"]
		if name == "" {
			name = "unbekannt"
		}
		p.fail(Result{Code: "PF_SYS_OS", Bereich: bSystem, Voraussetzung: "Betriebssystem",
			Beobachtet: "gefunden: " + name, Soll: "Debian 13 (trixie), frisch installiert",
			Abhilfe: []string{
				"Den Server beim Anbieter mit dem Abbild „Debian 13“ (amd64 oder arm64) neu installieren.",
				"FamilienWölkchen auf einem frischen, nur dafür genutzten Server erneut starten.",
			}})
	}
	// Das Startskript wählt das Programm passend zum Prozessor (v2.2: amd64
	// und arm64); ein Programm der falschen Architektur käme gar nicht bis
	// hierher, die Prüfung bleibt als zweite Sicherung.
	if m := p.unameMachine(); manifest.ArchVonUname(m) == runtime.GOARCH {
		p.ok(bSystem, "Architektur", runtime.GOARCH)
	} else {
		p.fail(Result{Code: "PF_SYS_ARCH", Bereich: bSystem, Voraussetzung: "Architektur",
			Beobachtet: "gefunden: " + m, Soll: runtime.GOARCH + " (dieses Programm); unterstützt sind amd64 (x86_64) und arm64 (aarch64)",
			Abhilfe: []string{"Das Startskript der Freigabe verwenden; es wählt das Programm passend zum Prozessor.",
				"Andere Prozessoren (etwa 32-Bit-ARM) werden nicht unterstützt; dann einen Servertyp mit amd64- oder arm64-Prozessor wählen."}})
	}
	if os.Geteuid() == 0 {
		p.ok(bSystem, "Rechte", "läuft als root")
	} else {
		p.fail(Result{Code: "PF_SYS_ROOT", Bereich: bSystem, Voraussetzung: "Rechte",
			Beobachtet: "läuft nicht als root", Soll: "Aufruf als root",
			Abhilfe: []string{"Mit „sudo -i“ root werden und den Aufruf wiederholen."}})
	}
	if comm, _ := os.ReadFile("/proc/1/comm"); strings.TrimSpace(string(comm)) == "systemd" {
		p.ok(bSystem, "Init-System", "systemd")
	} else {
		p.fail(Result{Code: "PF_SYS_SYSTEMD", Bereich: bSystem, Voraussetzung: "Init-System",
			Beobachtet: "Prozess 1 ist nicht systemd", Soll: "systemd als Prozess 1 (Standard bei Debian 13)",
			Abhilfe: []string{"Ein unverändertes Debian-13-Abbild des Anbieters verwenden."}})
	}
	rel := p.kernelRelease()
	if kernelAtLeast(rel, 6, 1) {
		p.ok(bSystem, "Kernel", rel)
	} else {
		p.fail(Result{Code: "PF_SYS_KERNEL", Bereich: bSystem, Voraussetzung: "Kernel",
			Beobachtet: "Kernel " + rel, Soll: "Linux 6.1 oder neuer mit eigenem Kernel (Debian 13 liefert 6.12)",
			Abhilfe: []string{"Den Debian-Kernel verwenden („apt install " + sysx.KernelPaket() + "“ und Neustart) oder ein Standardabbild des Anbieters wählen."}})
	}
	p.checkVirt(ctx)
	p.checkKernelFeatures(ctx)
}

func (p *runner) unameMachine() string {
	out, err := sysx.Output(context.Background(), sysx.Cmd{Prog: "uname", Args: []string{"-m"}, Timeout: 5 * time.Second})
	if err != nil {
		return "unbekannt"
	}
	return strings.TrimSpace(string(out))
}

func (p *runner) kernelRelease() string {
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return "unbekannt"
	}
	return strings.TrimSpace(string(b))
}

func kernelAtLeast(rel string, major, minor int) bool {
	parts := strings.SplitN(rel, ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, err1 := strconv.Atoi(parts[0])
	mi, err2 := strconv.Atoi(strings.TrimFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	if err1 != nil || err2 != nil {
		return false
	}
	return ma > major || (ma == major && mi >= minor)
}

func (p *runner) checkVirt(ctx context.Context) {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemd-detect-virt", Args: []string{"--container"}, Timeout: 10 * time.Second})
	kind := strings.TrimSpace(string(r.Stdout))
	if err != nil {
		p.fail(Result{Code: "PF_VIRT_UNBEKANNT", Bereich: bSystem, Voraussetzung: "Vollwertige VM mit eigenem Kernel",
			Beobachtet: "Virtualisierung nicht feststellbar", Soll: "systemd-detect-virt meldet keinen Container",
			Abhilfe: []string{"Ein unverändertes Debian-13-Abbild verwenden (systemd-detect-virt gehört zu systemd)."}})
		return
	}
	if kind != "none" && kind != "" {
		p.fail(Result{Code: "PF_VIRT_CONTAINER", Bereich: bSystem, Voraussetzung: "Vollwertige VM mit eigenem Kernel",
			Beobachtet: "der Server ist ein Container (" + kind + ")",
			Soll:       "vollwertige virtuelle Maschine (etwa KVM) mit eigenem Kernel; Container-vServer wie OpenVZ oder LXC reichen nicht",
			Abhilfe: []string{
				"Beim Anbieter einen „Cloud-Server“ oder „VPS“ auf KVM-Basis wählen, keinen Container-vServer.",
				"Grund: WireGuard, Firewall, Zeitdienst und Dienst-Sandboxen brauchen einen eigenen Kernel.",
			}})
		return
	}
	vm, _ := sysx.Run(ctx, sysx.Cmd{Prog: "systemd-detect-virt", Args: []string{"--vm"}, Timeout: 10 * time.Second})
	v := strings.TrimSpace(string(vm.Stdout))
	if v == "" || v == "none" {
		v = "kein Hypervisor erkannt (eigene Hardware)"
	}
	p.ok(bSystem, "Vollwertige VM mit eigenem Kernel", v)
}

func (p *runner) checkKernelFeatures(ctx context.Context) {
	// WireGuard: eine kurzlebige Testschnittstelle anlegen und sofort entfernen.
	name := "fwpf" + strconv.Itoa(os.Getpid()%10000)
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"link", "add", name, "type", "wireguard"}, Timeout: 20 * time.Second})
	if err == nil && r.ExitCode == 0 {
		sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"link", "del", name}, Timeout: 10 * time.Second})
		p.ok(bSystem, "WireGuard-Kernelmodul", "nutzbar")
	} else {
		p.fail(Result{Code: "PF_KERN_WIREGUARD", Bereich: bSystem, Voraussetzung: "WireGuard-Kernelmodul",
			Beobachtet: "eine WireGuard-Testschnittstelle ließ sich nicht anlegen",
			Soll:       "Kernelmodul wireguard ladbar (im Debian-13-Kernel enthalten)",
			Abhilfe: []string{
				"Den Debian-Standardkernel verwenden: „apt install " + sysx.KernelPaket() + "“, danach neu starten.",
				"Prüfen, ob das Modul gesperrt ist: „grep -r wireguard /etc/modprobe.d/“ und eine Sperre entfernen.",
				"Bei Container-vServern ist WireGuard nicht verfügbar; dann eine KVM-VM wählen.",
			}})
	}
	// nftables: Modul laden lassen, ohne Regeln zu ändern.
	r, err = sysx.Run(ctx, sysx.Cmd{Prog: "modprobe", Args: []string{"nf_tables"}, Timeout: 20 * time.Second})
	if _, st := os.Stat("/sys/module/nf_tables"); (err == nil && r.ExitCode == 0) || st == nil {
		p.ok(bSystem, "nftables im Kernel", "verfügbar")
	} else {
		p.fail(Result{Code: "PF_KERN_NFTABLES", Bereich: bSystem, Voraussetzung: "nftables im Kernel",
			Beobachtet: "Kernelmodul nf_tables nicht ladbar", Soll: "nf_tables verfügbar (Debian-13-Kernel)",
			Abhilfe: []string{"Den Debian-Standardkernel verwenden („apt install " + sysx.KernelPaket() + "“) und neu starten."}})
	}
	// cgroups v2 mit den nötigen Controllern.
	b, err := os.ReadFile("/sys/fs/cgroup/cgroup.controllers")
	ctrl := strings.Fields(string(b))
	missing := []string{}
	for _, want := range []string{"cpu", "memory", "pids", "io"} {
		if !contains(ctrl, want) {
			missing = append(missing, want)
		}
	}
	if err == nil && len(missing) == 0 {
		p.ok(bSystem, "cgroups v2", "cpu, memory, pids, io")
	} else {
		obs := "cgroups v2 nicht eingehängt"
		if err == nil {
			obs = "fehlende Controller: " + strings.Join(missing, ", ")
		}
		p.fail(Result{Code: "PF_KERN_CGROUP2", Bereich: bSystem, Voraussetzung: "cgroups v2",
			Beobachtet: obs, Soll: "einheitliche cgroup-v2-Hierarchie mit cpu, memory, pids und io (Debian-13-Standard)",
			Abhilfe: []string{"Kernelparameter wie „systemd.unified_cgroup_hierarchy=0“ oder „cgroup_disable=memory“ aus /etc/default/grub entfernen, „update-grub“ ausführen und neu starten."}})
	}
	p.checkSandbox(ctx)
	if b, err := os.ReadFile("/sys/module/apparmor/parameters/enabled"); err == nil && strings.TrimSpace(string(b)) == "Y" {
		p.ok(bSystem, "AppArmor", "aktiv; die eigenen Dienste bekommen erzwingende Profile")
	} else {
		p.hint(bSystem, "AppArmor", "nicht aktiv; die Dienste laufen nur mit ihren systemd-Sandboxen, die AppArmor-Profile wirken erst mit eingeschaltetem AppArmor")
	}
}

// checkSandbox startet eine kurzlebige transiente Unit mit den Sandboxoptionen
// der eigenen Dienste und prüft, dass ein Schreibversuch nach /usr scheitert.
func (p *runner) checkSandbox(ctx context.Context) {
	args := []string{"--wait", "--quiet", "--pipe", "--collect",
		"-p", "ProtectSystem=strict", "-p", "ProtectHome=yes", "-p", "PrivateTmp=yes",
		"-p", "NoNewPrivileges=yes", "-p", "MemoryMax=64M", "-p", "TasksMax=16",
		"-p", "SystemCallFilter=@system-service", "-p", "RestrictAddressFamilies=AF_UNIX",
		"-p", "PrivateNetwork=yes", "-p", "CapabilityBoundingSet=",
		"/bin/sh", "-c", "touch /usr/.familienwoelkchen-sandboxtest 2>/dev/null && exit 3; exit 0"}
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemd-run", Args: args, Timeout: 30 * time.Second, Beat: p.beat})
	os.Remove("/usr/.familienwoelkchen-sandboxtest")
	if err == nil && r.ExitCode == 0 {
		p.ok(bSystem, "systemd-Sandboxen", "ProtectSystem, PrivateTmp, Systemaufruffilter und Speichergrenzen wirksam")
		return
	}
	obs := "die Test-Unit mit Sandboxoptionen ließ sich nicht starten"
	if r.ExitCode == 3 {
		obs = "die Test-Unit konnte trotz ProtectSystem=strict nach /usr schreiben"
	}
	p.fail(Result{Code: "PF_KERN_SANDBOX", Bereich: bSystem, Voraussetzung: "systemd-Sandboxen",
		Beobachtet: obs, Soll: "systemd kann Dienste mit ProtectSystem, PrivateTmp, NoNewPrivileges, Systemaufruffilter und cgroup-Grenzen starten",
		Abhilfe: []string{
			"Ein unverändertes Debian-13-Abbild mit eigenem Kernel verwenden.",
			"Container-vServer und stark angepasste Kernel unterstützen diese Funktionen oft nicht.",
		}})
}

const bTools = "Werkzeuge, Zertifikate und Paketquellen"

// requiredTools sind die für Startskript, Vorprüfung und Installation nötigen
// Programme eines frischen Debian 13.
var requiredTools = map[string]string{
	"ssh-keygen": "openssh-client", "sha256sum": "coreutils", "tar": "tar", "gzip": "gzip",
	"apt-get": "apt", "dpkg": "dpkg", "dpkg-deb": "dpkg", "dpkg-query": "dpkg",
	"systemctl": "systemd", "systemd-run": "systemd", "systemd-detect-virt": "systemd",
	"ip": "iproute2", "unshare": "util-linux", "mount": "mount", "modprobe": "kmod",
	"useradd": "passwd", "groupadd": "passwd", "sshd": "openssh-server",
}

func (p *runner) checkTools() {
	var missing, pkgs []string
	for _, name := range sortedKeys(requiredTools) {
		if _, err := sysx.LookPath(name); err != nil {
			missing = append(missing, name)
			if !contains(pkgs, requiredTools[name]) {
				pkgs = append(pkgs, requiredTools[name])
			}
		}
	}
	if len(missing) == 0 {
		p.ok(bTools, "Bootstrap- und Prüfwerkzeuge", "vollständig")
		return
	}
	p.fail(Result{Code: "PF_TOOLS_FEHLEN", Bereich: bTools, Voraussetzung: "Bootstrap- und Prüfwerkzeuge",
		Beobachtet: "es fehlen: " + strings.Join(missing, ", "),
		Soll:       "alle Werkzeuge eines Debian-13-Standardabbilds vorhanden",
		Abhilfe: []string{
			"Fehlende Pakete installieren: apt-get install " + strings.Join(pkgs, " "),
			"Danach die Vorprüfung wiederholen.",
		}})
}

// checkCA prüft die CA-Basis und unsichere TLS-Zwangsfallbacks.
func (p *runner) checkCA(ctx context.Context) {
	b, err := os.ReadFile("/etc/ssl/certs/ca-certificates.crt")
	n := 0
	for err == nil {
		var blk *pem.Block
		blk, b = pem.Decode(b)
		if blk == nil {
			break
		}
		if _, e := x509.ParseCertificate(blk.Bytes); e == nil {
			n++
		}
	}
	if n >= 50 {
		p.ok(bTools, "Zertifikatsbasis", fmt.Sprintf("%d Wurzelzertifikate", n))
	} else {
		p.fail(Result{Code: "PF_CA_FEHLT", Bereich: bTools, Voraussetzung: "Zertifikatsbasis",
			Beobachtet: fmt.Sprintf("%d lesbare Wurzelzertifikate in /etc/ssl/certs/ca-certificates.crt", n),
			Soll:       "Debian-Paket ca-certificates mit vollständiger Wurzelliste",
			Abhilfe:    []string{"apt-get install --reinstall ca-certificates && update-ca-certificates"}})
	}
	var bad []string
	for _, k := range []string{"SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "GODEBUG", "NODE_TLS_REJECT_UNAUTHORIZED"} {
		if os.Getenv(k) != "" {
			bad = append(bad, "Umgebungsvariable "+k)
		}
	}
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "apt-config", Args: []string{"dump"}, Timeout: 20 * time.Second})
	for _, line := range strings.Split(string(out), "\n") {
		l := strings.ToLower(line)
		if (strings.Contains(l, "verify-peer") || strings.Contains(l, "verify-host")) && strings.Contains(l, "\"false\"") ||
			(strings.Contains(l, "allowinsecurerepositories") || strings.Contains(l, "allowunauthenticated") ||
				strings.Contains(l, "allowdowngradetoinsecurerepositories")) && strings.Contains(l, "\"true\"") {
			bad = append(bad, "APT-Einstellung "+strings.TrimSpace(line))
		}
	}
	if len(bad) == 0 {
		p.ok(bTools, "Kein unsicherer TLS-Fallback", "keine abschwächenden Einstellungen")
		return
	}
	p.fail(Result{Code: "PF_TLS_UNSICHER", Bereich: bTools, Voraussetzung: "Kein unsicherer TLS-Fallback",
		Beobachtet: strings.Join(bad, "; "),
		Soll:       "keine Einstellungen, die Zertifikats- oder Signaturprüfungen abschalten oder umlenken",
		Abhilfe: []string{
			"Die genannten Variablen aus der Shellumgebung entfernen (etwa in /etc/environment oder ~/.profile).",
			"Die genannten Einstellungen aus /etc/apt/apt.conf und /etc/apt/apt.conf.d/ entfernen.",
		}})
}

// Quellenbefund ist die Auswertung einer Quelldatei von APT.
type Quellenbefund struct {
	// Quellen zählt die wirksamen Einträge.
	Quellen int
	// Fremd nennt Einträge, die nicht zu Debian trixie gehören; leer heißt:
	// Die Datei enthält nur Debian-Quellen, gleich von welchem Spiegel.
	Fremd []string
}

// PruefeQuellen wertet eine Datei aus /etc/apt aus (sources.list, *.list,
// *.sources); andere Endungen liest APT nicht.
func PruefeQuellen(name string, b []byte) Quellenbefund {
	var q Quellenbefund
	for _, e := range parseAptSources(name, b) {
		q.Quellen++
		for _, s := range e.suites {
			switch s {
			case "trixie", "trixie-updates", "trixie-security", "trixie-backports":
			default:
				q.Fremd = append(q.Fremd, fmt.Sprintf("%s: Suite %s", name, s))
			}
		}
		if e.signedBy != "" && e.signedBy != "/usr/share/keyrings/debian-archive-keyring.gpg" &&
			e.signedBy != "/usr/share/keyrings/debian-archive-keyring.pgp" {
			q.Fremd = append(q.Fremd, fmt.Sprintf("%s: Signaturschlüssel %s", name, e.signedBy))
		}
	}
	return q
}

// checkAptSources prüft, dass nur Debian-Quellen mit dem Debian-Archivschlüssel
// eingetragen sind. Spiegel des Anbieters ersetzt der Installer durch die
// Hauptserver von Debian; andere fremde Quellen führen zum Abbruch.
func (p *runner) checkAptSources() {
	files, _ := filepath.Glob(p.root + "/etc/apt/sources.list.d/*")
	files = append(files, p.root+"/etc/apt/sources.list")
	var foreign []string
	ersetzt := 0
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), "familienwoelkchen-") {
			// Eigene Quellen aus dem Komponentenrahmen; der Installer schreibt sie neu.
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		q := PruefeQuellen(filepath.Base(f), b)
		foreign = append(foreign, q.Fremd...)
		ersetzt += q.Quellen
	}
	if len(foreign) > 0 {
		p.fail(Result{Code: "PF_APT_FREMDQUELLE", Bereich: bTools, Voraussetzung: "Paketquellen",
			Beobachtet: "fremde Paketquellen: " + strings.Join(foreign, "; "),
			Soll:       "nur Debian trixie, trixie-updates und trixie-security mit dem Debian-Archivschlüssel (der Server dient nur FamilienWölkchen)",
			Abhilfe: []string{
				"Die genannten Einträge aus /etc/apt/sources.list und /etc/apt/sources.list.d/ entfernen.",
				"Pakete aus diesen Quellen nicht weiter verwenden; am sichersten ist ein frisch installierter Server.",
			}})
		return
	}
	obs := "nur Debian-Quellen"
	if ersetzt > 0 {
		obs += "; die Installation ersetzt sie durch deb.debian.org und security.debian.org"
	}
	p.ok(bTools, "Paketquellen", obs)
}

type aptEntry struct {
	suites   []string
	signedBy string
}

// parseAptSources liest das deb822- und das Einzeilenformat genug, um Suites
// und signed-by zu bestimmen.
func parseAptSources(name string, b []byte) []aptEntry {
	var out []aptEntry
	if strings.HasSuffix(name, ".sources") {
		for _, stanza := range strings.Split(string(b), "\n\n") {
			var e aptEntry
			enabled := true
			for _, line := range strings.Split(stanza, "\n") {
				k, v, ok := strings.Cut(line, ":")
				if !ok || strings.HasPrefix(line, "#") || strings.HasPrefix(line, " ") {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(k)) {
				case "suites":
					e.suites = strings.Fields(v)
				case "signed-by":
					e.signedBy = strings.TrimSpace(v)
				case "enabled":
					enabled = strings.TrimSpace(strings.ToLower(v)) != "no"
				}
			}
			if enabled && len(e.suites) > 0 {
				out = append(out, e)
			}
		}
		return out
	}
	if !strings.HasSuffix(name, ".list") && name != "sources.list" {
		return nil
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || (f[0] != "deb" && f[0] != "deb-src") {
			continue
		}
		var e aptEntry
		i := 1
		if strings.HasPrefix(f[1], "[") {
			for ; i < len(f); i++ {
				if v, ok := strings.CutPrefix(strings.Trim(f[i], "[]"), "signed-by="); ok {
					e.signedBy = v
				}
				if strings.HasSuffix(f[i], "]") {
					i++
					break
				}
			}
		}
		if i+1 < len(f) {
			e.suites = []string{f[i+1]}
			out = append(out, e)
		}
	}
	return out
}
