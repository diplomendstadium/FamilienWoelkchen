package vpn

// Anbieter-Pfad im Kernel (SPEC.md 12.5): Schnittstelle wg-fw-anb,
// Routingtabelle AnbTabelle mit nur der Standardroute über diese
// Schnittstelle und je Quelladresse ein Regelpaar „lookup AnbTabelle“ und
// gleich danach „unreachable“. Fehlt die Route (Schnittstelle weg, Verbindung
// entfernt), greift die zweite Regel; die Hauptroute erreichen diese
// Adressen nie. Alles läuft im Hauptnamensraum mit CAP_NET_ADMIN; ein eigener
// Netz-Namensraum bräuchte CAP_SYS_ADMIN.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// AnbieterSoll ist der gewünschte Zustand des Anbieter-Pfads.
type AnbieterSoll struct {
	// V ist die Verbindung (nil: keine; die Schnittstelle wird entfernt).
	V        *Anbieter
	Endpunkt netip.AddrPort
	// IPv6 leitet IPv6 der Anbieter-Geräte über den Anbieter.
	IPv6 bool
	// Quellen sind die Adressen mit Regelpaar: Anbieter-Geräte und die
	// Tunneladressen der Verbindung.
	Quellen []netip.Addr
	// Erzwingen richtet die Schnittstelle neu ein (nach Ersetzen).
	Erzwingen bool
}

// AnbieterIst ist der gelesene Zustand im Kernel.
type AnbieterIst struct {
	Link      bool
	PeerPub   string
	Peers     int
	Endpunkt  string
	Handshake int64
	RX, TX    int64
	Adressen  []netip.Addr
	// Route4 und Route6: Standardroute über AnbSchnittstelle in AnbTabelle.
	Route4, Route6 bool
	// Regeln sind die Quellen mit vollständigem Regelpaar.
	Regeln []netip.Addr
}

// anbieterSchnittstelleOK prüft Schnittstelle, Gegenstelle, Adressen und
// Routen gegen den Sollzustand.
func anbieterSchnittstelleOK(soll AnbieterSoll, ist AnbieterIst) error {
	v := soll.V
	switch {
	case v == nil:
		return errors.New("keine Verbindung hinterlegt")
	case !ist.Link:
		return errors.New("Schnittstelle fehlt oder ist nicht aktiv")
	case ist.Peers != 1 || ist.PeerPub != v.PeerPub:
		return errors.New("Gegenstelle weicht ab")
	case !slices.Contains(ist.Adressen, v.Adresse4):
		return errors.New("IPv4-Tunneladresse fehlt")
	case soll.IPv6 && !slices.Contains(ist.Adressen, v.Adresse6):
		return errors.New("IPv6-Tunneladresse fehlt")
	case !ist.Route4:
		return errors.New("IPv4-Route fehlt")
	case ist.Route6 != soll.IPv6:
		return errors.New("IPv6-Route weicht ab")
	}
	return nil
}

// AnbieterNachweis prüft den vollständigen Pfad: Schnittstelle, Routen und
// das Regelpaar jeder Quelle. Erst danach stehen Anbieter-Geräte in den
// Peer-Sets der Firewall.
func AnbieterNachweis(soll AnbieterSoll, ist AnbieterIst) error {
	if err := anbieterSchnittstelleOK(soll, ist); err != nil {
		return err
	}
	for _, q := range soll.Quellen {
		if !slices.Contains(ist.Regeln, q) {
			return fmt.Errorf("Routingregel für %s fehlt", q)
		}
	}
	return nil
}

