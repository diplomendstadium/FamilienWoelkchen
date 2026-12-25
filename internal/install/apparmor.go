package install

// AppArmor-Profile der eigenen Dienste ohne Root-Rechte (SPEC.md 5.2).
//
// Fast alle Dienste laufen aus derselben Programmdatei; ein an den Pfad
// gebundenes Profil kann sie nicht unterscheiden. Jeder Dienst bekommt deshalb
// ein benanntes Profil, das systemd beim Start zuweist (AppArmorProfile= in
// der Unit). Die Profile ergänzen die systemd-Sandbox: Auch wer einen Dienst
// übernimmt, kommt nur an die Dateien, Sockets und Netze, die der Dienst
// wirklich braucht. Root-Dienste (Broker, Jobs, Vollbackup, Mailzertifikat)
// führen Installer, Updates und Paketverwaltung aus und bleiben bewusst ohne
// eigenes Profil; ihr Schutz ist die schmale Brokerschnittstelle.
//
// Ist AppArmor im Kernel abgeschaltet, wirkt AppArmorProfile= laut systemd
// nicht; die Dienste laufen dann nur mit ihrer systemd-Sandbox, und der
// Selbsttest weist darauf hin.

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	// AppArmorDir enthält die Profile; apparmor.service lädt sie beim Start.
	AppArmorDir = "/etc/apparmor.d"
	// AppArmorPrefix ist Datei- und Profilnamenspräfix.
	AppArmorPrefix = "familienwoelkchen-"
	// AppArmorAktiv meldet, ob AppArmor im Kernel eingeschaltet ist.
	AppArmorAktiv = "/sys/module/apparmor/parameters/enabled"
	// AppArmorProfileListe listet die geladenen Profile mit Modus (nur root).
	AppArmorProfileListe = "/sys/kernel/security/apparmor/profiles"
)

// appArmorProfil beschreibt ein Dienstprofil.
type appArmorProfil struct {
	Name      string   // ohne Präfix, etwa "maild"
	Unit      string   // zugehörige Unit (für Selbsttest und Integritätsprüfung)
	Caps      []string // erlaubte Capabilities
	Netz      bool     // IPv4/IPv6 (Datagramm und Stream)
	Netlink   bool     // Netlink (Adressen, Routen, WireGuard)
	Nameserv  bool     // Namensauflösung und Zertifikatsbasis
	Regeln    []string // Datei- und Socketregeln
	Kommentar string
	// OhneGo: kein Go-Dienst (Prosody); die Grundregeln für Go und der
	// Brokersocket entfallen.
	OhneGo bool
}

// goGrund sind die Zugriffe jedes Go-Dienstes: Programm, Zeitzonen,
// Laufzeitinformationen aus /proc und /sys, sd_notify und der Broker.
var goGrund = []string{
	"/usr/local/sbin/familienwoelkchen mr,",
	"/etc/localtime r,",
	"/usr/share/zoneinfo/** r,",
	"@{PROC}/sys/kernel/random/boot_id r,",
	"@{PROC}/sys/net/core/somaxconn r,",
	"owner @{PROC}/@{pid}/cgroup r,",
	"owner @{PROC}/@{pid}/mountinfo r,",
	"owner @{PROC}/@{pid}/stat r,",
	"/sys/fs/cgroup/** r,",
	"/sys/kernel/mm/transparent_hugepage/hpage_pmd_size r,",
	"/sys/devices/system/cpu/online r,",
	"/run/systemd/notify w,",
	"/run/familienwoelkchen/broker.sock rw,",
	"/run/familienwoelkchen/plattenstufe r,",
}

// vpnProgramme richten die WireGuard-Schnittstelle ein und trennen
// Verbindungen (conntrack bei Widerruf, Ablauf und Moduswechsel); sie laufen
// unter dem Profil des VPN-Dienstes weiter (ix), nie unter einem eigenen.
var vpnProgramme = []string{"/usr/bin/ip", "/usr/sbin/ip", "/usr/bin/wg", "/usr/sbin/nft", "/usr/sbin/conntrack"}

