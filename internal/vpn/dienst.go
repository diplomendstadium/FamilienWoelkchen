package vpn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Takte des Dienstes (SPEC.md 12.1, 12.3): Ablauf und Widerruf wirken
// spätestens nach 60 Sekunden, hier nach höchstens 15; gemessen wird alle
// 60 Sekunden.
const (
	AbgleichTakt = 15 * time.Second
	MessTakt     = 60 * time.Second
	// MaxAblauf ist der späteste wählbare Ablauf.
	MaxAblauf = 5 * 365 * 24 * time.Hour
)

// Dienst ist der laufende VPN-Adapter.
type Dienst struct {
	K   Konfig
	S   *Store
	Sys System
	// Melde und Behoben geben Ereignisse an den Broker (Ausfall unkritisch).
	Melde   func(code, param string)
	Behoben func(code, param string)
	// PlatteKritisch meldet D4 (keine neue Persistenz, SPEC.md 19.2).
	PlatteKritisch func() bool
	// DNSZaehlerEntfernen entfernt die DNS-Zähler einer früheren Geräteadresse.
	DNSZaehlerEntfernen func(ctx context.Context, adressen []netip.Addr) error
	Logf                func(format string, args ...any)
	// SchluesselPfad ersetzt den Pfad des Serverschlüssels (nur Tests).
	SchluesselPfad string
	// TorGewaehlt meldet die Wahl des Tor-Modus (SPEC.md 3.3.1); ohne
	// Wahl bleiben Tor-Geräte gesperrt.
	TorGewaehlt func() bool
	// TorPruefen prüft den Tor-Pfad über den DNS-Filter (eine Auflösung
	// über Tors DNSPort); Voraussetzung für die Freigabe nach normal→tor.
	TorPruefen func(ctx context.Context) error
	// DNSAnbieter übergibt dem DNS-Filter Anbieter-Geräte und DNS-Wege der
	// Verbindungen (SPEC.md 12.5); ohne Erfolg bleiben Anbieter-Geräte
	// gesperrt.
	DNSAnbieter func(ctx context.Context, a AnbieterDNS) error
	// AnbieterPruefen prüft den Weg über die Verbindung nr (eine Auflösung
	// über deren DNS-Server durch den Tunnel); Voraussetzung für die Freigabe
	// nach einem Wechsel in den Modus anbieter.
	AnbieterPruefen func(ctx context.Context, nr int) error
	// Zufall liefert eine Zufallszahl in [0, n) für die Wahl der
	// Ausgangsverbindung (nil: math/rand/v2; Tests legen sie fest).
	Zufall func(n int) int
	// Nachschlagen löst einen Namen als Endpunkt auf (nil: lokaler Resolver).
	Nachschlagen func(ctx context.Context, host string) ([]netip.Addr, error)
	// Speedtest misst eine Ausgangsverbindung (nil: keine Speedtests;
	// im Betrieb die Funktion Speedtest, SPEC.md 12.5).
	Speedtest SpeedtestFunk
	// SpeedtestPause ersetzt die zufällige Pause von 60 bis 240 Minuten
	// durch eine feste (nur Testbuild im Labor, SPEC.md 22.4); 0 = Standard.
	SpeedtestPause time.Duration
	// Ausgang liest Boot-ID und gesendete Bytes der Ethernet-Schnittstellen
	// des Servers (nil: keine Messung; im Betrieb AusgangLinux, SPEC.md 12.3).
	Ausgang func(ctx context.Context) (boot string, bytes uint64, err error)

	mu        sync.Mutex
	netz6     netip.Prefix
	serverPub string
	fehler    bool
	// setsText ist der zuletzt geschriebene Stand der Firewall-Sets (Befund
	// F-10): Der Abgleich schreibt nur bei Änderung; SetsPruefen vergleicht
	// jede Minute mit dem Kernel, und SetsErneuern (nach dem Neuladen der
	// Firewall) leert ihn, damit der nächste Abgleich sofort schreibt.
	setsText string
	setsSoll Sets
	erneuern chan struct{}
	zuletzt  time.Time
	// klassen ist der zuletzt eingetragene Pfad je Adresse (normal/tor/anbieter).
	klassen map[netip.Addr]string

	// Anbieter-Pfad (SPEC.md 12.5): Verbindungen nach Nummer, Zuweisung je
	// Gerät, Verkehrsproben für den Ruhezustand und beim Start die aus dem
	// Kernel gelesenen Zuweisungen.
	anb            map[int]*anbVerb
	anbLadeFehler  string
	anbZuw         map[string]anbZuweisung
	anbProben      map[string][]verkehrsProbe
	anbUebernommen map[netip.Addr]int
	// anbSauber: Weder Schnittstelle noch Regeln vorhanden, nichts zu tun.
	anbSauber bool
	// Speedtests: gespeicherter Stand, nächste Runde, laufende Runde.
	speed         speedStand
	speedNaechste time.Time
	speedLaeuft   atomic.Bool
	// ausgangMonat ist der Monat, für den offene Verkehrswarnungen zuletzt
	// abgeglichen wurden (nur im Messtakt benutzt).
	ausgangMonat string
}

