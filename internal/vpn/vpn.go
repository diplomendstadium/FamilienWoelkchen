// Package vpn ist der VPN-Konfigurationsadapter (SPEC.md 5.2, 12): Geräte
// (Peers) mit Schlüssel, Tunneladressen, Ablauf und Widerruf, Abgleich mit
// der WireGuard-Schnittstelle und den Peer-Sets der Firewall, Messung von
// letzter Verbindung und stündlichem Verkehr.
//
// Der Adapter läuft als eigenes Dienstkonto Konto mit CAP_NET_ADMIN und ist
// der einzige Schreiber der VPN-Datenbank. Die VPN-Oberfläche erreicht ihn
// nur über den Socket mit fester Operationsliste.
package vpn

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/curve25519"
)

// Feste Namen und Pfade.
const (
	Konto       = "fw-wg"
	SocketGrp   = "fw-wg"
	Unit        = "familienwoelkchen-vpn.service"
	StateDir    = "/var/lib/familienwoelkchen-wg"
	DBPfad      = StateDir + "/vpn.db"
	SchluesselP = StateDir + "/server.key"
	RunDir      = "/run/familienwoelkchen-wg"
	Socket      = RunDir + "/vpn.sock"
	KonfigPfad  = "/etc/familienwoelkchen/vpn.json"
	// Schnittstelle ist der Name der WireGuard-Schnittstelle (höchstens 15 Zeichen).
	Schnittstelle = "wg-fw"
	Port          = 51820
	MTU           = 1420
	// MaxGeraete ist das Standardbudget aktiver Geräte (SPEC.md 12.1).
	MaxGeraete = 30
	// Tabelle und Sets der Firewall (nftables.conf).
	NftTabelle = "familienwoelkchen"
	NftSet4    = "vpn_peer4"
	NftSet6    = "vpn_peer6"
	// Geräte mit Ausnahme von den Torrent-Protokollregeln.
	NftFrei4 = "vpn_torrent_frei4"
	NftFrei6 = "vpn_torrent_frei6"
	// Geräte im Tor-Modus (SPEC.md 14). Die Sets sind zu vpn_peer4/6
	// disjunkt: Eine Adresse in keinem Set wird nie weitergeleitet.
	NftTor4 = "vpn_tor4"
	NftTor6 = "vpn_tor6"
)

// Modi eines Geräts (SPEC.md 12.1, 12.5, 14).
const (
	ModusNormal = "normal"
	ModusTor    = "tor"
	// ModusAnbieter: Ausgang über die hinterlegte VPN-Anbieter-Verbindung.
	ModusAnbieter = "anbieter"
)

// Netz4 ist das interne IPv4-Netz der Geräte; der Server hat .1. Es liegt
// abseits üblicher Heimnetze (192.168.x, 10.0.x).
var Netz4 = netip.MustParsePrefix("10.218.0.0/24")

// Kleinster und größter Geräteindex (letztes Oktett / letzte Gruppe).
const (
	minIndex = 2
	maxIndex = 254
)

// Konfig ist die vom Installer geschriebene Konfiguration.
type Konfig struct {
	Domain string `json:"domain"`
	// ULA ist das zufällige /48 der Installation (RFC 4193); das Gerätenetz
	// ist dessen erstes /64 mit Subnetz 1.
	ULA string `json:"ula"`
	// IPv6 meldet einen funktionierenden IPv6-Ausgang des Servers.
	IPv6 bool `json:"ipv6"`
	// LaborNetze schreibt und liest nur ein Testbuild (Abschnitt 22.3).
	LaborNetze []string `json:"labor_netze,omitempty"`
}

