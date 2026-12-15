package vpn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Zeiten des Anbieter-Pfads (SPEC.md 12.5).
const (
	// AnbieterPruefFrist begrenzt die Prüfung beim Moduswechsel.
	AnbieterPruefFrist = 20 * time.Second
	// AnbieterWarnenAb: so alt darf der letzte Handshake sein, bevor die
	// Oberfläche warnt; AnbieterMeldenAb: dann entsteht ein Ereignis.
	AnbieterWarnenAb = 10 * time.Minute
	AnbieterMeldenAb = time.Hour
	// AnbieterGestoertAb: So lange ohne Handshake gilt eine Verbindung als
	// gestört; ihre Geräte weichen sofort auf eine funktionierende aus. Mit
	// einem Keepalive von höchstens AnbKeepalive Sekunden erneuert WireGuard
	// den Handshake etwa alle zwei Minuten.
	AnbieterGestoertAb = 3 * time.Minute
	// AnbieterWechselNach: Nach so langer Zuweisung erhält ein Gerät eine
	// andere zufällige Verbindung, sobald es ruht.
	AnbieterWechselNach = 2 * time.Hour
	// Ein Gerät ruht, wenn sein letzter Handshake älter als
	// AnbieterGestoertAb ist oder es in RuheFenster weniger als RuheBytes
	// übertragen hat. Ein Wechsel trennt bestehende Verbindungen; im Ruhezustand
	// bemerkt das niemand.
	RuheFenster = 5 * time.Minute
	RuheBytes   = 32 << 10
	// neuAufloesenAb: Ein Name als Endpunkt wird neu aufgelöst, wenn so
	// lange kein Handshake gelang (höchstens so oft).
	neuAufloesenAb = 5 * time.Minute
)

// ErrKeinAnbieter meldet einen Wechsel in den Modus anbieter ohne Verbindung.
var ErrKeinAnbieter = errors.New("keine Ausgangsverbindung hinterlegt")

// AnbieterWeg ist der DNS-Weg einer Verbindung: die ihr zugewiesenen Geräte,
// der DNS-Server des Anbieters und die Hilfsadresse, an die der DNS-Filter
// seine Anfragen bindet.
type AnbieterWeg struct {
	Nr       int      `json:"nr"`
	Adressen []string `json:"adressen"`
	DNS4     string   `json:"dns4,omitempty"`
	DNS6     string   `json:"dns6,omitempty"`
	Quelle4  string   `json:"quelle4,omitempty"`
	Quelle6  string   `json:"quelle6,omitempty"`
}

// AnbieterDNS übergibt dem DNS-Filter alle Anbieter-Geräte und die DNS-Wege
// der Verbindungen (Operation anbieter.setzen). Einem Gerät ohne Weg
// antwortet der Filter mit SERVFAIL.
type AnbieterDNS struct {
	Adressen []string      `json:"adressen"`
	Wege     []AnbieterWeg `json:"wege"`
}

// anbVerb ist der Zustand einer hinterlegten Verbindung im Dienst.
type anbVerb struct {
	v         *Anbieter
	ep        netip.AddrPort
	epZeit    time.Time
	erzwingen bool
	ist       AnbieterVerbIst
	// seit: hinterlegt oder Dienst gestartet (Schonfrist ohne Handshake).
	seit time.Time
	// frei: Pfad nachgewiesen und vom DNS-Filter übernommen.
	frei     bool
	fehler   string
	gemeldet bool
}

// anbZuweisung ist die Verbindung eines Geräts und seit wann es sie hat.
type anbZuweisung struct {
	nr   int
	seit time.Time
}

// verkehrsProbe ist die Summe der Zähler eines Geräts zu einem Zeitpunkt.
type verkehrsProbe struct {
	t     time.Time
	summe uint64
}

func (d *Dienst) jetzt() time.Time { return d.S.Now() }

