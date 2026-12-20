package verwaltung

// Verwaltung der Tor-Freigaben unter tor.HAUPTDOMAIN (SPEC.md 10.6): Liste,
// neue Freigabe (Verschlüsselung und Upload im Browser) und vorzeitiges
// Beenden. Die Oberfläche sieht nur Chiffrate; Passwort, Dateiname und
// Inhalt kennt nur der Browser.

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/testadressen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

// teilPfad erkennt /freigaben/{16 hex}/teil.
func teilPfad(p string) bool {
	id, ok := strings.CutPrefix(p, "/freigaben/")
	if !ok {
		return false
	}
	id, ok = strings.CutSuffix(id, "/teil")
	return ok && tordateien.GueltigeID(id)
}

func (s *Server) torVoll(w http.ResponseWriter, r *http.Request) (*Sitzung, bool) {
	if s.cfg.Dienst != DienstTorDateien {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, false
	}
	ss, _, ok := s.need(w, r, StufeVoll)
	return ss, ok
}

func (s *Server) torPost(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	if s.cfg.Dienst != DienstTorDateien {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, nil, false
	}
	ss, _, f, ok := s.needPost(w, r, felder, StufeVoll)
	return ss, f, ok
}

// torZeile ist eine Freigabe für die Liste.
type torZeile struct {
	ID, Notiz, Status, Angelegt, Ablauf, Beendet, Grenze, Zuletzt, Groesse string
	Aktiv, Hochladen                                                       bool
	Downloads, Abgebrochen                                                 int
	Fortschritt                                                            int
	Onion                                                                  string
}

var torGrund = map[string]string{
	tordateien.GrundAblauf: "abgelaufen", tordateien.GrundBeendet: "vorzeitig beendet",
	tordateien.GrundGrenze: "Downloadgrenze erreicht", tordateien.GrundFehler: "durch Fehler beendet",
}

func torGrenzeText(n int) string {
	switch n {
	case 0:
		return "beliebig oft"
	case 1:
		return "einmal"
	}
	return strconv.Itoa(n) + "-mal"
}

func unixZeit(t int64) string {
	if t <= 0 {
		return ""
	}
	return zeit(time.Unix(t, 0))
}

// torMB rundet auf Megabyte (dezimal, wie die Grenze „1 GB“).
func torMB(n uint64) string {
	if n >= 1_000_000_000 {
		return strings.Replace(strconv.FormatFloat(float64(n)/1e9, 'f', 2, 64), ".", ",", 1) + " GB"
	}
	return strconv.FormatUint((n+500_000)/1_000_000, 10) + " MB"
}

type torStartDaten struct {
	Fehler          string
	Zeilen          []torZeile
	Aktiv, MaxAktiv int
	Frei, Gesamt    string
	VolleListe      bool
}

func (s *Server) torStart(w http.ResponseWriter, r *http.Request, ss *Sitzung) {
	d := torStartDaten{MaxAktiv: tordateien.MaxAktiv}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	u, err := s.cfg.TorAblage.Liste(ctx)
	if err != nil {
		d.Fehler = torMeldung(err)
	} else {
		d.Aktiv, d.Frei, d.Gesamt = u.Aktiv, torMB(u.Frei), torMB(u.Gesamt)
		d.VolleListe = u.Aktiv >= tordateien.MaxAktiv
		for _, f := range u.Freigaben {
			z := torZeile{ID: f.ID, Notiz: f.Notiz, Angelegt: unixZeit(f.Angelegt), Ablauf: unixZeit(f.Ablauf), Beendet: unixZeit(f.Beendet),
				Grenze: torGrenzeText(f.Grenze), Zuletzt: unixZeit(f.Zuletzt), Groesse: torMB(uint64(f.Groesse)),
				Downloads: f.Downloads, Abgebrochen: f.Abgebrochen, Aktiv: f.Status == tordateien.StatusAktiv,
				Hochladen: f.Status == tordateien.StatusHochladen}
			switch f.Status {
			case tordateien.StatusAktiv:
				z.Status = "aktiv"
				z.Onion = "http://" + f.Onion + ".onion/"
			case tordateien.StatusHochladen:
				z.Status = "Upload läuft"
				if f.Groesse > 0 {
					z.Fortschritt = int(f.Hochgeladen * 100 / f.Groesse)
				}
			default:
				z.Status = torGrund[f.Grund]
			}
			d.Zeilen = append(d.Zeilen, z)
		}
	}
	s.render(w, http.StatusOK, "tordateien", "Tor-Freigaben", ss, "", d)
}

// torMeldung gibt Fachfehler der Ablage weiter, sonst eine feste Meldung.
func torMeldung(err error) string {
	var f *tordateien.Fehler
	if errors.As(err, &f) {
		return f.Meldung
	}
	return "Die Ablage der Tor-Freigaben meldet einen Fehler. Bitte später erneut versuchen."
}

type torNeuDaten struct {
	MaxDatei, MaxTeil int64
	MaxTage           int
	// MaxText nennt MaxDatei; Knapp: Der Speicher lässt weniger als 1 GB zu.
	MaxText string
	Knapp   bool
}