// Netz6 liefert das IPv6-Gerätenetz.
func (k Konfig) Netz6() (netip.Prefix, error) {
	p, err := netip.ParsePrefix(k.ULA)
	if err != nil || p.Bits() != 48 || !p.Addr().Is6() || p.Addr().As16()[0] != 0xfd || p.Masked() != p {
		return netip.Prefix{}, errors.New("ULA-Präfix ungültig")
	}
	a := p.Addr().As16()
	a[7] = 1 // Subnetz-ID 1
	return netip.PrefixFrom(netip.AddrFrom16(a), 64), nil
}

// Pruefen prüft die Konfiguration.
func (k Konfig) Pruefen() error {
	if k.Domain == "" || strings.ContainsAny(k.Domain, " /:\n") {
		return errors.New("Domain fehlt")
	}
	_, err := k.Netz6()
	return err
}

// NeuesULA erzeugt ein zufälliges ULA-/48 (fd + 40 Zufallsbits).
func NeuesULA() string {
	var a [16]byte
	a[0] = 0xfd
	if _, err := rand.Read(a[1:6]); err != nil {
		panic(err)
	}
	return netip.PrefixFrom(netip.AddrFrom16(a), 48).String()
}

// Adresse4 liefert die IPv4-Tunneladresse zu einem Index.
func Adresse4(idx int) netip.Addr {
	a := Netz4.Addr().As4()
	a[3] = byte(idx)
	return netip.AddrFrom4(a)
}

// Adresse6 liefert die IPv6-Tunneladresse zu einem Index.
func Adresse6(netz netip.Prefix, idx int) netip.Addr {
	a := netz.Addr().As16()
	a[14] = byte(idx >> 8)
	a[15] = byte(idx)
	return netip.AddrFrom16(a)
}

// Server4 und Server6 sind die Adressen des Servers im Tunnel (DNS-Filter).
func Server4() netip.Addr                  { return Adresse4(1) }
func Server6(netz netip.Prefix) netip.Addr { return Adresse6(netz, 1) }

// IndexAus ordnet eine Tunneladresse ihrem Index zu (0: keine Geräteadresse).
func IndexAus(netz6 netip.Prefix, a netip.Addr) int {
	a = a.Unmap()
	var idx int
	switch {
	case a.Is4() && Netz4.Contains(a):
		idx = int(a.As4()[3])
	case a.Is6() && netz6.Contains(a):
		b := a.As16()
		for i := 8; i < 14; i++ {
			if b[i] != 0 {
				return 0
			}
		}
		idx = int(b[14])<<8 | int(b[15])
	}
	if idx < minIndex || idx > maxIndex {
		return 0
	}
	return idx
}

// Schlüssel (Curve25519, WireGuard-Format: 32 Byte, Base64 mit Padding).

// NeuerSchluessel erzeugt einen privaten Schlüssel mit WireGuards Klammerung.
func NeuerSchluessel() ([32]byte, error) {
	var k [32]byte
	if _, err := rand.Read(k[:]); err != nil {
		return k, err
	}
	k[0] &= 248
	k[31] = (k[31] & 127) | 64
	return k, nil
}

// NeuerPSK erzeugt den Zusatzschlüssel eines Geräts (WireGuard PresharedKey).
// WireGuard mischt ihn in jeden Handshake: Aufgezeichneter Verkehr bleibt auch
// dann geschützt, wenn ein Quantencomputer Curve25519 bricht (SPEC.md 6.3).
func NeuerPSK() (string, error) {
	var k [32]byte
	if _, err := rand.Read(k[:]); err != nil {
		return "", err
	}
	return SchluesselText(k), nil
}

// Oeffentlich berechnet den öffentlichen Schlüssel.
func Oeffentlich(priv [32]byte) ([32]byte, error) {
	var pub [32]byte
	b, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return pub, err
	}
	copy(pub[:], b)
	return pub, nil
}

// SchluesselText kodiert einen Schlüssel.
func SchluesselText(k [32]byte) string { return base64.StdEncoding.EncodeToString(k[:]) }

