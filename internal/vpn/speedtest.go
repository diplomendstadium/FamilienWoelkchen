package vpn

// Speedtests der Anbieter-Verbindungen (SPEC.md 12.5): Stehen mehr als vier
// gesunde Verbindungen zur Verfügung, lädt der WireGuard-Adapter nach einer
// zufälligen Pause von 60 bis 240 Minuten über jede von ihnen nacheinander
// eine Testdatei (höchstens SpeedtestBytes oder SpeedtestDauer). Bis zur
// nächsten Runde meiden neue Zuweisungen das langsamste Fünftel (abgerundet);
// Geräte auf einer solchen Verbindung wechseln im Ruhezustand. Schaffen alle
// gemessenen Verbindungen mehr als SpeedtestSchnellMbps, bleiben alle in
// Gebrauch. Die Messungen der letzten sieben Tage zeigt die Seite
// „VPN-Anbieter“ als Mittelwert je Verbindung.
//
// Die Testdatei kommt vom Speedtest-Dienst von Cloudflare (SPEC.md 8.3). Die
// Verbindung geht von der Hilfsadresse der Verbindung aus und damit nur durch
// deren Tunnel; der Name wird über den DNS-Server des Anbieters aufgelöst.
// Der Dienst sieht nur die Ausgangsadresse des Anbieters, nie die des
// Servers.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"time"
)

const (
	// SpeedtestAb: so viele gesunde Verbindungen braucht es mindestens.
	SpeedtestAb = 5
	// Pause zwischen zwei Runden, vor jeder Runde neu zufällig und
	// gleichverteilt (seit v2.1 60–240 statt 20–90 Minuten: mit bis zu 20
	// Verbindungen bleibt die Datenmenge so bei höchstens etwa 4,8 GB am Tag).
	SpeedtestPauseMin = 60 * time.Minute
	SpeedtestPauseMax = 240 * time.Minute
	// SpeedtestSchnellMbps: Liegen alle Messungen einer Runde darüber,
	// bleiben alle Verbindungen in Gebrauch.
	SpeedtestSchnellMbps = 100
	// Grenzen einer Messung.
	SpeedtestBytes = 25_000_000
	SpeedtestDauer = 10 * time.Second
	// speedtestFrist begrenzt eine Messung samt Auflösung und Aufbau.
	speedtestFrist = 25 * time.Second
	// SpeedtestAufbewahren: so lange bleiben Messungen gespeichert.
	SpeedtestAufbewahren = 7 * 24 * time.Hour
	// SpeedtestHost und SpeedtestPfad bilden die Adresse der Testdatei.
	SpeedtestHost = "speed.cloudflare.com"
	SpeedtestPfad = "/__down?bytes=25000000"

	einstSpeedtest = "anbieter.speedtest"
)

// SpeedMessung ist eine Messung einer Verbindung.
type SpeedMessung struct {
	Zeit int64   `json:"t"`
	Nr   int     `json:"nr"`
	Mbps float64 `json:"mbps"`
	// OK: Die Messung kam zustande; sonst zählt sie als 0 Mbit/s für die
	// Auswahl, nicht aber für den Mittelwert.
	OK bool `json:"ok"`
}

// speedStand wird in der VPN-Datenbank gehalten, damit die Auswahl einen
// Neustart des Dienstes übersteht.
type speedStand struct {
	Messungen []SpeedMessung `json:"messungen"`
	// Langsam sind die Verbindungen, die bis zur nächsten Runde gemieden
	// werden; Runde ist deren Zeitpunkt.
	Langsam []int `json:"langsam"`
	Runde   int64 `json:"runde"`
}

// SpeedtestFunk misst eine Verbindung: Sie lädt über die Hilfsadresse
// quelle (Auflösung über dns) und liefert die Datenrate in Mbit/s.
type SpeedtestFunk func(ctx context.Context, quelle, dns netip.Addr) (float64, error)

