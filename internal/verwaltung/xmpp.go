package verwaltung

// Adminseite „XMPP“ (SPEC.md 3.3.1, 10.7): Wahl, DNS von xmpp. und
// gruppen.xmpp., Föderation, Speicher, Konten mit Herkunft, Blöcke mit
// Zugangsliste, PIN der öffentlichen Seite, Statistik der letzten 31 Tage
// und Anleitungen. Passwörter stehen nur einmal auf der Ergebnisseite.
// Löschen, neue Passwörter, PIN, Föderation, Abwahl und Vergrößern
// verlangen eine frische Bestätigung.

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

type xmppRoh struct {
	Gewaehlt       bool               `json:"gewaehlt"`
	Pruefung       xmpp.Pruefung      `json:"pruefung"`
	Einstellungen  xmpp.Einstellungen `json:"einstellungen"`
	Prosody        string             `json:"prosody"`
	Seite          string             `json:"seite"`
	IPv4           string             `json:"ipv4"`
	IPv6           string             `json:"ipv6"`
	Groesse        uint64             `json:"groesse"`
	Genutzt        int64              `json:"genutzt"`
	Vergroesserbar uint64             `json:"vergroesserbar"`
	Ansicht        *xmpp.Ansicht      `json:"ansicht"`
	AnsichtFehler  string             `json:"ansicht_fehler"`
	Pruefen        *job.Job           `json:"xmpp-pruefen"`
	Anwahl         *job.Job           `json:"xmpp-anwahl"`
	Abwahl         *job.Job           `json:"xmpp-abwahl"`
	Einstellen     *job.Job           `json:"xmpp-einstellungen"`
	Vergroessern   *job.Job           `json:"xmpp-vergroessern"`
}

type xmppKontoZeile struct {
	Name, Adresse, Herkunft, Erstellt, Aktiv, Uploads string
	Unbekannt                                         bool
	// Loescht: Tag der automatischen Löschung (leer: unbekannt);
	// LoeschtBald: innerhalb der Vorwarnzeit; Behalten: Schalter „nicht
	// automatisch löschen“.
	Loescht               string
	LoeschtBald, Behalten bool
}

type xmppBlockZeile struct {
	ID                     int64
	Name, Ablauf, Erstellt string
	Konten                 int
}

type xmppDaten struct {
	// Platz ist die Platzlage für die Wahl (nil: passt oder unbekannt),
	// Bedarf der Eintrag im Komponentenregister.
	Platz                          *platzAnzeige
	Bedarf                         bedarf.Komponente
	BrokerFehler                   bool
	Domain, Host, Gruppen, Adresse string
	IPv4, IPv6                     string
	Gewaehlt, Aktiv, Zertifikat    bool
	Geprueft, Grund                string
	Befund                         []string
	ProsodyText, ProsodyKlasse     string
	Foederation                    bool
	Auftrag                        auftragAnzeige
	Frisch                         bool
	Groesse, Genutzt               string
	// VMax ist die größte Vergrößerung in Bytes (Schritte von 0,5 GB), als
	// Attribut mit Punkt und als Text mit Komma.
	VMax                                 uint64
	VMaxAttr, VMaxText                   string
	Konten                               []xmppKontoZeile
	Fremd                                []string
	Sperren                              int
	InaktivMonate, SperreMonate          int
	VorwarnTage                          int
	Bloecke                              []xmppBlockZeile
	DatenFehler                          string
	PINGesetzt, PINOffen                 bool
	PINText                              string
	PINTage, PINTageMax, PINMin          int
	PINKonten, PINKontenMax              int
	MaxKonten, BlockMax, Anzahl          int
	DateiMB, TagMB                       int
	UploadTage, OfflineTage              int
	Morgen, InEinemJahr, Vorschlag       string
	SchaubildNachrichten, SchaubildAktiv template.HTML
	Statistik                            []xmppStatZeile
	DNSNamen                             []string
}

