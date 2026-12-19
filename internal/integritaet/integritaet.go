// Package integritaet prüft den Server täglich und nach jedem Start auf
// bekannte Anzeichen einer Kompromittierung (SPEC.md 16.5). Es braucht keinen
// Außenkontakt und speichert keine Nutzerdaten, nur Prüfsummen von
// Systemdateien und eine Liste offener Ports.
//
// Zwei Arten von Befunden:
//
//   - Feste Regeln ohne Ausgangslage: veränderte Programmdateien aus
//     Debian-Paketen (dpkg --verify ohne Konfigurationsdateien), veränderte
//     Dateien der installierten Freigabe, SUID-/SGID-Dateien, die keinem Paket
//     gehören, weitere Konten mit UID 0, /etc/ld.so.preload, Prozesse aus
//     Temporärverzeichnissen und ein Kernel mit fremden Modulen.
//   - Änderungen gegenüber der Ausgangslage: SSH-Zugänge und -Konfiguration,
//     Kontenliste, Autostart (systemd-Units, Cron, Kernelmodule beim Start)
//     und von außen erreichbare TCP-Ports. Die Ausgangslage entsteht nach jeder
//     Installation und jedem FamilienWölkchen-Update; eine gemeldete Änderung
//     wird danach übernommen, damit sie genau einmal gemeldet wird.
package integritaet

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// BasisDatei ist die Ausgangslage (root, 0600).
const BasisDatei = "/var/lib/familienwoelkchen/integritaet.json"

// Befundarten; sie entsprechen den Ereigniscodes INTEGRITAET_*.
const (
	Paketdatei  = "PAKETDATEI"
	Freigabe    = "FREIGABE"
	FremdeSUID  = "SUID"
	UID0        = "UID0"
	Preload     = "PRELOAD"
	Prozess     = "PROZESS"
	Kernel      = "KERNEL"
	Gastagent   = "GASTAGENT"
	Aenderung   = "AENDERUNG"
	PruefFehler = "FEHLER"
)

// Bereiche der Änderungserkennung (Parameter von INTEGRITAET_AENDERUNG).
const (
	BereichSSH       = "ssh"
	BereichKonten    = "konten"
	BereichAutostart = "autostart"
	BereichPorts     = "ports"
)

// Befund ist eine Auffälligkeit; Pfad ist eine Systemdatei, ein Port oder
// ein Kontoname, nie Nutzerinhalt.
type Befund struct {
	Art     string `json:"art"`
	Bereich string `json:"bereich,omitempty"`
	Pfad    string `json:"pfad"`
	Text    string `json:"text"`
}

// Basis ist die Ausgangslage der Änderungserkennung.
type Basis struct {
	Erstellt int64                        `json:"erstellt"`
	Dateien  map[string]map[string]string `json:"dateien"` // Bereich → Pfad → SHA-256
	Konten   []string                     `json:"konten"`
	Ports    []string                     `json:"ports"`
}

// Pruefer führt die Prüfung aus. Wurzel verschiebt alle Pfade (Tests).
type Pruefer struct {
	Wurzel string
	// Dpkg liefert die Ausgabe von „dpkg --verify“ (Tests ersetzen es).
	Dpkg func(ctx context.Context) ([]byte, error)
	// Freigabe prüft die Dateien der installierten Freigabe gegen das
	// signierte Manifest und nennt abweichende Dateien.
	Freigabe func(ctx context.Context) ([]string, error)
	// Fortschritt meldet Schritt i (0-basiert); Herzschlag hält den Auftrag am Leben.
	Fortschritt func(i int)
	Herzschlag  func()
}

func (p *Pruefer) pfad(s string) string { return filepath.Join(p.Wurzel, s) }

func (p *Pruefer) schritt(i int) {
	if p.Fortschritt != nil {
		p.Fortschritt(i)
	}
}

func (p *Pruefer) beat() {
	if p.Herzschlag != nil {
		p.Herzschlag()
	}
}

// Ergebnis einer Prüfung.
type Ergebnis struct {
	Zeit    int64    `json:"zeit"`
	Befunde []Befund `json:"befunde"`
	// Neu: Ausgangslage bei dieser Prüfung erst angelegt.
	Neu bool `json:"neu,omitempty"`
}

