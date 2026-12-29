package verwaltung

// VPN-Oberfläche (SPEC.md 12, 13): Geräte, Schlüssel, Ablauf und Widerruf,
// Verkehr der letzten 336 Stunden, DNS-Filter mit Listen, Resolvern,
// Freigaben und Kennzahlen sowie Anleitungen. Die Oberfläche spricht nur mit
// dem WireGuard-Adapter und dem DNS-Filter über deren Unix-Sockets.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/boombuler/barcode/qr"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// LokalClient ruft eine Operation eines lokalen Dienstes auf (im Test ersetzbar).
type LokalClient func(ctx context.Context, socket, op string, args, aus any) error

// CSP der Seiten mit Schlüsselerzeugung im Browser: nur eigene Skripte,
// Anfragen nur an die eigene Herkunft.
const cspSkript = "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func (s *Server) lokal(ctx context.Context, socket, op string, args, aus any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.cfg.Lokal(ctx, socket, op, args, aus)
}

// fachText liefert die Meldung eines Fachfehlers oder einen festen Text.
func fachText(err error, sonst string) string {
	var f *lokalrpc.Fehler
	if errors.As(err, &f) {
		switch f.Code {
		case lokalrpc.CodeUngueltig, lokalrpc.CodeUnbekannt, lokalrpc.CodeVerboten, lokalrpc.CodeFehler, lokalrpc.CodeAusgelastet:
		default:
			return f.Meldung
		}
	}
	return sonst
}

const nichtErreichbar = "Der WireGuard-Adapter ist gerade nicht erreichbar. Abhilfe: im Adminbereich den Selbsttest ansehen."
const dnsNichtErreichbar = "Der DNS-Filter ist gerade nicht erreichbar. Abhilfe: im Adminbereich den Selbsttest ansehen."

func (s *Server) vpnVoll(w http.ResponseWriter, r *http.Request) (*Sitzung, bool) {
	if s.cfg.Dienst != "vpn" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, false
	}
	ss, _, ok := s.need(w, r, StufeVoll)
	return ss, ok
}

func (s *Server) vpnPost(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	if s.cfg.Dienst != "vpn" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, nil, false
	}
	ss, _, f, ok := s.needPost(w, r, felder, StufeVoll)
	return ss, f, ok
}

// --- Formatierung ----------------------------------------------------------

