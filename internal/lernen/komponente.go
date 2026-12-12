package lernen

// Komponente Lernspiele (SPEC.md 3.3.1, 10.5): Wahl, DNS-Prüfung und die
// Caddy-Dateien. Die Lernspiele sind wählbar wie Etherpad. Gewählt heißt:
// Der Dienst läuft. Aktiv heißt zusätzlich: lernen.HAUPTDOMAIN zeigt
// nachweislich auf diesen Server, Caddy bedient den Namen und leitet die
// früheren Adressen unter /werkzeuge/ dorthin weiter. Ohne passendes DNS
// (etwa nach dem Update auf v1.8) bleiben die Lernspiele inaktiv; der
// Adminbereich zeigt dann, was am DNS fehlt. So stellt Caddy nie
// aussichtslose Zertifikatsanfragen.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Wahl ist der Inhalt von WahlPfad.
type Wahl struct {
	Gewaehlt bool `json:"gewaehlt"`
}

// LiesWahl liest die Wahl. Fehlt die Datei, gelten die Lernspiele als
// gewählt (Update auf v1.8: die Spiele gab es vorher unter den Werkzeugen);
// eine unlesbare Datei gilt als abgewählt.
func LiesWahl(pfad string) bool {
	b, err := os.ReadFile(pfad)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	var w Wahl
	if err != nil || strictjson.Decode(b, 4096, &w) != nil {
		return false
	}
	return w.Gewaehlt
}

// Gewaehlt liest die Wahl am festen Pfad.
func Gewaehlt() bool { return LiesWahl(WahlPfad) }

// Pruefung ist das Ergebnis der letzten DNS-Prüfung (PruefungPfad).
type Pruefung struct {
	// Aktiv: DNS passt, Caddy bedient lernen.HAUPTDOMAIN.
	Aktiv    bool  `json:"aktiv"`
	Geprueft int64 `json:"geprueft"`
	// Befund nennt, was am DNS nicht passt (nur Namen und Adressen aus
	// öffentlichem DNS).
	Befund []string `json:"befund,omitempty"`
	// Zertifikat: Caddy liefert für den Namen ein gültiges Zertifikat aus
	// (nur nach einer Prüfung mit aktivem Namen aussagekräftig).
	Zertifikat bool `json:"zertifikat"`
}

// LiesPruefung liest das Prüfergebnis; ohne Datei ist nichts geprüft.
func LiesPruefung(pfad string) Pruefung {
	var p Pruefung
	b, err := os.ReadFile(pfad)
	if err != nil || strictjson.Decode(b, 16<<10, &p) != nil {
		return Pruefung{}
	}
	if len(p.Befund) > 20 {
		p.Befund = p.Befund[:20]
	}
	return p
}

// Aktiv meldet, ob die Lernspiele gewählt und erreichbar eingerichtet sind.
func Aktiv() bool { return Gewaehlt() && LiesPruefung(PruefungPfad).Aktiv }

// SchreibeWahl ersetzt die Wahl atomar (0644, nur root schreibt).
func SchreibeWahl(pfad string, gewaehlt bool) error {
	b, _ := json.MarshalIndent(Wahl{Gewaehlt: gewaehlt}, "", "  ")
	return schreibeAtomar(pfad, append(b, '\n'))
}

// SchreibePruefung ersetzt das Prüfergebnis atomar.
func SchreibePruefung(pfad string, p Pruefung) error {
	if p.Befund == nil {
		p.Befund = []string{}
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	return schreibeAtomar(pfad, append(b, '\n'))
}

func schreibeAtomar(pfad string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		return err
	}
	tmp := pfad + ".neu"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, pfad); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// DienstKonfig ist der Inhalt von KonfigPfad (vom Installer geschrieben).
type DienstKonfig struct {
	Hauptdomain string `json:"hauptdomain"`
}

