package vpn

// Anbieter-Pfad im Kernel (SPEC.md 12.5): je Verbindung n die Schnittstelle
// wg-fw-anbN und die Routingtabelle AnbTabelle(n) mit nur der Standardroute
// über diese Schnittstelle. Jede Quelladresse (Anbieter-Gerät oder
// Hilfsadresse des DNS-Filters) hat ein Regelpaar: „lookup AnbTabelle(n)“
// ihrer Verbindung und gleich danach „unreachable“. Fehlt die Route
// (Schnittstelle weg, Verbindung entfernt) oder ist noch keine Verbindung
// zugewiesen, greift die zweite Regel; die Hauptroute erreichen diese Adressen
// nie. Alles läuft im Hauptnamensraum mit CAP_NET_ADMIN; ein eigener
// Netz-Namensraum bräuchte CAP_SYS_ADMIN.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// AnbieterVerbSoll ist der gewünschte Zustand einer Verbindung.
type AnbieterVerbSoll struct {
	V        *Anbieter
	Endpunkt netip.AddrPort
	// IPv6 leitet IPv6 der zugewiesenen Geräte über diese Verbindung.
	IPv6 bool
	// Erzwingen richtet die Schnittstelle neu ein (nach Ersetzen).
	Erzwingen bool
}

// AnbieterSoll ist der gewünschte Zustand des Anbieter-Pfads.
type AnbieterSoll struct {
	// Verbindungen nach Nummer; jede andere Anbieter-Schnittstelle wird
	// entfernt.
	Verbindungen map[int]AnbieterVerbSoll
	// Regeln ordnet jeder Quelladresse ihre Verbindung zu; 0 heißt nur
	// „unreachable“ (Anbieter-Gerät ohne Verbindung).
	Regeln map[netip.Addr]int
	// Hilfe sind die Hilfsadressen des DNS-Filters (auf lo); andere Adressen
	// aus den Hilfsnetzen werden dort entfernt.
	Hilfe []netip.Addr
	// Netz6 ist das Gerätenetz (bestimmt das IPv6-Hilfsnetz).
	Netz6 netip.Prefix
}

// AnbieterVerbIst ist der gelesene Zustand einer Verbindung.
type AnbieterVerbIst struct {
	Link      bool
	PeerPub   string
	Peers     int
	Endpunkt  string
	Handshake int64
	RX, TX    int64
	Adressen  []netip.Addr
	// Route4 und Route6: Standardroute über die Schnittstelle in deren Tabelle.
	Route4, Route6 bool
}

// AnbieterIst ist der gelesene Zustand im Kernel.
type AnbieterIst struct {
	// Verbindungen nach Nummer: jede vorhandene Anbieter-Schnittstelle.
	Verbindungen map[int]AnbieterVerbIst
	// Regeln sind die Quellen mit vollständigem Regelpaar und ihre
	// Verbindung (0: nur „unreachable“).
	Regeln map[netip.Addr]int
	// Hilfe sind die Adressen aus den Hilfsnetzen auf lo.
	Hilfe []netip.Addr
	// Alt meldet Reste aus v1.3 (Schnittstelle wg-fw-anb).
	Alt bool
}