// torHoechstText nennt eine Höchstgröße abgerundet, damit sie sicher passt.
func torHoechstText(n int64) string {
	if n >= tordateien.MaxDatei {
		return "1 GB"
	}
	return strconv.FormatInt(n/1_000_000, 10) + " MB"
}

func (s *Server) torNeuForm(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.torVoll(w, r)
	if !ok {
		return
	}
	// Befund F-03: Die Grenze folgt dem freien Speicher; der Browser lehnt
	// größere Dateien vor dem Verschlüsseln ab (Anlegen prüft noch einmal).
	d := torNeuDaten{MaxDatei: tordateien.MaxDatei, MaxTeil: tordateien.MaxTeil, MaxTage: tordateien.MaxTage}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if u, err := s.cfg.TorAblage.Liste(ctx); err == nil && u.MaxJetzt < d.MaxDatei {
		d.MaxDatei, d.Knapp = u.MaxJetzt, true
	}
	d.MaxText = torHoechstText(d.MaxDatei)
	w.Header().Set("Content-Security-Policy", cspSkript)
	s.renderSeite(w, http.StatusOK, "tordateien_neu", seite{Titel: "Neue Freigabe", TorSkript: true, Daten: d}, ss)
}

func torJSON(w http.ResponseWriter, err error, daten any) {
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "meldung": torMeldung(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "daten": daten})
}

// torNeu legt eine Freigabe an (Aufruf aus tordateien.js).
func (s *Server) torNeu(w http.ResponseWriter, r *http.Request) {
	_, f, ok := s.torPost(w, r, "tage", "grenze", "groesse", "notiz")
	if !ok {
		return
	}
	tage, e1 := strconv.Atoi(f["tage"])
	grenze, e2 := strconv.Atoi(f["grenze"])
	groesse, e3 := strconv.ParseInt(f["groesse"], 10, 64)
	if errors.Join(e1, e2, e3) != nil {
		torJSON(w, &tordateien.Fehler{Meldung: "Ungültige Angaben."}, nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id, err := s.cfg.TorAblage.Anlegen(ctx, tordateien.Neu{Tage: tage, Grenze: grenze, Groesse: groesse, Notiz: f["notiz"]})
	torJSON(w, err, map[string]string{"id": id})
}

// torTeil reicht einen Teil des Chiffrats an die Ablage weiter (ohne ihn zu
// puffern). Das CSRF-Token steht im Kopf X-FW-CSRF.
func (s *Server) torTeil(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.torVoll(w, r)
	if !ok {
		return
	}
	if !checkCSRF(ss, map[string]string{"csrf": r.Header.Get("X-FW-CSRF")}) {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "meldung": "Das Formular ist abgelaufen. Bitte die Seite neu laden."})
		return
	}
	ab, err := strconv.ParseInt(r.URL.Query().Get("ab"), 10, 64)
	if err != nil || ab < 0 {
		torJSON(w, &tordateien.Fehler{Meldung: "Ungültiger Versatz."}, nil)
		return
	}
	// Langsame Anschlüsse (Befund F-04): Nur diese Route verlängert Lese-
	// und Schreibfrist des Servers (30 s) auf die Frist je Teil.
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(tordateien.TeilFrist))
	rc.SetWriteDeadline(time.Now().Add(tordateien.TeilFrist + 30*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), tordateien.TeilFrist)
	defer cancel()
	n, err := s.cfg.TorAblage.Teil(ctx, r.PathValue("id"), ab, r.Body)
	torJSON(w, err, map[string]int64{"hochgeladen": n})
}

// torFertig aktiviert die Freigabe; die Antwort nennt die Onion-Adresse.
func (s *Server) torFertig(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.torPost(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	f, err := s.cfg.TorAblage.Fertig(ctx, r.PathValue("id"))
	torJSON(w, err, map[string]any{"onion": f.Onion, "ablauf": unixZeit(f.Ablauf)})
}

// torBeenden beendet eine Freigabe vorzeitig oder bricht einen Upload ab.
func (s *Server) torBeenden(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.torPost(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	if err := s.cfg.TorAblage.Beenden(ctx, r.PathValue("id")); err != nil {
		ss.Hinweis = torMeldung(err)
	} else {
		ss.Hinweis = "Die Freigabe ist beendet: Datei und Onion-Adresse sind gelöscht."
	}
	redirect(w, r, "/")
}

func (s *Server) torAgeJS(w http.ResponseWriter, r *http.Request) {
	name, typ := "age.js", "text/javascript; charset=utf-8"
	if r.URL.Path == "/age-lizenzen.txt" {
		name, typ = "age-lizenzen.txt", "text/plain; charset=utf-8"
	}
	b, err := tordateien.WebDatei(name)
	if s.cfg.Dienst != DienstTorDateien || err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

func (s *Server) torWoerter(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.torVoll(w, r); !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(testadressen.WortlisteText()))
}