type xmppStatZeile struct {
	Tag                                    string
	Einzel, Gruppe, Aktiv, Konten, Uploads int64
	Belegung                               string
}

var xmppHerkunft = map[string]string{xmpp.HerkunftAdmin: "Adminbereich", xmpp.HerkunftPIN: "PIN-Seite", xmpp.HerkunftBlock: "Block"}

func xmppMB(n int64) string {
	if n <= 0 {
		return "0 MB"
	}
	return strings.Replace(fmt.Sprintf("%.1f MB", float64(n)/1e6), ".", ",", 1)
}

func (s *Server) xmppDaten(ctx context.Context, ss *Sitzung) xmppDaten {
	host := xmpp.Host(s.cfg.Domain)
	jetzt := s.cfg.Now().In(berlin)
	d := xmppDaten{Domain: s.cfg.Domain, Host: host, Gruppen: xmpp.GruppenHost(s.cfg.Domain), Adresse: "https://" + host + "/",
		Frisch: s.frisch(ss), DNSNamen: []string{"xmpp", "gruppen.xmpp"}, PINTage: xmpp.PINTageStd, PINTageMax: xmpp.PINTageMax, PINMin: xmpp.PINMin,
		PINKonten: xmpp.PINKontenStd, PINKontenMax: xmpp.PINKontenMax, MaxKonten: xmpp.MaxKonten, BlockMax: xmpp.BlockMax,
		InaktivMonate: xmpp.InaktivMonate, SperreMonate: xmpp.SperreMonate, VorwarnTage: xmpp.VorwarnTage,
		DateiMB: xmpp.DateiMax / 1e6, TagMB: xmpp.TagMax / 1e6, UploadTage: xmpp.UploadTage, OfflineTage: xmpp.OfflineTage,
		Morgen: jetzt.AddDate(0, 0, 1).Format(time.DateOnly), InEinemJahr: jetzt.AddDate(1, 0, 0).Format(time.DateOnly),
		Vorschlag: jetzt.AddDate(0, 1, 0).Format(time.DateOnly)}
	bctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(bctx, "xmpp.status", nil)
	var roh xmppRoh
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	if b, _ := json.Marshal(r.Daten); json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Gewaehlt, d.Aktiv, d.Zertifikat = roh.Gewaehlt, roh.Gewaehlt && roh.Pruefung.Aktiv, roh.Pruefung.Zertifikat
	d.Bedarf, _ = bedarf.Nach("xmpp")
	if !roh.Gewaehlt {
		d.Platz = s.platzlage(ctx, "xmpp")
	}
	d.IPv4, d.IPv6, d.Befund, d.Grund = roh.IPv4, roh.IPv6, roh.Pruefung.Befund, roh.Pruefung.Grund
	d.Foederation = roh.Einstellungen.Foederation
	if roh.Pruefung.Geprueft > 0 {
		d.Geprueft = datum(roh.Pruefung.Geprueft)
	}
	d.Auftrag = lernenAuftrag(lernenStatusRoh{Pruefen: roh.Pruefen, Anwahl: roh.Anwahl, Abwahl: roh.Abwahl})
	for _, j := range []*job.Job{roh.Einstellen, roh.Vergroessern} {
		if a := lernenAuftrag(lernenStatusRoh{Pruefen: j}); a.Text != "" && (d.Auftrag.Text == "" || a.Laeuft) {
			d.Auftrag = a
		}
	}
	if !roh.Gewaehlt {
		return d
	}
	switch roh.Prosody {
	case "active", "reloading":
		d.ProsodyText, d.ProsodyKlasse = "Prosody läuft", "gut"
	case "activating":
		d.ProsodyText, d.ProsodyKlasse = "Prosody startet", "warn"
	default:
		d.ProsodyText, d.ProsodyKlasse = "Prosody läuft nicht ("+roh.Prosody+")", "schlecht"
	}
	if roh.Groesse > 0 {
		d.Groesse = strings.Replace(fmt.Sprintf("%.1f GB", float64(roh.Groesse)/1e9), ".", ",", 1)
		d.Genutzt = xmppMB(roh.Genutzt)
		d.VMax = roh.Vergroesserbar
		d.VMaxAttr, d.VMaxText = bedarf.GBAttribut(roh.Vergroesserbar), bedarf.GBZahl(roh.Vergroesserbar)
	}
	d.DatenFehler = roh.AnsichtFehler
	a := roh.Ansicht
	if a == nil {
		return d
	}
	if a.DatenFehler != "" {
		d.DatenFehler = "Prosodys Daten sind gerade nicht lesbar (läuft Prosody?)."
	}
	d.Anzahl, d.Fremd, d.Sperren = len(a.Konten), a.Fremd, a.Sperren
	bald := jetzt.AddDate(0, 0, xmpp.VorwarnTage).Unix()
	for _, k := range a.Konten {
		z := xmppKontoZeile{Name: k.Name, Adresse: k.Name + "@" + host, Herkunft: xmppHerkunft[k.Herkunft],
			Erstellt: datum(k.Erstellt), Aktiv: "nie", Uploads: xmppMB(k.Uploads), Unbekannt: k.Unbekannt, Behalten: k.Behalten}
		if k.LoeschtAm > 0 {
			z.Loescht = time.Unix(k.LoeschtAm, 0).In(berlin).Format("02.01.2006")
			z.LoeschtBald = k.LoeschtAm <= bald
		}
		if k.Herkunft == xmpp.HerkunftBlock && k.BlockName != "" {
			z.Herkunft = "Block „" + k.BlockName + "“"
		}
		if k.Aktiv > 0 {
			z.Aktiv = datum(k.Aktiv)
		}
		d.Konten = append(d.Konten, z)
	}
	for _, b := range a.Bloecke {
		d.Bloecke = append(d.Bloecke, xmppBlockZeile{ID: b.ID, Name: b.Name, Ablauf: datumText(b.Ablauf), Erstellt: datum(b.Erstellt), Konten: b.Konten})
	}
	if p := a.PIN; p != nil {
		d.PINGesetzt, d.PINOffen = true, a.PINOffen
		switch {
		case a.PINOffen:
			d.PINText = fmt.Sprintf("Die PIN ist gültig bis %s; %d von %d Konten angelegt.", datum(p.GueltigBis), p.Konten, p.MaxKonten)
		case p.Grund != "":
			d.PINText = "Die PIN ist geschlossen: " + p.Grund + "."
		case p.Konten >= p.MaxKonten:
			d.PINText = fmt.Sprintf("Die PIN ist verbraucht (%d Konten angelegt).", p.Konten)
		default:
			d.PINText = "Die PIN ist abgelaufen."
		}
	}
	d.SchaubildNachrichten, d.SchaubildAktiv, d.Statistik = xmppSchaubilder(a.Statistik)
	return d
}