// AppArmorProfile sind die Profile in fester Reihenfolge.
var appArmorProfile = []appArmorProfil{
	{Name: "dns", Unit: "familienwoelkchen-dns.service", Caps: []string{"net_bind_service"}, Netz: true, Netlink: true, Nameserv: true,
		Kommentar: "DNS-Filter für VPN-Geräte (SPEC.md 13)",
		Regeln: []string{
			"/etc/familienwoelkchen/dns.json r,",
			"/etc/familienwoelkchen/dns-labor-ca.pem r,",
			"/etc/familienwoelkchen/tor/wahl.json r,",
			"/var/lib/familienwoelkchen-dns/ rw,",
			"/var/lib/familienwoelkchen-dns/** rwk,",
			"/run/familienwoelkchen-dns/ rw,",
			"/run/familienwoelkchen-dns/** rw,",
		}},
	{Name: "lernen", Unit: "familienwoelkchen-lernen.service",
		Kommentar: "Lernspiele (SPEC.md 10.5)",
		Regeln: []string{
			"/etc/familienwoelkchen/lernen.json r,",
			// Der Verwaltungssocket ordnet die UID des Aufrufers (SO_PEERCRED)
			// einem Kontonamen zu; Go liest dafür /etc/passwd direkt.
			"/etc/passwd r,",
			"/var/lib/familienwoelkchen-lernen/ rw,",
			"/var/lib/familienwoelkchen-lernen/** rwk,",
			"/run/familienwoelkchen-lernen/ rw,",
			"/run/familienwoelkchen-lernen/** rw,",
			"/run/credentials/familienwoelkchen-lernen.service/ r,",
			"/run/credentials/familienwoelkchen-lernen.service/* r,",
			"/run/familienwoelkchen-argon2.lock rwk,",
			"/run/familienwoelkchen-web/lernen.sock rw,",
		}},
	{Name: "torablage", Unit: "familienwoelkchen-torablage.service",
		Kommentar: "Ablage der Tor-Freigaben ohne Netz (SPEC.md 10.6)",
		Regeln: []string{
			// Der API-Socket ordnet die UID des Aufrufers (SO_PEERCRED) einem
			// Kontonamen zu; Go liest dafür /etc/passwd direkt.
			"/etc/passwd r,",
			"/etc/group r,",
			"/var/lib/familienwoelkchen-torablage/ rw,",
			"/var/lib/familienwoelkchen-torablage/** rwk,",
			"/run/familienwoelkchen-torablage/ rw,",
			"/run/familienwoelkchen-torablage/** rw,",
			"/run/familienwoelkchen-torablage-onion/onion.sock rw,",
			"/srv/torablage/ r,",
			"/srv/torablage/daten/ rw,",
			"/srv/torablage/daten/** rw,",
		}},
	{Name: "ortung", Unit: "familienwoelkchen-ortung.service",
		Kommentar: "Ortungsdienst von GPS ohne Netz (SPEC.md 10.8)",
		Regeln: []string{
			// Der API-Socket ordnet die UID des Aufrufers einem Kontonamen zu.
			"/etc/passwd r,",
			"/etc/group r,",
			"/var/lib/familienwoelkchen-ortung/ rw,",
			"/var/lib/familienwoelkchen-ortung/** rwk,",
			"/var/lib/familienwoelkchen-karte/ r,",
			"/var/lib/familienwoelkchen-karte/deutschland.pmtiles r,",
			"/run/familienwoelkchen-ortung/ rw,",
			"/run/familienwoelkchen-ortung/** rw,",
			"/run/credentials/familienwoelkchen-ortung.service/ r,",
			"/run/credentials/familienwoelkchen-ortung.service/* r,",
			"/run/familienwoelkchen-web/ortung.sock rw,",
		}},
	// Tor selbst und der Abgleich davor (dasselbe Programm wie die übrigen
	// Dienste) laufen unter diesem Profil.
	{Name: "toronion", Unit: "familienwoelkchen-toronion.service", Netz: true, Nameserv: true,
		Kommentar: "Tor-Instanz der Onion-Dienste (SPEC.md 10.6)",
		Regeln: []string{
			"/usr/bin/tor mr,",
			"/usr/sbin/tor mr,",
			"/dev/null rw,",
			"@{PROC}/meminfo r,",
			"@{PROC}/sys/kernel/random/uuid r,",
			"owner @{PROC}/@{pid}/fd/ r,",
			"owner @{PROC}/@{pid}/limits r,",
			"/sys/devices/system/cpu/ r,",
			"/sys/devices/system/cpu/** r,",
			"/etc/familienwoelkchen/toronion/ r,",
			"/etc/familienwoelkchen/toronion/** r,",
			"/var/lib/familienwoelkchen-toronion/ rw,",
			"/var/lib/familienwoelkchen-toronion/** rwk,",
			"/run/familienwoelkchen-torablage-onion/onion.sock rw,",
		}},
	// Prosody (Lua) unter dem Interpreter /usr/bin/lua5.4; ohne Broker,
	// ohne Programmstart, schreibt nur ins eigene Datenverzeichnis.
	{Name: "xmpp", Unit: "familienwoelkchen-xmpp.service", Netz: true, Nameserv: true, OhneGo: true,
		Kommentar: "XMPP-Server Prosody (SPEC.md 10.7)",
		Regeln: []string{
			"/usr/bin/lua5.4 mr,",
			"/usr/bin/prosody r,",
			"/usr/lib/prosody/ r,",
			"/usr/lib/prosody/** mr,",
			"/usr/share/lua/ r,",
			"/usr/share/lua/** r,",
			"/usr/lib/" + sysx.Triplett() + "/lua/** mr,",
			"/usr/share/zoneinfo/** r,",
			"/etc/localtime r,",
			"/etc/mime.types r,",
			"/dev/urandom r,",
			"@{PROC}/sys/kernel/random/uuid r,",
			"owner @{PROC}/@{pid}/stat r,",
			"owner @{PROC}/@{pid}/fd/ r,",
			"/etc/familienwoelkchen/xmpp/prosody/ r,",
			"/etc/familienwoelkchen/xmpp/prosody/** r,",
			"/srv/xmpp/ r,",
			"/srv/xmpp/daten/ rw,",
			"/srv/xmpp/daten/** rwk,",
			"/run/familienwoelkchen-xmpp/ rw,",
			"/run/familienwoelkchen-xmpp/** rwk,",
		}},
	{Name: "xmpppin", Unit: "familienwoelkchen-xmpppin.service",
		Kommentar: "Öffentliche Seite des XMPP-Servers ohne Netz und Daten (SPEC.md 10.7)",
		Regeln: []string{
			"/etc/familienwoelkchen/xmpp/dienst.json r,",
			"/run/familienwoelkchen-web/xmpp.sock rw,",
		}},
	{Name: "maild", Unit: "familienwoelkchen-maild.service", Netz: true, Nameserv: true,
		Kommentar: "Maildienst (SPEC.md 15)",
		Regeln: []string{
			"/run/credentials/familienwoelkchen-maild.service/ r,",
			"/run/credentials/familienwoelkchen-maild.service/* r,",
			"/etc/familienwoelkchen/mail.json r,",
			"/etc/familienwoelkchen/mail/ rw,",
			"/etc/familienwoelkchen/mail/** rwk,",
			"/etc/familienwoelkchen/mail-tls/ r,",
			"/etc/familienwoelkchen/mail-tls/** r,",
			"/etc/caddy/familienwoelkchen-autoconfig r,",
			"/etc/caddy/familienwoelkchen-autoconfig-hosts r,",
			"/var/lib/caddy/.local/share/caddy/certificates/ r,",
			"/var/lib/caddy/.local/share/caddy/certificates/** r,",
			"/var/lib/familienwoelkchen-maild/ rw,",
			"/var/lib/familienwoelkchen-maild/** rwk,",
			"/var/lib/familienwoelkchen-postfach/ r,",
			"/var/lib/familienwoelkchen-postfach/** r,",
			"/var/spool/postfix/fw-milter/ rw,",
			"/var/spool/postfix/fw-milter/** rw,",
			"/run/familienwoelkchen-maild/ rw,",
			"/run/familienwoelkchen-maild/** rw,",
			"/run/dovecot/fw-maild-* rw,",
			"/run/dovecot/fw-quota-* rw,",
		}},
	{Name: "monitor", Unit: "familienwoelkchen-monitor.service",
		Kommentar: "Messwerte und Dienstüberwachung (SPEC.md 16)",
		Regeln: []string{
			"@{PROC}/stat r,",
			"@{PROC}/meminfo r,",
		}},
	{Name: "protokoll", Unit: "familienwoelkchen-protokoll.service",
		Kommentar: "Protokolldienst am Syslog-Socket (SPEC.md 8)",
		Regeln: []string{
			"/run/systemd/journal/syslog rw,",
			"/etc/familienwoelkchen/mail.json r,",
			"/run/familienwoelkchen-protokoll/ rw,",
			"/run/familienwoelkchen-protokoll/** rw,",
			"/run/familienwoelkchen-maild/mail.sock rw,",
		}},
	{Name: "vpn", Unit: "familienwoelkchen-vpn.service", Caps: []string{"net_admin"}, Netz: true, Netlink: true, Nameserv: true,
		Kommentar: "WireGuard-Adapter (SPEC.md 12)",
		Regeln: []string{
			"/usr/bin/ip ix,",
			"/usr/sbin/ip ix,",
			"/usr/bin/wg ix,",
			"/usr/sbin/nft ix,",
			"/usr/sbin/conntrack ix,",
			"/usr/share/iproute2/** r,",
			"/etc/iproute2/** r,",
			"/etc/familienwoelkchen/tor/wahl.json r,",
			"/etc/familienwoelkchen/vpn.json r,",
			"/var/lib/familienwoelkchen-wg/ rw,",
			"/var/lib/familienwoelkchen-wg/** rwk,",
			"/run/familienwoelkchen-wg/ rw,",
			"/run/familienwoelkchen-wg/** rw,",
			"/run/familienwoelkchen-dns/*.sock rw,",
		}},
}

