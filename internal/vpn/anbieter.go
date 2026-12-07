package vpn

// Ausgang über einen VPN-Anbieter (SPEC.md 12.5): genau eine
// WireGuard-Verbindung zu einem kommerziellen Anbieter, die der Betreiber als
// Text einfügt. Der Text wird streng gelesen und nie als Shell- oder
// wg-quick-Datei ausgeführt; gespeichert werden nur die geprüften Werte.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Feste Namen des Anbieter-Pfads.
const (
	// AnbSchnittstelle ist die WireGuard-Schnittstelle zum Anbieter.
	AnbSchnittstelle = "wg-fw-anb"
	// AnbTabelle ist die Routingtabelle der Anbieter-Geräte; sie kennt nur
	// die Standardroute über AnbSchnittstelle.
	AnbTabelle = 51821
	// AnbRegelPrio ist die Priorität der Routingregel je Quelladresse; mit
	// AnbRegelPrio+1 folgt für dieselbe Adresse „unreachable“.
	AnbRegelPrio = 9100
	// NftAnbTabelle ist die eigene nftables-Tabelle des Anbieter-Pfads.
	NftAnbTabelle = "familienwoelkchen-anbieter"
	NftAnb4       = "anb4"
	NftAnb6       = "anb6"
	// AnbKeepalive hält die Verbindung offen, wenn die Konfiguration nichts
	// vorgibt; so zeigt der letzte Handshake einen Ausfall zuverlässig an.
	AnbKeepalive = 25
	// MaxAnbieterText begrenzt den eingefügten Text.
	MaxAnbieterText = 8 << 10
	// einstAnbieter ist der Speicherort der Verbindung in setting.
	einstAnbieter = "anbieter.verbindung"
)

// Schlüsseldateien für wg (nur im Laufzeitverzeichnis, 0600).
var (
	AnbKeyPfad = RunDir + "/anbieter.key"
	AnbPSKPfad = RunDir + "/anbieter.psk"
)

// Anbieter ist eine geprüfte Anbieter-Verbindung. Privat und PSK verlassen
// den Adapter nie; Ansicht liefert die Angaben ohne Geheimnisse.
type Anbieter struct {
	Adresse4 netip.Addr `json:"adresse4"`
	Adresse6 netip.Addr `json:"adresse6,omitzero"`
	DNS4     netip.Addr `json:"dns4,omitzero"`
	DNS6     netip.Addr `json:"dns6,omitzero"`
	PeerPub  string     `json:"peer_pub"`
	Endpunkt string     `json:"endpunkt"`
	// Alle6 meldet AllowedIPs mit ::/0.
	Alle6     bool   `json:"alle6"`
	Keepalive int    `json:"keepalive"`
	Privat    string `json:"privat"`
	PSK       string `json:"psk,omitempty"`
	// Gespeichert ist der Zeitpunkt des Hinterlegens.
	Gespeichert int64 `json:"gespeichert"`
}

// AnbieterAnsicht sind die anzeigbaren Angaben einer Verbindung.
type AnbieterAnsicht struct {
	Adressen    []string `json:"adressen"`
	DNS         []string `json:"dns"`
	Endpunkt    string   `json:"endpunkt"`
	IPv6        bool     `json:"ipv6"`
	Gespeichert int64    `json:"gespeichert"`
	// Handshake ist der letzte Handshake (0: noch keiner).
	Handshake int64 `json:"handshake"`
	// Frei meldet den nachgewiesenen Pfad (Anbieter-Geräte freigegeben).
	Frei bool  `json:"frei"`
	RX   int64 `json:"rx,omitempty"`
	TX   int64 `json:"tx,omitempty"`
	// Fehler ist ein fester Text, warum der Pfad nicht nachgewiesen ist.
	Fehler string `json:"fehler,omitempty"`
}

// IPv6 meldet, ob IPv6 der Anbieter-Geräte über den Anbieter geht: Der
// Anbieter vergibt eine IPv6-Adresse und leitet ::/0, und der Server hat
// selbst einen IPv6-Ausgang (sonst sperrt die Firewall IPv6 im Tunnel).
func (a *Anbieter) IPv6(server bool) bool {
	return server && a.Adresse6.IsValid() && a.Alle6
}

