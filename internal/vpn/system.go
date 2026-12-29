package vpn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// System kapselt die Eingriffe in Schnittstelle, Firewall-Sets und
// Verbindungsverfolgung (im Test ersetzbar). Alle Argumente stammen aus der
// eigenen Datenbank und sind geprüft; Namen von Schnittstelle, Tabelle und
// Sets sind fest.
type System interface {
	// SchnittstelleSichern legt die Schnittstelle bei Bedarf an und setzt
	// Schlüssel, Port, MTU und Serveradressen; neu meldet eine Neuanlage.
	SchnittstelleSichern(ctx context.Context, netz6 netip.Prefix) (neu bool, err error)
	Dump(ctx context.Context) ([]byte, error)
	// PeerSetzen setzt Adressen und Zusatzschlüssel (leer: keiner).
	PeerSetzen(ctx context.Context, pub, psk string, ips []netip.Prefix) error
	PeerEntfernen(ctx context.Context, pub string) error
	// SetsSetzen ersetzt die Peer-Sets der Firewall in einer Transaktion.
	SetsSetzen(ctx context.Context, s Sets) error
	// SetsLesen liest die Peer-Sets aus dem Kernel (Nachweis nach einem
	// Moduswechsel, SPEC.md 14).
	SetsLesen(ctx context.Context) (Sets, error)
	// VerbindungenTrennen entfernt Verbindungsverfolgungseinträge der Adressen.
	VerbindungenTrennen(ctx context.Context, adressen []netip.Addr) error
	// AnbieterAbgleichen bringt den Anbieter-Pfad (Schnittstelle, Routen,
	// Regeln) auf den Sollzustand und liest ihn danach (SPEC.md 12.5).
	AnbieterAbgleichen(ctx context.Context, soll AnbieterSoll) (AnbieterIst, error)
	// AnbieterLesen liest den Anbieter-Pfad (beim Start: Zuweisungen der
	// Geräte übernehmen).
	AnbieterLesen(ctx context.Context, netz6 netip.Prefix) (AnbieterIst, error)
}

// Linux ist das System mit ip, wg, nft und conntrack.
type Linux struct{}

// geraetPSKPfad: Datei für wg, nur während PeerSetzen (Abgleiche laufen nie gleichzeitig).
const geraetPSKPfad = RunDir + "/geraet.psk"

func lauf(ctx context.Context, prog string, stdin string, args ...string) ([]byte, error) {
	c := sysx.Cmd{Prog: prog, Args: args, Timeout: 20 * time.Second}
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	return sysx.Output(ctx, c)
}

func (Linux) SchnittstelleSichern(ctx context.Context, netz6 netip.Prefix) (bool, error) {
	neu := false
	if r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-o", "link", "show", "dev", Schnittstelle}, Timeout: 10 * time.Second}); err != nil {
		return false, err
	} else if r.ExitCode != 0 {
		if _, err := lauf(ctx, "ip", "", "link", "add", "dev", Schnittstelle, "type", "wireguard"); err != nil {
			return false, err
		}
		neu = true
	}
	if _, err := lauf(ctx, "wg", "", "set", Schnittstelle, "listen-port", fmt.Sprint(Port), "private-key", SchluesselP); err != nil {
		return neu, err
	}
	if _, err := lauf(ctx, "ip", "", "link", "set", "dev", Schnittstelle, "mtu", fmt.Sprint(MTU)); err != nil {
		return neu, err
	}
	if _, err := lauf(ctx, "ip", "", "address", "replace", netip.PrefixFrom(Server4(), Netz4.Bits()).String(), "dev", Schnittstelle); err != nil {
		return neu, err
	}
	// nodad: Die Adresse ist im Tunnel eindeutig; ohne Wartezeit kann der
	// DNS-Filter sofort darauf lauschen.
	if _, err := lauf(ctx, "ip", "", "-6", "address", "replace", netip.PrefixFrom(Server6(netz6), 64).String(), "dev", Schnittstelle, "nodad"); err != nil {
		return neu, err
	}
	// Nach Übernahme eines anderen ULA-Präfixes (Wiederherstellung) bleibt
	// sonst die alte Adresse bis zum Neustart an der Schnittstelle.
	if b, err := lauf(ctx, "ip", "", "-j", "-6", "address", "show", "dev", Schnittstelle, "scope", "global"); err == nil {
		for _, alt := range fremdeAdressen(b, netip.PrefixFrom(Server6(netz6), 64)) {
			lauf(ctx, "ip", "", "-6", "address", "del", alt, "dev", Schnittstelle)
		}
	}
	_, err := lauf(ctx, "ip", "", "link", "set", "dev", Schnittstelle, "up")
	return neu, err
}

