package preflight

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	bAdresse = "Adressen und Ports"
	bZugang  = "Administrativer Zugang"
)

// Nicht öffentliche Sonderbereiche (IANA Special-Purpose Registry), die
// IsPrivate/IsGlobalUnicast nicht abdecken.
var specialV4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
}
var specialV6 = []netip.Prefix{
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("64:ff9b::/96"),
}

func laborPublic(a netip.Addr) bool {
	if c := labor.Active(); c != nil {
		for _, n := range c.OeffentlicheNetze {
			if netip.MustParsePrefix(n).Contains(a) {
				return true
			}
		}
	}
	return false
}

// IsPublic meldet, ob a eine öffentliche Unicast-Adresse ist.
func IsPublic(a netip.Addr) bool {
	a = a.Unmap()
	if laborPublic(a) {
		return true
	}
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	list := specialV4
	if a.Is6() {
		list = specialV6
		if !netip.MustParsePrefix("2000::/3").Contains(a) {
			return false
		}
	}
	for _, p := range list {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func publicAddrs() (v4, v6 []netip.Addr) {
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			pn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(pn.IP)
			if !ok {
				continue
			}
			ip = ip.Unmap()
			if !IsPublic(ip) {
				continue
			}
			if ip.Is4() {
				v4 = append(v4, ip)
			} else {
				v6 = append(v6, ip)
			}
		}
	}
	return
}

func hasDefaultRoute6() bool {
	b, err := os.ReadFile("/proc/net/ipv6_route")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 10 && f[0] == strings.Repeat("0", 32) && f[1] == "00" && f[9] != "lo" {
			return true
		}
	}
	return false
}

func (p *runner) checkAddresses() {
	v4, v6 := publicAddrs()
	switch {
	case p.in.IPv4 != "":
		want, err := netip.ParseAddr(p.in.IPv4)
		if err != nil || !want.Is4() || !containsAddr(v4, want) {
			p.fail(Result{Code: "PF_NET_IPV4", Bereich: bAdresse, Voraussetzung: "Öffentliche IPv4",
				Beobachtet: "die angegebene Adresse " + p.in.IPv4 + " ist keiner Schnittstelle als öffentliche Adresse zugeordnet",
				Soll:       "eine der öffentlichen IPv4-Adressen dieses Servers: " + joinAddrs(v4),
				Abhilfe:    []string{"Die Option --ipv4 mit einer der genannten Adressen angeben."}})
			return
		}
		p.facts.IPv4 = want
	case len(v4) == 1:
		p.facts.IPv4 = v4[0]
	case len(v4) == 0:
		p.fail(Result{Code: "PF_NET_IPV4", Bereich: bAdresse, Voraussetzung: "Öffentliche IPv4",
			Beobachtet: "keiner Netzwerkschnittstelle ist eine öffentliche IPv4-Adresse zugeordnet",
			Soll:       "eine feste öffentliche IPv4-Adresse direkt auf dem Server (nicht nur hinter NAT)",
			Abhilfe: []string{
				"Beim Anbieter eine öffentliche IPv4-Adresse für den Server buchen.",
				"Server hinter NAT (nur private Adresse wie 10.x oder 192.168.x) werden nicht unterstützt.",
			}})
		return
	default:
		p.fail(Result{Code: "PF_NET_IPV4_MEHRDEUTIG", Bereich: bAdresse, Voraussetzung: "Öffentliche IPv4",
			Beobachtet: "mehrere öffentliche IPv4-Adressen: " + joinAddrs(v4),
			Soll:       "eindeutig gewählte Adresse",
			Abhilfe:    []string{"Die gewünschte Adresse mit --ipv4 ADRESSE angeben."}})
		return
	}
	p.ok(bAdresse, "Öffentliche IPv4", p.facts.IPv4.String())

	v6ok := len(v6) > 0 && hasDefaultRoute6()
	switch p.in.IPv6 {
	case "ja":
		if !v6ok {
			p.fail(Result{Code: "PF_NET_IPV6_FEHLT", Bereich: bAdresse, Voraussetzung: "IPv6",
				Beobachtet: "IPv6 gewählt, aber keine öffentliche IPv6-Adresse mit Standardroute gefunden",
				Soll:       "öffentliche IPv6-Adresse auf einer Schnittstelle und eine IPv6-Standardroute",
				Abhilfe: []string{
					"IPv6 beim Anbieter aktivieren und am Server einrichten oder ohne IPv6 installieren (--ipv6 nein).",
				}})
			return
		}
		p.facts.IPv6 = v6[0]
		if len(v6) > 1 {
			// Die erste stabile Adresse verwenden; die Auswahl wird angezeigt.
			sort.Slice(v6, func(i, j int) bool { return v6[i].Less(v6[j]) })
			p.facts.IPv6 = v6[0]
		}
		p.ok(bAdresse, "IPv6", "aktiviert mit "+p.facts.IPv6.String())
	case "nein":
		msg := "nicht genutzt; Dienste lauschen nicht öffentlich auf IPv6, für die Namen darf kein AAAA bestehen"
		if v6ok {
			msg = "vorhanden, aber bewusst nicht genutzt; " + msg[len("nicht genutzt; "):]
		}
		p.ok(bAdresse, "IPv6", msg)
	default:
		if v6ok {
			p.fail(Result{Code: "PF_NET_IPV6_ENTSCHEIDUNG", Bereich: bAdresse, Voraussetzung: "IPv6",
				Beobachtet: "öffentliche IPv6-Adresse gefunden: " + joinAddrs(v6),
				Soll:       "ausdrückliche Entscheidung, ob IPv6 genutzt wird",
				Abhilfe: []string{
					"Mit IPv6: --ipv6 ja angeben und für alle Namen AAAA-Einträge sowie v6check." + p.in.Domain + " (nur AAAA) setzen.",
					"Ohne IPv6: --ipv6 nein angeben; dann darf für die Namen kein AAAA-Eintrag existieren.",
				}})
			return
		}
		p.in.IPv6 = "nein"
		p.ok(bAdresse, "IPv6", "keine öffentliche IPv6 vorhanden; Installation nur mit IPv4")
	}
}