// xmppSchaubilder zeichnet Nachrichten je Tag (1:1 und Gruppen) und aktive
// Konten der letzten 31 Tage; dazu die Tabelle, neuester Tag zuerst.
func xmppSchaubilder(st []xmpp.Statistik) (nachrichten, aktiv template.HTML, zeilen []xmppStatZeile) {
	if len(st) == 0 {
		return "", "", nil
	}
	n := schaubild{Titel: fmt.Sprintf("Nachrichten je Tag, letzte %d Tage", len(st))}
	k := schaubild{Titel: fmt.Sprintf("Aktive Konten und Konten insgesamt je Tag, letzte %d Tage", len(st))}
	ein, gru, sum, akt, kon := make([]float64, len(st)), make([]float64, len(st)), make([]float64, len(st)), make([]float64, len(st)), make([]float64, len(st))
	for i, t := range st {
		x, achse := t.Tag, ""
		if tg, err := time.Parse(time.DateOnly, t.Tag); err == nil {
			x = wochentagKurz[tg.Weekday()] + " " + tg.Format("02.01.")
			if (len(st)-1-i)%5 == 0 {
				achse = tg.Format("02.01.")
			}
		}
		if i == len(st)-1 {
			x += " (heute bis jetzt)"
		}
		n.X, n.XAchse = append(n.X, x), append(n.XAchse, achse)
		ein[i], gru[i], sum[i] = float64(t.Einzel), float64(t.Gruppe), float64(t.Einzel+t.Gruppe)
		akt[i], kon[i] = float64(t.Aktiv), float64(t.Konten)
	}
	k.X, k.XAchse = n.X, n.XAchse
	n.Linien = []linie{{Name: "Nachrichten insgesamt", Werte: sum, Gesamt: true}, {Name: "1:1", Werte: ein}, {Name: "Gruppen", Werte: gru}}
	k.Linien = []linie{{Name: "Konten insgesamt", Werte: kon, Gesamt: true}, {Name: "aktive Konten", Werte: akt}}
	for i := len(st) - 1; i >= 0; i-- {
		t := st[i]
		zeilen = append(zeilen, xmppStatZeile{Tag: datumText(t.Tag), Einzel: t.Einzel, Gruppe: t.Gruppe, Aktiv: t.Aktiv,
			Konten: t.Konten, Uploads: t.Uploads, Belegung: xmppMB(t.Belegung)})
	}
	return n.HTML(), k.HTML(), zeilen
}