// anbieterVerbOK prüft Schnittstelle, Gegenstelle, Adressen und Routen einer
// Verbindung gegen den Sollzustand.
func anbieterVerbOK(soll AnbieterVerbSoll, ist AnbieterVerbIst) error {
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

// AnbieterNachweis prüft den vollständigen Pfad der Verbindung nr:
// Schnittstelle, Routen, die Hilfsadressen auf lo und das Regelpaar jeder
// Quelle, die ihr zugeordnet ist. Erst danach stehen Geräte dieser
// Verbindung in den Peer-Sets der Firewall.
func AnbieterNachweis(soll AnbieterSoll, ist AnbieterIst, nr int) error {
	vs, ok := soll.Verbindungen[nr]
	if !ok {
		return errors.New("keine Verbindung hinterlegt")
	}
	if err := anbieterVerbOK(vs, ist.Verbindungen[nr]); err != nil {
		return err
	}
	for q, n := range soll.Regeln {
		if n != nr {
			continue
		}
		if m, ok := ist.Regeln[q]; !ok || m != nr {
			return fmt.Errorf("Routingregel für %s fehlt", q)
		}
		if (HilfeNetz4.Contains(q) || HilfeNetz6(soll.Netz6).Contains(q)) && !slices.Contains(ist.Hilfe, q) {
			return fmt.Errorf("Hilfsadresse %s fehlt", q)
		}
	}
	return nil
}

// AnbieterAbgleichen bringt Schnittstellen, Routen, Hilfsadressen und Regeln
// auf den Sollzustand und liefert den danach gelesenen Zustand.
func (Linux) AnbieterAbgleichen(ctx context.Context, soll AnbieterSoll) (AnbieterIst, error) {
	ist, err := anbieterLesen(ctx, soll.Netz6)
	if err != nil {
		return ist, err
	}
	// Erst die Regeln: Neue Quellen erhalten zuerst „unreachable“, dann die
	// Tabelle; ein Wechsel der Verbindung entfernt die alte Tabellenregel vor
	// der neuen. So gibt es keinen Augenblick mit Hauptroute.
	if err := regelnAbgleichen(ctx, soll.Regeln); err != nil {
		return ist, err
	}
	if err := hilfeAbgleichen(ctx, soll.Hilfe, ist.Hilfe); err != nil {
		return ist, err
	}
	if ist.Alt {
		if _, err := lauf(ctx, "ip", "", "link", "del", "dev", AltSchnittstelle); err != nil {
			return ist, err
		}
		tabelleLeeren(ctx, AltTabelle)
	}
	for nr := range ist.Verbindungen {
		if _, ok := soll.Verbindungen[nr]; !ok {
			if _, err := lauf(ctx, "ip", "", "link", "del", "dev", AnbSchnittstelle(nr)); err != nil {
				return ist, err
			}
		}
	}
	for nr := 1; nr <= MaxAnbieter; nr++ {
		vs, ok := soll.Verbindungen[nr]
		if !ok {
			if _, da := ist.Verbindungen[nr]; da {
				tabelleLeeren(ctx, AnbTabelle(nr))
			}
			continue
		}
		if vs.Erzwingen || anbieterVerbOK(vs, ist.Verbindungen[nr]) != nil {
			if err := anbieterEinrichten(ctx, nr, vs, ist.Verbindungen[nr]); err != nil {
				return ist, err
			}
		}
	}
	return anbieterLesen(ctx, soll.Netz6)
}

func tabelleLeeren(ctx context.Context, tabelle int) {
	for _, fam := range []string{"-4", "-6"} {
		sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{fam, "route", "flush", "table", strconv.Itoa(tabelle)}, Timeout: 10 * time.Second})
	}
}