func bytesText(b int64) string {
	einheiten := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	x, i := float64(b), 0
	for x >= 1024 && i < len(einheiten)-1 {
		x /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", b)
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", x, einheiten[i]), ".", ",", 1)
}

func quoteText(q float64, ok bool) string {
	if !ok {
		return "noch keine Daten"
	}
	return strings.Replace(fmt.Sprintf("%.1f %%", q*100), ".", ",", 1)
}

func zahlText(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func tagText(u int64) string {
	if u <= 0 {
		return ""
	}
	return time.Unix(u, 0).In(berlin).Format("02.01.2006")
}

// alterText beschreibt ein Alter grob („vor 3 Stunden“).
func alterText(now time.Time, u int64) string {
	if u <= 0 {
		return "noch nie"
	}
	d := now.Sub(time.Unix(u, 0))
	switch {
	case d < 2*time.Minute:
		return "gerade eben"
	case d < 2*time.Hour:
		return fmt.Sprintf("vor %d Minuten", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("vor %d Stunden", int(d.Hours()))
	}
	return fmt.Sprintf("vor %d Tagen", int(d.Hours()/24))
}

var statusText = map[string][2]string{
	vpn.StatusAktiv: {"aktiv", "gut"}, vpn.StatusAbgelaufen: {"abgelaufen", "warn"}, vpn.StatusWiderrufen: {"widerrufen", "schlecht"},
}

// --- Geräteliste (Startseite der VPN-Verwaltung) ----------------------------

type geraetZeile struct {
	ID, Name, Status, Klasse, Adresse4, Adresse6 string
	Letzte, Ablauf                               string
	// Online ist die durchschnittliche Verbindungszeit je Tag der letzten
	// 14 Tage („3,4 h“), OnlineSeit der erste Tag mit Messung, falls der
	// Zeitraum noch nicht ganz erfasst ist (SPEC.md 12.3).
	Online, OnlineSeit string
	// handshake ordnet die Liste (zuletzt gesehen zuerst).
	handshake               int64
	Empfangen24, Gesendet24 string
	TorrentFrei             bool
	Quantenschutz           bool // eigener Zusatzschlüssel (SPEC.md 6.3)
	// Tor: Gerät im Tor-Modus (SPEC.md 14); Anbieter: Ausgang über den
	// VPN-Anbieter (SPEC.md 12.5).
	Tor, Anbieter bool
	ModusName     string
	// AnbieterNr ist die gerade zugewiesene Ausgangsverbindung (0: keine),
	// AnbieterName ihr Name (leer: keiner).
	AnbieterNr   int
	AnbieterName string
}

// anbieterNamen ordnet den Nummern der Ausgangsverbindungen ihre Namen zu.
func anbieterNamen(l []vpn.AnbieterAnsicht) map[int]string {
	m := map[int]string{}
	for _, a := range l {
		m[a.Nr] = a.Name
	}
	return m
}

var modusNamen = map[string]string{vpn.ModusNormal: "normal", vpn.ModusTor: "Tor", vpn.ModusAnbieter: "über den Ausgangs-Mixer"}

type vpnStartDaten struct {
	Fehler      string
	Status      vpn.Uebersicht
	Geraete     []geraetZeile
	Voll        bool
	DNS         *dnsKurz
	DNSFehler   bool
	Widerrufene int
	// Prüfzustand nach einer Wiederherstellung.
	PruefungSicherung, PruefungSeit string
	Gesperrte                       int
	// AnbieterGestoert zählt Ausgangsverbindungen ohne nachgewiesenen Weg
	// oder ohne frischen Handshake; AnbieterKeine: keine ist nutzbar.
	AnbieterGestoert int
	AnbieterKeine    bool
	// Verkehr ist das Schaubild der Datenmenge aller Geräte (28 Tage);
	// VerkehrFehler: nicht abrufbar.
	Verkehr       vpnVerkehr
	VerkehrFehler bool
	// Ausgang ist der ausgehende Verkehr des Servers im laufenden Monat mit
	// Warnschwelle (SPEC.md 12.3).
	Ausgang       ausgangDaten
	AusgangFehler bool
}

type dnsKurz struct {
	FilterAktiv         bool
	Regeln              string
	Sperrquote, Cache   string
	Anfragen            string
	Notanker, Pausiert  bool
	ResolverAusgefallen []int
	ListenMitFehler     int
}

func (s *Server) geraetZeile(g vpn.GeraetAnsicht) geraetZeile {
	st := statusText[g.Status]
	z := geraetZeile{ID: g.ID, Name: g.Name, Status: st[0], Klasse: st[1], Letzte: alterText(s.cfg.Now(), g.Handshake),
		Empfangen24: bytesText(g.RX24), Gesendet24: bytesText(g.TX24), TorrentFrei: g.TorrentFrei, Quantenschutz: g.Quantenschutz, Tor: g.Modus == vpn.ModusTor,
		Anbieter: g.Modus == vpn.ModusAnbieter, ModusName: modusNamen[g.Modus], AnbieterNr: g.AnbieterNr}
	if len(g.Adressen) == 2 {
		z.Adresse4, z.Adresse6 = g.Adressen[0], g.Adressen[1]
	}
	z.handshake = g.Handshake
	z.Online, z.OnlineSeit = onlineText(g.Online, s.cfg.Now())
	if g.Ablauf > 0 {
		z.Ablauf = datum(g.Ablauf)
	}
	switch {
	case g.Gesperrt:
		z.Status, z.Klasse = "gesperrt bis zur Freigabe", "warn"
	case g.Status != vpn.StatusAktiv:
	case g.UmschaltungOffen:
		z.Status, z.Klasse = "gesperrt: Umstellung nicht abgeschlossen", "schlecht"
	case g.TorGesperrt:
		z.Status, z.Klasse = "gesperrt: Tor-Modus abgewählt", "schlecht"
	case g.AnbieterGesperrt:
		z.Status, z.Klasse = "gesperrt: Weg über den Ausgangs-Mixer nicht nachgewiesen", "schlecht"
	}
	return z
}

func (s *Server) dnsStatus(ctx context.Context) (dnsfilter.Status, error) {
	var st dnsfilter.Status
	err := s.lokal(ctx, dnsfilter.Socket, "status", nil, &st)
	return st, err
}

func (s *Server) vpnStart(w http.ResponseWriter, r *http.Request, ss *Sitzung) {
	ctx := r.Context()
	d := vpnStartDaten{}
	var geraete []vpn.GeraetAnsicht
	if err := s.lokal(ctx, vpn.Socket, "status", nil, &d.Status); err != nil {
		d.Fehler = nichtErreichbar
	} else if err := s.lokal(ctx, vpn.Socket, "geraete", nil, &geraete); err != nil {
		d.Fehler = nichtErreichbar
	}
	namen := anbieterNamen(d.Status.Anbieter)
	for _, g := range geraete {
		if g.Status == vpn.StatusWiderrufen {
			d.Widerrufene++
		}
		if g.Gesperrt {
			d.Gesperrte++
		}
		z := s.geraetZeile(g)
		z.AnbieterName = namen[g.AnbieterNr]
		d.Geraete = append(d.Geraete, z)
	}
	sortiereGeraete(d.Geraete)
	d.Voll = d.Fehler == "" && d.Status.Aktive >= d.Status.Max
	nutzbar := 0
	for _, a := range d.Status.Anbieter {
		if a.Frei && !a.Gestoert {
			nutzbar++
		} else {
			d.AnbieterGestoert++
		}
	}
	d.AnbieterKeine = len(d.Status.Anbieter) > 0 && nutzbar == 0
	if d.Fehler == "" {
		var a vpn.Ausgang
		if err := s.lokal(ctx, vpn.Socket, "ausgang", nil, &a); err != nil {
			d.AusgangFehler = true
		} else {
			d.Ausgang = ausgangAnsicht(a, s.cfg.Now())
		}
	}
	if d.Fehler == "" {
		var stunden []vpn.Stundenwert
		if err := s.lokal(ctx, vpn.Socket, "verkehr.gesamt", nil, &stunden); err != nil {
			d.VerkehrFehler = true
		} else {
			d.Verkehr = vpnVerkehrAus(stunden, s.cfg.Now())
		}
	}
	if p := d.Status.Pruefung; p != nil {
		d.PruefungSeit = zeit(time.Unix(p.Seit, 0))
		d.PruefungSicherung = zeit(time.Unix(p.Sicherung, 0))
	}
	if st, err := s.dnsStatus(ctx); err != nil {
		d.DNSFehler = true
	} else {
		q, ok := st.Statistik.Gesamt24.Sperrquote()
		c, cok := st.Statistik.Gesamt24.Cachequote()
		k := &dnsKurz{FilterAktiv: st.FilterAktiv, Regeln: zahlText(int64(st.Regeln)), Sperrquote: quoteText(q, ok), Cache: quoteText(c, cok),
			Anfragen: zahlText(st.Statistik.Gesamt24.Eingang), Notanker: st.Notanker, Pausiert: st.Pausiert}
		for _, z := range st.Resolver {
			if !z.Erreichbar {
				k.ResolverAusgefallen = append(k.ResolverAusgefallen, z.Rang)
			}
		}
		for _, l := range st.Listen {
			if l.Aktiv && l.Stand.Fehler != "" {
				k.ListenMitFehler++
			}
		}
		d.DNS = k
	}
	s.render(w, http.StatusOK, "vpn", "Geräte", ss, "", d)
}

// --- Neues Gerät ---------------------------------------------------------

type vpnNeuDaten struct {
	Fehler                string
	Voll                  bool
	Aktive, Max           int
	Name, Ablauf, Eigener string
	Verfahren             string
	Heute, Spaetestens    string
	// Modus beim Anlegen (SPEC.md 12.1); Tor nur, wenn im Adminbereich
	// gewählt, anbieter nur mit hinterlegter Verbindung (SPEC.md 12.5).
	Modus       string
	TorGewaehlt bool
	AnbieterDa  bool
}

func (s *Server) vpnNeuForm(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	s.zeigeNeu(w, ss, vpnNeuDaten{Verfahren: "server", Modus: vpn.ModusNormal}, http.StatusOK)
}

func (s *Server) zeigeNeu(w http.ResponseWriter, ss *Sitzung, d vpnNeuDaten, status int) {
	var u vpn.Uebersicht
	if err := s.lokal(context.Background(), vpn.Socket, "status", nil, &u); err != nil {
		d.Fehler = nichtErreichbar
	} else {
		d.Aktive, d.Max, d.Voll = u.Aktive, u.Max, u.Aktive >= u.Max
		d.TorGewaehlt = u.TorGewaehlt
		d.AnbieterDa = len(u.Anbieter) > 0
	}
	now := s.cfg.Now().In(berlin)
	d.Heute = now.AddDate(0, 0, 1).Format("2006-01-02")
	d.Spaetestens = now.AddDate(5, 0, -1).Format("2006-01-02")
	w.Header().Set("Content-Security-Policy", cspSkript)
	s.renderSkript(w, status, "vpn_neu", "Neues Gerät", ss, "", d)
}

// ablaufAus liest ein Datum (JJJJ-MM-TT); das Gerät gilt bis zum Ende dieses
// Tages in Europe/Berlin. Leer heißt: ohne Ablauf.
func ablaufAus(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, berlin)
	if err != nil {
		return 0, errors.New("Das Ablaufdatum ist ungültig.")
	}
	return t.AddDate(0, 0, 1).Unix(), nil
}

type angelegt struct {
	Geraet      vpn.GeraetAnsicht `json:"geraet"`
	Konfig      string            `json:"konfig"`
	Dateiname   string            `json:"dateiname"`
	Platzhalter string            `json:"platzhalter"`
	TorOffen    bool              `json:"tor_offen"`
	AnbOffen    bool              `json:"anbieter_offen"`
}

// vpnFertigDaten zeigt eine fertige Konfiguration ohne JavaScript.
type vpnFertigDaten struct {
	ID, Name, Dateiname string
	Konfig              string
	MitSchluessel       bool
	Tor, TorOffen       bool
	Anbieter, AnbOffen  bool
	QR                  template.HTML
	Download            template.URL
}

func (s *Server) vpnNeu(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "name", "ablauf", "verfahren", "public_key", "antwort", "modus")
	if !ok {
		return
	}
	jsonAntwort := f["antwort"] == "json"
	d := vpnNeuDaten{Name: f["name"], Ablauf: f["ablauf"], Eigener: f["public_key"], Verfahren: f["verfahren"], Modus: f["modus"]}
	scheitern := func(msg string) {
		if jsonAntwort {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "fehler": msg})
			return
		}
		d.Fehler = msg
		s.zeigeNeu(w, ss, d, http.StatusOK)
	}
	ablauf, err := ablaufAus(f["ablauf"])
	if err != nil {
		scheitern(err.Error())
		return
	}
	modus := f["modus"]
	if modus == "" {
		modus = vpn.ModusNormal
	}
	if modus != vpn.ModusNormal && modus != vpn.ModusTor && modus != vpn.ModusAnbieter {
		scheitern("Bitte einen Modus wählen.")
		return
	}
	var priv [32]byte
	pub := strings.TrimSpace(f["public_key"])
	switch f["verfahren"] {
	case "browser":
		if !jsonAntwort {
			scheitern("Die Schlüsselerzeugung im Browser braucht JavaScript. Bitte „Schlüssel vom Server erzeugen lassen“ wählen.")
			return
		}
	case "eigen":
	case "server":
		// Flüchtig: Der private Schlüssel wird nur in diese Antwort geschrieben
		// und nirgends gespeichert (SPEC.md 12.1).
		if priv, err = vpn.NeuerSchluessel(); err == nil {
			var p [32]byte
			if p, err = vpn.Oeffentlich(priv); err == nil {
				pub = vpn.SchluesselText(p)
			}
		}
		if err != nil {
			scheitern("Es konnte kein Schlüssel erzeugt werden.")
			return
		}
	default:
		scheitern("Bitte ein Verfahren für den Schlüssel wählen.")
		return
	}
	var a angelegt
	if err := s.lokal(r.Context(), vpn.Socket, "anlegen", map[string]any{"name": f["name"], "public_key": pub, "ablauf": ablauf, "modus": modus}, &a); err != nil {
		scheitern(fachText(err, nichtErreichbar))
		return
	}
	if jsonAntwort {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": a.Geraet.ID, "konfig": a.Konfig, "dateiname": a.Dateiname, "platzhalter": a.Platzhalter,
			"tor": modus == vpn.ModusTor, "tor_offen": a.TorOffen, "anbieter": modus == vpn.ModusAnbieter, "anbieter_offen": a.AnbOffen})
		return
	}
	fd := vpnFertigDaten{ID: a.Geraet.ID, Name: a.Geraet.Name, Dateiname: a.Dateiname, Konfig: a.Konfig,
		Tor: modus == vpn.ModusTor, TorOffen: a.TorOffen, Anbieter: modus == vpn.ModusAnbieter, AnbOffen: a.AnbOffen}
	if f["verfahren"] == "server" {
		fd.Konfig = strings.Replace(a.Konfig, a.Platzhalter, vpn.SchluesselText(priv), 1)
		fd.MitSchluessel = true
		priv = [32]byte{}
		fd.QR = qrSVG(fd.Konfig, "QR-Code der Konfiguration")
	}
	fd.Download = template.URL("data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString([]byte(fd.Konfig)))
	s.render(w, http.StatusOK, "vpn_fertig", "Gerät eingerichtet", ss, "", fd)
}