func (s *Server) xmppSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.xmppDaten(r.Context(), ss)
	refresh := 0
	if d.Auftrag.Laeuft {
		refresh = 5
	}
	w.Header().Set("Cache-Control", "no-store")
	s.renderRefresh(w, http.StatusOK, "xmpp", "XMPP", ss, "", d, refresh)
}

// xmppBroker ruft eine XMPP-Operation auf; fehler ist die anzeigbare Meldung
// der Fachlogik, ok=false ein Fehler des Brokers.
func (s *Server) xmppBroker(ctx context.Context, op string, args any, aus any) (fehler string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, op, args)
	if err != nil || !r.OK {
		return "", false
	}
	b, _ := json.Marshal(r.Daten)
	var f struct {
		Fehler string `json:"fehler"`
	}
	json.Unmarshal(b, &f)
	if f.Fehler != "" {
		return f.Fehler, true
	}
	if aus != nil {
		json.Unmarshal(b, aus)
	}
	return "", true
}

const xmppBrokerFehler = "Der Auftrag ist fehlgeschlagen. Bitte erneut versuchen; bleibt der Fehler, die Fehlerübersicht und den Selbsttest ansehen."

// frischNoetig leitet zur Bestätigung um, wenn sie nicht frisch ist.
func (s *Server) frischNoetig(w http.ResponseWriter, r *http.Request, ss *Sitzung, was string) bool {
	if s.frisch(ss) {
		return false
	}
	ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach " + was + " erneut auslösen."
	s.zurBestaetigung(w, r, ss)
	return true
}

// xmppAuftrag startet Prüfen, Wählen oder Abwählen.
func (s *Server) xmppAuftrag(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "verstanden", "trotz")
	if !ok {
		return
	}
	art := map[string]string{"pruefen": "xmpp-pruefen", "waehlen": "xmpp-anwahl", "abwaehlen": "xmpp-abwahl"}[f["aktion"]]
	if art == "" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if art == "xmpp-anwahl" && s.waehlenTrotzPlatz(w, r, ss, "xmpp", f["trotz"], "/xmpp") {
		return
	}
	if art == "xmpp-abwahl" {
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass alle Konten, Nachrichten und Uploads gelöscht werden."
			redirect(w, r, "/xmpp")
			return
		}
		if s.frischNoetig(w, r, ss, "die Abwahl") {
			return
		}
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": art}); !ok {
		ss.Hinweis = "Der Auftrag konnte nicht gestartet werden (läuft vielleicht schon)."
	} else {
		ss.Hinweis = map[string]string{
			"xmpp-pruefen": "Die Prüfung läuft.",
			"xmpp-anwahl":  "XMPP wird gewählt und eingerichtet. Danach legst du hier Konten an.",
			"xmpp-abwahl":  "Die Abwahl läuft: Alle Konten, Kontaktlisten, Nachrichten und Uploads werden gelöscht.",
		}[art]
	}
	redirect(w, r, "/xmpp")
}