// Vorbereiten lädt oder erzeugt den Serverschlüssel und richtet die
// Schnittstelle ein. Abgelaufene Geräte werden vor der Freigabe entfernt,
// weil der Abgleich nur aktive Geräte einträgt (SPEC.md 12.1).
func (d *Dienst) Vorbereiten(ctx context.Context) error {
	if d.Logf == nil {
		d.Logf = log.Printf
	}
	for _, f := range []*func(string, string){&d.Melde, &d.Behoben} {
		if *f == nil {
			*f = func(string, string) {}
		}
	}
	if d.PlatteKritisch == nil {
		d.PlatteKritisch = func() bool { return false }
	}
	d.standardTor()
	n6, err := d.K.Netz6()
	if err != nil {
		return err
	}
	d.netz6 = n6
	d.anbieterLaden(ctx, n6)
	if d.SchluesselPfad == "" {
		d.SchluesselPfad = SchluesselP
	}
	pub, err := ServerSchluessel(d.SchluesselPfad)
	if err != nil {
		return err
	}
	d.serverPub = pub
	neu, err := d.Sys.SchnittstelleSichern(ctx, n6)
	if err != nil {
		return fmt.Errorf("WireGuard-Schnittstelle nicht einrichtbar: %w", err)
	}
	if neu {
		if err := d.S.NeueSchnittstelle(ctx); err != nil {
			return err
		}
	}
	// Der zuletzt eingetragene Pfad je Adresse steht im Kernel; ändert er
	// sich beim ersten Abgleich, werden bestehende Verbindungen getrennt.
	d.klassen = map[netip.Addr]string{}
	if ist, err := d.Sys.SetsLesen(ctx); err == nil {
		for _, a := range append(append(append([]netip.Addr{}, ist.V4...), ist.V6...), append(ist.Tor4, ist.Tor6...)...) {
			// Anbieter-Geräte stehen zugleich in V4/V6; Klasse erkennt sie.
			d.klassen[a] = ist.Klasse(a)
		}
	}
	return d.Abgleichen(ctx)
}

func (d *Dienst) torGewaehlt() bool { return d.TorGewaehlt != nil && d.TorGewaehlt() }

func (d *Dienst) standardTor() {
	if d.TorGewaehlt == nil {
		d.TorGewaehlt = func() bool { return false }
	}
	if d.TorPruefen == nil {
		d.TorPruefen = func(context.Context) error { return errors.New("Tor-Pfad nicht prüfbar") }
	}
}