// qrSVG erzeugt den QR-Code als eingebettetes SVG (keine Bild-URL, die den
// Schlüssel tragen müsste). titel ist fester Text für Vorlesehilfen.
func qrSVG(text, titel string) template.HTML {
	c, err := qr.Encode(text, qr.M, qr.Unicode)
	if err != nil {
		return ""
	}
	n := c.Bounds().Dx()
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="qrbild" viewBox="-4 -4 %d %d" role="img" aria-label="%s" shape-rendering="crispEdges"><rect x="-4" y="-4" width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n+8, n+8, template.HTMLEscapeString(titel), n+8, n+8)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if v, _, _, _ := c.At(x, y).RGBA(); v == 0 {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String())
}

// --- Gerät ----------------------------------------------------------------

type verkehrTag struct {
	Tag, Empfangen, Gesendet string
	Ungefaehr                bool
}

type balken struct {
	X, Y, H   int
	Ungefaehr bool
}

type vpnGeraetDaten struct {
	G                  geraetZeile
	Erstellt           string
	AblaufFeld         string
	Aktiv, Widerrufen  bool
	Tage               []verkehrTag
	Balken             []balken
	Empfangen14        string
	Gesendet14         string
	Ungefaehr          bool
	Heute, Spaetestens string
	// Tor-Modus: Wahl im Adminbereich und Zustand der Umstellung.
	TorGewaehlt, UmschaltungOffen bool
	TorPfadAus                    bool
	// Anbieter-Modus (SPEC.md 12.5): Verbindung hinterlegt, Weg nachgewiesen.
	AnbieterDa, AnbieterFrei bool
	// AnbieterEndpunkt ist der Endpunkt der zugewiesenen Verbindung.
	AnbieterEndpunkt string
	// Ziele sind die angebotenen Umstellungen.
	Ziele []modusZiel
}