// xmppFoederation schaltet die Föderation um (frische Bestätigung).
func (s *Server) xmppFoederation(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "an")
	if !ok {
		return
	}
	if f["an"] != "ja" && f["an"] != "nein" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if s.frischNoetig(w, r, ss, "das Umschalten der Föderation") {
		return
	}
	if fehler, ok := s.xmppBroker(r.Context(), "xmpp.foederation", map[string]bool{"an": f["an"] == "ja"}, nil); !ok {
		ss.Hinweis = xmppBrokerFehler
	} else if fehler != "" {
		ss.Hinweis = fehler
	} else if f["an"] == "ja" {
		ss.Hinweis = "Die Föderation wird eingeschaltet: Port 5269 öffnet sich, Prosody startet neu."
	} else {
		ss.Hinweis = "Die Föderation wird ausgeschaltet: Port 5269 schließt sich, Prosody startet neu."
	}
	redirect(w, r, "/xmpp#foederation")
}

// xmppVergroessern vergrößert den Speicher.
func (s *Server) xmppVergroessern(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "gb", "verstanden")
	if !ok {
		return
	}
	um, lesbar := bedarf.GBLesen(f["gb"])
	switch {
	case f["verstanden"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass sich der Speicher später nicht verkleinern lässt."
	case !lesbar || um < bedarf.VolumeSchritt || um%bedarf.VolumeSchritt != 0:
		ss.Hinweis = "Bitte eine Größe in Schritten von 0,5 GB angeben, etwa 0,5 oder 1,5."
	default:
		if s.frischNoetig(w, r, ss, "die Vergrößerung") {
			return
		}
		if fehler, ok := s.xmppBroker(r.Context(), "xmpp.vergroessern", map[string]uint64{"um": um}, nil); !ok {
			ss.Hinweis = xmppBrokerFehler
		} else if fehler != "" {
			ss.Hinweis = fehler
		} else {
			ss.Hinweis = fmt.Sprintf("Der Speicher von XMPP wird um %s GB vergrößert; Chats laufen dabei weiter.", bedarf.GBZahl(um))
		}
	}
	redirect(w, r, "/xmpp#speicher")
}

// xmppZugangSeite zeigt Zugangsdaten einmal (Einzelkonto oder Block).
type xmppZugangSeite struct {
	Titel, Text string
	Block       bool
	Anzahl      int
}

// xmppZugangsText ist die Zugangsliste als schlichter Text; jeder Abschnitt
// steht für sich.
func xmppZugangsText(titel, host, ablauf string, z []xmpp.Zugang, block bool) string {
	var b strings.Builder
	b.WriteString("Zugangsliste: " + titel + "\n")
	b.WriteString("Chatserver: " + host + "\n")
	if ablauf != "" {
		b.WriteString(strconv.Itoa(len(z)) + " Konten, gültig bis einschließlich " + ablauf + "\n")
	}
	for _, a := range z {
		b.WriteString("\n----------------------------------------\n\n")
		b.WriteString("XMPP-Adresse: " + a.Adresse + "\n")
		b.WriteString("Passwort: " + a.Passwort + "\n\n")
		b.WriteString("Apps: Conversations (Android, F-Droid), Monal (iPhone, iPad, Mac), Gajim (Windows, Linux), Dino (Linux).\n")
		b.WriteString("In der App „Bestehendes Konto“ oder „Anmelden“ wählen und Adresse und Passwort eingeben; den Server findet die App selbst.\n")
		if block {
			b.WriteString("Alle anderen Konten dieser Liste stehen schon in der Kontaktliste.\n")
		}
		if ablauf != "" {
			b.WriteString("Gültig bis einschließlich " + ablauf + "; danach werden Konto, Kontakte und Uploads gelöscht.\n")
		}
	}
	b.WriteString("\nAnleitung: https://" + host + "/\n")
	return b.String()
}