// AnbieterAbgleichen bringt Schnittstelle, Routen und Regeln auf den
// Sollzustand und liefert den danach gelesenen Zustand.
func (Linux) AnbieterAbgleichen(ctx context.Context, soll AnbieterSoll) (AnbieterIst, error) {
	ist, err := anbieterLesen(ctx)
	if err != nil {
		return ist, err
	}
	// Erst die Regeln: Neue Quellen erhalten zuerst „unreachable“, dann die
	// Tabelle; so gibt es keinen Augenblick mit Hauptroute.
	if err := regelnAbgleichen(ctx, soll.Quellen); err != nil {
		return ist, err
	}
	if soll.V == nil {
		if ist.Link {
			if _, err := lauf(ctx, "ip", "", "link", "del", "dev", AnbSchnittstelle); err != nil {
				return ist, err
			}
		}
		routenLeeren(ctx, 4)
		routenLeeren(ctx, 6)
	} else if soll.Erzwingen || anbieterSchnittstelleOK(soll, ist) != nil {
		if err := anbieterEinrichten(ctx, soll, ist); err != nil {
			return ist, err
		}
	}
	return anbieterLesen(ctx)
}

func routenLeeren(ctx context.Context, fam int) {
	sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-" + strconv.Itoa(fam), "route", "flush", "table", strconv.Itoa(AnbTabelle)}, Timeout: 10 * time.Second})
}

func anbieterEinrichten(ctx context.Context, soll AnbieterSoll, ist AnbieterIst) error {
	v := soll.V
	if !ist.Link {
		// Eine vorhandene, aber nicht aktive Schnittstelle bleibt bestehen.
		if r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-o", "link", "show", "dev", AnbSchnittstelle}, Timeout: 10 * time.Second}); err != nil {
			return err
		} else if r.ExitCode != 0 {
			if _, err := lauf(ctx, "ip", "", "link", "add", "dev", AnbSchnittstelle, "type", "wireguard"); err != nil {
				return err
			}
		}
	}
	// Schlüssel nur kurz als Datei im Laufzeitverzeichnis: wg liest sie von
	// dort, auf der Kommandozeile stünden sie in der Prozessliste.
	defer os.Remove(AnbKeyPfad)
	defer os.Remove(AnbPSKPfad)
	if _, err := sysx.WriteFileAtomic(AnbKeyPfad, []byte(v.Privat+"\n"), 0o600, os.Getuid(), os.Getgid()); err != nil {
		return err
	}
	psk := "/dev/null"
	if v.PSK != "" {
		if _, err := sysx.WriteFileAtomic(AnbPSKPfad, []byte(v.PSK+"\n"), 0o600, os.Getuid(), os.Getgid()); err != nil {
			return err
		}
		psk = AnbPSKPfad
	}
	if _, err := lauf(ctx, "wg", "", "set", AnbSchnittstelle, "private-key", AnbKeyPfad); err != nil {
		return err
	}
	if b, err := lauf(ctx, "wg", "", "show", AnbSchnittstelle, "peers"); err == nil {
		for _, p := range strings.Fields(string(b)) {
			if p != v.PeerPub {
				if _, err := lauf(ctx, "wg", "", "set", AnbSchnittstelle, "peer", p, "remove"); err != nil {
					return err
				}
			}
		}
	}
	erlaubt := "0.0.0.0/0"
	if soll.IPv6 {
		erlaubt += ",::/0"
	}
	if _, err := lauf(ctx, "wg", "", "set", AnbSchnittstelle, "peer", v.PeerPub, "endpoint", soll.Endpunkt.String(),
		"allowed-ips", erlaubt, "persistent-keepalive", strconv.Itoa(v.Keepalive), "preshared-key", psk); err != nil {
		return err
	}
	if _, err := lauf(ctx, "ip", "", "link", "set", "dev", AnbSchnittstelle, "mtu", strconv.Itoa(MTU)); err != nil {
		return err
	}
	soll4 := netip.PrefixFrom(v.Adresse4, 32)
	if _, err := lauf(ctx, "ip", "", "address", "replace", soll4.String(), "dev", AnbSchnittstelle); err != nil {
		return err
	}
	gewollt := []netip.Addr{v.Adresse4}
	if soll.IPv6 {
		if _, err := lauf(ctx, "ip", "", "-6", "address", "replace", netip.PrefixFrom(v.Adresse6, 128).String(), "dev", AnbSchnittstelle, "nodad"); err != nil {
			return err
		}
		gewollt = append(gewollt, v.Adresse6)
	}
	if b, err := lauf(ctx, "ip", "", "-j", "address", "show", "dev", AnbSchnittstelle); err == nil {
		for _, p := range adressenAus(b) {
			if !slices.Contains(gewollt, p.Addr()) && !p.Addr().IsLinkLocalUnicast() {
				if _, err := lauf(ctx, "ip", "", "address", "del", p.String(), "dev", AnbSchnittstelle); err != nil {
					return err
				}
			}
		}
	}
	if _, err := lauf(ctx, "ip", "", "link", "set", "dev", AnbSchnittstelle, "up"); err != nil {
		return err
	}
	if _, err := lauf(ctx, "ip", "", "route", "replace", "default", "dev", AnbSchnittstelle, "table", strconv.Itoa(AnbTabelle)); err != nil {
		return err
	}
	if soll.IPv6 {
		_, err := lauf(ctx, "ip", "", "-6", "route", "replace", "default", "dev", AnbSchnittstelle, "table", strconv.Itoa(AnbTabelle))
		return err
	}
	routenLeeren(ctx, 6)
	return nil
}

