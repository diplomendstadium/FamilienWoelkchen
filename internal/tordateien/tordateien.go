// Package tordateien ist die Komponente Tor-Freigaben (SPEC.md 3.3.1, 10.6):
// Der Betreiber verschlüsselt eine Datei im Browser mit einem Passwort (age,
// scrypt) und gibt sie über einen eigenen Onion-Dienst je Freigabe frei.
//
// Vier Teile mit je eigenem Konto, eigener Sandbox und eigenem
// AppArmor-Profil:
//
//   - die Verwaltung unter tor.HAUPTDOMAIN (Zugang „tordateien“, Konto
//     fw-tordateien, Benutzer hausmeister mit Passwort und TOTP),
//   - die Ablage (Konto fw-torablage): hält Chiffrate, Freigabeliste und
//     Zähler, liefert über einen Unix-Socket ohne Netz an Tor aus und beendet
//     Freigaben bei Ablauf, Abbruch und letztem Download,
//   - eine eigene Tor-Instanz nur für Onion-Dienste (Konto fw-toronion, ohne
//     SOCKS- und Steuerport, mit PoW-Schutz),
//   - der Broker, der für die Ablage nur Onion-Dienste anlegt und entfernt;
//     die geheimen Onion-Schlüssel sieht nur er und Tor.
//
// Der Server sieht weder Passwort noch Klartext, Dateiname oder Dateityp:
// Der Browser verschlüsselt ein tar-Archiv mit genau einer Datei.
package tordateien

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Feste Namen und Pfade.
const (
	// KomponentenID ist der Name in --komponenten.
	KomponentenID = "torfreigaben"
	// Dienst ist der Verwaltungszugang (Konto fw-tordateien, Socket
	// /run/familienwoelkchen-web/tordateien.sock); er antwortet unter
	// tor.HAUPTDOMAIN.
	Dienst      = "tordateien"
	Unterdomain = "tor"

	// Ablage.
	AblageKonto  = "fw-torablage"
	AblageUnit   = "familienwoelkchen-torablage.service"
	AblageDir    = "/var/lib/familienwoelkchen-torablage"
	AblageRunDir = "/run/familienwoelkchen-torablage"
	// OnionSocket bedient Tor: Socket-Unit mit Gruppe fw-toronion, eigenes
	// Verzeichnis (das Laufzeitverzeichnis der Ablage endet mit dem Dienst).
	OnionSocket     = "/run/familienwoelkchen-torablage-onion/onion.sock"
	OnionSocketUnit = "familienwoelkchen-torablage.socket"
	// APISocket bedient die Verwaltung: Primärgruppe der Ablage, in der
	// außer ihr nur fw-tordateien ist (Zusatzgruppe der Verwaltungs-Unit).
	APISocket = AblageRunDir + "/api.sock"
	APIGruppe = AblageKonto

	// Datenvolume der Chiffrate (vorab belegt, Standard 500 MB aus
	// internal/bedarf, im Adminbereich vergrößerbar).
	VolumeDir      = AblageDir + "-volume"
	VolumeImage    = VolumeDir + "/daten.img"
	MountUnit      = "srv-torablage.mount"
	Mount          = "/srv/torablage"
	VolumeStandard = bedarf.VolumeKlein

	// Tor-Instanz der Onion-Dienste.
	OnionKonto    = "fw-toronion"
	OnionUnit     = "familienwoelkchen-toronion.service"
	OnionStateDir = "/var/lib/familienwoelkchen-toronion"
	// OnionDienstDir enthält je Freigabe ein Verzeichnis mit Schlüssel.
	OnionDienstDir = OnionStateDir + "/dienste"
	// OnionKonfigDir gehört root mit Gruppe fw-toronion (2750): Der Broker
	// schreibt torrc und je Dienst den Seed des Schlüssels, Tor liest sie.
	OnionKonfigDir     = "/etc/familienwoelkchen/toronion"
	OnionTorrc         = OnionKonfigDir + "/torrc"
	OnionSchluesselDir = OnionKonfigDir + "/schluessel"

	// Wahl, Prüfergebnis und Caddy-Datei.
	WahlDir      = "/etc/familienwoelkchen/tordateien"
	WahlPfad     = WahlDir + "/wahl.json"
	PruefungPfad = WahlDir + "/pruefung.json"
	CaddyDir     = "/etc/caddy/familienwoelkchen-tordateien"
	CaddyHost    = CaddyDir + "/host.caddy"
	// WebSocket ist der Socket der Verwaltung unter tor.HAUPTDOMAIN.
	WebSocket = "/run/familienwoelkchen-web/" + Dienst + ".sock"
)

// Grenzen (SPEC.md 10.6).
const (
	// MaxAktiv ist die Höchstzahl gleichzeitig aktiver Freigaben (je eine
	// Onion-Adresse).
	MaxAktiv = 20
	// MaxDatei ist die größte Datei (Klartext, ohne tar- und age-Rahmen).
	MaxDatei = 1_000_000_000
	// MaxChiffrat begrenzt das Chiffrat: Datei, tar-Rahmen (höchstens
	// 64 KiB mit langem Namen) und age (Kopf unter 1 KiB, 16 Bytes je 64 KiB).
	MaxChiffrat = MaxDatei + MaxDatei/4096 + 128<<10
	// MaxTage ist die längste Laufzeit, Aufbewahren die Sichtbarkeit beendeter
	// Freigaben in der Liste.
	MaxTage     = 31
	Aufbewahren = 30 * 24 * time.Hour
	// MaxTeil ist ein Teil des Uploads.
	MaxTeil = 8 << 20
	// TeilFrist ist die Zeit für einen Teil von Browser bis Ablage (Befund
	// F-04): 8 MiB in 10 Minuten reichen bis etwa 0,11 Mbit/s. Die übrigen
	// Fristen der Verwaltungen bleiben kurz.
	TeilFrist = 10 * time.Minute
	// KopfGrenze: Bis zu dieser Länge liefert die Ablage den Anfang des
	// Chiffrats ungezählt aus (Passwortprüfung und Dateiname vor dem Download).
	KopfGrenze = 128 << 10
	// MaxNotiz ist die Länge der Notiz des Betreibers (nur in der Verwaltung).
	MaxNotiz = 80
)