// anbBereit legt die Zustandstabellen an, falls anbieterLaden nicht lief.
func (d *Dienst) anbBereit() {
	if d.anb == nil {
		d.anb = map[int]*anbVerb{}
	}
	if d.anbZuw == nil {
		d.anbZuw = map[string]anbZuweisung{}
	}
	if d.anbProben == nil {
		d.anbProben = map[string][]verkehrsProbe{}
	}
}

// anbieterLaden liest die gespeicherten Verbindungen beim Start und
// übernimmt die Zuweisungen der Geräte aus dem Kernel: Ein Neustart des
// Dienstes trennt so keine Verbindungen.
func (d *Dienst) anbieterLaden(ctx context.Context, netz6 netip.Prefix) {
	l, err := d.S.AnbieterLesen(ctx)
	d.anb, d.anbLadeFehler = map[int]*anbVerb{}, ""
	if err != nil {
		d.Logf("Ausgangsverbindungen: %v", err)
		d.anbLadeFehler = "Die gespeicherten Ausgangsverbindungen sind unlesbar. Bitte die Konfigurationen erneut einfügen."
	}
	for _, v := range l {
		d.anb[v.Nr] = &anbVerb{v: v, seit: d.jetzt()}
	}
	d.anbZuw, d.anbProben, d.anbUebernommen = map[string]anbZuweisung{}, map[string][]verkehrsProbe{}, nil
	if ist, err := d.Sys.AnbieterLesen(ctx, netz6); err == nil {
		d.anbUebernommen = ist.Regeln
	}
	d.speedLaden(ctx)
}