// LiesKonfig liest die Dienstkonfiguration.
func LiesKonfig(pfad string) (DienstKonfig, error) {
	var k DienstKonfig
	b, err := os.ReadFile(pfad)
	if err != nil {
		return k, err
	}
	if err := strictjson.Decode(b, 4096, &k); err != nil {
		return k, err
	}
	if !gueltigeDomain(k.Hauptdomain) {
		return k, errors.New("Hauptdomain ungültig")
	}
	return k, nil
}

// KonfigText ist der Inhalt von KonfigPfad.
func KonfigText(domain string) []byte {
	b, _ := json.MarshalIndent(DienstKonfig{Hauptdomain: domain}, "", "  ")
	return append(b, '\n')
}

// gueltigeDomain: nur Kleinbuchstaben, Ziffern, Punkt und Bindestrich (die
// Domain landet in Caddy-Dateien und Seiten).
func gueltigeDomain(d string) bool {
	if len(d) < 3 || len(d) > 200 || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
		return false
	}
	for _, c := range d {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return false
		}
	}
	return !strings.Contains(d, "..")
}

// Host ist der Name der Lernspiele.
func Host(domain string) string { return Unterdomain + "." + domain }

// Leertexte der Caddy-Dateien (inaktiv oder abgewählt).
const (
	CaddyHostLeer      = "# FamilienWölkchen: Lernspiele nicht aktiv (SPEC.md 10.5). Vom Installer oder Jobausführer geschrieben.\n"
	CaddyUmleitungLeer = "# FamilienWölkchen: Lernspiele nicht aktiv, keine Weiterleitung (SPEC.md 10.5).\n"
)

// CaddyTexte liefert Host-Block und Weiterleitungen für eine aktive
// Komponente. Der Host-Block nutzt die Schnipsel „gemeinsam“, „stil“ und
// „statisch_kopf“ des Caddyfiles. Caddy ersetzt X-FW-Client-IP durch die
// Clientadresse; der Dienst nutzt sie nur flüchtig für die Grenzen.
func CaddyTexte(domain string) (host, umleitung string, err error) {
	if !gueltigeDomain(domain) {
		return "", "", errors.New("Hauptdomain ungültig")
	}
	h := Host(domain)
	host = fmt.Sprintf(`# FamilienWölkchen: Lernspiele (SPEC.md 10.5). Vom Installer oder Jobausführer geschrieben.
https://%s {
	import gemeinsam
	request_body {
		max_size 16KB
	}
	handle /stil.css {
		import stil
	}
	handle {
		reverse_proxy unix/%s {
			header_up X-FW-Client-IP {remote_host}
		}
	}
	handle_errors 502 503 504 {
		header Cache-Control "no-store"
		header Retry-After "10"
		import statisch_kopf
		respond "Die Lernspiele sind gerade nicht erreichbar. Bitte in einer Minute neu laden." 503
	}
}
`, h, WebSocket)
	var b strings.Builder
	b.WriteString("# FamilienWölkchen: frühere Adressen der Lernspiele (bis v1.7 unter /werkzeuge/).\n")
	for _, a := range Apps {
		for _, endung := range []string{".html", ".webmanifest"} {
			fmt.Fprintf(&b, "redir /werkzeuge/%s%s https://%s/%s%s 301\n", a, endung, h, a, endung)
		}
	}
	return host, b.String(), nil
}

// AlteWerkzeugdateien sind die Dateien der Spiele unter /werkzeuge/ bis
// v1.7; der Installer entfernt sie.
func AlteWerkzeugdateien() []string {
	var l []string
	for _, a := range Apps {
		l = append(l, a+".html", a+".webmanifest")
		for _, px := range []string{"180", "192", "512"} {
			l = append(l, "symbole/"+a+"-"+px+".png")
		}
	}
	return l
}

// UnixZeit für die Prüfung (im Test ersetzbar).
var UnixZeit = func() int64 { return time.Now().Unix() }