// speedLaden liest den gespeicherten Stand; ein unlesbarer gilt als leer.
func (d *Dienst) speedLaden(ctx context.Context) {
	d.speed = speedStand{}
	if v := d.S.Einstellung(ctx, einstSpeedtest); v != "" {
		if err := json.Unmarshal([]byte(v), &d.speed); err != nil {
			d.Logf("Speedtests: gespeicherter Stand unlesbar, beginne neu")
			d.speed = speedStand{}
		}
	}
	d.speedPlanen()
}

func (d *Dienst) speedSpeichern(ctx context.Context) {
	if d.PlatteKritisch != nil && d.PlatteKritisch() {
		return
	}
	b, _ := json.Marshal(d.speed)
	if err := d.S.SetzeEinstellung(ctx, einstSpeedtest, string(b)); err != nil {
		d.Logf("Speedtests nicht gespeichert: %v", err)
	}
}

// speedPlanen legt den nächsten Zeitpunkt fest: 60 bis 240 Minuten ab jetzt.
func (d *Dienst) speedPlanen() {
	if d.SpeedtestPause > 0 {
		d.speedNaechste = d.jetzt().Add(d.SpeedtestPause)
		return
	}
	spanne := int((SpeedtestPauseMax - SpeedtestPauseMin) / time.Second)
	d.speedNaechste = d.jetzt().Add(SpeedtestPauseMin + time.Duration(d.zufall(spanne+1))*time.Second)
}

// langsam meldet eine Verbindung, die bis zur nächsten Runde gemieden wird.
func (d *Dienst) langsam(nr int) bool { return slices.Contains(d.speed.Langsam, nr) }

// speedZiel ist eine zu messende Verbindung.
type speedZiel struct {
	nr          int
	quelle, dns netip.Addr
}

// speedZiele sind die gesunden Verbindungen mit ihrem Messweg.
func (d *Dienst) speedZiele() []speedZiel {
	var z []speedZiel
	for _, nr := range slices.Sorted(maps.Keys(d.anb)) {
		s := d.anb[nr]
		if !d.gesund(s) {
			continue
		}
		switch {
		case s.v.DNS4.IsValid():
			z = append(z, speedZiel{nr, Hilfe4(nr), s.v.DNS4})
		case s.v.DNS6.IsValid() && s.v.IPv6(d.K.IPv6):
			z = append(z, speedZiel{nr, Hilfe6(d.netz6, nr), s.v.DNS6})
		}
	}
	return z
}