// regel ist ein Eintrag aus „ip -j rule show“.
type regel struct {
	Prio   int    `json:"priority"`
	Src    string `json:"src"`
	SrcLen *int   `json:"srclen"`
	Table  string `json:"table"`
	Action string `json:"action"`
}

func regelnLesen(ctx context.Context, fam int) ([]regel, error) {
	b, err := lauf(ctx, "ip", "", "-j", "-"+strconv.Itoa(fam), "rule", "show")
	if err != nil {
		return nil, err
	}
	var r []regel
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("Routingregeln unlesbar: %w", err)
	}
	return r, nil
}

// regelPaare liefert die Quellen mit vollständigem Regelpaar und die
// Regeln in den eigenen Prioritäten, die nicht dazugehören.
func regelPaare(rs []regel) (paare []netip.Addr, fremd []regel) {
	tab, unr := map[netip.Addr]bool{}, map[netip.Addr]bool{}
	for _, r := range rs {
		if r.Prio != AnbRegelPrio && r.Prio != AnbRegelPrio+1 {
			continue
		}
		a, err := netip.ParseAddr(r.Src)
		if err != nil || r.SrcLen != nil {
			fremd = append(fremd, r)
			continue
		}
		switch {
		case r.Prio == AnbRegelPrio && r.Table == strconv.Itoa(AnbTabelle) && r.Action == "":
			tab[a] = true
		case r.Prio == AnbRegelPrio+1 && r.Action == "unreachable":
			unr[a] = true
		default:
			fremd = append(fremd, r)
		}
	}
	for a := range tab {
		if unr[a] {
			paare = append(paare, a)
		}
	}
	slices.SortFunc(paare, func(x, y netip.Addr) int { return x.Compare(y) })
	return paare, fremd
}

