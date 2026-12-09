package dnsfilter

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
)

// Quelle ist eine Filterliste.
type Quelle struct {
	ID       string `json:"id"`
	URL      string `json:"url"`
	Titel    string `json:"titel"`
	Lizenz   string `json:"lizenz"`
	Standard bool   `json:"standard"`
	Aktiv    bool   `json:"aktiv"`
}

// Standardquellen sind die Listen der Grundeinstellung (SPEC.md 13.1, 12.4).
// FamilienWölkchen verteilt keine Listendaten; jede Instanz lädt sie selbst.
var Standardquellen = []Quelle{
	{ID: "L1", URL: "https://raw.githubusercontent.com/StevenBlack/hosts/master/alternates/porn/hosts", Titel: "StevenBlack Unified hosts + porn",
		Lizenz: "MIT (Sammlung); Teilquellen mit eigenen Bedingungen, u. a. CC BY 3.0, CC BY-SA 4.0, CC BY-NC-SA 4.0", Standard: true, Aktiv: true},
	{ID: "L2", URL: "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/adblock/multi.txt", Titel: "HaGeZi Multi NORMAL",
		Lizenz: "GPL-3.0", Standard: true, Aktiv: true},
	{ID: "L3", URL: "https://adaway.org/hosts.txt", Titel: "AdAway",
		Lizenz: "CC BY 3.0, Namensnennung: AdAway (adaway.org)", Standard: true, Aktiv: true},
	{ID: "L4", URL: "https://nsfw.oisd.nl", Titel: "OISD nsfw", Lizenz: "GPL-3.0", Standard: true, Aktiv: true},
	{ID: "L5", URL: "https://small.oisd.nl", Titel: "OISD small", Lizenz: "GPL-3.0", Standard: true, Aktiv: true},
	{ID: "L6", URL: "https://blocklistproject.github.io/Lists/porn.txt", Titel: "Block List Project: Porn",
		Lizenz: "Unlicense (Repository; Dateikopf nennt MIT)", Standard: true, Aktiv: true},
	{ID: "L7", URL: "https://blocklistproject.github.io/Lists/torrent.txt", Titel: "Block List Project: Torrent",
		Lizenz: "Unlicense (Repository; Dateikopf nennt MIT)", Standard: true, Aktiv: true},
	{ID: "L8", URL: "https://blocklistproject.github.io/Lists/piracy.txt", Titel: "Block List Project: Piracy",
		Lizenz: "Unlicense (Repository; Dateikopf nennt MIT)", Standard: true, Aktiv: true},
}

// StandardVorV14 ist die Zahl der Standardlisten bis v1.3 (L1–L7). Bestehende
// Instanzen erhalten später hinzugekommene Standardlisten einmalig
// (Speicher.standardNachtragen); entfernt der Betreiber sie danach, bleibt das so.
const StandardVorV14 = 7

// MaxQuellen begrenzt die Zahl der Listen.
const MaxQuellen = 16

// MaxURL begrenzt die Länge einer Listen- oder Resolver-URL.
const MaxURL = 512

// PruefeURL prüft eine Listen- oder Resolver-URL: nur https, kein
// Benutzeranteil, kein Fragment, kein lokaler Name, Port 443 (SPEC.md 13.1).
// Die Zieladresse prüft der Abruf bei jedem Verbindungsaufbau erneut.
func PruefeURL(s string) (*url.URL, error) {
	if len(s) > MaxURL || strings.ContainsAny(s, " \t\r\n\\") {
		return nil, errors.New("Die Adresse ist zu lang oder enthält Leer- oder Steuerzeichen.")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" {
		return nil, errors.New("Nur Adressen mit https:// sind erlaubt.")
	}
	if u.User != nil || u.Fragment != "" || u.RawFragment != "" {
		return nil, errors.New("Die Adresse darf weder Benutzerdaten noch ein # enthalten.")
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, errors.New("Nur der HTTPS-Standardport 443 ist erlaubt.")
	}
	h := strings.ToLower(u.Hostname())
	if a, err := netip.ParseAddr(h); err == nil {
		if !OeffentlicheAdresse(a) {
			return nil, errors.New("Die Adresse zeigt auf ein lokales oder privates Netz.")
		}
	} else if !GueltigerName(h) && h != "localhost" {
		return nil, errors.New("Der Servername ist ungültig.")
	} else if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".internal") ||
		strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".home.arpa") || !strings.Contains(h, ".") {
		return nil, errors.New("Lokale Servernamen sind nicht erlaubt.")
	}
	return u, nil
}

// nichtOeffentlich sind Adressbereiche, die nie Ziel eines Abrufs sein
// dürfen: lokale, private, gemeinsam genutzte und reservierte Netze sowie
// Metadatendienste der Hoster (169.254.169.254, fd00:ec2::254).
var nichtOeffentlich = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "::ffff:0:0/96", "64:ff9b:1::/48", "100::/64", "fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// OeffentlicheAdresse meldet, ob a ein zulässiges Abrufziel ist.
func OeffentlicheAdresse(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() {
		return false
	}
	for _, p := range nichtOeffentlich {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Resolver ist ein DoH-Resolver mit festen Bootstrapadressen (SPEC.md 13.2).
type Resolver struct {
	Rang      int          `json:"rang"`
	URL       string       `json:"url"`
	Bootstrap []netip.Addr `json:"bootstrap"`
}

// Standardresolver mit geprüften Bootstrapadressen der Betreiber: Der
// Hostname wird nie unverschlüsselt aufgelöst; TLS prüft ihn trotzdem.
var Standardresolver = []Resolver{
	{Rang: 1, URL: "https://dns.adguard-dns.com/dns-query", Bootstrap: adressen("94.140.14.14", "94.140.15.15", "2a10:50c0::ad1:ff", "2a10:50c0::ad2:ff")},
	{Rang: 2, URL: "https://family.cloudflare-dns.com/dns-query", Bootstrap: adressen("1.1.1.3", "1.0.0.3", "2606:4700:4700::1113", "2606:4700:4700::1003")},
	{Rang: 3, URL: "https://dns.quad9.net/dns-query", Bootstrap: adressen("9.9.9.9", "149.112.112.112", "2620:fe::fe", "2620:fe::9")},
}

func adressen(s ...string) []netip.Addr {
	out := make([]netip.Addr, len(s))
	for i, x := range s {
		out[i] = netip.MustParseAddr(x)
	}
	return out
}

// PruefeResolver prüft einen geänderten Resolver.
func PruefeResolver(r Resolver) error {
	if r.Rang < 1 || r.Rang > 3 {
		return errors.New("Rang muss 1, 2 oder 3 sein.")
	}
	u, err := PruefeURL(r.URL)
	if err != nil {
		return err
	}
	if _, err := netip.ParseAddr(u.Hostname()); err == nil {
		return errors.New("Bitte den Servernamen des Resolvers angeben; die Adressen gehören in das Feld darunter.")
	}
	if u.Path == "" || u.Path == "/" {
		return errors.New("Die Adresse braucht den Pfad des DoH-Dienstes, meist /dns-query.")
	}
	if len(r.Bootstrap) < 1 || len(r.Bootstrap) > 4 {
		return errors.New("Bitte ein bis vier IP-Adressen des Resolvers angeben.")
	}
	for _, a := range r.Bootstrap {
		if !OeffentlicheAdresse(a) {
			return errors.New("Die IP-Adressen des Resolvers müssen öffentlich sein.")
		}
	}
	return nil
}