// listener beschreibt einen lauschenden Socket aus /proc/net.
type listener struct {
	proto string
	addr  netip.AddrPort
	inode string
	uid   string
}

func readListeners() []listener {
	var out []listener
	for _, f := range []struct{ file, proto string }{
		{"/proc/net/tcp", "tcp"}, {"/proc/net/tcp6", "tcp"}, {"/proc/net/udp", "udp"}, {"/proc/net/udp6", "udp"},
	} {
		fh, err := os.Open(f.file)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Scan()
		for sc.Scan() {
			x := strings.Fields(sc.Text())
			if len(x) < 10 {
				continue
			}
			if f.proto == "tcp" && x[3] != "0A" {
				continue
			}
			if f.proto == "udp" && x[3] != "07" {
				continue
			}
			ap, ok := parseProcAddr(x[1])
			if !ok {
				continue
			}
			out = append(out, listener{proto: f.proto, addr: ap, inode: x[9], uid: x[7]})
		}
		fh.Close()
	}
	return out
}

func parseProcAddr(s string) (netip.AddrPort, bool) {
	h, pt, ok := strings.Cut(s, ":")
	if !ok {
		return netip.AddrPort{}, false
	}
	port, err := strconv.ParseUint(pt, 16, 16)
	if err != nil {
		return netip.AddrPort{}, false
	}
	var b []byte
	for i := 0; i+8 <= len(h); i += 8 {
		w, err := strconv.ParseUint(h[i:i+8], 16, 32)
		if err != nil {
			return netip.AddrPort{}, false
		}
		b = append(b, byte(w), byte(w>>8), byte(w>>16), byte(w>>24))
	}
	a, ok := netip.AddrFromSlice(b)
	return netip.AddrPortFrom(a.Unmap(), uint16(port)), ok
}

// procRoot ist das Prozessdateisystem (für Tests änderbar).
var procRoot = "/proc"