// Quellen sind die Tunneladressen der Verbindung (Absender der DNS-Anfragen
// des Filters).
func (a *Anbieter) Quellen() []netip.Addr {
	out := []netip.Addr{a.Adresse4}
	if a.Adresse6.IsValid() {
		out = append(out, a.Adresse6)
	}
	return out
}

// unzulaessig erklärt Schlüssel, die der Server bewusst nicht übernimmt.
var unzulaessig = map[string]string{
	"postup":     "Befehle aus der Konfiguration führt der Server nie aus",
	"postdown":   "Befehle aus der Konfiguration führt der Server nie aus",
	"preup":      "Befehle aus der Konfiguration führt der Server nie aus",
	"predown":    "Befehle aus der Konfiguration führt der Server nie aus",
	"table":      "die Routingtabelle legt der Server selbst fest",
	"fwmark":     "Markierungen legt der Server selbst fest",
	"mtu":        "die MTU legt der Server passend zum Gerätetunnel fest",
	"listenport": "der Server wählt den eigenen Port selbst",
	"saveconfig": "der Server speichert die Konfiguration selbst",
}

// fehlerText ist ein Eingabefehler mit verständlicher Erklärung.
type fehlerText string

func (f fehlerText) Error() string { return string(f) }

func ff(format string, a ...any) error { return fehlerText(fmt.Sprintf(format, a...)) }