// endpunkt liefert die Adresse des Endpunkts; ein Name wird bei Bedarf neu
// aufgelöst. Scheitert die Auflösung, bleibt die bisherige Adresse.
func (d *Dienst) endpunkt(ctx context.Context, s *anbVerb) (netip.AddrPort, error) {
	host, _, _ := net.SplitHostPort(s.v.Endpunkt)
	_, keineIP := netip.ParseAddr(host)
	now := d.jetzt()
	alt := s.ist.Handshake == 0 || now.Sub(time.Unix(s.ist.Handshake, 0)) > AnbieterGestoertAb
	if s.ep.IsValid() && (keineIP == nil || !alt || now.Sub(s.epZeit) < neuAufloesenAb) {
		return s.ep, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ep, err := EndpunktAufloesen(cctx, s.v.Endpunkt, d.K.IPv6, d.Nachschlagen)
	s.epZeit = now
	if err != nil {
		if s.ep.IsValid() {
			return s.ep, nil
		}
		return ep, err
	}
	if s.ep.IsValid() && ep != s.ep {
		s.erzwingen = true
	}
	s.ep = ep
	return ep, nil
}

// handshakeFrisch meldet eine Verbindung, deren letzter Handshake höchstens
// AnbieterGestoertAb zurückliegt (ohne Handshake: Schonfrist ab seit).
func (d *Dienst) handshakeFrisch(s *anbVerb) bool {
	now := d.jetzt()
	if s.ist.Handshake > 0 {
		return now.Sub(time.Unix(s.ist.Handshake, 0)) <= AnbieterGestoertAb
	}
	return now.Sub(s.seit) < AnbieterGestoertAb
}

func (d *Dienst) gesund(s *anbVerb) bool { return s.frei && d.handshakeFrisch(s) }

// kandidaten sind die Verbindungen, aus denen zufällig gewählt wird: die
// gesunden, sonst die nachgewiesenen, sonst alle eingerichteten. Mit nurGesund
// nur die gesunden. ohne wird übergangen.
func (d *Dienst) kandidaten(ohne int, nurGesund bool) []int {
	var gesund, frei, alle []int
	for _, nr := range slices.Sorted(maps.Keys(d.anb)) {
		s := d.anb[nr]
		if nr == ohne || !s.ep.IsValid() {
			continue
		}
		alle = append(alle, nr)
		if s.frei {
			frei = append(frei, nr)
		}
		if d.gesund(s) {
			gesund = append(gesund, nr)
		}
	}
	// Bis zur nächsten Speedtest-Runde meiden neue Zuweisungen das
	// langsamste Fünftel, solange eine andere gesunde Verbindung bleibt.
	if schnell := slices.DeleteFunc(slices.Clone(gesund), d.langsam); len(schnell) > 0 {
		gesund = schnell
	}
	switch {
	case nurGesund || len(gesund) > 0:
		return gesund
	case len(frei) > 0:
		return frei
	}
	return alle
}

func (d *Dienst) zufall(n int) int {
	if d.Zufall != nil {
		return d.Zufall(n)
	}
	return rand.IntN(n)
}

// ruht meldet ein Gerät ohne nennenswerten Verkehr (RuheFenster, RuheBytes)
// und führt dafür die Verkehrsproben.
func (d *Dienst) ruht(g Geraet, peers map[string]PeerZaehler, now time.Time) bool {
	p, ok := peers[g.PublicKey]
	if !ok {
		delete(d.anbProben, g.ID)
		return true
	}
	l := append(d.anbProben[g.ID], verkehrsProbe{t: now, summe: p.RX + p.TX})
	// Nur die jüngste Probe, die mindestens RuheFenster alt ist, und alle
	// danach bleiben.
	alt := -1
	for i, x := range l {
		if now.Sub(x.t) >= RuheFenster {
			alt = i
		}
	}
	if alt > 0 {
		l = slices.Delete(l, 0, alt)
		alt = 0
	}
	d.anbProben[g.ID] = l
	if p.Handshake == 0 || now.Sub(time.Unix(p.Handshake, 0)) > AnbieterGestoertAb {
		return true
	}
	// Zähler neu (Peer neu eingetragen): zählt als Ruhe.
	return alt == 0 && (p.RX+p.TX < l[0].summe || p.RX+p.TX-l[0].summe < RuheBytes)
}

// zuweisen gibt jedem Anbieter-Gerät eine Verbindung (SPEC.md 12.5): neu
// eine zufällige, bei gestörter Verbindung sofort eine zufällige gesunde und
// nach AnbieterWechselNach im Ruhezustand eine andere zufällige gesunde. Es
// liefert die Adressen der Geräte, deren Verbindung wechselte.
func (d *Dienst) zuweisen(geraete []Geraet, peers map[string]PeerZaehler) (trennen []netip.Addr) {
	now := d.jetzt()
	waehle := func(l []int) int { return l[d.zufall(len(l))] }
	bleiben := map[string]bool{}
	for _, g := range geraete {
		bleiben[g.ID] = true
		a4 := Adresse4(g.Index)
		z, ok := d.anbZuw[g.ID]
		s := d.anb[z.nr]
		neu := z
		ruht := d.ruht(g, peers, now)
		switch {
		case !ok || s == nil || !s.ep.IsValid():
			neu = anbZuweisung{}
			if nr, da := d.anbUebernommen[a4]; da && !ok && d.anb[nr] != nil && d.anb[nr].ep.IsValid() {
				neu = anbZuweisung{nr: nr, seit: now}
			} else if k := d.kandidaten(0, false); len(k) > 0 {
				neu = anbZuweisung{nr: waehle(k), seit: now}
			}
		case !d.gesund(s):
			if k := d.kandidaten(z.nr, true); len(k) > 0 {
				neu = anbZuweisung{nr: waehle(k), seit: now}
			}
		case d.langsam(z.nr) && ruht:
			// Im langsamsten Fünftel: im Ruhezustand zu einer schnelleren.
			if k := slices.DeleteFunc(d.kandidaten(z.nr, true), d.langsam); len(k) > 0 {
				neu = anbZuweisung{nr: waehle(k), seit: now}
			}
		case now.Sub(z.seit) >= AnbieterWechselNach && ruht:
			if k := d.kandidaten(z.nr, true); len(k) > 0 {
				neu = anbZuweisung{nr: waehle(k), seit: now}
			}
		}
		if neu.nr == 0 {
			delete(d.anbZuw, g.ID)
		} else {
			d.anbZuw[g.ID] = neu
		}
		if ok && z.nr != neu.nr {
			trennen = append(trennen, a4, Adresse6(d.netz6, g.Index))
		}
	}
	for id := range d.anbZuw {
		if !bleiben[id] {
			delete(d.anbZuw, id)
		}
	}
	for id := range d.anbProben {
		if !bleiben[id] {
			delete(d.anbProben, id)
		}
	}
	d.anbUebernommen = nil
	return trennen
}

// anbieterAbgleich weist den Anbieter-Geräten ihre Verbindungen zu, bringt
// den Anbieter-Pfad auf den Stand und entscheidet je Verbindung, ob ihre
// Geräte freigegeben werden dürfen: nur mit im Kernel nachgewiesenem Pfad
// (Schnittstelle, Routen, Regelpaar je Adresse) und einem DNS-Filter, der
// die Geräte kennt. Die Tabelle NftAnbTabelle entsteht danach mit den
// Peer-Sets in einer Transaktion. Sonst bleiben die Geräte gesperrt; nie
// stilles Umschalten auf direkten Verkehr (SPEC.md 12.5). Geliefert werden die
// Hilfsadressen (für die Firewall) und die Adressen der Geräte mit neuer
// Verbindung.
func (d *Dienst) anbieterAbgleich(ctx context.Context, alle []Geraet, peers map[string]PeerZaehler) (quellen, trennen []netip.Addr) {
	d.anbBereit()
	var geraete []Geraet
	for _, g := range alle {
		if g.Modus == ModusAnbieter && g.Widerrufen == 0 {
			geraete = append(geraete, g)
		}
	}
	soll := AnbieterSoll{Verbindungen: map[int]AnbieterVerbSoll{}, Regeln: map[netip.Addr]int{}, Netz6: d.netz6}
	nrn := slices.Sorted(maps.Keys(d.anb))
	for _, nr := range nrn {
		s := d.anb[nr]
		s.fehler = ""
		ep, err := d.endpunkt(ctx, s)
		if err != nil {
			s.fehler = "Der Endpunkt des Anbieters lässt sich nicht auflösen."
			continue
		}
		ipv6 := s.v.IPv6(d.K.IPv6)
		soll.Verbindungen[nr] = AnbieterVerbSoll{V: s.v, Endpunkt: ep, IPv6: ipv6, Erzwingen: s.erzwingen}
		soll.Regeln[Hilfe4(nr)] = nr
		soll.Hilfe = append(soll.Hilfe, Hilfe4(nr))
		if ipv6 {
			soll.Regeln[Hilfe6(d.netz6, nr)] = nr
			soll.Hilfe = append(soll.Hilfe, Hilfe6(d.netz6, nr))
		}
	}
	trennen = d.zuweisen(geraete, peers)
	for _, g := range geraete {
		nr := d.anbZuw[g.ID].nr
		if _, ok := soll.Verbindungen[nr]; !ok {
			nr = 0
		}
		soll.Regeln[Adresse4(g.Index)], soll.Regeln[Adresse6(d.netz6, g.Index)] = nr, nr
	}
	// Nichts eingerichtet und nichts zu tun: kein Kernelzugriff. Die
	// Meldung an den DNS-Filter folgt trotzdem; sie ersetzt dort auch eine
	// unlesbar gewordene Liste.
	if leer := d.anbSauber && len(soll.Verbindungen) == 0 && len(soll.Regeln) == 0; !leer {
		ist, err := d.Sys.AnbieterAbgleichen(ctx, soll)
		if err != nil {
			d.Logf("Anbieter-Pfad: %v", err)
			for _, s := range d.anb {
				if s.fehler == "" {
					s.fehler = "Der Weg über den Ausgangs-Mixer ließ sich im System nicht einrichten."
				}
			}
		} else {
			d.anbSauber = len(soll.Verbindungen) == 0 && len(soll.Regeln) == 0 && len(ist.Verbindungen) == 0 &&
				len(ist.Regeln) == 0 && len(ist.Hilfe) == 0 && !ist.Alt
			for nr := range soll.Verbindungen {
				s := d.anb[nr]
				s.ist, s.erzwingen = ist.Verbindungen[nr], false
				if err := AnbieterNachweis(soll, ist, nr); err != nil {
					d.Logf("Anbieter-Pfad %d nicht nachgewiesen: %v", nr, err)
					s.fehler = "Der Weg über den Ausgangs-Mixer ist im System nicht vollständig eingerichtet."
				}
			}
		}
	}
	dns := AnbieterDNS{Adressen: []string{}, Wege: []AnbieterWeg{}}
	wege := map[int]int{}
	for _, nr := range nrn {
		vs, ok := soll.Verbindungen[nr]
		if !ok {
			continue
		}
		s, w := d.anb[nr], AnbieterWeg{Nr: nr, Adressen: []string{}}
		if s.v.DNS4.IsValid() {
			w.DNS4, w.Quelle4 = s.v.DNS4.String(), Hilfe4(nr).String()
		}
		if vs.IPv6 && s.v.DNS6.IsValid() {
			w.DNS6, w.Quelle6 = s.v.DNS6.String(), Hilfe6(d.netz6, nr).String()
		}
		if w.DNS4 == "" && w.DNS6 == "" && s.fehler == "" {
			s.fehler = "Der DNS-Server des Anbieters ist nur über IPv6 erreichbar, der Server hat aber keinen IPv6-Ausgang."
		}
		wege[nr] = len(dns.Wege)
		dns.Wege = append(dns.Wege, w)
	}
	for _, g := range geraete {
		a := []string{Adresse4(g.Index).String(), Adresse6(d.netz6, g.Index).String()}
		dns.Adressen = append(dns.Adressen, a...)
		if i, ok := wege[d.anbZuw[g.ID].nr]; ok {
			dns.Wege[i].Adressen = append(dns.Wege[i].Adressen, a...)
		}
	}
	dnsOK := false
	if d.DNSAnbieter != nil {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := d.DNSAnbieter(cctx, dns)
		cancel()
		if err != nil {
			d.Logf("DNS-Filter (Anbieter): %v", err)
		} else {
			dnsOK = true
		}
	}
	for _, nr := range nrn {
		s := d.anb[nr]
		_, eingerichtet := soll.Verbindungen[nr]
		if !dnsOK && s.fehler == "" {
			s.fehler = "Der DNS-Filter hat die Geräte des Ausgangs-Mixers nicht übernommen."
		}
		s.frei = eingerichtet && s.fehler == ""
		d.anbieterEreignis(nr, s)
	}
	return soll.Hilfe, trennen
}

// anbGeraetFrei meldet, ob ein Anbieter-Gerät freigegeben werden darf: Es
// hat eine Verbindung, und deren Pfad ist nachgewiesen.
func (d *Dienst) anbGeraetFrei(id string) bool {
	z, ok := d.anbZuw[id]
	s := d.anb[z.nr]
	return ok && s != nil && s.frei
}

// anbieterEreignis meldet VPN_ANBIETER_GETRENNT, wenn mit einer Verbindung
// seit einer Stunde kein Handshake gelang, und gibt es mit dem nächsten
// Handshake frei.
func (d *Dienst) anbieterEreignis(nr int, s *anbVerb) {
	letzte := s.seit
	if hs := time.Unix(s.ist.Handshake, 0); s.ist.Handshake > 0 && hs.After(letzte) {
		letzte = hs
	}
	alter := d.jetzt().Sub(letzte)
	switch {
	case alter > AnbieterMeldenAb && !s.gemeldet:
		d.Melde("VPN_ANBIETER_GETRENNT", strconv.Itoa(nr))
		s.gemeldet = true
	case alter <= AnbieterWarnenAb && s.gemeldet:
		d.Behoben("VPN_ANBIETER_GETRENNT", strconv.Itoa(nr))
		s.gemeldet = false
	}
}

// AnbieterSetzen hinterlegt eine neue Verbindung (nr 0), ersetzt eine
// (a != nil) oder entfernt sie (a == nil). Bestehende Verbindungen der ihr
// zugewiesenen Geräte werden getrennt: Sie liefen über den alten Tunnel.
// Geräte einer entfernten Verbindung erhalten sofort eine andere.
func (d *Dienst) AnbieterSetzen(ctx context.Context, nr int, a *Anbieter) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.PlatteKritisch() {
		return lokalrpc.NeuerFehler("VPN_PLATTE", "Der Speicher ist fast voll; Änderungen sind gerade nicht möglich.")
	}
	d.anbBereit()
	var l []*Anbieter
	for _, x := range slices.Sorted(maps.Keys(d.anb)) {
		l = append(l, d.anb[x].v)
	}
	if nr != 0 && d.anb[nr] == nil {
		return lokalrpc.NeuerFehler("VPN_ANBIETER_UNBEKANNT", "Diese Ausgangsverbindung gibt es nicht (mehr).")
	}
	if a != nil {
		if nr == 0 {
			if len(l) >= MaxAnbieter {
				return lokalrpc.NeuerFehler("VPN_ANBIETER_VOLL", fmt.Sprintf("Es sind bereits %d Ausgangsverbindungen hinterlegt. Ersetze oder entferne zuerst eine.", MaxAnbieter))
			}
			nr = freieAnbieterNr(l)
		}
		for _, x := range l {
			if x.Nr != nr && x.PeerPub == a.PeerPub && x.Endpunkt == a.Endpunkt && x.Privat == a.Privat {
				return eingabefehler(fmt.Sprintf("Diese Konfiguration ist bereits als Verbindung %d hinterlegt.", x.Nr))
			}
		}
		a.Nr, a.Gespeichert = nr, d.jetzt().Unix()
		l = slices.DeleteFunc(l, func(x *Anbieter) bool { return x.Nr == nr })
		l = append(l, a)
		sortiereAnbieter(l)
	} else {
		l = slices.DeleteFunc(l, func(x *Anbieter) bool { return x.Nr == nr })
	}
	if err := d.S.AnbieterSpeichern(ctx, l); err != nil {
		return err
	}
	var betroffen []netip.Addr
	if alle, err := d.S.Geraete(ctx); err == nil {
		for _, g := range alle {
			if z, ok := d.anbZuw[g.ID]; ok && z.nr == nr {
				betroffen = append(betroffen, Adresse4(g.Index), Adresse6(d.netz6, g.Index))
			}
		}
	}
	if alt := d.anb[nr]; alt != nil && alt.gemeldet {
		d.Behoben("VPN_ANBIETER_GETRENNT", strconv.Itoa(nr))
	}
	d.anbLadeFehler = ""
	if a != nil {
		d.anb[nr] = &anbVerb{v: a, seit: d.jetzt(), erzwingen: true}
	} else {
		delete(d.anb, nr)
	}
	d.speedVergessen(ctx, nr)
	err := d.abgleichen(ctx)
	if len(betroffen) > 0 {
		if e := d.Sys.VerbindungenTrennen(ctx, betroffen); e != nil {
			d.Logf("Verbindungseinträge nicht vollständig entfernt: %v", e)
		}
	}
	return err
}

