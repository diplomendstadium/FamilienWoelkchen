// Package gps ist die Komponente GPS (SPEC.md 3.3.1, 10.8): Handys der
// Familie senden ihren Standort mit der freien App OwnTracks (HTTP-Format) an
// gps.HAUPTDOMAIN; angemeldet sieht der Betreiber alle Geräte und bis zu 24
// Stunden Verlauf auf einer Karte, die auf dem eigenen Server liegt.
//
// Zwei Teile mit je eigenem Konto, eigener Sandbox und eigenem
// AppArmor-Profil:
//
//   - die Verwaltung unter gps.HAUPTDOMAIN (Zugang „gps“, Konto fw-gps,
//     Benutzer hausmeister mit Passwort und TOTP),
//   - der Ortungsdienst (Konto fw-ortung, kein Netz): nimmt Standorte an,
//     löscht sie nach 24 Stunden, liefert Kartenkacheln und die öffentlichen
//     Seiten der Freigabelinks.
//
// Der Server kennt die Standorte der letzten 24 Stunden im Klartext.
package gps

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

// Feste Namen und Pfade.
const (
	// KomponentenID ist der Name in --komponenten.
	KomponentenID = "gps"
	// Dienst ist der Verwaltungszugang (Konto fw-gps, Socket
	// /run/familienwoelkchen-web/gps.sock).
	Dienst      = "gps"
	Unterdomain = "gps"

	// Ortungsdienst.
	OrtungKonto  = "fw-ortung"
	OrtungUnit   = "familienwoelkchen-ortung.service"
	OrtungDir    = "/var/lib/familienwoelkchen-ortung"
	OrtungDB     = OrtungDir + "/ortung.db"
	OrtungRunDir = "/run/familienwoelkchen-ortung"
	// APISocket bedient die Verwaltung: Primärgruppe des Dienstes, in der
	// außer ihm nur fw-gps ist (Zusatzgruppe der Verwaltungs-Unit).
	APISocket = OrtungRunDir + "/api.sock"
	APIGruppe = OrtungKonto
	// OrtungSocket legt systemd für Caddy an (Empfang und Freigabelinks).
	OrtungSocket     = "/run/familienwoelkchen-web/ortung.sock"
	OrtungSocketUnit = "familienwoelkchen-ortung.socket"
	// SchluesselPfad schützt die Prüfwerte der Gerätepasswörter.
	SchluesselPfad = "/etc/familienwoelkchen/geheim/gps-geraete.key"

	// Karte: root schreibt, alle dürfen lesen (öffentliche Daten).
	KarteDir  = "/var/lib/familienwoelkchen-karte"
	KartePfad = KarteDir + "/deutschland.pmtiles"
	// KarteStandPfad nennt den Prüfwert der eingerichteten Karte.
	KarteStandPfad = KarteDir + "/stand.json"

	// Wahl, Prüfergebnis und Caddy-Datei.
	WahlDir      = "/etc/familienwoelkchen/gps"
	WahlPfad     = WahlDir + "/wahl.json"
	PruefungPfad = WahlDir + "/pruefung.json"
	CaddyDir     = "/etc/caddy/familienwoelkchen-gps"
	CaddyHost    = CaddyDir + "/host.caddy"
	// WebSocket ist der Socket der Verwaltung.
	WebSocket = "/run/familienwoelkchen-web/" + Dienst + ".sock"
)

// Grenzen (SPEC.md 10.8).
const (
	// Aufbewahrung: Kein Standort bleibt länger gespeichert.
	Aufbewahrung = 24 * time.Hour
	MaxGeraete   = 20
	MaxFreigaben = 20
	// MinAbstand: dichter gemeldete Standorte eines Geräts werden verworfen.
	MinAbstand = 5 * time.Second
	// MaxVorlauf ist die geduldete Abweichung einer vorgehenden Handyuhr.
	MaxVorlauf = 5 * time.Minute
	// MaxMeldung begrenzt eine Meldung der App.
	MaxMeldung = 16 << 10
	// MaxName ist die Länge eines Gerätenamens.
	MaxName = 30
	// MaxVerlauf ist die Höchstzahl der Punkte, die eine Verlaufsabfrage liefert.
	MaxVerlauf = 2000
)

// Stunden sind die wählbaren Laufzeiten eines Freigabelinks.
var Stunden = []int{4, 8, 12, 24}

// GueltigeStunden prüft eine Laufzeit.
func GueltigeStunden(n int) bool {
	for _, s := range Stunden {
		if s == n {
			return true
		}
	}
	return false
}

// Host ist der Name der Komponente.
func Host(domain string) string { return Unterdomain + "." + domain }

// Wahl und Prüfergebnis haben dasselbe Format wie bei den Tor-Freigaben.
type Pruefung = tordateien.Pruefung