// fremdeAdressen liefert die IPv6-Adressen aus „ip -j address show“, die
// nicht die eigene Serveradresse sind.
func fremdeAdressen(b []byte, eigen netip.Prefix) []string {
	var links []struct {
		AddrInfo []struct {
			Family    string `json:"family"`
			Local     string `json:"local"`
			Prefixlen int    `json:"prefixlen"`
		} `json:"addr_info"`
	}
	if json.Unmarshal(b, &links) != nil {
		return nil
	}
	var out []string
	for _, l := range links {
		for _, a := range l.AddrInfo {
			ip, err := netip.ParseAddr(a.Local)
			if a.Family != "inet6" || err != nil {
				continue
			}
			p := netip.PrefixFrom(ip, a.Prefixlen)
			if p != eigen {
				out = append(out, p.String())
			}
		}
	}
	return out
}

func (Linux) Dump(ctx context.Context) ([]byte, error) {
	return lauf(ctx, "wg", "", "show", Schnittstelle, "dump")
}

func (Linux) PeerSetzen(ctx context.Context, pub, psk string, ips []netip.Prefix) error {
	s := make([]string, len(ips))
	for i, p := range ips {
		s[i] = p.String()
	}
	// Den Zusatzschlüssel liest wg aus einer kurzlebigen Datei; auf der
	// Kommandozeile stünde er in der Prozessliste.
	pfad := "/dev/null"
	if psk != "" {
		pfad = geraetPSKPfad
		defer os.Remove(pfad)
		if _, err := sysx.WriteFileAtomic(pfad, []byte(psk+"\n"), 0o600, os.Getuid(), os.Getgid()); err != nil {
			return err
		}
	}
	_, err := lauf(ctx, "wg", "", "set", Schnittstelle, "peer", pub, "preshared-key", pfad, "allowed-ips", strings.Join(s, ","))
	return err
}

func (Linux) PeerEntfernen(ctx context.Context, pub string) error {
	_, err := lauf(ctx, "wg", "", "set", Schnittstelle, "peer", pub, "remove")
	return err
}

// Sets sind die Adressmengen der Firewall: Geräte im normalen Modus, davon
// die mit Ausnahme von den Torrent-Protokollregeln, und Geräte im Tor-Modus.
// Anbieter-Geräte stehen in V4/V6 und zugleich in Anb4/Anb6 der eigenen
// Tabelle NftAnbTabelle; AnbQuellen sind die Hilfsadressen des DNS-Filters
// (eine je Verbindung und Adressfamilie).
type Sets struct {
	V4, V6, Frei4, Frei6, Tor4, Tor6 []netip.Addr
	Anb4, Anb6, AnbQuellen           []netip.Addr
}

func (s *Sets) felder() []struct {
	set string
	a   *[]netip.Addr
} {
	return []struct {
		set string
		a   *[]netip.Addr
	}{{NftSet4, &s.V4}, {NftSet6, &s.V6}, {NftFrei4, &s.Frei4}, {NftFrei6, &s.Frei6}, {NftTor4, &s.Tor4}, {NftTor6, &s.Tor6}}
}

