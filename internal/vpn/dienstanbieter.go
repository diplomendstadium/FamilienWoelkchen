package vpn

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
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
	// neuAufloesenAb: Ein Name als Endpunkt wird neu aufgelöst, wenn so
	// lange kein Handshake gelang (höchstens so oft).
	neuAufloesenAb = 5 * time.Minute
)

// ErrKeinAnbieter meldet einen Wechsel in den Modus anbieter ohne Verbindung.
var ErrKeinAnbieter = errors.New("keine Anbieter-Verbindung hinterlegt")

// AnbieterDNS übergibt dem DNS-Filter die Anbieter-Geräte und den DNS-Weg
// des Anbieters (Operation anbieter.setzen). Ohne DNS-Server antwortet der
// Filter diesen Geräten mit SERVFAIL.
type AnbieterDNS struct {
	Adressen []string `json:"adressen"`
	DNS4     string   `json:"dns4,omitempty"`
	DNS6     string   `json:"dns6,omitempty"`
	Quelle4  string   `json:"quelle4,omitempty"`
	Quelle6  string   `json:"quelle6,omitempty"`
}

func (d *Dienst) jetzt() time.Time { return d.S.Now() }

// anbieterLaden liest die gespeicherte Verbindung beim Start.
func (d *Dienst) anbieterLaden(ctx context.Context) {
	a, err := d.S.AnbieterLesen(ctx)
	d.anb, d.anbLadeFehler = a, ""
	if err != nil {
		d.Logf("Anbieter-Verbindung: %v", err)
		d.anbLadeFehler = "Die gespeicherte Anbieter-Verbindung ist unlesbar. Bitte die Konfiguration erneut einfügen."
	}
	d.anbSeit = d.jetzt()
}