// ParseAnbieter liest eine WireGuard-Konfiguration eines Anbieters (SPEC.md
// 12.5). netz6 ist das IPv6-Gerätenetz; Adressen darin oder im IPv4-Netz der
// Geräte sind unzulässig, weil sie mit den eigenen Geräten kollidierten.
func ParseAnbieter(text string, netz6 netip.Prefix, serverPub string) (*Anbieter, error) {
	if len(text) > MaxAnbieterText {
		return nil, ff("Der Text ist zu lang; erwartet wird eine einzelne WireGuard-Konfiguration.")
	}
	a := &Anbieter{}
	abschnitt := ""
	zaehl := map[string]int{}
	gesehen := map[string]bool{}
	var adressen, dns, erlaubt []string
	for nr, zeile := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		z := strings.TrimSpace(zeile)
		if z == "" || strings.HasPrefix(z, "#") || strings.HasPrefix(z, ";") {
			continue
		}
		if strings.HasPrefix(z, "[") && strings.HasSuffix(z, "]") {
			abschnitt = strings.ToLower(strings.TrimSpace(z[1 : len(z)-1]))
			if abschnitt != "interface" && abschnitt != "peer" {
				return nil, ff("Zeile %d: Unbekannter Abschnitt %q. Erlaubt sind [Interface] und [Peer].", nr+1, z)
			}
			zaehl[abschnitt]++
			if zaehl[abschnitt] > 1 {
				if abschnitt == "peer" {
					return nil, ff("Die Konfiguration enthält mehr als einen [Peer]. Erlaubt ist genau eine Gegenstelle.")
				}
				return nil, ff("Die Konfiguration enthält mehr als einen Abschnitt [Interface].")
			}
			continue
		}
		k, v, ok := strings.Cut(z, "=")
		if !ok {
			return nil, ff("Zeile %d ist keine Zuweisung der Form „Name = Wert“.", nr+1)
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		if abschnitt == "" {
			return nil, ff("Zeile %d steht vor [Interface] oder [Peer].", nr+1)
		}
		if grund, ok := unzulaessig[k]; ok {
			return nil, ff("Zeile %d: %s wird nicht übernommen, denn %s. Bitte die Zeile löschen.", nr+1, strings.TrimSpace(strings.SplitN(z, "=", 2)[0]), grund)
		}
		schluessel := abschnitt + "." + k
		mehrfach := k == "address" || k == "dns" || k == "allowedips"
		if gesehen[schluessel] && !mehrfach {
			return nil, ff("Zeile %d: %s steht doppelt.", nr+1, strings.TrimSpace(strings.SplitN(z, "=", 2)[0]))
		}
		gesehen[schluessel] = true
		switch schluessel {
		case "interface.privatekey":
			k, err := ParseSchluessel(v)
			if err != nil {
				return nil, ff("PrivateKey ist kein gültiger WireGuard-Schlüssel.")
			}
			a.Privat = SchluesselText(k)
		case "interface.address":
			adressen = append(adressen, liste(v)...)
		case "interface.dns":
			dns = append(dns, liste(v)...)
		case "peer.publickey":
			k, err := ParseSchluessel(v)
			if err != nil {
				return nil, ff("PublicKey ist kein gültiger WireGuard-Schlüssel.")
			}
			a.PeerPub = SchluesselText(k)
		case "peer.presharedkey":
			k, err := ParseSchluessel(v)
			if err != nil {
				return nil, ff("PresharedKey ist kein gültiger WireGuard-Schlüssel.")
			}
			a.PSK = SchluesselText(k)
		case "peer.endpoint":
			if err := pruefeEndpunkt(v); err != nil {
				return nil, err
			}
			a.Endpunkt = v
		case "peer.allowedips":
			erlaubt = append(erlaubt, liste(v)...)
		case "peer.persistentkeepalive":
			if strings.EqualFold(v, "off") {
				a.Keepalive = 0
				break
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 65535 {
				return nil, ff("PersistentKeepalive muss eine Zahl von 0 bis 65535 sein.")
			}
			a.Keepalive = n
		default:
			return nil, ff("Zeile %d: %s ist in [%s] nicht vorgesehen. Bitte die Zeile löschen.", nr+1, strings.TrimSpace(strings.SplitN(z, "=", 2)[0]), map[string]string{"interface": "Interface", "peer": "Peer"}[abschnitt])
		}
	}
	if zaehl["interface"] != 1 || zaehl["peer"] != 1 {
		return nil, ff("Erwartet wird genau ein Abschnitt [Interface] und genau ein Abschnitt [Peer].")
	}
	for _, pflicht := range []struct{ k, name string }{{"interface.privatekey", "PrivateKey"}, {"interface.address", "Address"},
		{"interface.dns", "DNS"}, {"peer.publickey", "PublicKey"}, {"peer.endpoint", "Endpoint"}, {"peer.allowedips", "AllowedIPs"}} {
		if !gesehen[pflicht.k] {
			return nil, ff("%s fehlt in der Konfiguration.", pflicht.name)
		}
	}
	if a.Keepalive == 0 {
		a.Keepalive = AnbKeepalive
	}
	for _, s := range adressen {
		ip, err := adresseAus(s)
		if err != nil {
			return nil, ff("Address %q ist keine IP-Adresse.", s)
		}
		ziel := &a.Adresse4
		if ip.Is6() {
			ziel = &a.Adresse6
		}
		if ziel.IsValid() {
			return nil, ff("Address enthält mehr als eine Adresse je Adressfamilie; erlaubt sind eine IPv4- und höchstens eine IPv6-Adresse.")
		}
		*ziel = ip
	}
	if !a.Adresse4.IsValid() {
		return nil, ff("Address enthält keine IPv4-Adresse; sie ist nötig.")
	}
	for _, s := range dns {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return nil, ff("DNS %q ist keine IP-Adresse. Suchdomänen werden nicht übernommen; bitte nur die Serveradresse angeben.", s)
		}
		ip = ip.Unmap()
		ziel := &a.DNS4
		if ip.Is6() {
			ziel = &a.DNS6
		}
		if ziel.IsValid() {
			return nil, ff("DNS enthält mehr als einen Server je Adressfamilie; bitte nur einen angeben.")
		}
		*ziel = ip
	}
	if a.DNS6.IsValid() && !a.Adresse6.IsValid() {
		return nil, ff("Der IPv6-DNS-Server braucht eine IPv6-Adresse unter Address.")
	}
	alle4 := false
	for _, s := range erlaubt {
		p, err := netip.ParsePrefix(s)
		if err != nil || p.Bits() != 0 {
			return nil, ff("AllowedIPs darf nur 0.0.0.0/0 und ::/0 enthalten, weil der ganze Verkehr über den Anbieter gehen soll (gefunden: %q).", s)
		}
		if p.Addr().Is4() {
			alle4 = true
		} else {
			a.Alle6 = true
		}
	}
	if !alle4 {
		return nil, ff("AllowedIPs muss 0.0.0.0/0 enthalten.")
	}
	for _, ip := range []netip.Addr{a.Adresse4, a.Adresse6, a.DNS4, a.DNS6} {
		if ip.IsValid() && (Netz4.Contains(ip) || netz6.Contains(ip) || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast()) {
			return nil, ff("Die Adresse %s ist hier nicht nutzbar: Sie liegt im Netz der eigenen Geräte oder ist keine gewöhnliche Adresse.", ip)
		}
	}
	if a.PeerPub == serverPub || a.PeerPub == a.Privat {
		return nil, ff("PublicKey ist der falsche Schlüssel; erwartet wird der öffentliche Schlüssel des Anbieter-Servers.")
	}
	return a, nil
}