func anbieterEinrichten(ctx context.Context, nr int, soll AnbieterVerbSoll, ist AnbieterVerbIst) error {
	v, dev, tab := soll.V, AnbSchnittstelle(nr), strconv.Itoa(AnbTabelle(nr))
	if !ist.Link {
		// Eine vorhandene, aber nicht aktive Schnittstelle bleibt bestehen.
		if r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-o", "link", "show", "dev", dev}, Timeout: 10 * time.Second}); err != nil {
			return err
		} else if r.ExitCode != 0 {
			if _, err := lauf(ctx, "ip", "", "link", "add", "dev", dev, "type", "wireguard"); err != nil {
				return err
			}
		}
	}
	// Schlüssel nur kurz als Datei im Laufzeitverzeichnis: wg liest sie von
	// dort, auf der Kommandozeile stünden sie in der Prozessliste.
	key, pskPfad := anbKeyPfad(nr), anbPSKPfad(nr)
	defer os.Remove(key)
	defer os.Remove(pskPfad)
	if _, err := sysx.WriteFileAtomic(key, []byte(v.Privat+"\n"), 0o600, os.Getuid(), os.Getgid()); err != nil {
		return err
	}
	psk := "/dev/null"
	if v.PSK != "" {
		if _, err := sysx.WriteFileAtomic(pskPfad, []byte(v.PSK+"\n"), 0o600, os.Getuid(), os.Getgid()); err != nil {
			return err
		}
		psk = pskPfad
	}
	if _, err := lauf(ctx, "wg", "", "set", dev, "private-key", key); err != nil {
		return err
	}
	if b, err := lauf(ctx, "wg", "", "show", dev, "peers"); err == nil {
		for _, p := range strings.Fields(string(b)) {
			if p != v.PeerPub {
				if _, err := lauf(ctx, "wg", "", "set", dev, "peer", p, "remove"); err != nil {
					return err
				}
			}
		}
	}
	erlaubt := "0.0.0.0/0"
	if soll.IPv6 {
		erlaubt += ",::/0"
	}
	if _, err := lauf(ctx, "wg", "", "set", dev, "peer", v.PeerPub, "endpoint", soll.Endpunkt.String(),
		"allowed-ips", erlaubt, "persistent-keepalive", strconv.Itoa(v.Keepalive), "preshared-key", psk); err != nil {
		return err
	}
	if _, err := lauf(ctx, "ip", "", "link", "set", "dev", dev, "mtu", strconv.Itoa(MTU)); err != nil {
		return err
	}
	if _, err := lauf(ctx, "ip", "", "address", "replace", netip.PrefixFrom(v.Adresse4, 32).String(), "dev", dev); err != nil {
		return err
	}
	gewollt := []netip.Addr{v.Adresse4}
	if soll.IPv6 {
		if _, err := lauf(ctx, "ip", "", "-6", "address", "replace", netip.PrefixFrom(v.Adresse6, 128).String(), "dev", dev, "nodad"); err != nil {
			return err
		}
		gewollt = append(gewollt, v.Adresse6)
	}
	if b, err := lauf(ctx, "ip", "", "-j", "address", "show", "dev", dev); err == nil {
		for _, p := range adressenAus(b) {
			if !slices.Contains(gewollt, p.Addr()) && !p.Addr().IsLinkLocalUnicast() {
				if _, err := lauf(ctx, "ip", "", "address", "del", p.String(), "dev", dev); err != nil {
					return err
				}
			}
		}
	}
	if _, err := lauf(ctx, "ip", "", "link", "set", "dev", dev, "up"); err != nil {
		return err
	}
	if _, err := lauf(ctx, "ip", "", "route", "replace", "default", "dev", dev, "table", tab); err != nil {
		return err
	}
	if soll.IPv6 {
		_, err := lauf(ctx, "ip", "", "-6", "route", "replace", "default", "dev", dev, "table", tab)
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-6", "route", "flush", "table", tab}, Timeout: 10 * time.Second})
	return nil
}