// verwaltungProfil liefert das Profil einer Verwaltungsoberfläche.
func verwaltungProfil(dienst string) appArmorProfil {
	p := appArmorProfil{Name: "verwaltung-" + dienst, Unit: "familienwoelkchen-verwaltung@" + dienst + ".service",
		Kommentar: "Verwaltungsoberfläche " + dienst + " (SPEC.md 7, 16.1)",
		Regeln: []string{
			"/etc/familienwoelkchen/verwaltung.json r,",
			"/var/lib/familienwoelkchen-" + dienst + "/ rw,",
			"/var/lib/familienwoelkchen-" + dienst + "/** rwk,",
			"/run/credentials/familienwoelkchen-verwaltung@" + dienst + ".service/ r,",
			"/run/credentials/familienwoelkchen-verwaltung@" + dienst + ".service/* r,",
			"/run/familienwoelkchen-argon2.lock rwk,",
			"/run/familienwoelkchen-web/" + dienst + ".sock rw,",
		}}
	switch dienst {
	case "admin":
		p.Regeln = append(p.Regeln, "/run/familienwoelkchen-lernen/rpc.sock rw,",
			"/var/lib/familienwoelkchen-sicherungen/ r,", "/var/lib/familienwoelkchen-sicherungen/*.age r,")
	case "mail":
		p.Regeln = append(p.Regeln, "/run/familienwoelkchen-maild/mail.sock rw,")
	case "vpn":
		p.Regeln = append(p.Regeln, "/run/familienwoelkchen-wg/*.sock rw,", "/run/familienwoelkchen-dns/*.sock rw,")
	case "tordateien":
		p.Regeln = append(p.Regeln, "/run/familienwoelkchen-torablage/ r,", "/run/familienwoelkchen-torablage/api.sock rw,")
	case "gps":
		p.Regeln = append(p.Regeln, "/run/familienwoelkchen-ortung/ r,", "/run/familienwoelkchen-ortung/api.sock rw,")
	}
	return p
}