// endpunkt liefert die Adresse des Endpunkts; ein Name wird bei Bedarf neu
// aufgelöst. Scheitert die Auflösung, bleibt die bisherige Adresse.
func (d *Dienst) endpunkt(ctx context.Context) (netip.AddrPort, error) {
	host, _, _ := net.SplitHostPort(d.anb.Endpunkt)
	_, keineIP := netip.ParseAddr(host)
	now := d.jetzt()
	alt := d.anbIst.Handshake == 0 || now.Sub(time.Unix(d.anbIst.Handshake, 0)) > 3*time.Minute
	if d.anbEP.IsValid() && (keineIP == nil || !alt || now.Sub(d.anbEPZeit) < neuAufloesenAb) {
		return d.anbEP, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ep, err := EndpunktAufloesen(cctx, d.anb.Endpunkt, d.K.IPv6, d.Nachschlagen)
	d.anbEPZeit = now
	if err != nil {
		if d.anbEP.IsValid() {
			return d.anbEP, nil
		}
		return ep, err
	}
	if d.anbEP.IsValid() && ep != d.anbEP {
		d.anbErzwingen = true
	}
	d.anbEP = ep
	return ep, nil
}

// anbieterAbgleich bringt den Anbieter-Pfad auf den Stand und entscheidet,
// ob Anbieter-Geräte freigegeben werden dürfen: nur mit hinterlegter
// Verbindung, im Kernel nachgewiesenem Pfad (Schnittstelle, Routen,
// Regelpaar je Adresse) und einem DNS-Filter, der die Geräte kennt. Die
// Tabelle NftAnbTabelle entsteht danach mit den Peer-Sets in einer
// Transaktion. Sonst bleiben Anbieter-Geräte gesperrt; nie stilles
// Umschalten auf direkten Verkehr (SPEC.md 12.5).
func (d *Dienst) anbieterAbgleich(ctx context.Context, alle []Geraet) (quellen []netip.Addr) {
	var geraete []netip.Addr
	for _, g := range alle {
		if g.Modus == ModusAnbieter && g.Widerrufen == 0 {
			geraete = append(geraete, Adresse4(g.Index), Adresse6(d.netz6, g.Index))
		}
	}
	soll := AnbieterSoll{Quellen: append([]netip.Addr(nil), geraete...)}
	fehler := ""
	if d.anb != nil {
		soll.IPv6 = d.anb.IPv6(d.K.IPv6)
		soll.Quellen = append(soll.Quellen, d.anb.Adresse4)
		if soll.IPv6 {
			soll.Quellen = append(soll.Quellen, d.anb.Adresse6)
		}
		if ep, err := d.endpunkt(ctx); err != nil {
			fehler = "Der Endpunkt des Anbieters lässt sich nicht auflösen."
		} else {
			soll.V, soll.Endpunkt, soll.Erzwingen = d.anb, ep, d.anbErzwingen
		}
	} else if d.anbLadeFehler != "" {
		fehler = d.anbLadeFehler
	}
	// Nichts eingerichtet und nichts zu tun: kein Kernelzugriff. Die
	// Meldung an den DNS-Filter folgt trotzdem; sie ersetzt dort auch eine
	// unlesbar gewordene Liste.
	if leer := d.anbSauber && soll.V == nil && len(soll.Quellen) == 0; leer {
		d.anbIst = AnbieterIst{}
	} else if ist, err := d.Sys.AnbieterAbgleichen(ctx, soll); err != nil {
		d.Logf("Anbieter-Pfad: %v", err)
		if fehler == "" {
			fehler = "Der Anbieter-Pfad ließ sich im System nicht einrichten."
		}
	} else {
		d.anbIst, d.anbErzwingen = ist, false
		d.anbSauber = soll.V == nil && len(soll.Quellen) == 0 && !ist.Link && len(ist.Regeln) == 0
		if soll.V != nil {
			if err := AnbieterNachweis(soll, ist); err != nil {
				d.Logf("Anbieter-Pfad nicht nachgewiesen: %v", err)
				fehler = "Der Anbieter-Pfad ist im System nicht vollständig eingerichtet."
			}
		}
	}
	dns := AnbieterDNS{Adressen: []string{}}
	for _, a := range geraete {
		dns.Adressen = append(dns.Adressen, a.String())
	}
	if soll.V != nil {
		if d.anb.DNS4.IsValid() {
			dns.DNS4, dns.Quelle4 = d.anb.DNS4.String(), d.anb.Adresse4.String()
		}
		if soll.IPv6 && d.anb.DNS6.IsValid() {
			dns.DNS6, dns.Quelle6 = d.anb.DNS6.String(), d.anb.Adresse6.String()
		}
		if dns.DNS4 == "" && dns.DNS6 == "" && fehler == "" {
			fehler = "Der DNS-Server des Anbieters ist nur über IPv6 erreichbar, der Server hat aber keinen IPv6-Ausgang."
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
	if !dnsOK && fehler == "" && soll.V != nil {
		fehler = "Der DNS-Filter hat die Anbieter-Geräte nicht übernommen."
	}
	d.anbFrei = soll.V != nil && fehler == "" && dnsOK
	d.anbFehler = fehler
	d.anbieterEreignis()
	if d.anb != nil {
		return d.anb.Quellen()
	}
	return nil
}

// anbieterEreignis meldet VPN_ANBIETER_GETRENNT, wenn trotz hinterlegter
// Verbindung seit einer Stunde kein Handshake gelang, und gibt es mit dem
// nächsten Handshake frei.
func (d *Dienst) anbieterEreignis() {
	if d.anb == nil {
		if d.anbGemeldet {
			d.Behoben("VPN_ANBIETER_GETRENNT", "")
			d.anbGemeldet = false
		}
		return
	}
	letzte := d.anbSeit
	if hs := time.Unix(d.anbIst.Handshake, 0); d.anbIst.Handshake > 0 && hs.After(letzte) {
		letzte = hs
	}
	alter := d.jetzt().Sub(letzte)
	switch {
	case alter > AnbieterMeldenAb && !d.anbGemeldet:
		d.Melde("VPN_ANBIETER_GETRENNT", "")
		d.anbGemeldet = true
	case alter <= AnbieterWarnenAb && d.anbGemeldet:
		d.Behoben("VPN_ANBIETER_GETRENNT", "")
		d.anbGemeldet = false
	}
}

func (d *Dienst) anbieterGeraeteAdressen(ctx context.Context) []netip.Addr {
	alle, err := d.S.Geraete(ctx)
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, g := range alle {
		if g.Modus == ModusAnbieter {
			out = append(out, Adresse4(g.Index), Adresse6(d.netz6, g.Index))
		}
	}
	return out
}

// AnbieterSetzen hinterlegt, ersetzt (a != nil) oder entfernt (a == nil)
// die Verbindung. Bestehende Verbindungen der Anbieter-Geräte werden
// getrennt: Sie liefen über die alte Tunneladresse.
func (d *Dienst) AnbieterSetzen(ctx context.Context, a *Anbieter) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.PlatteKritisch() {
		return lokalrpc.NeuerFehler("VPN_PLATTE", "Der Speicher ist fast voll; Änderungen sind gerade nicht möglich.")
	}
	if a != nil {
		a.Gespeichert = d.jetzt().Unix()
		if err := d.S.AnbieterSpeichern(ctx, a); err != nil {
			return err
		}
	} else if err := d.S.AnbieterEntfernen(ctx); err != nil {
		return err
	}
	d.anb, d.anbLadeFehler, d.anbEP, d.anbErzwingen = a, "", netip.AddrPort{}, true
	d.anbIst, d.anbSeit = AnbieterIst{}, d.jetzt()
	err := d.abgleichen(ctx)
	if t := d.anbieterGeraeteAdressen(ctx); len(t) > 0 {
		if e := d.Sys.VerbindungenTrennen(ctx, t); e != nil {
			d.Logf("Verbindungseinträge nicht vollständig entfernt: %v", e)
		}
	}
	return err
}

// anbieterAnsicht sind die anzeigbaren Angaben ohne Schlüssel.
func (d *Dienst) anbieterAnsicht() *AnbieterAnsicht {
	if d.anb == nil {
		return nil
	}
	a := &AnbieterAnsicht{Endpunkt: d.anb.Endpunkt, IPv6: d.anb.IPv6(d.K.IPv6), Gespeichert: d.anb.Gespeichert,
		Handshake: d.anbIst.Handshake, Frei: d.anbFrei, RX: d.anbIst.RX, TX: d.anbIst.TX, Fehler: d.anbFehler}
	for _, x := range d.anb.Quellen() {
		a.Adressen = append(a.Adressen, x.String())
	}
	for _, x := range []netip.Addr{d.anb.DNS4, d.anb.DNS6} {
		if x.IsValid() {
			a.DNS = append(a.DNS, x.String())
		}
	}
	return a
}

// anbieterOps sind die Operationen der Anbieter-Verbindung. Ersetzen und
// Entfernen verlangt die Oberfläche nur nach frischer Bestätigung.
func (d *Dienst) anbieterOps(ops map[string]lokalrpc.Op) {
	ops["anbieter.speichern"] = lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var e struct {
			Konfig string `json:"konfig"`
		}
		if err := strictjson.Decode(raw, MaxAnbieterText+1024, &e); err != nil {
			return nil, err
		}
		a, err := ParseAnbieter(e.Konfig, d.netz6, d.serverPub)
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
		if err := d.AnbieterSetzen(ctx, a); err != nil {
			return nil, err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.anbieterAnsicht(), nil
	}}
	ops["anbieter.entfernen"] = lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		if err := lokalrpc.Leer(raw); err != nil {
			return nil, err
		}
		return nil, d.AnbieterSetzen(ctx, nil)
	}}
}