// Arten liefert die Befundarten (bei Änderungen mit Bereich) ohne Doppelte.
func (e Ergebnis) Arten() map[string][]string {
	out := map[string][]string{}
	for _, b := range e.Befunde {
		if !contains(out[b.Art], b.Bereich) {
			out[b.Art] = append(out[b.Art], b.Bereich)
		}
	}
	return out
}

// Pruefen führt alle Prüfungen aus. Fehlt die Ausgangslage, wird sie angelegt
// und keine Änderung gemeldet; danach werden gemeldete Änderungen übernommen.
func (p *Pruefer) Pruefen(ctx context.Context, jetzt time.Time) (Ergebnis, error) {
	e := Ergebnis{Zeit: jetzt.Unix()}
	paket, err := p.paketDateien()
	if err != nil {
		e.Befunde = append(e.Befunde, Befund{Art: PruefFehler, Pfad: "/var/lib/dpkg/info", Text: "Paketlisten nicht lesbar"})
	}
	p.schritt(0)
	geaendert := p.dpkgPruefen(ctx, &e)
	p.freigabePruefen(ctx, &e)
	p.beat()
	p.schritt(1)
	p.suidPruefen(ctx, paket, &e)
	p.festeRegeln(&e)
	p.schritt(2)
	jetztBasis := p.basisErfassen()
	alt, err := LeseBasis(p.pfad(BasisDatei))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		e.Neu = true
	case err != nil:
		e.Befunde = append(e.Befunde, Befund{Art: PruefFehler, Pfad: BasisDatei, Text: "Ausgangslage nicht lesbar; sie wird neu angelegt"})
		e.Neu = true
	default:
		e.Befunde = append(e.Befunde, vergleichen(alt, jetztBasis, paket, geaendert)...)
	}
	p.schritt(3)
	jetztBasis.Erstellt = jetzt.Unix()
	if err := p.schreibeBasis(jetztBasis); err != nil {
		return e, err
	}
	sort.SliceStable(e.Befunde, func(i, j int) bool {
		if e.Befunde[i].Art != e.Befunde[j].Art {
			return e.Befunde[i].Art < e.Befunde[j].Art
		}
		return e.Befunde[i].Pfad < e.Befunde[j].Pfad
	})
	return e, nil
}

// NeueBasis legt die Ausgangslage neu an (nach Installation und Update).
func (p *Pruefer) NeueBasis(jetzt time.Time) error {
	b := p.basisErfassen()
	b.Erstellt = jetzt.Unix()
	return p.schreibeBasis(b)
}

// UnitsAngleichen übernimmt nur die Autostart-Einträge der genannten Units
// (Dateien und Symlinks mit genau diesem Namen, etwa in *.wants) neu in die
// Ausgangslage. Aufträge, die eine Komponente wählen oder abwählen,
// ändern damit genau ihre eigenen Einträge, ohne andere Änderungen zu
// übernehmen. Ohne Ausgangslage tut sie nichts.
func (p *Pruefer) UnitsAngleichen(units ...string) error {
	alt, err := LeseBasis(p.pfad(BasisDatei))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	betroffen := func(pf string) bool { return contains(units, filepath.Base(pf)) }
	if alt.Dateien == nil {
		alt.Dateien = map[string]map[string]string{}
	}
	m := alt.Dateien[BereichAutostart]
	if m == nil {
		m = map[string]string{}
	}
	for pf := range m {
		if betroffen(pf) {
			delete(m, pf)
		}
	}
	for pf, h := range p.basisErfassen().Dateien[BereichAutostart] {
		if betroffen(pf) {
			m[pf] = h
		}
	}
	alt.Dateien[BereichAutostart] = m
	return p.schreibeBasis(alt)
}

// PortsAngleichen setzt die festen Ports einer Komponente in der Ausgangslage
// auf den gewollten Stand: die Ports aus offen werden aufgenommen, die
// übrigen aus alle entfernt; andere Ports bleiben unberührt. Aufträge, die
// solche Ports öffnen oder schließen (XMPP wählen, abwählen, Föderation),
// lösen damit keine Meldung aus, eine fremde Portänderung aber weiterhin.
// Ohne Ausgangslage tut sie nichts.
func (p *Pruefer) PortsAngleichen(alle, offen []int) error {
	alt, err := LeseBasis(p.pfad(BasisDatei))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	name := func(n int) string { return "tcp/" + strconv.Itoa(n) }
	set := map[string]bool{}
	for _, x := range alt.Ports {
		set[x] = true
	}
	for _, n := range alle {
		delete(set, name(n))
	}
	for _, n := range offen {
		if slices.Contains(alle, n) {
			set[name(n)] = true
		}
	}
	alt.Ports = alt.Ports[:0]
	for x := range set {
		alt.Ports = append(alt.Ports, x)
	}
	sort.Strings(alt.Ports)
	return p.schreibeBasis(alt)
}