type modusZiel struct {
	Wert, Text string
	Haupt      bool
}

// modusZiele liefert die Knöpfe zum Umstellen: bei offener Umstellung zuerst
// deren Abschluss, sonst jeden anderen verfügbaren Modus.
func modusZiele(d vpnGeraetDaten, modus string) []modusZiel {
	var out []modusZiel
	if d.UmschaltungOffen {
		out = append(out, modusZiel{Wert: modus, Text: "Umstellung abschließen", Haupt: true})
	}
	for _, z := range []struct {
		wert, text string
		da         bool
	}{{vpn.ModusNormal, "Auf normal umstellen", true}, {vpn.ModusTor, "Auf Tor-Modus umstellen", d.TorGewaehlt},
		{vpn.ModusAnbieter, "Auf „über den Ausgangs-Mixer“ umstellen", d.AnbieterDa}} {
		if z.wert != modus && z.da {
			out = append(out, modusZiel{Wert: z.wert, Text: z.text})
		}
	}
	return out
}

func (s *Server) vpnGeraet(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !vpn.GueltigeID(id) {
		s.fehler(w, r, http.StatusNotFound, "Dieses Gerät gibt es nicht.")
		return
	}
	var a struct {
		Geraet  vpn.GeraetAnsicht `json:"geraet"`
		Verkehr []vpn.Stundenwert `json:"verkehr"`
	}
	if err := s.lokal(r.Context(), vpn.Socket, "geraet", map[string]string{"id": id}, &a); err != nil {
		var f *lokalrpc.Fehler
		if errors.As(err, &f) && f.Code == "VPN_GERAET_UNBEKANNT" {
			s.fehler(w, r, http.StatusNotFound, "Dieses Gerät gibt es nicht (mehr).")
			return
		}
		s.fehler(w, r, http.StatusServiceUnavailable, nichtErreichbar)
		return
	}
	g := a.Geraet
	d := vpnGeraetDaten{G: s.geraetZeile(g), Erstellt: datum(g.Erstellt), Aktiv: g.Status == vpn.StatusAktiv, Widerrufen: g.Status == vpn.StatusWiderrufen,
		Empfangen14: bytesText(g.RX14), Gesendet14: bytesText(g.TX14), UmschaltungOffen: g.UmschaltungOffen}
	var u vpn.Uebersicht
	if s.lokal(r.Context(), vpn.Socket, "status", nil, &u) == nil {
		d.TorGewaehlt = u.TorGewaehlt
		d.AnbieterDa = len(u.Anbieter) > 0
		d.AnbieterFrei = !g.AnbieterGesperrt
		for _, x := range u.Anbieter {
			if x.Nr == g.AnbieterNr {
				d.AnbieterEndpunkt, d.G.AnbieterName = x.Endpunkt, x.Name
			}
		}
	}
	d.Ziele = modusZiele(d, g.Modus)
	if d.TorGewaehlt {
		if st, err := s.dnsStatus(r.Context()); err == nil && st.Tor.Geprueft && !st.Tor.Erreichbar {
			d.TorPfadAus = true
		}
	}
	if g.Ablauf > 0 {
		d.AblaufFeld = time.Unix(g.Ablauf-1, 0).In(berlin).Format("2006-01-02")
	}
	now := s.cfg.Now().In(berlin)
	d.Heute = now.AddDate(0, 0, 1).Format("2006-01-02")
	d.Spaetestens = now.AddDate(5, 0, -1).Format("2006-01-02")
	// Tageswerte (Europe/Berlin) und Stundenbalken; Stunden vor der Anlage
	// des Geräts zählen nicht als Lücke.
	type summe struct {
		rx, tx    int64
		ungefaehr bool
	}
	tage := map[string]*summe{}
	var reihe []string
	var max int64 = 1
	for _, h := range a.Verkehr {
		if h.RX+h.TX > max {
			max = h.RX + h.TX
		}
	}
	for i, h := range a.Verkehr {
		t := time.Unix(h.Stunde*3600, 0).In(berlin).Format("02.01.2006")
		vt := tage[t]
		if vt == nil {
			vt = &summe{}
			tage[t] = vt
			reihe = append(reihe, t)
		}
		luecke := h.Ungefaehr || (!h.Messung && (h.Stunde+1)*3600 > g.Erstellt && h.Stunde*3600 < s.cfg.Now().Unix()-3600)
		vt.ungefaehr = vt.ungefaehr || luecke
		d.Ungefaehr = d.Ungefaehr || luecke
		vt.rx += h.RX
		vt.tx += h.TX
		hb := int((h.RX + h.TX) * 60 / max)
		d.Balken = append(d.Balken, balken{X: i, Y: 61 - hb, H: hb, Ungefaehr: luecke})
	}
	for i := len(reihe) - 1; i >= 0; i-- {
		vt := tage[reihe[i]]
		d.Tage = append(d.Tage, verkehrTag{Tag: reihe[i], Empfangen: bytesText(vt.rx), Gesendet: bytesText(vt.tx), Ungefaehr: vt.ungefaehr})
	}
	w.Header().Set("Content-Security-Policy", cspSkript)
	s.renderSkript(w, http.StatusOK, "vpn_geraet", g.Name, ss, "", d)
}