// hilfeAbgleichen setzt die Hilfsadressen des DNS-Filters auf lo und
// entfernt dort übrige Adressen aus den Hilfsnetzen.
func hilfeAbgleichen(ctx context.Context, soll, ist []netip.Addr) error {
	for _, a := range ist {
		if !slices.Contains(soll, a) {
			if _, err := lauf(ctx, "ip", "", "address", "del", netip.PrefixFrom(a, a.BitLen()).String(), "dev", "lo"); err != nil {
				return err
			}
		}
	}
	for _, a := range soll {
		if slices.Contains(ist, a) {
			continue
		}
		args := []string{"address", "replace", netip.PrefixFrom(a, a.BitLen()).String(), "dev", "lo"}
		if a.Is6() {
			args = append([]string{"-6"}, append(args, "nodad")...)
		}
		if _, err := lauf(ctx, "ip", "", args...); err != nil {
			return err
		}
	}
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

// regelPaare liefert die Quellen mit vollständigem Regelpaar und deren
// Verbindung (0: nur „unreachable“) sowie die Regeln in den eigenen
// Prioritäten, die nicht dazugehören (auch die Tabelle aus v1.3).
func regelPaare(rs []regel) (paare map[netip.Addr]int, fremd []regel) {
	tab, unr := map[netip.Addr]int{}, map[netip.Addr]bool{}
	for _, r := range rs {
		if r.Prio != AnbRegelPrio && r.Prio != AnbRegelPrio+1 {
			continue
		}
		a, err := netip.ParseAddr(r.Src)
		if err != nil || r.SrcLen != nil {
			fremd = append(fremd, r)
			continue
		}
		t, _ := strconv.Atoi(r.Table)
		nr, eigen := anbNrAusTabelle(t)
		switch {
		case r.Prio == AnbRegelPrio && eigen && r.Action == "":
			if _, doppelt := tab[a]; doppelt {
				fremd = append(fremd, r)
				continue
			}
			tab[a] = nr
		case r.Prio == AnbRegelPrio+1 && r.Action == "unreachable":
			unr[a] = true
		default:
			fremd = append(fremd, r)
		}
	}
	paare = map[netip.Addr]int{}
	for a := range unr {
		paare[a] = tab[a]
	}
	return paare, fremd
}

func regelLoeschen(ctx context.Context, f string, r regel) error {
	args := []string{f, "rule", "del", "priority", strconv.Itoa(r.Prio)}
	if r.Src != "" && r.Src != "all" {
		src := r.Src
		if r.SrcLen != nil {
			src += "/" + strconv.Itoa(*r.SrcLen)
		}
		args = append(args, "from", src)
	}
	if r.Table != "" && r.Action == "" {
		args = append(args, "lookup", r.Table)
	}
	_, err := lauf(ctx, "ip", "", args...)
	return err
}

func regelnAbgleichen(ctx context.Context, quellen map[netip.Addr]int) error {
	for _, fam := range []int{4, 6} {
		rs, err := regelnLesen(ctx, fam)
		if err != nil {
			return err
		}
		f := "-" + strconv.Itoa(fam)
		soll := map[netip.Addr]int{}
		for q, nr := range quellen {
			if q.Is4() == (fam == 4) {
				soll[q] = nr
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
			nr, gewollt := soll[a]
			if err != nil || r.SrcLen != nil || slices.ContainsFunc(fremd, func(x regel) bool { return x == r }) || !gewollt {
				weg = append(weg, r)
				continue
			}
			if r.Prio == AnbRegelPrio {
				if t, _ := strconv.Atoi(r.Table); t != AnbTabelle(nr) || nr == 0 {
					weg = append(weg, r) // Verbindung gewechselt
					continue
				}
				hatTab[a] = true
			} else {
				hatUnr[a] = true
			}
		}
		slices.SortStableFunc(weg, func(x, y regel) int { return x.Prio - y.Prio })
		for _, r := range weg {
			if err := regelLoeschen(ctx, f, r); err != nil {
				return err
			}
		}
		for _, q := range slices.SortedFunc(maps.Keys(soll), func(x, y netip.Addr) int { return x.Compare(y) }) {
			if !hatUnr[q] {
				if _, err := lauf(ctx, "ip", "", f, "rule", "add", "from", q.String(), "unreachable", "priority", strconv.Itoa(AnbRegelPrio+1)); err != nil {
					return err
				}
			}
			if nr := soll[q]; nr != 0 && !hatTab[q] {
				if _, err := lauf(ctx, "ip", "", f, "rule", "add", "from", q.String(), "lookup", strconv.Itoa(AnbTabelle(nr)), "priority", strconv.Itoa(AnbRegelPrio)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// AnbieterLesen liest den Zustand des Anbieter-Pfads aus dem Kernel (beim
// Start: die bestehenden Zuweisungen der Geräte übernehmen).
func (Linux) AnbieterLesen(ctx context.Context, netz6 netip.Prefix) (AnbieterIst, error) {
	return anbieterLesen(ctx, netz6)
}

func anbieterLesen(ctx context.Context, netz6 netip.Prefix) (AnbieterIst, error) {
	ist := AnbieterIst{Verbindungen: map[int]AnbieterVerbIst{}, Regeln: map[netip.Addr]int{}}
	for _, fam := range []int{4, 6} {
		rs, err := regelnLesen(ctx, fam)
		if err != nil {
			return ist, err
		}
		p, _ := regelPaare(rs)
		maps.Copy(ist.Regeln, p)
	}
	b, err := lauf(ctx, "ip", "", "-j", "address", "show", "dev", "lo")
	if err != nil {
		return ist, err
	}
	for _, p := range adressenAus(b) {
		if a := p.Addr(); HilfeNetz4.Contains(a) || (netz6.IsValid() && HilfeNetz6(netz6).Contains(a)) {
			ist.Hilfe = append(ist.Hilfe, a)
		}
	}
	b, err = lauf(ctx, "ip", "", "-j", "link", "show", "type", "wireguard")
	if err != nil {
		return ist, err
	}
	var links []struct {
		Name  string   `json:"ifname"`
		Flags []string `json:"flags"`
	}
	if json.Unmarshal(b, &links) != nil {
		return ist, errors.New("Schnittstellen unlesbar")
	}
	for _, l := range links {
		if l.Name == AltSchnittstelle {
			ist.Alt = true
			continue
		}
		nr, ok := anbNrAusSchnittstelle(l.Name)
		if !ok {
			continue
		}
		v, err := verbindungLesen(ctx, nr, slices.Contains(l.Flags, "UP"))
		if err != nil {
			return ist, err
		}
		ist.Verbindungen[nr] = v
	}
	return ist, nil
}

func verbindungLesen(ctx context.Context, nr int, up bool) (AnbieterVerbIst, error) {
	v := AnbieterVerbIst{Link: up}
	dev, tab := AnbSchnittstelle(nr), strconv.Itoa(AnbTabelle(nr))
	for _, fam := range []int{4, 6} {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-j", "-" + strconv.Itoa(fam), "route", "show", "table", tab}, Timeout: 10 * time.Second})
		if err != nil {
			return v, err
		}
		// Exitcode ungleich null: Die Tabelle gibt es (noch) nicht.
		if r.ExitCode == 0 && standardRoute(r.Stdout, dev) {
			if fam == 4 {
				v.Route4 = true
			} else {
				v.Route6 = true
			}
		}
	}
	b, err := lauf(ctx, "ip", "", "-j", "address", "show", "dev", dev)
	if err != nil {
		return v, err
	}
	for _, p := range adressenAus(b) {
		v.Adressen = append(v.Adressen, p.Addr())
	}
	d, err := lauf(ctx, "wg", "", "show", dev, "dump")
	if err != nil {
		return v, err
	}
	anbieterDump(d, &v)
	return v, nil
}

// anbieterDump liest Gegenstelle, Endpunkt, Handshake und Zähler aus
// „wg show dump“; Schlüsselspalten der Schnittstelle werden übergangen.
func anbieterDump(b []byte, ist *AnbieterVerbIst) {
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

func standardRoute(b []byte, dev string) bool {
	var rs []struct {
		Dst string `json:"dst"`
		Dev string `json:"dev"`
	}
	if json.Unmarshal(b, &rs) != nil {
		return false
	}
	for _, r := range rs {
		if r.Dst == "default" && r.Dev == dev {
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
// Weiterleitung, eigene Pakete über die Anbieter-Schnittstellen und deren
// Adressumsetzung ein und verwirft nie etwas, das den SSH-Zugang betrifft:
// Eingehend sperrt sie nur neue Verbindungen über Anbieter-Schnittstellen.
//
//   - Pakete der Anbieter-Geräte verlassen den Server nur über eine
//     Anbieter-Schnittstelle (welche, bestimmt die Routingregel des Geräts).
//   - Über Anbieter-Schnittstellen gehen nur Pakete der Anbieter-Geräte
//     (weitergeleitet) und Pakete von den Hilfsadressen (DNS-Filter); diese
//     erhalten beim Verlassen die Tunneladresse der Verbindung.
//   - Antworten an Anbieter-Geräte kommen nur über Anbieter-Schnittstellen.
//   - Der Anbieter soll Geräte nicht unterscheiden können: Kette „gleich“
//     vereinheitlicht alles, was Paketköpfe über das Gerät verraten (SPEC.md
//     12.5, „Ein Gerät nach außen“), und „nach“ vergibt zufällige Quellports.
//     „nach“ steht vor der Adressumsetzung der Firewall (srcnat), die sonst
//     die Quellports der Geräte beibehielte.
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
	wg, anb := Schnittstelle, anbPraefix+"*"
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
	chain gleich {
		type filter hook postrouting priority mangle; policy accept;
		oifname != "%[2]s" return
		ip ttl set 64
		ip dscp set cs0
		ip frag-off & 0x4000 == 0x4000 ip id set 0
		ip frag-off & 0x4000 == 0 ip id set numgen random mod 65536
		ip6 hoplimit set 64
		ip6 dscp set cs0
		ip6 flowlabel set 0
		tcp flags syn / syn,rst reset tcp option timestamp
	}
	chain nach {
		type nat hook postrouting priority srcnat - 1; policy accept;
		oifname "%[2]s" meta l4proto { tcp, udp } masquerade to :1024-65535 fully-random
		oifname "%[2]s" masquerade fully-random
	}
}
`, wg, anb)
	return b.String()
}
