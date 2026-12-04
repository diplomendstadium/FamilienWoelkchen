package mail

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Port-25-Nachweis (SPEC.md 9.2, 15.1). Ausgehend: Verbindungstests ohne
// Mailversand zu den MX von posteo.de, gmx.net und mailbox.org; über IPv4
// müssen mindestens zwei die Begrüßung senden, IPv6 wird nur angezeigt.
// Eingehend: eine zufällige, 30 Minuten gültige Prüfadresse unter
// mail.HAUPTDOMAIN, an die der Betreiber aus einem fremden Postfach schreibt;
// angenommen wird nur sie, der Inhalt wird verworfen, gespeichert nur das
// Ergebnis. Ein einmal erbrachter Nachweis bleibt bestehen; spätere
// gescheiterte Prüfungen erscheinen als Hinweis.

// Einstellungen.
const (
	einstellungPort25Aus         = "port25_aus"          // Zeit des ersten Nachweises
	einstellungPort25Ein         = "port25_ein"          // Zeit des ersten Nachweises
	einstellungPort25AusGeprueft = "port25_aus_geprueft" // letzte Prüfung
	einstellungPort25AusOK       = "port25_aus_ok"       // ja/nein
	einstellungPort25AusText     = "port25_aus_text"     // Beobachtung (nur Prüfziele)
	einstellungPruefadresse      = "pruefadresse"
	einstellungPruefadresseBis   = "pruefadresse_bis"
)

// Grenzen.
const (
	PruefadresseDauer   = 30 * time.Minute
	Port25Takt          = 24 * time.Hour
	port25MinOK         = 2
	pruefadressePraefix = "pruefung-"
)

// Port25Ziele sind die dokumentierten Prüfziele (wie die Vorprüfung).
var Port25Ziele = []string{"posteo.de", "gmx.net", "mailbox.org"}

// SMTPGruss verbindet sich von src zu dst:25, liest die Begrüßung und
// beendet mit QUIT. Es wird nie eine Mail versendet.
type SMTPGruss func(ctx context.Context, src, dst netip.Addr) error

// SMTPBegruessung ist der echte Verbindungstest.
func SMTPBegruessung(ctx context.Context, src, dst netip.Addr) error {
	d := net.Dialer{Timeout: 15 * time.Second}
	if src.IsValid() {
		d.LocalAddr = &net.TCPAddr{IP: src.AsSlice()}
	}
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(dst, 25).String())
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReader(c)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return fmt.Errorf("keine SMTP-Begrüßung")
		}
		if !strings.HasPrefix(line, "220") {
			return fmt.Errorf("unerwartete Begrüßung")
		}
		if len(line) < 4 || line[3] != '-' {
			break
		}
	}
	fmt.Fprint(c, "QUIT\r\n")
	return nil
}

type port25Ziel struct {
	name   string
	v4, v6 netip.Addr
}

// port25Ziele löst die MX mit niedrigster Präferenz auf.
func (d *Dienst) port25Ziele(ctx context.Context) []port25Ziel {
	if d.DNS == nil {
		return nil
	}
	p := &DNSPruefer{DNS: d.DNS}
	var out []port25Ziel
	for _, dom := range Port25Ziele {
		rrs, err := p.abfrage(ctx, dom, dns.TypeMX)
		if err != nil {
			continue
		}
		var mxs []*dns.MX
		for _, rr := range rrs {
			mxs = append(mxs, rr.(*dns.MX))
		}
		if len(mxs) == 0 {
			continue
		}
		sort.Slice(mxs, func(i, j int) bool { return mxs[i].Preference < mxs[j].Preference })
		host := mxs[0].Mx
		z := port25Ziel{name: dom}
		if rrs, err := p.abfrage(ctx, host, dns.TypeA); err == nil && len(rrs) > 0 {
			z.v4, _ = netip.AddrFromSlice(rrs[0].(*dns.A).A.To4())
		}
		if rrs, err := p.abfrage(ctx, host, dns.TypeAAAA); err == nil && len(rrs) > 0 {
			z.v6, _ = netip.AddrFromSlice(rrs[0].(*dns.AAAA).AAAA)
		}
		out = append(out, z)
	}
	return out
}

// familieTesten verbindet sich parallel mit allen Zielen einer Familie.
func (d *Dienst) familieTesten(ctx context.Context, ziele []port25Ziel, src string, v6 bool) (ok, fehl, ohne []string) {
	quelle, _ := netip.ParseAddr(src)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, z := range ziele {
		dst := z.v4
		if v6 {
			dst = z.v6
		}
		if !dst.IsValid() {
			ohne = append(ohne, z.name)
			continue
		}
		wg.Add(1)
		go func(name string, dst netip.Addr) {
			defer wg.Done()
			err := d.Gruss(ctx, quelle, dst)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok = append(ok, name)
			} else {
				fehl = append(fehl, name)
			}
		}(z.name, dst)
	}
	wg.Wait()
	sort.Strings(ok)
	sort.Strings(fehl)
	return ok, fehl, ohne
}

func beobachtung(familie, zusatz string, ok, fehl, ohne []string) string {
	var t []string
	if g := len(ok) + len(fehl); g == 0 {
		t = append(t, familie+zusatz+": kein Prüfziel mit "+familie+"-Adresse")
	} else {
		t = append(t, fmt.Sprintf("%s%s: Begrüßung von %d von %d Prüfzielen", familie, zusatz, len(ok), g))
	}
	if len(fehl) > 0 {
		t = append(t, "gescheitert: "+strings.Join(fehl, ", "))
	}
	if len(ohne) > 0 {
		t = append(t, "ohne "+familie+"-Adresse: "+strings.Join(ohne, ", "))
	}
	return strings.Join(t, "; ")
}