func (s *Server) vpnGeraetKonfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.vpnVoll(w, r); !ok {
		return
	}
	id := r.PathValue("id")
	if !vpn.GueltigeID(id) {
		s.fehler(w, r, http.StatusNotFound, "Dieses Gerät gibt es nicht.")
		return
	}
	var k map[string]string
	if err := s.lokal(r.Context(), vpn.Socket, "konfig", map[string]string{"id": id}, &k); err != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, fachText(err, nichtErreichbar))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+k["dateiname"]+`"`)
	w.Write([]byte(k["konfig"]))
}

func (s *Server) vpnGeraetAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "aktion", "name", "ablauf", "frei", "verstanden", "modus")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !vpn.GueltigeID(id) {
		s.fehler(w, r, http.StatusNotFound, "Dieses Gerät gibt es nicht.")
		return
	}
	zurueck := "/geraete/" + id
	var err error
	switch f["aktion"] {
	case "umbenennen":
		err = s.lokal(r.Context(), vpn.Socket, "umbenennen", map[string]string{"id": id, "name": f["name"]}, nil)
		ss.Hinweis = "Der Name ist geändert. Auf dem Gerät selbst bleibt der alte Tunnelname, bis du ihn dort änderst."
	case "ablauf":
		var ab int64
		if ab, err = ablaufAus(f["ablauf"]); err == nil {
			err = s.lokal(r.Context(), vpn.Socket, "ablauf", map[string]any{"id": id, "ablauf": ab}, nil)
		} else {
			err = lokalrpc.NeuerFehler("VPN_EINGABE", err.Error())
		}
		ss.Hinweis = "Der Ablauf ist geändert."
		if ab == 0 {
			ss.Hinweis = "Das Gerät läuft nicht mehr ab."
		}
	case "torrent":
		err = s.lokal(r.Context(), vpn.Socket, "torrent", map[string]any{"id": id, "frei": f["frei"] == "ja"}, nil)
		ss.Hinweis = "Die Torrent-Protokollregeln gelten wieder für dieses Gerät."
		if f["frei"] == "ja" {
			ss.Hinweis = "Die Torrent-Protokollregeln sind für dieses Gerät ausgesetzt. Die Sperrlisten gelten weiter."
		}
	case "modus":
		// Die Umstellung sperrt, trennt, prüft den Tor-Pfad und gibt frei;
		// das kann mit dem Aufbau eines Tor-Circuits einige Sekunden dauern
		// (Tor-Prüfung höchstens 20 s). Die Grenze bleibt unter der
		// WriteTimeout des Servers (30 s), damit die Antwort ankommt; bricht
		// sie ab, bleibt das Gerät gesperrt und der Aufruf lässt sich wiederholen.
		if f["modus"] != vpn.ModusNormal && f["modus"] != vpn.ModusTor && f["modus"] != vpn.ModusAnbieter {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 27*time.Second)
		err = s.cfg.Lokal(ctx, vpn.Socket, "modus", map[string]string{"id": id, "modus": f["modus"]}, nil)
		cancel()
		ss.Hinweis = "Das Gerät ist auf normal umgestellt. Bestehende Verbindungen wurden getrennt; Apps verbinden sich neu."
		switch f["modus"] {
		case vpn.ModusTor:
			ss.Hinweis = "Das Gerät ist auf den Tor-Modus umgestellt. Bestehende Verbindungen wurden getrennt; ab jetzt geht TCP-Verkehr nur über Tor."
		case vpn.ModusAnbieter:
			ss.Hinweis = "Das Gerät ist auf „über den Ausgangs-Mixer“ umgestellt. Bestehende Verbindungen wurden getrennt; ab jetzt geht sein Verkehr ins Internet nur über den Anbieter."
		}
	case "widerrufen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass das Gerät dauerhaft gesperrt wird."
			redirect(w, r, zurueck)
			return
		}
		err = s.lokal(r.Context(), vpn.Socket, "widerrufen", map[string]string{"id": id}, nil)
		ss.Hinweis = "Das Gerät ist widerrufen. Bestehende Verbindungen sind getrennt; es kann sich nicht mehr verbinden."
	case "loeschen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Gerät und Statistik gelöscht werden."
			redirect(w, r, zurueck)
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Löschen erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		err = s.lokal(r.Context(), vpn.Socket, "loeschen", map[string]string{"id": id}, nil)
		ss.Hinweis = "Das Gerät ist mit seinem Verkehr und seinen DNS-Zählern gelöscht."
		zurueck = "/"
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if err != nil {
		ss.Hinweis = fachText(err, nichtErreichbar)
	}
	redirect(w, r, zurueck)
}