// SpeedtestRunde misst, wenn es an der Zeit ist, alle gesunden
// Verbindungen und legt die gemiedenen fest. Die Messungen laufen ohne
// Sperre des Dienstes; Verbindungen, die währenddessen ersetzt oder
// entfernt wurden, zählen nicht.
func (d *Dienst) SpeedtestRunde(ctx context.Context) {
	d.mu.Lock()
	if d.speedNaechste.IsZero() {
		d.speedPlanen()
	}
	if d.Speedtest == nil || d.jetzt().Before(d.speedNaechste) {
		d.mu.Unlock()
		return
	}
	d.anbBereit()
	ziele := d.speedZiele()
	if len(ziele) < SpeedtestAb {
		// Zu wenige Verbindungen: alle in Gebrauch, später erneut schauen.
		if len(d.speed.Langsam) > 0 {
			d.speed.Langsam = nil
			d.speedSpeichern(ctx)
		}
		d.speedPlanen()
		d.mu.Unlock()
		return
	}
	gespeichert := map[int]int64{}
	for _, z := range ziele {
		gespeichert[z.nr] = d.anb[z.nr].v.Gespeichert
	}
	d.mu.Unlock()

	var runde []SpeedMessung
	for _, z := range ziele {
		if ctx.Err() != nil {
			return
		}
		cctx, cancel := context.WithTimeout(ctx, speedtestFrist)
		mbps, err := d.Speedtest(cctx, z.quelle, z.dns)
		cancel()
		m := SpeedMessung{Zeit: d.jetzt().Unix(), Nr: z.nr, Mbps: mbps, OK: err == nil}
		if err != nil {
			d.Logf("Speedtest Verbindung %d: %v", z.nr, err)
			m.Mbps = 0
		}
		runde = append(runde, m)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	// Nur Verbindungen, die noch dieselbe Konfiguration haben.
	runde = slices.DeleteFunc(runde, func(m SpeedMessung) bool {
		s := d.anb[m.Nr]
		return s == nil || s.v.Gespeichert != gespeichert[m.Nr]
	})
	d.speed.Messungen = append(d.speed.Messungen, runde...)
	d.speed.Langsam = langsamsteFuenftel(runde)
	d.speed.Runde = d.jetzt().Unix()
	d.speedAufraeumen()
	d.speedSpeichern(ctx)
	d.speedPlanen()
}

// langsamsteFuenftel wählt aus einer Runde mit mehr als vier Messungen das
// langsamste Fünftel (abgerundet; gescheiterte Messungen zählen als 0,
// Gleichstand nach Nummer). Liegen alle Messungen über
// SpeedtestSchnellMbps, wird keine gemieden.
func langsamsteFuenftel(runde []SpeedMessung) []int {
	if len(runde) < SpeedtestAb {
		return nil
	}
	alleSchnell := true
	for _, m := range runde {
		if !m.OK || m.Mbps <= SpeedtestSchnellMbps {
			alleSchnell = false
		}
	}
	if alleSchnell {
		return nil
	}
	l := slices.Clone(runde)
	sort.SliceStable(l, func(i, j int) bool {
		if l[i].Mbps != l[j].Mbps {
			return l[i].Mbps < l[j].Mbps
		}
		return l[i].Nr < l[j].Nr
	})
	var out []int
	for _, m := range l[:len(l)/5] {
		out = append(out, m.Nr)
	}
	slices.Sort(out)
	return out
}

// speedAufraeumen entfernt Messungen älter als SpeedtestAufbewahren und
// solche von Verbindungen, die es nicht mehr gibt.
func (d *Dienst) speedAufraeumen() {
	grenze := d.jetzt().Add(-SpeedtestAufbewahren).Unix()
	d.speed.Messungen = slices.DeleteFunc(d.speed.Messungen, func(m SpeedMessung) bool {
		return m.Zeit < grenze || d.anb[m.Nr] == nil
	})
	d.speed.Langsam = slices.DeleteFunc(d.speed.Langsam, func(nr int) bool { return d.anb[nr] == nil })
}

// speedVergessen entfernt Messungen und Auswahl einer ersetzten oder
// entfernten Verbindung: Eine neue Konfiguration ist ein anderer Server.
func (d *Dienst) speedVergessen(ctx context.Context, nr int) {
	n := len(d.speed.Messungen) + len(d.speed.Langsam)
	d.speed.Messungen = slices.DeleteFunc(d.speed.Messungen, func(m SpeedMessung) bool { return m.Nr == nr })
	d.speed.Langsam = slices.DeleteFunc(d.speed.Langsam, func(x int) bool { return x == nr })
	if len(d.speed.Messungen)+len(d.speed.Langsam) != n {
		d.speedSpeichern(ctx)
	}
}

// SpeedAnsicht ist die Anzeige der Messungen einer Verbindung.
type SpeedAnsicht struct {
	// Mittel7 ist der Mittelwert der gelungenen Messungen der letzten
	// sieben Tage in Mbit/s (Messungen7 Stück); Fehlgeschlagen7 zählt die
	// gescheiterten.
	Mittel7        float64 `json:"mittel7"`
	Messungen7     int     `json:"messungen7"`
	Fehlgeschlagen int     `json:"fehlgeschlagen7"`
	// Letzte ist die jüngste Messung (Zeit 0: keine).
	LetzteMbps float64 `json:"letzte_mbps"`
	LetzteOK   bool    `json:"letzte_ok"`
	LetzteZeit int64   `json:"letzte_zeit"`
	// Gemieden: bis zur nächsten Runde im langsamsten Fünftel.
	Gemieden bool `json:"gemieden,omitempty"`
}

func (d *Dienst) speedAnsicht(nr int) SpeedAnsicht {
	grenze := d.jetzt().Add(-SpeedtestAufbewahren).Unix()
	a := SpeedAnsicht{Gemieden: d.langsam(nr)}
	var summe float64
	for _, m := range d.speed.Messungen {
		if m.Nr != nr || m.Zeit < grenze {
			continue
		}
		if m.Zeit >= a.LetzteZeit {
			a.LetzteZeit, a.LetzteMbps, a.LetzteOK = m.Zeit, m.Mbps, m.OK
		}
		if m.OK {
			a.Messungen7++
			summe += m.Mbps
		} else {
			a.Fehlgeschlagen++
		}
	}
	if a.Messungen7 > 0 {
		a.Mittel7 = summe / float64(a.Messungen7)
	}
	return a
}

// SpeedUebersicht steht in der Übersicht des Adapters.
type SpeedUebersicht struct {
	// Aktiv: genug gesunde Verbindungen für Speedtests.
	Aktiv     bool  `json:"aktiv"`
	Naechste  int64 `json:"naechste"`
	Runde     int64 `json:"runde"`
	Gemiedene int   `json:"gemiedene"`
}

func (d *Dienst) speedUebersicht() SpeedUebersicht {
	u := SpeedUebersicht{Aktiv: len(d.speedZiele()) >= SpeedtestAb, Runde: d.speed.Runde, Gemiedene: len(d.speed.Langsam)}
	if !d.speedNaechste.IsZero() {
		u.Naechste = d.speedNaechste.Unix()
	}
	return u
}

// Speedtest lädt die Testdatei über die Hilfsadresse quelle. Die
// Auflösung geht an den DNS-Server dns des Anbieters, ebenfalls von quelle
// aus; beides verlässt den Server deshalb nur durch den Tunnel der
// Verbindung (Regelpaar der Hilfsadresse, SPEC.md 12.5). Gemessen wird ab dem
// ersten Byte der Antwort bis SpeedtestBytes oder SpeedtestDauer.
func Speedtest(ctx context.Context, quelle, dns netip.Addr) (float64, error) {
	lokal := func(netz string) net.Addr {
		if netz == "udp" || netz == "udp4" || netz == "udp6" {
			return &net.UDPAddr{IP: quelle.AsSlice()}
		}
		return &net.TCPAddr{IP: quelle.AsSlice()}
	}
	res := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, netz, _ string) (net.Conn, error) {
		dl := net.Dialer{LocalAddr: lokal(netz), Timeout: 5 * time.Second}
		return dl.DialContext(ctx, netz, netip.AddrPortFrom(dns, 53).String())
	}}
	familie := "tcp4"
	if quelle.Is6() {
		familie = "tcp6"
	}
	dl := &net.Dialer{LocalAddr: lokal("tcp"), Timeout: 8 * time.Second, Resolver: res}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dl.DialContext(ctx, familie, addr)
		},
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    8 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 16 << 10,
	}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+SpeedtestHost+SpeedtestPfad, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "FamilienWoelkchen-Speedtest")
	resp, err := cl.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, errors.New("Antwort " + resp.Status)
	}
	return lesenMessen(ctx, resp.Body, time.Now)
}

// lesenMessen liest bis SpeedtestBytes oder SpeedtestDauer ab dem ersten
// Byte und liefert die Datenrate in Mbit/s.
func lesenMessen(ctx context.Context, r io.Reader, jetzt func() time.Time) (float64, error) {
	puffer := make([]byte, 64<<10)
	var n int64
	var start time.Time
	for n < SpeedtestBytes {
		k, err := r.Read(puffer)
		if k > 0 {
			// Das erste Stück startet die Uhr und zählt selbst nicht mit.
			if start.IsZero() {
				start = jetzt()
			} else {
				n += int64(k)
			}
		}
		if !start.IsZero() && jetzt().Sub(start) >= SpeedtestDauer {
			break
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if n > 0 && ctx.Err() == nil {
				break
			}
			return 0, err
		}
	}
	dauer := jetzt().Sub(start)
	if n < 1<<20 || dauer <= 0 {
		return 0, errors.New("zu wenig Daten für eine Messung")
	}
	return float64(n) * 8 / dauer.Seconds() / 1e6, nil
}