// ParseSchluessel prüft einen öffentlichen Schlüssel streng: genau 44 Zeichen
// Standard-Base64, 32 Byte, nicht null und kein Punkt kleiner Ordnung.
func ParseSchluessel(s string) ([32]byte, error) {
	var k [32]byte
	if len(s) != 44 || !strings.HasSuffix(s, "=") || strings.HasSuffix(s, "==") {
		return k, errors.New("Der öffentliche Schlüssel muss 44 Zeichen lang sein und mit „=“ enden.")
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil || len(b) != 32 {
		return k, errors.New("Der öffentliche Schlüssel ist kein gültiger WireGuard-Schlüssel.")
	}
	copy(k[:], b)
	// Ein Schlüssel kleiner Ordnung ergibt mit jedem privaten Schlüssel
	// dasselbe gemeinsame Geheimnis; X25519 meldet das als Fehler.
	var probe [32]byte
	probe[0] = 9
	if _, err := curve25519.X25519(probe[:], k[:]); err != nil {
		return k, errors.New("Der öffentliche Schlüssel ist unbrauchbar.")
	}
	return k, nil
}

// Gerätenamen sind nur Anzeigenamen (SPEC.md 12.1).

// MaxName ist die größte Länge eines Gerätenamens in Zeichen.
const MaxName = 40

// PruefeName prüft und normalisiert einen Gerätenamen.
func PruefeName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" {
		return "", errors.New("Bitte einen Namen für das Gerät angeben.")
	}
	if !utf8.ValidString(n) || utf8.RuneCountInString(n) > MaxName {
		return "", fmt.Errorf("Der Gerätename darf höchstens %d Zeichen haben.", MaxName)
	}
	for _, r := range n {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.()'’", r)) {
			return "", errors.New("Der Gerätename darf nur Buchstaben, Ziffern, Leerzeichen und - _ . ( ) ' enthalten.")
		}
	}
	return n, nil
}

// Konfigurationstext des Geräts (SPEC.md 12.1). Der private Schlüssel steht
// nie darin; die Oberfläche setzt ihn im Browser ein oder der Nutzer trägt
// ihn selbst ein.

// Platzhalter steht anstelle des privaten Schlüssels.
const Platzhalter = "<PRIVATER_SCHLUESSEL>"

// KonfigText erzeugt die Gerätekonfiguration ohne privaten Schlüssel.
func KonfigText(k Konfig, serverPub, psk, name string, idx int, angelegt time.Time) (string, error) {
	netz6, err := k.Netz6()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# FamilienWölkchen – Gerät „%s“, angelegt am %s\n", name, angelegt.In(berlin).Format("02.01.2006"))
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", Platzhalter)
	fmt.Fprintf(&b, "Address = %s/32, %s/128\n", Adresse4(idx), Adresse6(netz6, idx))
	fmt.Fprintf(&b, "DNS = %s, %s\n", Server4(), Server6(netz6))
	fmt.Fprintf(&b, "MTU = %d\n", MTU)
	b.WriteString("\n[Peer]\n")
	fmt.Fprintf(&b, "PublicKey = %s\n", serverPub)
	if psk != "" {
		fmt.Fprintf(&b, "PresharedKey = %s\n", psk)
	}
	// Immer der volle Tunnel für IPv4 und IPv6: ohne IPv6-Ausgang sperrt der
	// Server IPv6 im Tunnel geschlossen, statt es am Tunnel vorbeizulassen.
	b.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	fmt.Fprintf(&b, "Endpoint = vpn.%s:%d\n", k.Domain, Port)
	return b.String(), nil
}

// Dateiname liefert einen festen, sicheren Dateinamen (zugleich Tunnelname
// in den WireGuard-Apps, höchstens 15 Zeichen).
func Dateiname(id string) string { return "wolke-" + id[:6] + ".conf" }

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return l
}()

// NeueID erzeugt eine zufällige Geräte-ID (16 Hexzeichen).
func NeueID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", b)
}

// GueltigeID prüft die Form einer Geräte-ID.
func GueltigeID(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