// vpnFreigeben gibt die wiederhergestellten Geräte frei (SPEC.md 17.5: nur
// nach bewusster Bestätigung mit starker Authentifizierung).
func (s *Server) vpnFreigeben(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "verstanden")
	if !ok {
		return
	}
	if f["verstanden"] != "ja" {
		ss.Hinweis = "Bitte bestätigen, dass du die Geräteliste geprüft hast."
		redirect(w, r, "/")
		return
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Freigabe erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	if err := s.lokal(r.Context(), vpn.Socket, "freigeben", nil, nil); err != nil {
		ss.Hinweis = fachText(err, nichtErreichbar)
	} else {
		ss.Hinweis = "Die wiederhergestellten Geräte sind freigegeben und können sich wieder verbinden."
	}
	redirect(w, r, "/")
}

// --- DNS-Filter -------------------------------------------------------------

type dnsListe struct {
	ID, Titel, URL, Lizenz string
	// Wirkung (SPEC.md 13.3): Einträge nur in dieser Liste, Sperren mit
	// Beteiligung und allein verantwortet (24 Stunden, 14 Tage).
	Eindeutig                  string
	Beteiligt24, Allein24      string
	Beteiligt14, Allein14      string
	Standard, Aktiv            bool
	Erfolg, Alter, Geaendert   string
	Eintraege, Zeilen, Verworf string
	Groesse                    string
	Fehler                     string
	Veraltet                   bool
}

type dnsResolver struct {
	Rang              int
	URL, Bootstrap    string
	Erreichbar        bool
	Check, Ausfall    string
	Versuche, Erfolge string
}

type dnsGeraet struct {
	Name                                     string
	Anfragen24, Gesperrt24, Quote24, Cache24 string
	Anfragen14, Quote14, Cache14             string
}

type dnsSeite struct {
	Fehler                     string
	FilterAktiv                bool
	Regeln, Seit               string
	Laeuft, Pausiert, Notanker bool
	Naechste                   string
	Listen                     []dnsListe
	Resolver                   []dnsResolver
	Freigaben                  string
	MaxFreigaben, MaxListen    int
	Gesamt24, Gesamt14         dnsGeraet
	Geraete                    []dnsGeraet
	Luecken                    []string
	Gespeichert                string
	CacheMiB                   int
	// Schaubilder „Alle Geräte“ (SPEC.md 13.3).
	Stunden48, Tage14, Quoten14 template.HTML
	// Tor-Pfad (SPEC.md 13.2, 14).
	Tor dnsTor
}

type dnsTor struct {
	Gewaehlt, Erreichbar, Geprueft bool
	Check, Ausfall, Antwort        string
}

var listenFehler = map[string]string{
	dnsfilter.FehlerAbruf: "Abruf fehlgeschlagen (Server nicht erreichbar oder keine Antwort 200).", dnsfilter.FehlerZuGross: "Liste größer als 64 MiB.",
	dnsfilter.FehlerKeinText: "Kein Text (Binärdaten oder unlesbare Kompression).", dnsfilter.FehlerLeer: "Keine gültigen Einträge.",
	dnsfilter.FehlerUngueltig: "Überwiegend ungültige Zeilen, etwa eine Fehlerseite.", dnsfilter.FehlerZuKlein: "Weniger als ein Viertel der bisherigen Einträge; der alte Stand bleibt aktiv.",
	dnsfilter.FehlerGesamt: "Alle Listen zusammen über 256 MiB.", dnsfilter.FehlerNichtErlbt: "Ziel liegt in einem lokalen oder privaten Netz.",
}