// prozesseFuerInode liefert die Programmnamen aller Prozesse, die einen
// Socket-Inode offen halten, sortiert und ohne Doppelte; leer, wenn ihn kein
// Prozess hält (Kernel-Sockets wie WireGuard). Lauschende Sockets erben
// Kindprozesse: Postfix startet je Verbindung ein „smtpd“, Dovecot hält
// „imap-login“ bereit. Nur den ersten Fund zu werten hielt einen solchen
// Kindprozess für fremde Software und ließ Updates kurz nach einer
// eingehenden Mail an der Vorprüfung scheitern (Laborbefund v2.3).
func prozesseFuerInode(inode string) []string {
	want := "socket:[" + inode + "]"
	fds, _ := filepath.Glob(filepath.Join(procRoot, "[0-9]*", "fd", "*"))
	seen := map[string]bool{}
	var out []string
	for _, fd := range fds {
		if l, err := os.Readlink(fd); err != nil || l != want {
			continue
		}
		pidDir := filepath.Dir(filepath.Dir(fd))
		comm, err := os.ReadFile(filepath.Join(pidDir, "comm"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(comm))
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// haeltSocket meldet, ob einer der Prozesse einen der Namen trägt.
func haeltSocket(procs []string, namen map[string]bool) bool {
	for _, p := range procs {
		if namen[p] {
			return true
		}
	}
	return false
}

// wireGuardKonto ist das Dienstkonto des WireGuard-Adapters (vpn.Konto).
const wireGuardKonto = "fw-wg"

// eigeneWireGuard erkennt den UDP-Socket der eigenen WireGuard-Schnittstelle:
// Er gehört dem Kernel (kein Prozess hält ihn), trägt aber die UID des
// Kontos, das die Schnittstelle eingerichtet hat (S6-Laborbefund 3).
func eigeneWireGuard(proto string, port uint16, uid string) bool {
	if proto != "udp" || port != 51820 {
		return false
	}
	u, err := user.Lookup(wireGuardKonto)
	return err == nil && u.Uid == uid
}

// ownProcess meldet, ob ein Prozessname zu FamilienWölkchen gehört.
var ownProcess = map[string]bool{"caddy": true, "unbound": true, "chronyd": true, "familienwoelkch": true}

// eigenerMailProzess sind Postfix (master) und Dovecot einer bestehenden
// Installation; auf einem frischen Host sind sie fremd.
var eigenerMailProzess = map[string]bool{"master": true, "dovecot": true}

func (p *runner) checkPorts() {
	type want struct {
		proto string
		port  uint16
		zweck string
		sshOK bool
	}
	wants := []want{
		{"tcp", 443, "HTTPS", false}, {"tcp", 25, "Mailempfang (SMTP)", false},
		{"tcp", 465, "Mailversand (Submission)", false}, {"tcp", 993, "Mailabruf (IMAP)", false},
		{"udp", 51820, "WireGuard", false}, {"tcp", 53, "lokaler Resolver", false},
		{"tcp", uint16(p.in.SSHPort), "SSH", true},
	}
	ls := readListeners()
	var conflicts []string
	for _, w := range wants {
		for _, l := range ls {
			if l.proto != w.proto || l.addr.Port() != w.port {
				continue
			}
			a := l.addr.Addr()
			// Der lokale Resolver darf nur auf Loopback-Adressen fremder
			// Dienste stören, die unbound später braucht (127.0.0.1, ::1).
			if w.port == 53 && !(a.IsUnspecified() || a == netip.MustParseAddr("127.0.0.1") || a == netip.IPv6Loopback()) {
				continue
			}
			if w.port != 53 && a.IsLoopback() {
				continue
			}
			procs := prozesseFuerInode(l.inode)
			if len(procs) == 0 && eigeneWireGuard(w.proto, w.port, l.uid) {
				continue
			}
			if w.sshOK && haeltSocket(procs, map[string]bool{"sshd": true}) {
				continue
			}
			// Hält der eigene Dienst den Socket, gehören auch seine Kindprozesse dazu.
			if haeltSocket(procs, ownProcess) || p.in.EigeneMail && haeltSocket(procs, eigenerMailProzess) {
				continue
			}
			proc := "unbekannt"
			if len(procs) > 0 {
				proc = strings.Join(procs, ", ")
			}
			conflicts = append(conflicts, fmt.Sprintf("%s/%d (%s) belegt durch %s", w.proto, w.port, w.zweck, proc))
		}
	}
	if len(conflicts) == 0 {
		p.ok(bAdresse, "Freie Ports", "443, 25, 465, 993, 51820/udp und 53 auf Loopback sind frei oder eigene Dienste")
		return
	}
	p.fail(Result{Code: "PF_NET_PORTKONFLIKT", Bereich: bAdresse, Voraussetzung: "Freie Ports",
		Beobachtet: strings.Join(dedupe(conflicts), "; "),
		Soll:       "die Ports sind frei oder eindeutig von FamilienWölkchen belegt",
		Abhilfe: []string{
			"Die genannten Programme gehören nicht zu FamilienWölkchen; FamilienWölkchen löscht keine fremde Software.",
			"Den Server frisch installieren (empfohlen) oder die fremden Dienste selbst entfernen, etwa mit „apt purge PAKET“.",
		}})
}

// checkSSHKey prüft, dass ein verwendbarer administrativer Schlüssel hinterlegt ist.
func (p *runner) checkSSHKey(ctx context.Context) {
	accounts := []string{"root"}
	if su := os.Getenv("SUDO_USER"); su != "" && su != "root" {
		accounts = append(accounts, su)
	} else {
		// Ohne aufrufende Person (Updates, Wiederholung aus dem Jobausführer):
		// root und alle Personenkonten mit Anmelde-Shell.
		accounts = Anmeldekonten()
	}
	if len(p.in.SSHKonten) > 0 {
		accounts = p.in.SSHKonten
	}
	var found []string
	for _, acc := range accounts {
		u, err := user.Lookup(acc)
		if err != nil {
			continue
		}
		path := filepath.Join(u.HomeDir, ".ssh", "authorized_keys")
		if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out, err := sysx.Output(ctx, sysx.Cmd{Prog: "ssh-keygen", Args: []string{"-l", "-f", path}, Timeout: 10 * time.Second})
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f := strings.Fields(line)
			if len(f) < 4 {
				continue
			}
			bits, _ := strconv.Atoi(f[0])
			typ := strings.Trim(f[len(f)-1], "()")
			usable := typ == "ED25519" || typ == "ECDSA" || typ == "ED25519-SK" || typ == "ECDSA-SK" || (typ == "RSA" && bits >= 3072)
			if usable {
				found = append(found, acc+": "+typ+" "+f[1])
			}
		}
	}
	p.facts.AdminKeys = found
	if len(found) > 0 {
		p.ok(bZugang, "SSH-Schlüssel für die Verwaltung", strings.Join(found, ", "))
		return
	}
	p.fail(Result{Code: "PF_SSH_SCHLUESSEL", Bereich: bZugang, Voraussetzung: "SSH-Schlüssel für die Verwaltung",
		Beobachtet: "kein verwendbarer Schlüssel in ~/.ssh/authorized_keys von " + strings.Join(accounts, " oder "),
		Soll:       "mindestens ein Ed25519-, ECDSA- oder RSA-Schlüssel (ab 3072 Bit), mit dem du dich anmeldest",
		Abhilfe: []string{
			"Auf deinem Rechner einen Schlüssel erzeugen: ssh-keygen -t ed25519",
			"Den öffentlichen Schlüssel beim Anbieter hinterlegen oder mit ssh-copy-id auf den Server kopieren.",
			"Prüfen, dass die Anmeldung mit dem Schlüssel funktioniert, bevor du die Installation erneut startest.",
			"FamilienWölkchen schaltet die Passwortanmeldung per SSH ab; ohne Schlüssel wärst du ausgesperrt.",
		}})
}

func containsAddr(list []netip.Addr, a netip.Addr) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}

func joinAddrs(list []netip.Addr) string {
	s := make([]string, len(list))
	for i, a := range list {
		s[i] = a.String()
	}
	if len(s) == 0 {
		return "keine"
	}
	return strings.Join(s, ", ")
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]string) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

// Anmeldekonten sind root und alle Personenkonten (UID 1000 bis 59999) mit
// Anmelde-Shell; über eines davon meldet sich der Betreiber per Schlüssel an.
func Anmeldekonten() []string {
	out := []string{"root"}
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 7 || f[0] == "root" {
			continue
		}
		uid, err := strconv.Atoi(f[2])
		if err != nil || uid < 1000 || uid >= 60000 || strings.HasSuffix(f[6], "nologin") || strings.HasSuffix(f[6], "false") {
			continue
		}
		out = append(out, f[0])
		if len(out) >= 50 {
			break
		}
	}
	return out
}