func (s *Server) zeigeXMPPZugaenge(w http.ResponseWriter, ss *Sitzung, titel, ablauf string, z []xmpp.Zugang, block bool) {
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, http.StatusOK, "xmpp_zugang", "Zugangsdaten", ss, "", xmppZugangSeite{
		Titel: titel, Text: xmppZugangsText(titel, xmpp.Host(s.cfg.Domain), ablauf, z, block), Block: block, Anzahl: len(z)})
}

// xmppKonto legt ein Konto an, setzt ein neues Passwort, schaltet die
// automatische Löschung oder löscht es.
func (s *Server) xmppKonto(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "name", "verstanden", "behalten")
	if !ok {
		return
	}
	name := strings.ToLower(strings.TrimSpace(f["name"]))
	switch f["aktion"] {
	case "anlegen":
		var aus struct {
			Zugang xmpp.Zugang `json:"zugang"`
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.konto.anlegen", map[string]string{"name": name}, &aus)
		if ok && fehler == "" && aus.Zugang.Adresse != "" {
			s.zeigeXMPPZugaenge(w, ss, aus.Zugang.Adresse, "", []xmpp.Zugang{aus.Zugang}, false)
			return
		}
		ss.Hinweis = map[bool]string{true: fehler, false: xmppBrokerFehler}[ok]
	case "passwort":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass das bisherige Passwort sofort ungültig wird."
			break
		}
		if s.frischNoetig(w, r, ss, "das neue Passwort") {
			return
		}
		var aus struct {
			Zugang xmpp.Zugang `json:"zugang"`
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.konto.passwort", map[string]string{"name": name}, &aus)
		if ok && fehler == "" && aus.Zugang.Adresse != "" {
			s.zeigeXMPPZugaenge(w, ss, aus.Zugang.Adresse, "", []xmpp.Zugang{aus.Zugang}, false)
			return
		}
		ss.Hinweis = map[bool]string{true: fehler, false: xmppBrokerFehler}[ok]
	case "behalten":
		behalten := f["behalten"] == "ja"
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.konto.behalten", map[string]any{"name": name, "behalten": behalten}, nil)
		switch {
		case !ok:
			ss.Hinweis = xmppBrokerFehler
		case fehler != "":
			ss.Hinweis = fehler
		case behalten:
			ss.Hinweis = "Das Konto " + name + "@" + xmpp.Host(s.cfg.Domain) + " wird nicht mehr automatisch gelöscht."
		default:
			ss.Hinweis = "Das Konto " + name + "@" + xmpp.Host(s.cfg.Domain) + " wird wieder nach " + strconv.Itoa(xmpp.InaktivMonate) + " Monaten ohne Anmeldung gelöscht."
		}
	case "loeschen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Konto, Kontaktliste, offene Nachrichten und Uploads gelöscht werden."
			break
		}
		if s.frischNoetig(w, r, ss, "das Löschen") {
			return
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.konto.loeschen", map[string]string{"name": name}, nil)
		switch {
		case !ok:
			ss.Hinweis = xmppBrokerFehler
		case fehler != "":
			ss.Hinweis = fehler
		default:
			ss.Hinweis = "Das Konto " + name + "@" + xmpp.Host(s.cfg.Domain) + " ist gelöscht."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/xmpp#konten")
}

// xmppBlock legt Blöcke an, verlängert sie, setzt neue Passwörter oder
// löscht sie.
func (s *Server) xmppBlock(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "id", "name", "anzahl", "ablauf", "verstanden")
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(f["id"], 10, 64)
	type blockAus struct {
		Block    xmpp.Block    `json:"block"`
		Zugaenge []xmpp.Zugang `json:"zugaenge"`
	}
	switch f["aktion"] {
	case "anlegen":
		anzahl, err := strconv.Atoi(strings.TrimSpace(f["anzahl"]))
		if err != nil {
			ss.Hinweis = fmt.Sprintf("Bitte eine Anzahl von 1 bis %d angeben.", xmpp.BlockMax)
			break
		}
		var aus blockAus
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.block.anlegen", map[string]any{"name": f["name"], "anzahl": anzahl, "ablauf": f["ablauf"]}, &aus)
		if ok && fehler == "" && len(aus.Zugaenge) > 0 {
			s.zeigeXMPPZugaenge(w, ss, "Block „"+aus.Block.Name+"“", datumText(aus.Block.Ablauf), aus.Zugaenge, true)
			return
		}
		ss.Hinweis = map[bool]string{true: fehler, false: xmppBrokerFehler}[ok]
	case "verlaengern":
		if s.frischNoetig(w, r, ss, "das Verlängern") {
			return
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.block.verlaengern", map[string]any{"id": id, "ablauf": f["ablauf"]}, nil)
		switch {
		case !ok:
			ss.Hinweis = xmppBrokerFehler
		case fehler != "":
			ss.Hinweis = fehler
		default:
			ss.Hinweis = "Der Block gilt jetzt bis einschließlich " + datumText(f["ablauf"]) + "."
		}
	case "zugaenge", "loeschen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte die Auswirkung mit dem Häkchen bestätigen."
			break
		}
		if s.frischNoetig(w, r, ss, "den Auftrag") {
			return
		}
		if f["aktion"] == "zugaenge" {
			var aus blockAus
			fehler, ok := s.xmppBroker(r.Context(), "xmpp.block.zugaenge", map[string]int64{"id": id}, &aus)
			if ok && fehler == "" && len(aus.Zugaenge) > 0 {
				s.zeigeXMPPZugaenge(w, ss, "Block „"+aus.Block.Name+"“ (neue Passwörter)", datumText(aus.Block.Ablauf), aus.Zugaenge, true)
				return
			}
			ss.Hinweis = map[bool]string{true: fehler, false: xmppBrokerFehler}[ok]
			break
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.block.loeschen", map[string]int64{"id": id}, nil)
		switch {
		case !ok:
			ss.Hinweis = xmppBrokerFehler
		case fehler != "":
			ss.Hinweis = fehler
		default:
			ss.Hinweis = "Der Block und alle seine Konten sind gelöscht."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/xmpp#bloecke")
}

// xmppPIN setzt oder schließt die PIN der öffentlichen Seite.
func (s *Server) xmppPIN(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "pin", "tage", "konten")
	if !ok {
		return
	}
	switch f["aktion"] {
	case "setzen":
		tage, e1 := strconv.Atoi(strings.TrimSpace(f["tage"]))
		konten, e2 := strconv.Atoi(strings.TrimSpace(f["konten"]))
		if e1 != nil || e2 != nil {
			ss.Hinweis = "Bitte Gültigkeit und Kontenzahl als ganze Zahlen angeben."
			break
		}
		if s.frischNoetig(w, r, ss, "das Setzen der PIN") {
			return
		}
		fehler, ok := s.xmppBroker(r.Context(), "xmpp.pin.setzen", map[string]any{"pin": f["pin"], "tage": tage, "konten": konten}, nil)
		switch {
		case !ok:
			ss.Hinweis = xmppBrokerFehler
		case fehler != "":
			ss.Hinweis = fehler
		default:
			ss.Hinweis = "Die PIN ist gesetzt. Gib sie nur gezielt weiter; der Server speichert nur einen Prüfwert."
		}
	case "schliessen":
		if fehler, ok := s.xmppBroker(r.Context(), "xmpp.pin.schliessen", nil, nil); !ok {
			ss.Hinweis = xmppBrokerFehler
		} else if fehler != "" {
			ss.Hinweis = fehler
		} else {
			ss.Hinweis = "Die PIN-Seite ist geschlossen; über sie entstehen keine Konten mehr."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/xmpp#pin")
}