// DpkgVerify liefert die Ausgabe von „dpkg --verify“; Exitcode 1 heißt
// „Abweichungen gefunden“, nicht Fehler.
func DpkgVerify(ctx context.Context) ([]byte, error) {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "dpkg", Args: []string{"--verify"}, Timeout: 8 * time.Minute, MaxOutput: 4 << 20})
	if err != nil {
		return nil, err
	}
	if r.ExitCode > 1 {
		return r.Stdout, errors.New("dpkg --verify: " + sysx.Short(r.Stderr))
	}
	return r.Stdout, nil
}

// --- Paketdateien ----------------------------------------------------------

// paketDateien liest alle Pfade, die Debian-Paketen gehören.
func (p *Pruefer) paketDateien() (map[string]bool, error) {
	out := map[string]bool{}
	dir := p.pfad("/var/lib/dpkg/info")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out, err
	}
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".list") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 64<<10), 64<<10)
		for s.Scan() {
			if z := s.Text(); strings.HasPrefix(z, "/") {
				out[z] = true
			}
		}
		f.Close()
	}
	// Umleitungen (dpkg-divert) gehören ebenfalls zu Paketen.
	if b, err := os.ReadFile(p.pfad("/var/lib/dpkg/diversions")); err == nil {
		for _, z := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(z, "/") {
				out[z] = true
			}
		}
	}
	return out, nil
}

// dpkgPruefen meldet veränderte Programmdateien (Prüfsumme weicht ab, keine
// Konfigurationsdatei) und liefert alle veränderten Pfade einschließlich der
// Konfigurationsdateien.
func (p *Pruefer) dpkgPruefen(ctx context.Context, e *Ergebnis) map[string]bool {
	geaendert := map[string]bool{}
	if p.Dpkg == nil {
		return geaendert
	}
	out, err := p.Dpkg(ctx)
	if err != nil && len(out) == 0 {
		e.Befunde = append(e.Befunde, Befund{Art: PruefFehler, Pfad: "dpkg --verify", Text: "Paketprüfung nicht ausführbar"})
		return geaendert
	}
	for _, z := range strings.Split(string(out), "\n") {
		flags, rest, ok := strings.Cut(z, " ")
		if !ok || len(flags) != 9 || len(rest) < 2 {
			continue
		}
		attr, pfad := rest[:1], strings.TrimSpace(rest[1:])
		if !strings.HasPrefix(pfad, "/") || flags[2] != '5' {
			continue
		}
		geaendert[pfad] = true
		if attr == "c" {
			continue
		}
		e.Befunde = append(e.Befunde, Befund{Art: Paketdatei, Pfad: pfad, Text: "Inhalt weicht vom Debian-Paket ab"})
	}
	return geaendert
}

func (p *Pruefer) freigabePruefen(ctx context.Context, e *Ergebnis) {
	if p.Freigabe == nil {
		return
	}
	abw, err := p.Freigabe(ctx)
	if err != nil {
		e.Befunde = append(e.Befunde, Befund{Art: Freigabe, Pfad: "Manifest", Text: "Installierte Freigabe nicht prüfbar: Manifest oder Signatur ungültig"})
		return
	}
	for _, d := range abw {
		e.Befunde = append(e.Befunde, Befund{Art: Freigabe, Pfad: d, Text: "Datei weicht vom signierten Manifest ab"})
	}
}

// --- SUID/SGID -------------------------------------------------------------

// suidWurzeln sind die durchsuchten Bäume; Datenvolumes (eigene Geräte) und
// Postfächer werden übersprungen.
var suidWurzeln = []string{"/usr", "/etc", "/opt", "/srv", "/var", "/root", "/home", "/tmp", "/dev/shm", "/boot"}

var suidAusnahmen = []string{"/var/lib/familienwoelkchen-postfach", "/var/lib/mysql", "/var/cache", "/var/log", "/srv/nextcloud"}