// Klasse liefert den Pfad einer Adresse: normal, tor, anbieter oder ""
// (gesperrt).
func (s Sets) Klasse(a netip.Addr) string {
	enthalten := func(l []netip.Addr) bool {
		for _, x := range l {
			if x == a {
				return true
			}
		}
		return false
	}
	switch {
	case (enthalten(s.V4) || enthalten(s.V6)) && (enthalten(s.Anb4) || enthalten(s.Anb6)):
		return ModusAnbieter
	case enthalten(s.V4) || enthalten(s.V6):
		return ModusNormal
	case enthalten(s.Tor4) || enthalten(s.Tor6):
		return ModusTor
	}
	return ""
}

// SetsText erzeugt die nft-Transaktion für die Sets; nft wendet sie atomar
// an. Sie ersetzt zugleich die Tabelle des Anbieter-Pfads: Lädt die Firewall
// neu (flush ruleset), fehlen beide, und Anbieter-Geräte erhalten ihre
// Freigabe nur zusammen mit dieser Tabelle zurück.
func SetsText(s Sets) string {
	var b strings.Builder
	b.WriteString(anbieterTabelleText(s))
	for _, x := range s.felder() {
		fmt.Fprintf(&b, "flush set inet %s %s\n", NftTabelle, x.set)
	}
	for _, y := range s.felder() {
		x := struct {
			set string
			a   []netip.Addr
		}{y.set, *y.a}
		if len(x.a) == 0 {
			continue
		}
		s := make([]string, len(x.a))
		for i, a := range x.a {
			s[i] = a.String()
		}
		fmt.Fprintf(&b, "add element inet %s %s { %s }\n", NftTabelle, x.set, strings.Join(s, ", "))
	}
	return b.String()
}

func (Linux) SetsSetzen(ctx context.Context, s Sets) error {
	_, err := lauf(ctx, "nft", SetsText(s), "-f", "-")
	return err
}

func (Linux) SetsLesen(ctx context.Context) (Sets, error) {
	var s Sets
	for _, x := range s.felder() {
		b, err := lauf(ctx, "nft", "", "-j", "list", "set", "inet", NftTabelle, x.set)
		if err != nil {
			return s, err
		}
		a, err := ParseSetJSON(b)
		if err != nil {
			return s, err
		}
		*x.a = a
	}
	for _, x := range []struct {
		set string
		a   *[]netip.Addr
	}{{NftAnb4, &s.Anb4}, {NftAnb6, &s.Anb6}} {
		b, err := lauf(ctx, "nft", "", "-j", "list", "set", "inet", NftAnbTabelle, x.set)
		if err != nil {
			return s, err
		}
		a, err := ParseSetJSON(b)
		if err != nil {
			return s, err
		}
		*x.a = a
	}
	return s, nil
}

// ParseSetJSON liest die Elemente aus „nft -j list set“.
func ParseSetJSON(b []byte) ([]netip.Addr, error) {
	var v struct {
		Nftables []struct {
			Set *struct {
				Elem []json.RawMessage `json:"elem"`
			} `json:"set"`
		} `json:"nftables"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, o := range v.Nftables {
		if o.Set == nil {
			continue
		}
		for _, e := range o.Set.Elem {
			var t string
			if json.Unmarshal(e, &t) != nil {
				return nil, fmt.Errorf("unerwartetes Set-Element %s", e)
			}
			a, err := netip.ParseAddr(t)
			if err != nil {
				return nil, err
			}
			out = append(out, a)
		}
	}
	return out, nil
}

func (Linux) VerbindungenTrennen(ctx context.Context, adressen []netip.Addr) error {
	for _, a := range adressen {
		for _, richtung := range []string{"-s", "-d"} {
			args := []string{"-D", richtung, a.String()}
			if a.Is6() {
				args = append([]string{"-f", "ipv6"}, args...)
			}
			// Exitcode 1 heißt: keine Einträge vorhanden.
			r, err := sysx.Run(ctx, sysx.Cmd{Prog: "conntrack", Args: args, Timeout: 10 * time.Second})
			if err != nil {
				return err
			}
			if r.ExitCode > 1 {
				return fmt.Errorf("conntrack endete mit Code %d", r.ExitCode)
			}
		}
	}
	return nil
}