func liste(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func adresseAus(s string) (netip.Addr, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Addr().Unmap(), nil
	}
	ip, err := netip.ParseAddr(s)
	return ip.Unmap(), err
}

// pruefeEndpunkt prüft „Host:Port“; Host ist eine IP-Adresse oder ein Name.
func pruefeEndpunkt(v string) error {
	host, port, err := net.SplitHostPort(v)
	if err != nil {
		return ff("Endpoint %q hat nicht die Form Host:Port.", v)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return ff("Endpoint %q hat keinen gültigen Port.", v)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return nil
	}
	if !gueltigerName(host) {
		return ff("Endpoint %q enthält keinen gültigen Namen.", v)
	}
	return nil
}

func gueltigerName(h string) bool {
	h = strings.TrimSuffix(h, ".")
	if len(h) == 0 || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// EndpunktAufloesen liefert die Adresse des Endpunkts; ein Name wird über
// den lokalen Resolver aufgelöst (IPv4 bevorzugt, IPv6 nur mit IPv6-Ausgang).
func EndpunktAufloesen(ctx context.Context, endpunkt string, ipv6 bool, nachschlagen func(context.Context, string) ([]netip.Addr, error)) (netip.AddrPort, error) {
	host, port, err := net.SplitHostPort(endpunkt)
	if err != nil {
		return netip.AddrPort{}, err
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return netip.AddrPort{}, err
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return netip.AddrPortFrom(ip.Unmap(), uint16(n)), nil
	}
	if nachschlagen == nil {
		nachschlagen = func(ctx context.Context, h string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", h)
		}
	}
	ips, err := nachschlagen(ctx, host)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("Endpunkt nicht auflösbar: %w", err)
	}
	var v6 netip.Addr
	for _, ip := range ips {
		ip = ip.Unmap()
		if ip.Is4() {
			return netip.AddrPortFrom(ip, uint16(n)), nil
		}
		if !v6.IsValid() {
			v6 = ip
		}
	}
	if ipv6 && v6.IsValid() {
		return netip.AddrPortFrom(v6, uint16(n)), nil
	}
	return netip.AddrPort{}, errors.New("Endpunkt ohne nutzbare Adresse")
}

// AnbieterLesen liefert die hinterlegte Verbindung (nil: keine).
func (s *Store) AnbieterLesen(ctx context.Context) (*Anbieter, error) {
	v := s.Einstellung(ctx, einstAnbieter)
	if v == "" {
		return nil, nil
	}
	var a Anbieter
	if err := json.Unmarshal([]byte(v), &a); err != nil {
		return nil, errors.New("gespeicherte Anbieter-Verbindung unlesbar")
	}
	if _, err := ParseSchluessel(a.Privat); err != nil || !a.Adresse4.IsValid() || a.PeerPub == "" {
		return nil, errors.New("gespeicherte Anbieter-Verbindung unvollständig")
	}
	return &a, nil
}

// AnbieterSpeichern hinterlegt oder ersetzt die Verbindung.
func (s *Store) AnbieterSpeichern(ctx context.Context, a *Anbieter) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return s.SetzeEinstellung(ctx, einstAnbieter, string(b))
}

// AnbieterEntfernen löscht die Verbindung; Anbieter-Geräte bleiben gesperrt.
func (s *Store) AnbieterEntfernen(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, einstAnbieter)
	return err
}