// hostSicht liefert den Pfad, unter dem die Dateisystemsicht des Systems
// (PID 1) erreichbar ist, wenn die Prüfung in einem eigenen
// Mount-Namensraum läuft. Der Jobausführer hat PrivateTmp=yes; ohne diesen
// Umweg sähe die Suche nur ein leeres privates /tmp und /var/tmp.
var hostSicht = func() string {
	eigen, err1 := os.Readlink("/proc/self/ns/mnt")
	system, err2 := os.Readlink("/proc/1/ns/mnt")
	if err1 != nil || err2 != nil || eigen == system {
		return ""
	}
	if _, err := os.Stat("/proc/1/root/"); err != nil {
		return ""
	}
	return "/proc/1/root"
}

func (p *Pruefer) suidPruefen(ctx context.Context, paket map[string]bool, e *Ergebnis) {
	basis, echt := p.Wurzel, p.Wurzel == ""
	if echt {
		basis = hostSicht()
	}
	in := func(s string) string { return filepath.Join(basis, s) }
	var wurzelDev uint64
	if st, err := os.Stat(in("/")); err == nil {
		wurzelDev = uint64(st.Sys().(*syscall.Stat_t).Dev)
	}
	n := 0
	for _, w := range suidWurzeln {
		var wDev uint64
		if st, err := os.Stat(in(w)); err == nil {
			wDev = uint64(st.Sys().(*syscall.Stat_t).Dev)
		}
		filepath.WalkDir(in(w), func(pf string, d fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel := "/" + strings.TrimPrefix(strings.TrimPrefix(pf, basis), "/")
			if d.IsDir() {
				for _, a := range suidAusnahmen {
					if rel == a {
						return fs.SkipDir
					}
				}
				// Andere Dateisysteme unterhalb der Suchwurzeln (Datenvolumes)
				// überspringen; die Suchwurzeln selbst (etwa /tmp oder /dev/shm
				// als tmpfs) werden mit ihren Unterverzeichnissen durchsucht.
				if rel != w && echt {
					if st, err := os.Lstat(pf); err == nil {
						dev := uint64(st.Sys().(*syscall.Stat_t).Dev)
						if dev != wurzelDev && dev != wDev {
							return fs.SkipDir
						}
					}
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if n++; n%5000 == 0 {
				p.beat()
			}
			info, err := d.Info()
			if err != nil || info.Mode()&(fs.ModeSetuid|fs.ModeSetgid) == 0 {
				return nil
			}
			if !paket[rel] {
				e.Befunde = append(e.Befunde, Befund{Art: FremdeSUID, Pfad: rel, Text: "SUID/SGID-Datei gehört zu keinem Debian-Paket"})
			}
			return nil
		})
	}
}

// --- Feste Regeln ----------------------------------------------------------

func (p *Pruefer) festeRegeln(e *Ergebnis) {
	for _, k := range kontenMitUID0(p.pfad("/etc/passwd")) {
		if k != "root" {
			e.Befunde = append(e.Befunde, Befund{Art: UID0, Pfad: k, Text: "Weiteres Konto mit Root-Rechten (UID 0)"})
		}
	}
	if b, err := os.ReadFile(p.pfad("/etc/ld.so.preload")); err == nil && len(bytes.TrimSpace(b)) > 0 {
		e.Befunde = append(e.Befunde, Befund{Art: Preload, Pfad: "/etc/ld.so.preload", Text: "Bibliothek wird in jedes Programm geladen"})
	}
	ents, _ := os.ReadDir(p.pfad("/proc"))
	for _, en := range ents {
		if _, err := strconv.Atoi(en.Name()); err != nil {
			continue
		}
		exe, err := os.Readlink(p.pfad(filepath.Join("/proc", en.Name(), "exe")))
		if err != nil {
			continue
		}
		if verdaechtigesProgramm(exe) {
			e.Befunde = append(e.Befunde, Befund{Art: Prozess, Pfad: strings.TrimSuffix(exe, " (deleted)"), Text: "Prozess läuft aus einem Temporärverzeichnis oder aus dem Arbeitsspeicher"})
		}
	}
	if b, err := os.ReadFile(p.pfad("/proc/sys/kernel/tainted")); err == nil {
		if t, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil && t&kernelFremd != 0 {
			e.Befunde = append(e.Befunde, Befund{Art: Kernel, Pfad: "/proc/sys/kernel/tainted", Text: "Kernel hat fremde, unsignierte oder proprietäre Module geladen"})
		}
	}
	for _, a := range []string{"/usr/sbin/qemu-ga", "/usr/bin/qemu-ga"} {
		if _, err := os.Stat(p.pfad(a)); err == nil {
			e.Befunde = append(e.Befunde, Befund{Art: Gastagent, Pfad: a, Text: "QEMU-Gastagent installiert: der Anbieter kann darüber Befehle im laufenden System ausführen"})
			break
		}
	}
}

// kernelFremd: proprietär (P, Bit 0), Modul außerhalb des Kernelbaums
// (O, Bit 12), unsigniert (E, Bit 13).
const kernelFremd = 1 | 1<<12 | 1<<13

var verdaechtigePraefixe = []string{"/tmp/", "/var/tmp/", "/dev/shm/", "/run/user/", "/memfd:"}

func verdaechtigesProgramm(exe string) bool {
	for _, v := range verdaechtigePraefixe {
		if strings.HasPrefix(exe, v) {
			return true
		}
	}
	return false
}

func kontenMitUID0(passwd string) []string {
	var out []string
	b, _ := os.ReadFile(passwd)
	for _, z := range strings.Split(string(b), "\n") {
		f := strings.Split(z, ":")
		if len(f) >= 3 && f[2] == "0" {
			out = append(out, f[0])
		}
	}
	return out
}

// --- Ausgangslage ----------------------------------------------------------

// bereiche sind die beobachteten Dateien je Bereich (Dateien oder Bäume).
var bereiche = map[string][]string{
	BereichSSH: {"/root/.ssh/authorized_keys", "/root/.ssh/authorized_keys2", "/etc/ssh/sshd_config", "/etc/ssh/sshd_config.d",
		"/home/*/.ssh/authorized_keys", "/home/*/.ssh/authorized_keys2", "/etc/sudoers", "/etc/sudoers.d"},
	BereichAutostart: {"/etc/systemd/system", "/usr/local/lib/systemd", "/etc/cron.d", "/etc/cron.hourly", "/etc/cron.daily",
		"/etc/cron.weekly", "/etc/cron.monthly", "/etc/crontab", "/var/spool/cron/crontabs", "/etc/rc.local",
		"/etc/modules", "/etc/modules-load.d", "/etc/modprobe.d", "/etc/udev/rules.d", "/etc/profile.d", "/etc/environment",
		"/etc/ld.so.conf.d", "/root/.bashrc", "/root/.profile"},
}

// eigeneAktivierung erkennt den Aktivierungs-Link einer eigenen Unit
// (/etc/systemd/system/*.wants/familienwoelkchen-…, Ziel ist dieselbe Unit
// oder ihre Vorlage in /etc/systemd/system). Broker und Aufträge schalten
// solche Units ein und aus (Tor-Modus, Tor-Instanz der Tor-Freigaben); das
// verschafft keinen neuen Autostart, denn die Unit-Datei selbst bleibt
// beobachtet. Maskieren (Ziel /dev/null) und fremde Ziele zählen weiter.
func eigeneAktivierung(rel, ziel string) bool {
	dir, name := filepath.Split(rel)
	if !strings.HasPrefix(name, "familienwoelkchen-") || !strings.HasPrefix(dir, "/etc/systemd/system/") ||
		!(strings.HasSuffix(dir, ".wants/") || strings.HasSuffix(dir, ".requires/")) {
		return false
	}
	vorlage := name
	if i := strings.Index(name, "@"); i > 0 {
		if j := strings.LastIndex(name, "."); j > i {
			vorlage = name[:i+1] + name[j:]
		}
	}
	return ziel == "/etc/systemd/system/"+name || ziel == "/etc/systemd/system/"+vorlage
}

func (p *Pruefer) basisErfassen() Basis {
	b := Basis{Dateien: map[string]map[string]string{}}
	for bereich, pfade := range bereiche {
		m := map[string]string{}
		for _, muster := range pfade {
			treffer, _ := filepath.Glob(p.pfad(muster))
			for _, t := range treffer {
				filepath.WalkDir(t, func(pf string, d fs.DirEntry, err error) error {
					if err != nil || d.IsDir() {
						return nil
					}
					rel := "/" + strings.TrimPrefix(strings.TrimPrefix(pf, p.Wurzel), "/")
					if d.Type()&fs.ModeSymlink != 0 {
						if z, err := os.Readlink(pf); err == nil && !eigeneAktivierung(rel, z) {
							m[rel] = "->" + z
						}
						return nil
					}
					if !d.Type().IsRegular() {
						return nil
					}
					if h, err := dateiHash(pf); err == nil {
						m[rel] = h
					}
					return nil
				})
			}
		}
		b.Dateien[bereich] = m
	}
	if pw, err := os.ReadFile(p.pfad("/etc/passwd")); err == nil {
		for _, z := range strings.Split(string(pw), "\n") {
			f := strings.Split(z, ":")
			if len(f) >= 7 {
				b.Konten = append(b.Konten, f[0]+":"+f[2]+":"+f[6])
			}
		}
		sort.Strings(b.Konten)
	}
	b.Ports = p.offenePorts()
	return b
}

func dateiHash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, 64<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// offenePorts liest TCP-Ports im Zustand LISTEN, die nicht nur auf Loopback
// lauschen (/proc/net/tcp und tcp6).
func (p *Pruefer) offenePorts() []string {
	set := map[string]bool{}
	for _, d := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(p.pfad(d))
		if err != nil {
			continue
		}
		for _, z := range strings.Split(string(b), "\n")[1:] {
			f := strings.Fields(z)
			if len(f) < 4 || f[3] != "0A" {
				continue
			}
			adr, port, ok := strings.Cut(f[1], ":")
			if !ok || loopback(adr) {
				continue
			}
			n, err := strconv.ParseUint(port, 16, 16)
			if err != nil {
				continue
			}
			set["tcp/"+strconv.FormatUint(n, 10)] = true
		}
	}
	var out []string
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// loopback erkennt 127.0.0.0/8 und ::1 im Hexformat von /proc/net.
func loopback(hexAdr string) bool {
	switch len(hexAdr) {
	case 8:
		return strings.HasSuffix(hexAdr, "7F")
	case 32:
		return hexAdr == "00000000000000000000000001000000" || strings.HasPrefix(hexAdr, "0000000000000000FFFF0000") && strings.HasSuffix(hexAdr, "7F")
	}
	return false
}

// vergleichen meldet neue und veränderte Dateien, neue Konten und neue Ports.
// Paketdateien, die dpkg als unverändert kennt, gelten als Update und nicht
// als Änderung.
func vergleichen(alt, neu Basis, paket, geaendert map[string]bool) []Befund {
	var out []Befund
	for bereich, dateien := range neu.Dateien {
		altB := alt.Dateien[bereich]
		for pf, h := range dateien {
			vorher, gab := altB[pf]
			if gab && vorher == h {
				continue
			}
			if paket[pf] && !geaendert[pf] {
				continue // aus einem Paketupdate, unverändert gegenüber Debian
			}
			text := "neu"
			if gab {
				text = "verändert"
			}
			out = append(out, Befund{Art: Aenderung, Bereich: bereich, Pfad: pf, Text: text})
		}
	}
	altK := map[string]bool{}
	for _, k := range alt.Konten {
		altK[k] = true
	}
	for _, k := range neu.Konten {
		if !altK[k] {
			name, _, _ := strings.Cut(k, ":")
			out = append(out, Befund{Art: Aenderung, Bereich: BereichKonten, Pfad: name, Text: "Konto neu oder geändert (UID oder Shell)"})
		}
	}
	altP := map[string]bool{}
	for _, x := range alt.Ports {
		altP[x] = true
	}
	for _, x := range neu.Ports {
		if !altP[x] {
			out = append(out, Befund{Art: Aenderung, Bereich: BereichPorts, Pfad: x, Text: "Port neu von außen erreichbar"})
		}
	}
	return out
}

// LeseBasis liest die Ausgangslage.
func LeseBasis(pfad string) (Basis, error) {
	var b Basis
	raw, err := os.ReadFile(pfad)
	if err != nil {
		return b, err
	}
	err = json.Unmarshal(raw, &b)
	return b, err
}

func (p *Pruefer) schreibeBasis(b Basis) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	ziel := p.pfad(BasisDatei)
	if err := os.MkdirAll(filepath.Dir(ziel), 0o700); err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(ziel, raw, 0o600, os.Getuid(), os.Getgid())
	return err
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