// anbieterAnsichten sind die anzeigbaren Angaben ohne Schlüssel.
func (d *Dienst) anbieterAnsichten() []AnbieterAnsicht {
	zahl := map[int]int{}
	for _, z := range d.anbZuw {
		zahl[z.nr]++
	}
	out := []AnbieterAnsicht{}
	for _, nr := range slices.Sorted(maps.Keys(d.anb)) {
		s := d.anb[nr]
		a := AnbieterAnsicht{Nr: nr, Name: s.v.Name, Speed: d.speedAnsicht(nr), Endpunkt: s.v.Endpunkt, IPv6: s.v.IPv6(d.K.IPv6), Gespeichert: s.v.Gespeichert,
			Handshake: s.ist.Handshake, Frei: s.frei, Gestoert: !d.handshakeFrisch(s), RX: s.ist.RX, TX: s.ist.TX,
			Geraete: zahl[nr], Fehler: s.fehler}
		for _, x := range s.v.Tunneladressen() {
			a.Adressen = append(a.Adressen, x.String())
		}
		for _, x := range []netip.Addr{s.v.DNS4, s.v.DNS6} {
			if x.IsValid() {
				a.DNS = append(a.DNS, x.String())
			}
		}
		out = append(out, a)
	}
	return out
}

// anbieterOps sind die Operationen der Ausgangsverbindungen. Ersetzen und
// Entfernen verlangt die Oberfläche nur nach frischer Bestätigung.
func (d *Dienst) anbieterOps(ops map[string]lokalrpc.Op) {
	// anbieter.speichern hinterlegt eine neue Verbindung (nr fehlt) oder
	// ersetzt die Verbindung nr.
	ops["anbieter.speichern"] = lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var e struct {
			Konfig string `json:"konfig"`
			Nr     int    `json:"nr,omitempty"`
			Name   string `json:"name,omitempty"`
		}
		if err := strictjson.Decode(raw, MaxAnbieterText+1024, &e); err != nil {
			return nil, err
		}
		name, err := PruefeAnbieterName(e.Name)
		if err != nil {
			return nil, eingabefehler(err.Error())
		}
		if e.Nr < 0 || e.Nr > MaxAnbieter {
			return nil, eingabefehler("Die Nummer der Verbindung ist ungültig.")
		}
		a, err := ParseAnbieter(e.Konfig, d.netz6, d.serverPub)
		if err == nil {
			a.Name = name
		}
		if err != nil {
			var f fehlerText
			if errors.As(err, &f) {
				return nil, eingabefehler(string(f))
			}
			return nil, err
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err = EndpunktAufloesen(cctx, a.Endpunkt, d.K.IPv6, d.Nachschlagen)
		cancel()
		if err != nil {
			return nil, eingabefehler("Der Endpoint lässt sich nicht auflösen. Bitte prüfen, ob der Name stimmt, oder die IP-Adresse des Anbieter-Servers eintragen.")
		}
		if err := d.AnbieterSetzen(ctx, e.Nr, a); err != nil {
			return nil, err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.anbieterAnsichten(), nil
	}}
	// anbieter.benennen ändert nur den Namen einer Verbindung.
	ops["anbieter.benennen"] = lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var e struct {
			Nr   int    `json:"nr"`
			Name string `json:"name"`
		}
		if err := strictjson.Decode(raw, 1024, &e); err != nil {
			return nil, err
		}
		name, err := PruefeAnbieterName(e.Name)
		if err != nil {
			return nil, eingabefehler(err.Error())
		}
		return nil, d.AnbieterBenennen(ctx, e.Nr, name)
	}}
	ops["anbieter.entfernen"] = lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var e struct {
			Nr int `json:"nr"`
		}
		if err := strictjson.Decode(raw, 64, &e); err != nil {
			return nil, err
		}
		if e.Nr < 1 || e.Nr > MaxAnbieter {
			return nil, eingabefehler("Die Nummer der Verbindung ist ungültig.")
		}
		return nil, d.AnbieterSetzen(ctx, e.Nr, nil)
	}}
}

// AnbieterBenennen setzt den Namen einer Verbindung; Weg, Zuweisungen und
// Messungen bleiben.
func (d *Dienst) AnbieterBenennen(ctx context.Context, nr int, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.PlatteKritisch() {
		return lokalrpc.NeuerFehler("VPN_PLATTE", "Der Speicher ist fast voll; Änderungen sind gerade nicht möglich.")
	}
	d.anbBereit()
	s := d.anb[nr]
	if s == nil {
		return lokalrpc.NeuerFehler("VPN_ANBIETER_UNBEKANNT", "Diese Ausgangsverbindung gibt es nicht (mehr).")
	}
	var l []*Anbieter
	for _, x := range slices.Sorted(maps.Keys(d.anb)) {
		v := *d.anb[x].v
		if x == nr {
			v.Name = name
		}
		l = append(l, &v)
	}
	if err := d.S.AnbieterSpeichern(ctx, l); err != nil {
		return err
	}
	s.v.Name = name
	return nil
}