// ServerSchluessel liest den privaten Serverschlüssel oder erzeugt ihn
// (0600, nur für das Dienstkonto) und liefert den öffentlichen.
func ServerSchluessel(pfad string) (string, error) {
	b, err := os.ReadFile(pfad)
	if errors.Is(err, os.ErrNotExist) {
		k, err := NeuerSchluessel()
		if err != nil {
			return "", err
		}
		b = []byte(SchluesselText(k) + "\n")
		if _, err := sysx.WriteFileAtomic(pfad, b, 0o600, os.Geteuid(), os.Getegid()); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	priv, err := ParseSchluessel(strings.TrimSpace(string(b)))
	if err != nil {
		return "", errors.New("Serverschlüssel unlesbar")
	}
	pub, err := Oeffentlich(priv)
	if err != nil {
		return "", err
	}
	return SchluesselText(pub), nil
}

func (d *Dienst) adressen(g Geraet) []netip.Prefix {
	return []netip.Prefix{netip.PrefixFrom(Adresse4(g.Index), 32), netip.PrefixFrom(Adresse6(d.netz6, g.Index), 128)}
}

// Abgleichen bringt Firewall-Sets und Schnittstelle auf den Stand der
// Datenbank. Reihenfolge: zuerst die Sets (gesperrte Adressen verlieren
// sofort jede Weiterleitung), dann die Peers, dann die Verbindungseinträge.
func (d *Dienst) Abgleichen(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	err := d.abgleichen(ctx)
	if err != nil {
		if !d.fehler {
			d.Melde("VPN_ABGLEICH_FEHLER", "")
		}
		d.fehler = true
		return err
	}
	if d.fehler {
		d.Behoben("VPN_ABGLEICH_FEHLER", "")
	}
	d.fehler = false
	return nil
}

func (d *Dienst) abgleichen(ctx context.Context) error {
	aktive, err := d.S.Aktive(ctx)
	if err != nil {
		return err
	}
	// Nach einer Wiederherstellung bleiben die wiederhergestellten Geräte
	// bis zur Freigabe durch den Betreiber gesperrt (SPEC.md 17.5).
	if p := d.S.LiesPruefung(ctx, d.K.ULA); p != nil {
		frei := aktive[:0]
		for _, g := range aktive {
			if g.Erstellt > p.Seit {
				frei = append(frei, g)
			}
		}
		aktive = frei
	}
	offen, err := d.S.OffeneUmschaltungen(ctx)
	if err != nil {
		return err
	}
	torGewaehlt := d.torGewaehlt()
	alle, err := d.S.Geraete(ctx)
	if err != nil {
		return err
	}
	dump, err := d.Sys.Dump(ctx)
	if err != nil {
		return err
	}
	_, ist, err := ParseDump(dump)
	if err != nil {
		return err
	}
	var sets Sets
	quellen, anbTrennen := d.anbieterAbgleich(ctx, alle, ist)
	sets.AnbQuellen = quellen
	soll := map[string]Geraet{}
	neueKlassen := map[netip.Addr]string{}
	for _, g := range aktive {
		soll[g.PublicKey] = g
		a4, a6 := Adresse4(g.Index), Adresse6(d.netz6, g.Index)
		switch {
		case offen[g.ID]:
			// Umschaltung offen: in keinem Set, also gesperrt (SPEC.md 14).
		case g.Modus == ModusTor:
			// Ohne gewählten Tor-Modus bleibt ein Tor-Gerät gesperrt; nie
			// stilles Umschalten auf direkten Verkehr (SPEC.md 3.3.1).
			if torGewaehlt {
				sets.Tor4, sets.Tor6 = append(sets.Tor4, a4), append(sets.Tor6, a6)
				neueKlassen[a4], neueKlassen[a6] = ModusTor, ModusTor
			}
		case g.Modus == ModusAnbieter:
			// Nur mit nachgewiesenem Pfad der zugewiesenen Verbindung; sonst
			// gesperrt, nie direkt (SPEC.md 12.5). Die Adressen stehen dann
			// zugleich in den Peer-Sets und in der Tabelle des Anbieter-Pfads.
			if d.anbGeraetFrei(g.ID) {
				sets.V4, sets.V6 = append(sets.V4, a4), append(sets.V6, a6)
				sets.Anb4, sets.Anb6 = append(sets.Anb4, a4), append(sets.Anb6, a6)
				neueKlassen[a4], neueKlassen[a6] = ModusAnbieter, ModusAnbieter
				if g.TorrentFrei {
					sets.Frei4, sets.Frei6 = append(sets.Frei4, a4), append(sets.Frei6, a6)
				}
			}
		default:
			sets.V4, sets.V6 = append(sets.V4, a4), append(sets.V6, a6)
			neueKlassen[a4], neueKlassen[a6] = ModusNormal, ModusNormal
			if g.TorrentFrei {
				sets.Frei4, sets.Frei6 = append(sets.Frei4, a4), append(sets.Frei6, a6)
			}
		}
	}
	if text := SetsText(sets); text != d.setsText {
		if err := d.Sys.SetsSetzen(ctx, sets); err != nil {
			d.setsText = ""
			return errors.Join(fmt.Errorf("Firewall-Sets: %w", err), d.peersSperren(ctx, soll, ist, neueKlassen, anbTrennen))
		}
		d.setsText, d.setsSoll = text, sets
	}
	// Wechselt eine Adresse den Pfad oder fällt sie heraus, werden ihre
	// bestehenden Verbindungen getrennt: Die Sets prüfen zwar jedes Paket,
	// aber Verbindungseinträge mit alter Umleitung (NAT) sollen nicht
	// weiterleben (SPEC.md 14).
	// Ein Wechsel der Ausgangsverbindung trennt ebenfalls: Die Einträge
	// tragen die Adressumsetzung des alten Tunnels.
	trennen := anbTrennen
	if d.klassen == nil {
		d.klassen = map[netip.Addr]string{}
	}
	for a, alt := range d.klassen {
		if alt != "" && neueKlassen[a] != alt {
			trennen = append(trennen, a)
		}
	}
	d.klassen = neueKlassen
	nachSchluessel := map[string]Geraet{}
	for _, g := range alle {
		nachSchluessel[g.PublicKey] = g
	}
	for pub, z := range ist {
		if _, ok := soll[pub]; ok {
			continue
		}
		if err := d.Sys.PeerEntfernen(ctx, pub); err != nil {
			return err
		}
		if g, ok := nachSchluessel[pub]; ok {
			d.S.ZaehlerVergessen(ctx, g.ID)
		}
		for _, ip := range z.AllowedIPs {
			if p, err := netip.ParsePrefix(ip); err == nil && p.IsSingleIP() {
				trennen = append(trennen, p.Addr())
			}
		}
	}
	for pub, g := range soll {
		want := d.adressen(g)
		if z, ok := ist[pub]; ok && gleicheIPs(z.AllowedIPs, want) && z.psk == g.psk {
			continue
		}
		if err := d.Sys.PeerSetzen(ctx, pub, g.psk, want); err != nil {
			return err
		}
	}
	if len(trennen) > 0 {
		sort.Slice(trennen, func(i, j int) bool { return trennen[i].Less(trennen[j]) })
		trennen = slices.Compact(trennen)
		if err := d.Sys.VerbindungenTrennen(ctx, trennen); err != nil {
			d.Logf("Verbindungseinträge nicht vollständig entfernt: %v", err)
		}
	}
	return nil
}

// peersSperren entzieht nach einem Fehler beim Schreiben der Sets allen Peers
// den Tunnel, deren Zugang sich ändern sollte: Die Firewall kennt noch den alten
// Stand, ein widerrufenes oder umgestelltes Gerät behielte sonst seinen alten
// Pfad (Audit v2.3, M-14). Unveränderte Geräte bleiben verbunden; nach einem
// Neustart ist der alte Stand unbekannt, dann trifft es alle. d.klassen
// bleibt, damit der nächste gelungene Abgleich die Verbindungen erneut trennt;
// er trägt auch die Peers wieder ein.
func (d *Dienst) peersSperren(ctx context.Context, soll map[string]Geraet, ist map[string]PeerZaehler, neu map[netip.Addr]string, wechsel []netip.Addr) error {
	var fehler []error
	trennen := slices.Clone(wechsel)
	for pub, z := range ist {
		if g, ok := soll[pub]; ok {
			a := Adresse4(g.Index)
			if d.klassen != nil && d.klassen[a] == neu[a] && !slices.Contains(wechsel, a) {
				continue
			}
		}
		if err := d.Sys.PeerEntfernen(ctx, pub); err != nil {
			fehler = append(fehler, err)
		}
		for _, ip := range z.AllowedIPs {
			if p, err := netip.ParsePrefix(ip); err == nil && p.IsSingleIP() {
				trennen = append(trennen, p.Addr())
			}
		}
	}
	if len(trennen) > 0 {
		sort.Slice(trennen, func(i, j int) bool { return trennen[i].Less(trennen[j]) })
		if err := d.Sys.VerbindungenTrennen(ctx, trennen); err != nil {
			fehler = append(fehler, err)
		}
	}
	return errors.Join(fehler...)
}

// TorPruefFrist begrenzt die Prüfung des Tor-Pfads beim Moduswechsel.
const TorPruefFrist = 20 * time.Second

// Fehler des Moduswechsels.
var (
	ErrTorAbgewaehlt = errors.New("Tor-Modus abgewählt")
	ErrAnbieterPfad  = errors.New("Anbieter-Pfad nicht nachgewiesen")
	ErrUmschaltung   = errors.New("Umschaltung nicht abgeschlossen")
)

// sollKlasse ist der Pfad, den der Abgleich für ein Gerät einträgt.
func (d *Dienst) sollKlasse(ctx context.Context, g Geraet) string {
	if g.Status(d.S.Now()) != StatusAktiv || d.S.UmschaltungOffen(ctx, g.ID) {
		return ""
	}
	if p := d.S.LiesPruefung(ctx, d.K.ULA); p != nil && g.Erstellt <= p.Seit {
		return ""
	}
	switch g.Modus {
	case ModusTor:
		if d.torGewaehlt() {
			return ModusTor
		}
		return ""
	case ModusAnbieter:
		if d.anbGeraetFrei(g.ID) {
			return ModusAnbieter
		}
		return ""
	}
	return ModusNormal
}

// Umschalten wechselt den Modus eines Geräts (SPEC.md 14): zuerst sperren
// (in keinem Set), bestehende Verbindungen trennen und die Sperre im Kernel
// nachweisen, beim Wechsel zu Tor den Tor-Pfad prüfen, dann freigeben und die
// Freigabe im Kernel nachweisen. Bei jedem Fehler bleibt das Gerät gesperrt;
// ein erneuter Aufruf setzt die Umschaltung fort.
func (d *Dienst) Umschalten(ctx context.Context, id, modus string) (Geraet, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	g, err := d.S.Geraet(ctx, id)
	if err != nil {
		return g, err
	}
	if g.Widerrufen != 0 {
		return g, errors.New("Ein widerrufenes Gerät kann nicht umgestellt werden.")
	}
	if modus == ModusTor && !d.torGewaehlt() {
		return g, ErrTorAbgewaehlt
	}
	if modus == ModusAnbieter && len(d.anb) == 0 {
		return g, ErrKeinAnbieter
	}
	if g.Modus == modus && !d.S.UmschaltungOffen(ctx, id) {
		return g, nil
	}
	if g, err = d.S.UmschaltungBeginnen(ctx, id, modus); err != nil {
		return g, err
	}
	adressen := []netip.Addr{Adresse4(g.Index), Adresse6(d.netz6, g.Index)}
	// Der Kernelstand dient gleich als Nachweis: erzwungen schreiben.
	d.setsText = ""
	if err := d.abgleichen(ctx); err != nil {
		return g, fmt.Errorf("%w: Sperre: %v", ErrUmschaltung, err)
	}
	if err := d.Sys.VerbindungenTrennen(ctx, adressen); err != nil {
		return g, fmt.Errorf("%w: Verbindungen: %v", ErrUmschaltung, err)
	}
	ist, err := d.Sys.SetsLesen(ctx)
	if err != nil {
		return g, fmt.Errorf("%w: Sets: %v", ErrUmschaltung, err)
	}
	for _, a := range adressen {
		if k := ist.Klasse(a); k != "" {
			return g, fmt.Errorf("%w: %s steht noch im Pfad %s", ErrUmschaltung, a, k)
		}
	}
	if modus == ModusTor {
		pctx, cancel := context.WithTimeout(ctx, TorPruefFrist)
		d.standardTor()
		err := d.TorPruefen(pctx)
		cancel()
		if err != nil {
			return g, fmt.Errorf("%w: Tor-Pfad: %v", ErrUmschaltung, err)
		}
	}
	if modus == ModusAnbieter {
		// Der Abgleich der Sperre hat dem Gerät eine Verbindung zugewiesen,
		// den Pfad eingerichtet und dem DNS-Filter das Gerät übergeben;
		// nachgewiesen wird er mit einer Auflösung über den DNS-Server der
		// Verbindung durch deren Tunnel.
		z, ok := d.anbZuw[id]
		if s := d.anb[z.nr]; !ok || s == nil {
			return g, fmt.Errorf("%w: %w: keine Verbindung zugewiesen", ErrUmschaltung, ErrAnbieterPfad)
		} else if !s.frei {
			return g, fmt.Errorf("%w: %w: Verbindung %d: %s", ErrUmschaltung, ErrAnbieterPfad, z.nr, s.fehler)
		}
		if d.AnbieterPruefen == nil {
			return g, fmt.Errorf("%w: %w: nicht prüfbar", ErrUmschaltung, ErrAnbieterPfad)
		}
		pctx, cancel := context.WithTimeout(ctx, AnbieterPruefFrist)
		err := d.AnbieterPruefen(pctx, z.nr)
		cancel()
		if err != nil {
			return g, fmt.Errorf("%w: %w: %v", ErrUmschaltung, ErrAnbieterPfad, err)
		}
	}
	if err := d.S.UmschaltungBeenden(ctx, id); err != nil {
		return g, err
	}
	d.setsText = ""
	if err := d.abgleichen(ctx); err != nil {
		return g, fmt.Errorf("Freigabe: %w", err)
	}
	soll := d.sollKlasse(ctx, g)
	if ist, err = d.Sys.SetsLesen(ctx); err != nil {
		return g, err
	}
	for _, a := range adressen {
		if k := ist.Klasse(a); k != soll {
			// Nicht im erwarteten Pfad: wieder sperren.
			d.S.UmschaltungBeginnen(ctx, id, modus)
			d.setsText = ""
			d.abgleichen(ctx)
			return g, fmt.Errorf("%w: %s im Pfad %q statt %q", ErrUmschaltung, a, k, soll)
		}
	}
	return d.S.Geraet(ctx, id)
}

func gleicheIPs(ist []string, soll []netip.Prefix) bool {
	if len(ist) != len(soll) {
		return false
	}
	a := append([]string(nil), ist...)
	b := make([]string, len(soll))
	for i, p := range soll {
		b[i] = p.String()
	}
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Messen liest die Zähler und speichert sie (nicht bei D4).
func (d *Dienst) Messen(ctx context.Context) error {
	dump, err := d.Sys.Dump(ctx)
	if err != nil {
		return err
	}
	_, peers, err := ParseDump(dump)
	if err != nil {
		return err
	}
	if d.PlatteKritisch() {
		return nil
	}
	if err := d.S.Messen(ctx, peers); err != nil {
		return err
	}
	d.ausgangMessen(ctx)
	d.mu.Lock()
	d.zuletzt = d.S.Now()
	d.mu.Unlock()
	return nil
}

// dnsBereinigen entfernt offene DNS-Zähler freigewordener Adressen.
func (d *Dienst) dnsBereinigen(ctx context.Context) {
	if d.DNSZaehlerEntfernen == nil {
		return
	}
	idx, err := d.S.OffeneDNSBereinigung(ctx)
	if err != nil {
		return
	}
	for _, i := range idx {
		if err := d.DNSZaehlerEntfernen(ctx, []netip.Addr{Adresse4(i), Adresse6(d.netz6, i)}); err != nil {
			return
		}
		d.S.DNSBereinigt(ctx, i)
	}
}

// SetsErneuern lässt den nächsten Abgleich die Sets sofort schreiben (nach
// dem Neuladen der Firewall, Operation „sets.erneuern“).
func (d *Dienst) SetsErneuern() {
	d.mu.Lock()
	d.setsText = ""
	if d.erneuern == nil {
		d.erneuern = make(chan struct{}, 1)
	}
	ch := d.erneuern
	d.mu.Unlock()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// SetsPruefen vergleicht den Kernelstand mit dem zuletzt geschriebenen und
// schreibt bei Abweichung sofort neu (etwa nach einem Neustart von
// nftables, der die Sets leert). Meldet, ob neu geschrieben wurde.
func (d *Dienst) SetsPruefen(ctx context.Context) (bool, error) {
	d.mu.Lock()
	text, soll := d.setsText, d.setsSoll
	d.mu.Unlock()
	if text == "" {
		return false, nil // der nächste Abgleich schreibt ohnehin
	}
	ist, err := d.Sys.SetsLesen(ctx)
	if err == nil && gleicheSets(ist, soll) {
		return false, nil
	}
	d.mu.Lock()
	if d.setsText == text {
		d.setsText = ""
	}
	d.mu.Unlock()
	return true, d.Abgleichen(ctx)
}

// gleicheSets vergleicht die Peer-Sets ohne Rücksicht auf die Reihenfolge.
func gleicheSets(a, b Sets) bool {
	fa, fb := a.felder(), b.felder()
	for i := range fa {
		x, y := *fa[i].a, *fb[i].a
		if len(x) != len(y) {
			return false
		}
		m := make(map[netip.Addr]bool, len(x))
		for _, v := range x {
			m[v] = true
		}
		for _, v := range y {
			if !m[v] {
				return false
			}
		}
	}
	return true
}

// Laufen führt die Takte aus, bis ctx endet.
func (d *Dienst) Laufen(ctx context.Context) {
	ab := time.NewTicker(AbgleichTakt)
	defer ab.Stop()
	d.mu.Lock()
	if d.erneuern == nil {
		d.erneuern = make(chan struct{}, 1)
	}
	erneuern := d.erneuern
	d.mu.Unlock()
	mess := time.NewTicker(MessTakt)
	defer mess.Stop()
	d.Messen(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-erneuern:
			if err := d.Abgleichen(ctx); err != nil {
				d.Logf("Abgleich fehlgeschlagen: %v", err)
			}
		case <-ab.C:
			if err := d.Abgleichen(ctx); err != nil {
				d.Logf("Abgleich fehlgeschlagen: %v", err)
			}
			// Speedtests laufen neben dem Abgleich; eine Runde dauert
			// bis zu einigen Minuten.
			if d.speedLaeuft.CompareAndSwap(false, true) {
				go func() {
					defer d.speedLaeuft.Store(false)
					d.SpeedtestRunde(ctx)
				}()
			}
		case <-mess.C:
			if err := d.Messen(ctx); err != nil {
				d.Logf("Messung fehlgeschlagen: %v", err)
			}
			if neu, err := d.SetsPruefen(ctx); neu {
				d.Logf("Firewall-Sets wichen vom Soll ab und wurden neu geschrieben (Fehler: %v)", err)
			}
			d.dnsBereinigen(ctx)
		}
	}
}

// Operationen des Sockets (SPEC.md 21.2: peers, traffic; Peer anlegen,
// widerrufen, befristen). Erlaubt sind die VPN-Oberfläche und root.

// GeraetAnsicht ist ein Gerät mit abgeleiteten Angaben für die Oberfläche.
type GeraetAnsicht struct {
	Geraet
	Status   string   `json:"status"`
	Adressen []string `json:"adressen"`
	RX24     int64    `json:"rx24"`
	TX24     int64    `json:"tx24"`
	RX14     int64    `json:"rx14"`
	TX14     int64    `json:"tx14"`
	// Gesperrt: aus einer Wiederherstellung, noch nicht freigegeben.
	Gesperrt bool `json:"gesperrt,omitempty"`
	// UmschaltungOffen: Moduswechsel nicht abgeschlossen, Gerät gesperrt.
	UmschaltungOffen bool `json:"umschaltung_offen,omitempty"`
	// TorGesperrt: Tor-Gerät bei abgewähltem Tor-Modus, gesperrt.
	TorGesperrt bool `json:"tor_gesperrt,omitempty"`
	// AnbieterGesperrt: Anbieter-Gerät ohne nachgewiesenen Anbieter-Pfad.
	AnbieterGesperrt bool `json:"anbieter_gesperrt,omitempty"`
	// AnbieterNr ist die zugewiesene Ausgangsverbindung (0: keine).
	AnbieterNr int `json:"anbieter_nr,omitempty"`
	// Online ist die Verbindungszeit der letzten 14 Tage (SPEC.md 12.3).
	Online Online `json:"online"`
}

// Uebersicht ist der Zustand des Adapters.
type Uebersicht struct {
	ServerPub   string `json:"server_pub"`
	Endpoint    string `json:"endpoint"`
	Netz4       string `json:"netz4"`
	Netz6       string `json:"netz6"`
	IPv6Ausgang bool   `json:"ipv6_ausgang"`
	Aktive      int    `json:"aktive"`
	// OhneQuantenschutz zählt aktive Geräte ohne Zusatzschlüssel (vor v2.10).
	OhneQuantenschutz int   `json:"ohne_quantenschutz"`
	Max               int   `json:"max"`
	LetzteMessung     int64 `json:"letzte_messung"`
	AbgleichOK        bool  `json:"abgleich_ok"`
	PlatteD4          bool  `json:"platte_d4"`
	// Pruefung ist der offene Prüfzustand nach einer Wiederherstellung.
	Pruefung *Pruefung `json:"pruefung,omitempty"`
	// TorGewaehlt ist die Wahl des Tor-Modus im Adminbereich.
	TorGewaehlt bool `json:"tor_gewaehlt"`
	// Anbieter sind die hinterlegten Ausgangsverbindungen ohne Schlüssel
	// (SPEC.md 12.5); AnbieterFehler meldet unlesbare gespeicherte.
	Anbieter       []AnbieterAnsicht `json:"anbieter"`
	AnbieterMax    int               `json:"anbieter_max"`
	AnbieterFehler string            `json:"anbieter_fehler,omitempty"`
	// Speedtest ist der Stand der Speedtests der Ausgangsverbindungen.
	Speedtest SpeedUebersicht `json:"speedtest"`
}

var erlaubt = []string{"fw-vpn", "root"}

func fachfehler(err error) error {
	switch {
	case errors.Is(err, ErrNichtDa):
		return lokalrpc.NeuerFehler("VPN_GERAET_UNBEKANNT", "Dieses Gerät gibt es nicht (mehr).")
	case errors.Is(err, ErrVoll):
		return lokalrpc.NeuerFehler("VPN_GERAETE_VOLL", fmt.Sprintf("Es sind bereits %d aktive Geräte eingerichtet. Widerrufe oder lösche zuerst ein Gerät.", MaxGeraete))
	case errors.Is(err, ErrSchluesselDa):
		return lokalrpc.NeuerFehler("VPN_SCHLUESSEL_VERGEBEN", "Dieser Schlüssel gehört schon zu einem Gerät. Erzeuge für jedes Gerät einen eigenen Schlüssel.")
	case errors.Is(err, ErrKeineAdressen):
		return lokalrpc.NeuerFehler("VPN_KEINE_ADRESSE", "Gerade ist keine Tunneladresse frei. Bitte in zehn Minuten erneut versuchen.")
	case errors.Is(err, ErrKeinAnbieter):
		return lokalrpc.NeuerFehler("VPN_KEIN_ANBIETER", "Es ist keine Ausgangsverbindung hinterlegt. Zuerst unter „VPN-Ausgangs-Mixer“ die Konfiguration eines VPN-Anbieters einfügen.")
	case errors.Is(err, ErrAnbieterPfad):
		return lokalrpc.NeuerFehler("VPN_UMSCHALTUNG", "Der Weg über den Ausgangs-Mixer ließ sich nicht nachweisen; das Gerät bleibt gesperrt, bis er funktioniert. Unter „VPN-Ausgangs-Mixer“ den Zustand der Ausgangsverbindungen ansehen und es in einer Minute erneut versuchen.")
	case errors.Is(err, ErrTorAbgewaehlt):
		return lokalrpc.NeuerFehler("VPN_TOR_ABGEWAEHLT", "Der Tor-Modus ist im Adminbereich abgewählt. Erst dort wieder wählen, dann das Gerät umstellen.")
	case errors.Is(err, ErrUmschaltung):
		return lokalrpc.NeuerFehler("VPN_UMSCHALTUNG", "Die Umstellung ist nicht abgeschlossen; das Gerät bleibt gesperrt, bis sie gelingt. Läuft Tor gerade erst an, in einer Minute erneut versuchen.")
	}
	return err
}

func eingabefehler(msg string) error { return lokalrpc.NeuerFehler("VPN_EINGABE", msg) }

func (d *Dienst) pruefeAblauf(ablauf int64) error {
	if ablauf == 0 {
		return nil
	}
	now := d.S.Now()
	if ablauf <= now.Unix() {
		return eingabefehler("Der Ablauf muss in der Zukunft liegen.")
	}
	if ablauf > now.Add(MaxAblauf).Unix() {
		return eingabefehler("Der Ablauf darf höchstens fünf Jahre in der Zukunft liegen.")
	}
	return nil
}

func (d *Dienst) ansicht(g Geraet, summen map[string][4]int64, online map[string]Online) GeraetAnsicht {
	v := summen[g.ID]
	a := GeraetAnsicht{Geraet: g, Status: g.Status(d.S.Now()),
		Adressen: []string{Adresse4(g.Index).String(), Adresse6(d.netz6, g.Index).String()},
		RX24:     v[0], TX24: v[1], RX14: v[2], TX14: v[3], Online: online[g.ID]}
	ctx := context.Background()
	if p := d.S.LiesPruefung(ctx, d.K.ULA); p != nil && a.Status == StatusAktiv && g.Erstellt <= p.Seit {
		a.Gesperrt = true
	}
	a.UmschaltungOffen = d.S.UmschaltungOffen(ctx, g.ID)
	a.TorGesperrt = g.Modus == ModusTor && !d.torGewaehlt()
	if g.Modus == ModusAnbieter {
		d.mu.Lock()
		a.AnbieterGesperrt = !d.anbGeraetFrei(g.ID)
		a.AnbieterNr = d.anbZuw[g.ID].nr
		d.mu.Unlock()
	}
	return a
}

func decodeID(raw json.RawMessage) (string, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := strictjson.Decode(raw, 128, &a); err != nil {
		return "", err
	}
	if !GueltigeID(a.ID) {
		return "", errors.New("strictjson: ID ungültig")
	}
	return a.ID, nil
}

// konfig liefert den Konfigurationstext eines Geräts ohne privaten Schlüssel.
// Den Zusatzschlüssel enthält er nur beim Einrichten (neu), später nicht mehr.
func (d *Dienst) konfig(g Geraet, neu bool) (map[string]string, error) {
	t, err := KonfigText(d.K, d.serverPub, g.psk, g.Name, g.Index, time.Unix(g.Erstellt, 0))
	if err != nil {
		return nil, err
	}
	if !neu && g.psk != "" {
		t = strings.Replace(t, "PresharedKey = "+g.psk, "# PresharedKey = (vorhanden, nur beim Einrichten angezeigt)", 1)
	}
	return map[string]string{"konfig": t, "dateiname": Dateiname(g.ID), "platzhalter": Platzhalter}, nil
}

// Ops liefert die Operationsliste.
func (d *Dienst) Ops() map[string]lokalrpc.Op {
	ops := map[string]lokalrpc.Op{
		// Nach dem Neuladen der Firewall (Installer als root): Sets sofort
		// neu schreiben, damit Geräte nicht bis zur Minutenprüfung fehlen.
		"sets.erneuern": {Erlaubt: []string{"root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			d.SetsErneuern()
			return nil, nil
		}},
		"status": {Erlaubt: append([]string{"fw-monitor"}, erlaubt...), Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			aktive, err := d.S.Aktive(ctx)
			if err != nil {
				return nil, err
			}
			ohne := 0
			for _, g := range aktive {
				if !g.Quantenschutz {
					ohne++
				}
			}
			d.mu.Lock()
			u := Uebersicht{OhneQuantenschutz: ohne, ServerPub: d.serverPub, Endpoint: fmt.Sprintf("vpn.%s:%d", d.K.Domain, Port), Netz4: Netz4.String(),
				Netz6: d.netz6.String(), IPv6Ausgang: d.K.IPv6, Aktive: len(aktive), Max: MaxGeraete,
				LetzteMessung: d.zuletzt.Unix(), AbgleichOK: !d.fehler, PlatteD4: d.PlatteKritisch(),
				Pruefung: d.S.LiesPruefung(ctx, d.K.ULA), TorGewaehlt: d.torGewaehlt(),
				Anbieter: d.anbieterAnsichten(), AnbieterMax: MaxAnbieter, AnbieterFehler: d.anbLadeFehler,
				Speedtest: d.speedUebersicht()}
			if d.zuletzt.IsZero() {
				u.LetzteMessung = 0
			}
			d.mu.Unlock()
			return u, nil
		}},
		"geraete": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			alle, err := d.S.Geraete(ctx)
			if err != nil {
				return nil, err
			}
			summen, err := d.S.Summen(ctx)
			if err != nil {
				return nil, err
			}
			online, err := d.S.OnlineZeiten(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]GeraetAnsicht, 0, len(alle))
			for _, g := range alle {
				out = append(out, d.ansicht(g, summen, online))
			}
			return out, nil
		}},
		"geraet": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			g, err := d.S.Geraet(ctx, id)
			if err != nil {
				return nil, fachfehler(err)
			}
			summen, err := d.S.Summen(ctx)
			if err != nil {
				return nil, err
			}
			v, err := d.S.Verkehr(ctx, id)
			if err != nil {
				return nil, err
			}
			online, err := d.S.OnlineZeiten(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"geraet": d.ansicht(g, summen, online), "verkehr": v}, nil
		}},
		// Ausgehender Verkehr des Servers im laufenden Monat und Warnschwelle
		// (SPEC.md 12.3).
		"ausgang": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			return d.S.AusgangStand(ctx), nil
		}},
		"ausgang.schwelle": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Zehntel int `json:"zehntel_tb"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			if d.PlatteKritisch() {
				return nil, eingabefehler("Die Festplatte ist fast voll; Einstellungen lassen sich gerade nicht speichern.")
			}
			if err := d.S.SetzeSchwelle(ctx, a.Zehntel); err != nil {
				if errors.Is(err, ErrSchwelle) {
					return nil, eingabefehler(err.Error())
				}
				return nil, err
			}
			return d.S.AusgangStand(ctx), nil
		}},
		// Anonyme Stundensummen aller Geräte für das 28-Tage-Schaubild der
		// VPN-Übersicht (SPEC.md 12.3).
		"verkehr.gesamt": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, _ json.RawMessage) (any, error) {
			return d.S.VerkehrGesamt(ctx)
		}},
		"konfig": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			g, err := d.S.Geraet(ctx, id)
			if err != nil {
				return nil, fachfehler(err)
			}
			return d.konfig(g, false)
		}},
		"anlegen": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Name      string `json:"name"`
				PublicKey string `json:"public_key"`
				Ablauf    int64  `json:"ablauf"`
				// Modus beim Anlegen (SPEC.md 12.1); leer heißt normal.
				Modus string `json:"modus,omitempty"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if a.Modus == "" {
				a.Modus = ModusNormal
			}
			if !gueltigerModus(a.Modus) {
				return nil, eingabefehler("Der Modus ist ungültig.")
			}
			if a.Modus == ModusTor && !d.torGewaehlt() {
				return nil, fachfehler(ErrTorAbgewaehlt)
			}
			d.mu.Lock()
			ohneAnbieter := len(d.anb) == 0
			d.mu.Unlock()
			if a.Modus == ModusAnbieter && ohneAnbieter {
				return nil, fachfehler(ErrKeinAnbieter)
			}
			name, err := PruefeName(a.Name)
			if err != nil {
				return nil, eingabefehler(err.Error())
			}
			k, err := ParseSchluessel(a.PublicKey)
			if err != nil {
				return nil, eingabefehler(err.Error())
			}
			if SchluesselText(k) == d.serverPub {
				return nil, eingabefehler("Das ist der Schlüssel des Servers, nicht der des Geräts.")
			}
			if err := d.pruefeAblauf(a.Ablauf); err != nil {
				return nil, err
			}
			g, err := d.S.AnlegenMitModus(ctx, name, SchluesselText(k), a.Ablauf, a.Modus)
			if err != nil {
				return nil, fachfehler(err)
			}
			pfadOffen := false
			if a.Modus != ModusNormal {
				// Freigabe erst nach nachgewiesenem Tor- oder Anbieter-Pfad,
				// wie beim Moduswechsel. Scheitert sie, bleibt das Gerät
				// gesperrt; die Konfiguration wird trotzdem ausgeliefert, weil
				// ein vom Server erzeugter Schlüssel sonst verloren wäre.
				if g2, err := d.Umschalten(ctx, g.ID, a.Modus); err != nil {
					d.Logf("Freigabe nach Anlage (%s): %v", a.Modus, err)
					pfadOffen = true
				} else {
					g = g2
				}
			} else if err := d.Abgleichen(ctx); err != nil {
				d.Logf("Abgleich nach Anlage: %v", err)
			}
			k2, err := d.konfig(g, true)
			if err != nil {
				return nil, err
			}
			return map[string]any{"geraet": d.ansicht(g, nil, nil), "konfig": k2["konfig"], "dateiname": k2["dateiname"], "platzhalter": Platzhalter,
				"tor_offen": pfadOffen && a.Modus == ModusTor, "anbieter_offen": pfadOffen && a.Modus == ModusAnbieter}, nil
		}},
		"widerrufen": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			g, err := d.S.Widerrufen(ctx, id)
			if err != nil {
				return nil, fachfehler(err)
			}
			if err := d.Abgleichen(ctx); err != nil {
				return nil, err
			}
			return d.ansicht(g, nil, nil), nil
		}},
		"loeschen": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			if _, err := d.S.Loeschen(ctx, id); err != nil {
				return nil, fachfehler(err)
			}
			if err := d.Abgleichen(ctx); err != nil {
				return nil, err
			}
			d.dnsBereinigen(ctx)
			return nil, nil
		}},
		"ablauf": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID     string `json:"id"`
				Ablauf int64  `json:"ablauf"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if !GueltigeID(a.ID) {
				return nil, errors.New("strictjson: ID ungültig")
			}
			if err := d.pruefeAblauf(a.Ablauf); err != nil {
				return nil, err
			}
			g, err := d.S.SetzeAblauf(ctx, a.ID, a.Ablauf)
			if err != nil {
				if errors.Is(err, ErrNichtDa) || errors.Is(err, ErrVoll) {
					return nil, fachfehler(err)
				}
				return nil, eingabefehler(err.Error())
			}
			if err := d.Abgleichen(ctx); err != nil {
				return nil, err
			}
			return d.ansicht(g, nil, nil), nil
		}},
		"umbenennen": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			if !GueltigeID(a.ID) {
				return nil, errors.New("strictjson: ID ungültig")
			}
			name, err := PruefeName(a.Name)
			if err != nil {
				return nil, eingabefehler(err.Error())
			}
			g, err := d.S.Umbenennen(ctx, a.ID, name)
			if err != nil {
				return nil, fachfehler(err)
			}
			return d.ansicht(g, nil, nil), nil
		}},
		"torrent": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID   string `json:"id"`
				Frei bool   `json:"frei"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if !GueltigeID(a.ID) {
				return nil, errors.New("strictjson: ID ungültig")
			}
			g, err := d.S.SetzeTorrentFrei(ctx, a.ID, a.Frei)
			if err != nil {
				return nil, fachfehler(err)
			}
			if err := d.Abgleichen(ctx); err != nil {
				return nil, err
			}
			return d.ansicht(g, nil, nil), nil
		}},
		// modus stellt ein Gerät auf normal, tor oder anbieter um (SPEC.md 12.5, 14).
		"modus": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID    string `json:"id"`
				Modus string `json:"modus"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if !GueltigeID(a.ID) || !gueltigerModus(a.Modus) {
				return nil, errors.New("strictjson: ID oder Modus ungültig")
			}
			g, err := d.Umschalten(ctx, a.ID, a.Modus)
			if err != nil {
				d.Logf("Moduswechsel: %v", err)
				if errors.Is(err, ErrNichtDa) || errors.Is(err, ErrTorAbgewaehlt) || errors.Is(err, ErrUmschaltung) || errors.Is(err, ErrKeinAnbieter) {
					return nil, fachfehler(err)
				}
				return nil, eingabefehler(err.Error())
			}
			return d.ansicht(g, nil, nil), nil
		}},
		// abgleichen: sofortiger Abgleich nach einer geänderten Wahl des
		// Tor-Modus (Broker, SPEC.md 3.3.1).
		"abgleichen": {Erlaubt: []string{"root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			return nil, d.Abgleichen(ctx)
		}},
		// freigeben beendet den Prüfzustand nach einer Wiederherstellung. Die
		// Oberfläche verlangt dafür eine frische Bestätigung; solange die
		// Installation das Netz der Sicherung nicht übernommen hat, passen die
		// Geräteadressen nicht und die Freigabe wird abgelehnt.
		"freigeben": {Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			p := d.S.LiesPruefung(ctx, d.K.ULA)
			if p == nil {
				return nil, nil
			}
			if !p.NetzPasst {
				return nil, lokalrpc.NeuerFehler("VPN_NETZ_ABWEICHEND",
					"Das Gerätenetz der Sicherung ist noch nicht übernommen. Zuerst auf dem Server „sudo familienwoelkchen install“ ausführen.")
			}
			if err := d.S.PruefungBeenden(ctx); err != nil {
				return nil, err
			}
			return nil, d.Abgleichen(ctx)
		}},
	}
	d.anbieterOps(ops)
	return ops
}