func summenZeile(name string, a, b dnsfilter.Summen) dnsGeraet {
	q24, ok24 := a.Sperrquote()
	c24, cok24 := a.Cachequote()
	q14, ok14 := b.Sperrquote()
	c14, cok14 := b.Cachequote()
	return dnsGeraet{Name: name, Anfragen24: zahlText(a.Eingang), Gesperrt24: zahlText(a.Gesperrt), Quote24: quoteText(q24, ok24), Cache24: quoteText(c24, cok24),
		Anfragen14: zahlText(b.Eingang), Quote14: quoteText(q14, ok14), Cache14: quoteText(c14, cok14)}
}

func (s *Server) vpnDNS(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	d := dnsSeite{MaxFreigaben: dnsfilter.MaxFreigaben, MaxListen: dnsfilter.MaxQuellen}
	st, err := s.dnsStatus(ctx)
	if err != nil {
		d.Fehler = dnsNichtErreichbar
		s.render(w, http.StatusOK, "vpn_dns", "DNS-Filter", ss, "", d)
		return
	}
	now := s.cfg.Now()
	d.FilterAktiv, d.Regeln, d.Seit = st.FilterAktiv, zahlText(int64(st.Regeln)), datum(st.FiltersetSeit)
	d.Laeuft, d.Pausiert, d.Notanker, d.Naechste, d.CacheMiB = st.Laeuft, st.Pausiert, st.Notanker, datum(st.Naechste), st.CacheMiB
	d.Tor = dnsTor{Gewaehlt: st.Tor.Gewaehlt, Erreichbar: st.Tor.Erreichbar, Geprueft: st.Tor.Geprueft,
		Check: datum(st.Tor.LetzterCheck), Ausfall: datum(st.Tor.AusfallSeit), Antwort: alterText(now, st.Tor.LetzteAntwort)}
	for _, l := range st.Listen {
		x := dnsListe{ID: l.ID, Titel: l.Titel, URL: l.URL, Lizenz: l.Lizenz, Standard: l.Standard, Aktiv: l.Aktiv,
			Erfolg: datum(l.LetzterErfolg), Alter: alterText(now, l.LetzterErfolg), Geaendert: datum(l.InhaltGeaendert),
			Eintraege: zahlText(int64(l.Eintraege)), Zeilen: zahlText(int64(l.Zeilen)), Verworf: zahlText(int64(l.Verworfen)),
			Groesse: bytesText(l.Bytes), Veraltet: l.LetzterErfolg > 0 && now.Sub(time.Unix(l.LetzterErfolg, 0)) > dnsfilter.ListeMeldenAb,
			Eindeutig: "–"}
		if l.Eindeutig >= 0 {
			x.Eindeutig = zahlText(int64(l.Eindeutig))
		}
		w24, w14 := st.Statistik.Listen24[l.ID], st.Statistik.Listen14[l.ID]
		x.Beteiligt24, x.Allein24 = zahlText(w24.Beteiligt), zahlText(w24.Allein)
		x.Beteiligt14, x.Allein14 = zahlText(w14.Beteiligt), zahlText(w14.Allein)
		if l.Fehler != "" {
			x.Fehler = listenFehler[l.Fehler]
			if x.Fehler == "" {
				x.Fehler = "Unbekannter Fehler."
			}
		}
		d.Listen = append(d.Listen, x)
	}
	for _, z := range st.Resolver {
		var bs []string
		for _, a := range z.Bootstrap {
			bs = append(bs, a.String())
		}
		v := st.Statistik.Versuche[z.Rang]
		d.Resolver = append(d.Resolver, dnsResolver{Rang: z.Rang, URL: z.URL, Bootstrap: strings.Join(bs, ", "), Erreichbar: z.Erreichbar,
			Check: datum(z.LetzterCheck), Ausfall: datum(z.AusfallSeit), Versuche: zahlText(v[0]), Erfolge: zahlText(v[1])})
	}
	d.Freigaben = strings.Join(st.Freigaben, "\n")
	d.Gesamt24 = summenZeile("Alle Geräte", st.Statistik.Gesamt24, st.Statistik.Gesamt14)
	// Tunneladressen den Gerätenamen zuordnen; je Gerät IPv4 und IPv6 zusammen.
	var geraete []vpn.GeraetAnsicht
	s.lokal(ctx, vpn.Socket, "geraete", nil, &geraete)
	// Geräte absteigend nach Sperrquote der 14 Tage, bei Gleichstand nach Name.
	type zeile struct {
		name  string
		a, b  dnsfilter.Summen
		quote float64
	}
	var zeilen []zeile
	for _, g := range geraete {
		var a, b dnsfilter.Summen
		for _, adr := range g.Adressen {
			x, y := st.Statistik.Adresse24[adr], st.Statistik.Adresse14[adr]
			a.Eingang, a.Gesperrt, a.Cache = a.Eingang+x.Eingang, a.Gesperrt+x.Gesperrt, a.Cache+x.Cache
			b.Eingang, b.Gesperrt, b.Cache = b.Eingang+y.Eingang, b.Gesperrt+y.Gesperrt, b.Cache+y.Cache
		}
		if b.Eingang > 0 {
			q, _ := b.Sperrquote()
			zeilen = append(zeilen, zeile{g.Name, a, b, q})
		}
	}
	sort.SliceStable(zeilen, func(i, j int) bool {
		if zeilen[i].quote != zeilen[j].quote {
			return zeilen[i].quote > zeilen[j].quote
		}
		return zeilen[i].name < zeilen[j].name
	})
	for _, z := range zeilen {
		d.Geraete = append(d.Geraete, summenZeile(z.name, z.a, z.b))
	}
	d.Stunden48, d.Tage14, d.Quoten14 = dnsSchaubilder(st.Statistik)
	for _, l := range st.Statistik.Luecken {
		d.Luecken = append(d.Luecken, datum(l))
	}
	d.Gespeichert = datum(st.Statistik.Gespeichert)
	s.render(w, http.StatusOK, "vpn_dns", "DNS-Filter", ss, "", d)
}