func regelnAbgleichen(ctx context.Context, quellen []netip.Addr) error {
	for _, fam := range []int{4, 6} {
		rs, err := regelnLesen(ctx, fam)
		if err != nil {
			return err
		}
		f := "-" + strconv.Itoa(fam)
		soll := map[netip.Addr]bool{}
		for _, q := range quellen {
			if q.Is4() == (fam == 4) {
				soll[q] = true
			}
		}
		_, fremd := regelPaare(rs)
		hatTab, hatUnr := map[netip.Addr]bool{}, map[netip.Addr]bool{}
		// Überzählige zuerst entfernen: die Tabellenregel vor „unreachable“.
		var weg []regel
		for _, r := range rs {
			if r.Prio != AnbRegelPrio && r.Prio != AnbRegelPrio+1 {
				continue
			}
			a, err := netip.ParseAddr(r.Src)
			if err != nil || r.SrcLen != nil || slices.ContainsFunc(fremd, func(x regel) bool { return x == r }) || !soll[a] {
				weg = append(weg, r)
				continue
			}
			if r.Prio == AnbRegelPrio {
				hatTab[a] = true
			} else {
				hatUnr[a] = true
			}
		}
		slices.SortStableFunc(weg, func(x, y regel) int { return x.Prio - y.Prio })
		for _, r := range weg {
			args := []string{f, "rule", "del", "priority", strconv.Itoa(r.Prio)}
			if r.Src != "" && r.Src != "all" {
				src := r.Src
				if r.SrcLen != nil {
					src += "/" + strconv.Itoa(*r.SrcLen)
				}
				args = append(args, "from", src)
			}
			if _, err := lauf(ctx, "ip", "", args...); err != nil {
				return err
			}
		}
		for q := range soll {
			if !hatUnr[q] {
				if _, err := lauf(ctx, "ip", "", f, "rule", "add", "from", q.String(), "unreachable", "priority", strconv.Itoa(AnbRegelPrio+1)); err != nil {
					return err
				}
			}
			if !hatTab[q] {
				if _, err := lauf(ctx, "ip", "", f, "rule", "add", "from", q.String(), "lookup", strconv.Itoa(AnbTabelle), "priority", strconv.Itoa(AnbRegelPrio)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func anbieterLesen(ctx context.Context) (AnbieterIst, error) {
	var ist AnbieterIst
	for _, fam := range []int{4, 6} {
		rs, err := regelnLesen(ctx, fam)
		if err != nil {
			return ist, err
		}
		p, _ := regelPaare(rs)
		ist.Regeln = append(ist.Regeln, p...)
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-j", "-" + strconv.Itoa(fam), "route", "show", "table", strconv.Itoa(AnbTabelle)}, Timeout: 10 * time.Second})
		if err != nil {
			return ist, err
		}
		// Exitcode ungleich null: Die Tabelle gibt es (noch) nicht.
		if r.ExitCode == 0 && standardRoute(r.Stdout) {
			if fam == 4 {
				ist.Route4 = true
			} else {
				ist.Route6 = true
			}
		}
	}
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-j", "link", "show", "dev", AnbSchnittstelle}, Timeout: 10 * time.Second})
	if err != nil {
		return ist, err
	}
	if r.ExitCode != 0 {
		return ist, nil
	}
	var links []struct {
		Flags []string `json:"flags"`
	}
	if json.Unmarshal(r.Stdout, &links) != nil || len(links) != 1 {
		return ist, errors.New("Schnittstelle unlesbar")
	}
	ist.Link = slices.Contains(links[0].Flags, "UP")
	b, err := lauf(ctx, "ip", "", "-j", "address", "show", "dev", AnbSchnittstelle)
	if err != nil {
		return ist, err
	}
	for _, p := range adressenAus(b) {
		ist.Adressen = append(ist.Adressen, p.Addr())
	}
	d, err := lauf(ctx, "wg", "", "show", AnbSchnittstelle, "dump")
	if err != nil {
		return ist, err
	}
	anbieterDump(d, &ist)
	return ist, nil
}

// anbieterDump liest Gegenstelle, Endpunkt, Handshake und Zähler aus
// „wg show dump“; Schlüsselspalten der Schnittstelle werden übergangen.
func anbieterDump(b []byte, ist *AnbieterIst) {
	zeilen := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	for _, z := range zeilen[min(1, len(zeilen)):] {
		f := strings.Split(z, "\t")
		if len(f) != 8 {
			continue
		}
		ist.Peers++
		ist.PeerPub = f[0]
		if f[2] != "(none)" {
			ist.Endpunkt = f[2]
		}
		ist.Handshake, _ = strconv.ParseInt(f[4], 10, 64)
		ist.RX, _ = strconv.ParseInt(f[5], 10, 64)
		ist.TX, _ = strconv.ParseInt(f[6], 10, 64)
	}
}

func standardRoute(b []byte) bool {
	var rs []struct {
		Dst string `json:"dst"`
		Dev string `json:"dev"`
	}
	if json.Unmarshal(b, &rs) != nil {
		return false
	}
	for _, r := range rs {
		if r.Dst == "default" && r.Dev == AnbSchnittstelle {
			return true
		}
	}
	return false
}

// adressenAus liefert alle Adressen aus „ip -j address show“.
func adressenAus(b []byte) []netip.Prefix {
	var links []struct {
		AddrInfo []struct {
			Local     string `json:"local"`
			Prefixlen int    `json:"prefixlen"`
		} `json:"addr_info"`
	}
	if json.Unmarshal(b, &links) != nil {
		return nil
	}
	var out []netip.Prefix
	for _, l := range links {
		for _, a := range l.AddrInfo {
			if ip, err := netip.ParseAddr(a.Local); err == nil {
				out = append(out, netip.PrefixFrom(ip, a.Prefixlen))
			}
		}
	}
	return out
}

// anbieterTabelleText ersetzt die eigene nftables-Tabelle atomar (in
// derselben Transaktion wie die Peer-Sets, SetsText). Sie greift nur in
// Weiterleitung und eigene Pakete über die Anbieter-Schnittstelle ein und
// verwirft nie etwas, das den SSH-Zugang betrifft: Eingehend sperrt sie nur
// neue Verbindungen über wg-fw-anb.
//
//   - Pakete der Anbieter-Geräte verlassen den Server nur über wg-fw-anb.
//   - Über wg-fw-anb gehen nur Pakete der Anbieter-Geräte (weitergeleitet)
//     und Pakete von den Tunneladressen der Verbindung (DNS-Filter).
//   - Antworten an Anbieter-Geräte kommen nur über wg-fw-anb.
func anbieterTabelleText(s Sets) string {
	var b strings.Builder
	t := NftAnbTabelle
	fmt.Fprintf(&b, "add table inet %s\ndelete table inet %s\ntable inet %s {\n", t, t, t)
	var q4, q6 []netip.Addr
	for _, a := range s.AnbQuellen {
		if a.Is4() {
			q4 = append(q4, a)
		} else {
			q6 = append(q6, a)
		}
	}
	for _, x := range []struct {
		name, typ string
		a         []netip.Addr
	}{{NftAnb4, "ipv4_addr", s.Anb4}, {NftAnb6, "ipv6_addr", s.Anb6}, {"quelle4", "ipv4_addr", q4}, {"quelle6", "ipv6_addr", q6}} {
		fmt.Fprintf(&b, "\tset %s { type %s;", x.name, x.typ)
		if len(x.a) > 0 {
			l := make([]string, len(x.a))
			for i, a := range x.a {
				l[i] = a.String()
			}
			fmt.Fprintf(&b, " elements = { %s };", strings.Join(l, ", "))
		}
		b.WriteString(" }\n")
	}
	wg, anb := Schnittstelle, AnbSchnittstelle
	fmt.Fprintf(&b, `	chain weiter {
		type filter hook forward priority filter - 1; policy accept;
		iifname "%[1]s" ip saddr @anb4 oifname != "%[2]s" reject with icmp type admin-prohibited
		iifname "%[1]s" ip6 saddr @anb6 oifname != "%[2]s" reject with icmpv6 type admin-prohibited
		iifname "%[2]s" oifname != "%[1]s" drop
		iifname "%[2]s" meta nfproto ipv4 ip daddr != @anb4 drop
		iifname "%[2]s" meta nfproto ipv6 ip6 daddr != @anb6 drop
		oifname "%[2]s" iifname != "%[1]s" drop
		oifname "%[2]s" meta nfproto ipv4 ip saddr != @anb4 drop
		oifname "%[2]s" meta nfproto ipv6 ip6 saddr != @anb6 drop
		oifname "%[1]s" ip daddr @anb4 iifname != "%[2]s" drop
		oifname "%[1]s" ip6 daddr @anb6 iifname != "%[2]s" drop
	}
	chain ein {
		type filter hook input priority filter - 1; policy accept;
		iifname "%[2]s" ct state != { established, related } drop
	}
	chain aus {
		type filter hook output priority filter - 1; policy accept;
		meta nfproto ipv4 ip saddr @quelle4 oifname != "%[2]s" reject
		meta nfproto ipv6 ip6 saddr @quelle6 oifname != "%[2]s" reject
		oifname "%[2]s" meta nfproto ipv4 ip saddr != @quelle4 reject
		oifname "%[2]s" meta nfproto ipv6 ip6 saddr != @quelle6 reject
	}
}
`, wg, anb)
	return b.String()
}