// VerwaltungsDienste sind die Verwaltungsoberflächen mit eigenem Zugang, eigenem
// Dienstkonto fw-DIENST und eigenem AppArmor-Profil.
var VerwaltungsDienste = []string{"admin", "mail", "vpn", "tordateien", "gps"}

// AlleAppArmorProfile liefert alle Dienstprofile.
func alleAppArmorProfile() []appArmorProfil {
	out := append([]appArmorProfil{}, appArmorProfile...)
	for _, d := range VerwaltungsDienste {
		out = append(out, verwaltungProfil(d))
	}
	return out
}

// AppArmorUnits ordnet jeder Unit ihren Profilnamen zu (für Selbsttest und
// Integritätsprüfung).
func AppArmorUnits() map[string]string {
	m := map[string]string{}
	for _, p := range alleAppArmorProfile() {
		m[p.Unit] = AppArmorPrefix + p.Name
	}
	return m
}

// text erzeugt das Profil. Nicht genannte Capabilities, Netzarten und
// Dateien sind verboten; ptrace, mount und Kernelschnittstellen ebenso.
func (p appArmorProfil) text() string { return p.textModus("enforce") }

func (p appArmorProfil) textModus(modus string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# FamilienWölkchen – AppArmor-Profil: %s.\n# Erzeugt vom Installer; Änderungen gehen beim nächsten Update verloren.\n", p.Kommentar)
	b.WriteString("abi <abi/4.0>,\ninclude <tunables/global>\n\n")
	fmt.Fprintf(&b, "profile %s%s flags=(%s) {\n", AppArmorPrefix, p.Name, modus)
	b.WriteString("  include <abstractions/base>\n")
	if p.Nameserv {
		b.WriteString("  include <abstractions/nameservice>\n  include <abstractions/ssl_certs>\n")
	}
	caps := append([]string{}, p.Caps...)
	sort.Strings(caps)
	for _, c := range caps {
		fmt.Fprintf(&b, "  capability %s,\n", c)
	}
	b.WriteString("  network unix,\n  unix,\n")
	if p.Netz {
		b.WriteString("  network inet dgram,\n  network inet stream,\n  network inet6 dgram,\n  network inet6 stream,\n")
	}
	if p.Netlink {
		b.WriteString("  network netlink raw,\n  network netlink dgram,\n")
	}
	b.WriteString("  signal (receive) peer=unconfined,\n  signal (send, receive) peer=" + AppArmorPrefix + p.Name + ",\n")
	if !p.OhneGo {
		for _, r := range goGrund {
			b.WriteString("  " + r + "\n")
		}
	}
	for _, r := range p.Regeln {
		b.WriteString("  " + r + "\n")
	}
	b.WriteString("  deny ptrace,\n  deny mount,\n  deny @{PROC}/sys/kernel/** w,\n  deny /sys/** w,\n}\n")
	return b.String()
}