func (s *Server) vpnDNSAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "aktion", "id", "aktiv", "url", "titel", "rang", "bootstrap", "namen")
	if !ok {
		return
	}
	ctx := r.Context()
	var err error
	switch f["aktion"] {
	case "liste_aktiv":
		err = s.lokal(ctx, dnsfilter.Socket, "liste.aktiv", map[string]any{"id": f["id"], "aktiv": f["aktiv"] == "ja"}, nil)
		ss.Hinweis = "Gespeichert. Das Filterset wird im Hintergrund neu aufgebaut."
	case "liste_entfernen":
		err = s.lokal(ctx, dnsfilter.Socket, "liste.entfernen", map[string]string{"id": f["id"]}, nil)
		ss.Hinweis = "Die Liste ist entfernt. Das Filterset wird im Hintergrund neu aufgebaut."
	case "liste_neu":
		err = s.lokal(ctx, dnsfilter.Socket, "liste.neu", map[string]string{"url": strings.TrimSpace(f["url"]), "titel": f["titel"]}, nil)
		ss.Hinweis = "Die Liste ist eingetragen und wird jetzt geladen. Ergebnis und Fehler stehen nach einigen Sekunden unten in der Liste."
	case "listen_aktualisieren":
		var a map[string]bool
		err = s.lokal(ctx, dnsfilter.Socket, "listen.aktualisieren", nil, &a)
		ss.Hinweis = "Die Aktualisierung läuft im Hintergrund; Seite in einer Minute neu laden."
		if err == nil && !a["gestartet"] {
			ss.Hinweis = "Es läuft bereits eine Aktualisierung."
		}
	case "listen_standard":
		err = s.lokal(ctx, dnsfilter.Socket, "listen.standard", nil, nil)
		ss.Hinweis = "Die Standardlisten sind wiederhergestellt und aktiv; eigene Listen bleiben eingetragen."
	case "resolver":
		rang, _ := strconv.Atoi(f["rang"])
		var bs []string
		for _, x := range strings.FieldsFunc(f["bootstrap"], func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' }) {
			bs = append(bs, x)
		}
		if bs == nil {
			bs = []string{}
		}
		err = s.lokal(ctx, dnsfilter.Socket, "resolver.setzen", map[string]any{"rang": rang, "url": strings.TrimSpace(f["url"]), "bootstrap": bs}, nil)
		ss.Hinweis = fmt.Sprintf("Resolver für Rang %d gespeichert; er wird sofort geprüft.", rang)
	case "resolver_standard":
		err = s.lokal(ctx, dnsfilter.Socket, "resolver.standard", nil, nil)
		ss.Hinweis = "Die Standardresolver sind wiederhergestellt."
	case "freigaben":
		var namen []string
		for _, z := range strings.Split(f["namen"], "\n") {
			if z = strings.TrimSpace(z); z != "" {
				namen = append(namen, z)
			}
		}
		if namen == nil {
			namen = []string{}
		}
		err = s.lokal(ctx, dnsfilter.Socket, "freigaben.setzen", map[string]any{"namen": namen}, nil)
		ss.Hinweis = "Die Freigaben sind gespeichert und wirken nach wenigen Sekunden."
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if err != nil {
		ss.Hinweis = fachText(err, dnsNichtErreichbar)
	}
	redirect(w, r, "/dns")
}

// --- Anleitungen und Skripte -------------------------------------------------

// Prüfdatum der Plattformangaben in den Anleitungen (SPEC.md 12.4).
const anleitungGeprueft = "03.12.2026"

// Prüfdatum der Angaben zu Mullvad VPN und IVPN (SPEC.md 12.5).
const anbieterGeprueft = "07.12.2026"

// wgtunnelGeprueft ist das Prüfdatum der Angaben zu WG Tunnel (Android und Desktop).
const wgtunnelGeprueft = "09.12.2026"

func (s *Server) vpnAnleitungen(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "vpn_anleitungen", "Anleitungen", ss, "", struct{ Geprueft, AnbieterGeprueft, WGTunnelGeprueft, Domain string }{anleitungGeprueft, anbieterGeprueft, wgtunnelGeprueft, s.cfg.Domain})
}

func (s *Server) skript(name string) http.HandlerFunc {
	return s.skriptFuer("vpn", name)
}

// skriptFuer liefert ein eingebettetes Skript nur auf der Oberfläche dienst.
func (s *Server) skriptFuer(dienst, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Dienst != dienst {
			http.NotFound(w, r)
			return
		}
		b, _ := webFS.ReadFile("web/" + name)
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(b)
	}
}