// Limits sind die wählbaren Downloadgrenzen (0: unbegrenzt bis zum Ablauf).
var Limits = []int{1, 10, 0}

// GueltigesLimit prüft eine Downloadgrenze.
func GueltigesLimit(n int) bool {
	for _, l := range Limits {
		if n == l {
			return true
		}
	}
	return false
}

// Host ist der Name der Verwaltung.
func Host(domain string) string { return Unterdomain + "." + domain }

// Wahl ist der Inhalt von WahlPfad.
type Wahl struct {
	Gewaehlt bool `json:"gewaehlt"`
}

// LiesWahl liest die Wahl; ohne oder mit unlesbarer Datei gilt die
// Komponente als nicht gewählt.
func LiesWahl(pfad string) bool {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return false
	}
	var w Wahl
	if strictjson.Decode(b, 4096, &w) != nil {
		return false
	}
	return w.Gewaehlt
}

// Gewaehlt liest die Wahl am festen Pfad.
func Gewaehlt() bool { return LiesWahl(WahlPfad) }

// WahlBekannt meldet, ob eine Wahl gespeichert ist (Update: neue Komponente).
func WahlBekannt(pfad string) bool {
	_, err := os.Stat(pfad)
	return err == nil
}

// SchreibeWahl ersetzt die Wahl atomar (0644, nur root schreibt).
func SchreibeWahl(pfad string, gewaehlt bool) error {
	b, _ := json.MarshalIndent(Wahl{Gewaehlt: gewaehlt}, "", "  ")
	return schreibeAtomar(pfad, append(b, '\n'))
}

// Pruefung ist das Ergebnis der letzten DNS-Prüfung von tor.HAUPTDOMAIN.
type Pruefung struct {
	// Aktiv: DNS passt, Caddy bedient tor.HAUPTDOMAIN.
	Aktiv      bool     `json:"aktiv"`
	Geprueft   int64    `json:"geprueft"`
	Befund     []string `json:"befund,omitempty"`
	Zertifikat bool     `json:"zertifikat"`
	// Grund nennt, warum ein Update die neue Komponente nicht eingeschaltet
	// hat (leer: gewählt oder bewusst abgewählt).
	Grund string `json:"grund,omitempty"`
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

// SchreibePruefung ersetzt das Prüfergebnis atomar.
func SchreibePruefung(pfad string, p Pruefung) error {
	if p.Befund == nil {
		p.Befund = []string{}
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	return schreibeAtomar(pfad, append(b, '\n'))
}

// Aktiv meldet, ob die Komponente gewählt und unter tor. erreichbar ist.
func Aktiv() bool { return Gewaehlt() && LiesPruefung(PruefungPfad).Aktiv }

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

// CaddyHostLeer ist die Caddy-Datei ohne aktive Komponente.
const CaddyHostLeer = "# FamilienWölkchen: Tor-Freigaben nicht aktiv (SPEC.md 10.6). Vom Installer oder Jobausführer geschrieben.\n"

// CaddyText ist der Host-Block von tor.HAUPTDOMAIN. Nur die Teile des
// Uploads dürfen größer als 64 KB sein (wie bei den übrigen Verwaltungen); die Verwaltung prüft Sitzung,
// CSRF-Token und Länge jedes Teils selbst.
func CaddyText(domain string) (string, error) {
	if !gueltigeDomain(domain) {
		return "", errors.New("Hauptdomain ungültig")
	}
	return fmt.Sprintf(`# FamilienWölkchen: Tor-Freigaben (SPEC.md 10.6). Vom Installer oder Jobausführer geschrieben.
https://%s {
	import gemeinsam
	@teil path_regexp teil ^/freigaben/[0-9a-f]{16}/teil$
	request_body @teil {
		max_size 9MB
	}
	@sonst not path_regexp ^/freigaben/[0-9a-f]{16}/teil$
	request_body @sonst {
		max_size 64KB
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
		respond "Die Verwaltung der Tor-Freigaben ist gerade nicht erreichbar. Bitte in einer Minute neu laden." 503
	}
}
`, Host(domain), WebSocket), nil
}

// GueltigeDomain prüft eine Hauptdomain (auch für die Komponente GPS).
func GueltigeDomain(d string) bool { return gueltigeDomain(d) }

// gueltigeDomain: nur Kleinbuchstaben, Ziffern, Punkt und Bindestrich.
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

// UnixZeit für die Prüfung (im Test ersetzbar).
var UnixZeit = func() int64 { return time.Now().Unix() }

// GueltigeID prüft die Kennung einer Freigabe (16 Hexziffern).
func GueltigeID(id string) bool {
	if len(id) != 16 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