// LiesWahl liest die Wahl; ohne Datei gilt die Komponente als nicht gewählt.
func LiesWahl(pfad string) bool { return tordateien.LiesWahl(pfad) }

// WahlBekannt meldet, ob eine Wahl gespeichert ist (Update: neue Komponente).
func WahlBekannt(pfad string) bool { return tordateien.WahlBekannt(pfad) }

// SchreibeWahl ersetzt die Wahl atomar.
func SchreibeWahl(pfad string, gewaehlt bool) error { return tordateien.SchreibeWahl(pfad, gewaehlt) }

// LiesPruefung liest das Ergebnis der letzten DNS-Prüfung.
func LiesPruefung(pfad string) Pruefung { return tordateien.LiesPruefung(pfad) }

// SchreibePruefung ersetzt das Prüfergebnis atomar.
func SchreibePruefung(pfad string, p Pruefung) error { return tordateien.SchreibePruefung(pfad, p) }

// Gewaehlt liest die Wahl am festen Pfad.
func Gewaehlt() bool { return LiesWahl(WahlPfad) }

// Aktiv meldet, ob die Komponente gewählt und unter gps. erreichbar ist.
func Aktiv() bool { return Gewaehlt() && LiesPruefung(PruefungPfad).Aktiv }

// CaddyHostLeer ist die Caddy-Datei ohne aktive Komponente.
const CaddyHostLeer = "# FamilienWölkchen: GPS nicht aktiv (SPEC.md 10.8). Vom Installer oder Jobausführer geschrieben.\n"

// CaddyText ist der Host-Block von gps.HAUPTDOMAIN: Empfang, Freigabelinks
// und Kartenprogramm gehen an den Ortungsdienst, alles andere an die
// Verwaltung mit Anmeldung.
func CaddyText(domain string) (string, error) {
	if !tordateien.GueltigeDomain(domain) {
		return "", errors.New("Hauptdomain ungültig")
	}
	return fmt.Sprintf(`# FamilienWölkchen: GPS (SPEC.md 10.8). Vom Installer oder Jobausführer geschrieben.
https://%s {
	import gemeinsam
	request_body {
		max_size 64KB
	}
	handle /stil.css {
		import stil
	}
	@ortung path /pub /ort/* /karte/*
	handle @ortung {
		reverse_proxy unix/%s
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
		respond "GPS ist gerade nicht erreichbar. Bitte in einer Minute neu laden." 503
	}
}
`, Host(domain), OrtungSocket, WebSocket), nil
}

// OSMLink verweist auf einen Ort bei openstreetmap.org. Erst der Klick
// verrät den Ort dort.
func OSMLink(lat, lon float64) string {
	return fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.6f&mlon=%.6f#map=16/%.6f/%.6f", lat, lon, lat, lon)
}

// AppLink ist der Einrichtungslink von OwnTracks (Android ab 2.6.0). Die App
// zeigt die Werte erst zur Ansicht und übernimmt sie nach Bestätigung. Der
// Link enthält das Passwort im Klartext: nur dort zeigen, wo es ohnehin steht.
func AppLink(adresse, login, passwort string) string {
	kurz := strings.ReplaceAll(login, "-", "")
	b, err := json.Marshal(struct {
		Typ        string `json:"_type"`
		Modus      int    `json:"mode"` // 3 = HTTP
		URL        string `json:"url"`
		Benutzer   string `json:"username"`
		Passwort   string `json:"password"`
		Geraet     string `json:"deviceId"`
		Kuerzel    string `json:"tid"`
		Schluessel string `json:"encryptionKey"` // leer: HTTPS schützt schon
	}{"configuration", 3, adresse, login, passwort, "handy", kurz[:min(len(kurz), 2)], ""})
	if err != nil {
		return ""
	}
	// Die App verlangt Standard-Base64 mit Füllzeichen; + / = müssen in der
	// Adresse maskiert sein.
	return "owntracks:///config?inline=" + url.QueryEscape(base64.StdEncoding.EncodeToString(b))
}

// NamePruefen bereinigt und prüft einen Gerätenamen.
func NamePruefen(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if n := len([]rune(s)); n < 1 || n > MaxName {
		return "", &Fehler{Meldung: fmt.Sprintf("Der Name braucht 1 bis %d Zeichen.", MaxName)}
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2060 && r <= 0x2069) || r == 0xfeff {
			return "", &Fehler{Meldung: "Der Name enthält unzulässige Zeichen."}
		}
	}
	return s, nil
}

// Fehler ist ein Fachfehler mit verständlicher Meldung.
type Fehler struct{ Meldung string }

func (f *Fehler) Error() string { return f.Meldung }

// ErrUnbekannt: Gerät oder Freigabe gibt es nicht (mehr).
var ErrUnbekannt = &Fehler{Meldung: "Dieses Gerät oder diese Freigabe gibt es nicht mehr."}