// AusgehendPruefen prüft Port 25 ausgehend und speichert das Ergebnis.
func (d *Dienst) AusgehendPruefen(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	ziele := d.port25Ziele(ctx)
	ok4, fehl4, ohne4 := d.familieTesten(ctx, ziele, d.K.IPv4, false)
	text := beobachtung("IPv4", "", ok4, fehl4, ohne4)
	if d.K.IPv6 != "" {
		ok6, fehl6, ohne6 := d.familieTesten(ctx, ziele, d.K.IPv6, true)
		text += ". " + beobachtung("IPv6", " (nur angezeigt)", ok6, fehl6, ohne6)
	}
	nachgewiesen := len(ok4) >= port25MinOK
	s := d.S
	jetzt := strconv.FormatInt(s.jetzt(), 10)
	ja := map[bool]string{true: "ja", false: "nein"}[nachgewiesen]
	for k, v := range map[string]string{einstellungPort25AusGeprueft: jetzt, einstellungPort25AusOK: ja, einstellungPort25AusText: text} {
		if err := s.EinstellungSetzen(ctx, k, v); err != nil {
			return false, err
		}
	}
	if nachgewiesen {
		if err := s.port25Belegt(ctx, einstellungPort25Aus); err != nil {
			return true, err
		}
	}
	return nachgewiesen, d.Aktualisieren(ctx)
}

// port25Belegt hält den ersten Nachweis einer Richtung fest und setzt den
// Gesamtnachweis, sobald beide Richtungen belegt sind.
func (s *Store) port25Belegt(ctx context.Context, richtung string) error {
	if s.Einstellung(ctx, richtung, "") == "" {
		if err := s.EinstellungSetzen(ctx, richtung, strconv.FormatInt(s.jetzt(), 10)); err != nil {
			return err
		}
	}
	if s.Einstellung(ctx, einstellungPort25Aus, "") != "" && s.Einstellung(ctx, einstellungPort25Ein, "") != "" {
		return s.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	}
	return nil
}

// NeuePruefadresse erzeugt eine 30 Minuten gültige Prüfadresse.
func (d *Dienst) NeuePruefadresse(ctx context.Context) (string, int64, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", 0, err
	}
	a := pruefadressePraefix + hex.EncodeToString(b) + "@" + Hostname(d.K.Domain)
	bis := d.S.Now().Add(PruefadresseDauer).Unix()
	if err := d.S.EinstellungSetzen(ctx, einstellungPruefadresse, a); err != nil {
		return "", 0, err
	}
	if err := d.S.EinstellungSetzen(ctx, einstellungPruefadresseBis, strconv.FormatInt(bis, 10)); err != nil {
		return "", 0, err
	}
	return a, bis, d.Aktualisieren(ctx)
}

// EingehendBelegt wird vom Empfangs-Milter gerufen, wenn eine Mail aus dem
// Internet an die gültige Prüfadresse angenommen wurde. Die Adresse ist
// danach verbraucht.
func (d *Dienst) EingehendBelegt(ctx context.Context) error {
	if err := d.S.port25Belegt(ctx, einstellungPort25Ein); err != nil {
		return err
	}
	if err := d.S.EinstellungSetzen(ctx, einstellungPruefadresse, ""); err != nil {
		return err
	}
	return d.Aktualisieren(ctx)
}

// Port25Status ist der Nachweisstand für die Oberflächen.
type Port25Status struct {
	Nachgewiesen bool   `json:"nachgewiesen"`
	AusSeit      int64  `json:"aus_seit"`
	EinSeit      int64  `json:"ein_seit"`
	AusGeprueft  int64  `json:"aus_geprueft"`
	AusZuletzt   bool   `json:"aus_zuletzt"`
	AusText      string `json:"aus_text"`
	Pruefadresse string `json:"pruefadresse,omitempty"`
	PruefBis     int64  `json:"pruef_bis,omitempty"`
}

func (s *Store) zahl(ctx context.Context, k string) int64 {
	n, _ := strconv.ParseInt(s.Einstellung(ctx, k, ""), 10, 64)
	return n
}

// Port25 liest den Nachweisstand.
func (s *Store) Port25(ctx context.Context) Port25Status {
	p := Port25Status{Nachgewiesen: s.Einstellung(ctx, EinstellungPort25, "") == "ja",
		AusSeit: s.zahl(ctx, einstellungPort25Aus), EinSeit: s.zahl(ctx, einstellungPort25Ein),
		AusGeprueft: s.zahl(ctx, einstellungPort25AusGeprueft), AusZuletzt: s.Einstellung(ctx, einstellungPort25AusOK, "") == "ja",
		AusText: s.Einstellung(ctx, einstellungPort25AusText, "")}
	if a, bis := s.pruefadresse(ctx); a != "" {
		p.Pruefadresse, p.PruefBis = a, bis
	}
	return p
}

// pruefadresse liefert die noch gültige Prüfadresse.
func (s *Store) pruefadresse(ctx context.Context) (string, int64) {
	a := s.Einstellung(ctx, einstellungPruefadresse, "")
	bis := s.zahl(ctx, einstellungPruefadresseBis)
	if a == "" || s.jetzt() >= bis {
		return "", 0
	}
	return a, bis
}