// appArmorAn meldet, ob AppArmor im Kernel aktiv ist.
func appArmorAn() bool {
	b, err := os.ReadFile(AppArmorAktiv)
	return err == nil && strings.TrimSpace(string(b)) == "Y"
}

// stepAppArmor schreibt die Profile und lädt geänderte sofort neu; laufende
// Dienste übernehmen ein neu geladenes Profil ohne Neustart. Muss vor den
// Units der Dienste laufen, sonst startet eine Unit mit AppArmorProfile= nicht.
func (in *installer) stepAppArmor(ctx context.Context) error {
	if !appArmorAn() {
		return nil
	}
	in.disp.Activity("AppArmor-Profile der Dienste laden")
	modus := "enforce"
	if c := labor.Active(); c != nil && c.AppArmorBeschwerde {
		modus = "complain" // nur Testbuild: Profile im Labor einfahren
	}
	for _, p := range alleAppArmorProfile() {
		pfad := AppArmorDir + "/" + AppArmorPrefix + p.Name
		ch, err := put(pfad, []byte(p.textModus(modus)), 0o644)
		if err != nil {
			return err
		}
		if !ch && appArmorGeladen(AppArmorPrefix+p.Name) == modus {
			continue
		}
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "apparmor_parser", Args: []string{"--replace", "--write-cache", pfad}, Timeout: 2 * time.Minute}); err != nil {
			return failStep(ExitStep, "AppArmor-Profil "+p.Name+" nicht ladbar: "+err.Error(),
				"Den Aufruf wiederholen. Bleibt der Fehler, zeigt „apparmor_parser -r "+pfad+"“ die Ursache.")
		}
	}
	return nil
}

// appArmorGeladen liefert den Modus eines geladenen Profils ("enforce",
// "complain", …) oder "" (nur root kann die Liste lesen).
func appArmorGeladen(name string) string {
	return AppArmorModi()[name]
}

// AppArmorModi liest die geladenen Profile mit Modus.
func AppArmorModi() map[string]string {
	b, err := os.ReadFile(AppArmorProfileListe)
	m := map[string]string{}
	if err != nil {
		return m
	}
	for _, z := range strings.Split(string(b), "\n") {
		// Format: "NAME (MODUS)"
		i := strings.LastIndex(z, " (")
		if i > 0 && strings.HasSuffix(z, ")") {
			m[z[:i]] = z[i+2 : len(z)-1]
		}
	}
	return m
}
