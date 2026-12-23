// Package xmpp ist die Komponente XMPP (SPEC.md 3.3.1, 10.7): ein
// Prosody-Server für name@xmpp.HAUPTDOMAIN mit Gruppenchats, Bild- und
// Dateiupload und Push für iOS-Apps, ohne Nachrichtenarchiv.
//
// Teile mit je eigenem Konto, eigener Sandbox und eigenem AppArmor-Profil:
//
//   - Prosody (Konto prosody aus dem Paket) mit eigener Konfiguration, Daten
//     in SQLite auf einem eigenen Volume; nur Kernmodule und zwei kleine
//     eigene Module (Tagesstatistik, alte OMEMO-Geräte),
//   - der PIN-Dienst (Konto fw-xmpppin) für die öffentliche Seite unter
//     xmpp.HAUPTDOMAIN: Anleitung und Kontoerstellung mit PIN,
//   - der Broker legt Konten über Prosodys Admin-Socket an und löscht sie;
//     das Kontenregister mit Herkunft, Blöcken und PIN hält nur er.
package xmpp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Feste Namen und Pfade.
const (
	// KomponentenID ist der Name in --komponenten.
	KomponentenID = "xmpp"
	Unterdomain   = "xmpp"

	// Prosody.
	ProsodyKonto = "prosody"
	// Unit ist die eigene Unit; die des Pakets (prosody.service) bleibt
	// maskiert.
	Unit         = "familienwoelkchen-xmpp.service"
	PaketUnit    = "prosody.service"
	RunDir       = "/run/familienwoelkchen-xmpp"
	AdminSocket  = RunDir + "/admin.sock"
	PIDDatei     = RunDir + "/prosody.pid"
	HTTPPort     = 5280
	PortC2S      = 5222
	PortC2STLS   = 5223
	PortS2S      = 5269
	ProsodyBin   = "/usr/bin/prosody"
	LuaBin       = "/usr/bin/lua5.4"
	ProsodyLib   = "/usr/lib/prosody"
	WahlDir      = "/etc/familienwoelkchen/xmpp"
	WahlPfad     = WahlDir + "/wahl.json"
	PruefungPfad = WahlDir + "/pruefung.json"
	// EinstellungenPfad hält die Schalter des Adminbereichs (nur root
	// schreibt).
	EinstellungenPfad = WahlDir + "/einstellungen.json"
	// ProsodyDir gehört root mit Gruppe prosody (2750): Konfiguration,
	// eigenes Modul und Zertifikate.
	ProsodyDir = WahlDir + "/prosody"
	KonfigPfad = ProsodyDir + "/prosody.cfg.lua"
	ModulDir   = ProsodyDir + "/module"
	TLSDir     = ProsodyDir + "/tls"

	// Datenvolume (vorab belegt, Standard 500 MB aus internal/bedarf, im
	// Adminbereich vergrößerbar): Prosodys SQLite-Datenbank und die Uploads.
	VolumeDir      = "/var/lib/familienwoelkchen-xmpp-volume"
	VolumeImage    = VolumeDir + "/daten.img"
	MountUnit      = "srv-xmpp.mount"
	Mount          = "/srv/xmpp"
	DatenDir       = Mount + "/daten"
	ProsodyDB      = DatenDir + "/prosody.sqlite"
	VolumeStandard = bedarf.VolumeKlein

	// RegisterDir hält das Kontenregister des Brokers (nur root).
	RegisterDir = "/var/lib/familienwoelkchen-xmpp"
	RegisterDB  = RegisterDir + "/register.db"

	// PIN-Dienst (öffentliche Seite).
	PinKonto  = "fw-xmpppin"
	PinUnit   = "familienwoelkchen-xmpppin.service"
	PinSocket = "/run/familienwoelkchen-web/xmpp.sock"

	CaddyDir  = "/etc/caddy/familienwoelkchen-xmpp"
	CaddyHost = CaddyDir + "/host.caddy"
)

// Grenzen (SPEC.md 10.7).
const (
	// DateiMax und TagMax begrenzen Uploads je Datei und je Konto und Tag;
	// UploadTage ist die Aufbewahrung.
	DateiMax   = 20_000_000
	TagMax     = 100_000_000
	UploadTage = 7
	// OfflineTage: Nicht abgeholte Nachrichten werden danach gelöscht.
	OfflineTage = 30
	// MaxKonten ist die Höchstzahl der Konten auf dem Server, BlockMax die
	// eines Blocks.
	MaxKonten = 500
	BlockMax  = 200
	// StatistikTage ist die Länge der Tagesstatistik.
	StatistikTage = 31
	// InaktivMonate: Konten ohne An- oder Abmeldung so lange löscht der
	// tägliche Auftrag, frühestens VorwarnTage nach der Meldung an den
	// Betreiber. Gelöschte Namen bleiben SperreMonate gesperrt.
	InaktivMonate = 6
	VorwarnTage   = 14
	SperreMonate  = 12
	// GeraeteTage: OMEMO-Geräte ohne Aktivität so lange entfernt das
	// Prosody-Modul mod_fw_geraete aus der Geräteliste.
	GeraeteTage = 28
	// Raumverlauf im Arbeitsspeicher.
	RaumVerlauf    = 20
	RaumVerlaufMax = 50
)

// Host ist der Name der Konten (name@Host) und der öffentlichen Seite.
func Host(domain string) string { return Unterdomain + "." + domain }

// GruppenHost ist der Name der Gruppenchats.
func GruppenHost(domain string) string { return "gruppen." + Host(domain) }

// UploadHost ist der Name der Upload-Komponente (ohne DNS; die Dateien
// liegen unter https://xmpp.HAUPTDOMAIN/file_share/).
func UploadHost(domain string) string { return "upload." + Host(domain) }

// Namen sind die DNS-Namen der Komponente.
func Namen(domain string) []string { return []string{Host(domain), GruppenHost(domain)} }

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

// Einstellungen sind die Schalter des Adminbereichs.
type Einstellungen struct {
	// Foederation: Kontakt zu anderen XMPP-Servern (Port 5269).
	Foederation bool `json:"foederation"`
}

// Standard: Föderation an (Entscheidung des Herausgebers).
var Standard = Einstellungen{Foederation: true}

// LiesEinstellungen liest die Schalter; ohne Datei gilt der Standard.
func LiesEinstellungen(pfad string) Einstellungen {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return Standard
	}
	var e Einstellungen
	if strictjson.Decode(b, 4096, &e) != nil {
		return Standard
	}
	return e
}

// SchreibeEinstellungen ersetzt die Schalter atomar.
func SchreibeEinstellungen(pfad string, e Einstellungen) error {
	b, _ := json.MarshalIndent(e, "", "  ")
	return schreibeAtomar(pfad, append(b, '\n'))
}

// Pruefung ist das Ergebnis der letzten DNS-Prüfung beider Namen.
type Pruefung struct {
	// Aktiv: DNS passt, Caddy bedient xmpp. und gruppen.xmpp.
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

// Aktiv meldet, ob die Komponente gewählt und unter xmpp. erreichbar ist.
func Aktiv() bool { return Gewaehlt() && LiesPruefung(PruefungPfad).Aktiv }

// UnixZeit ist die aktuelle Zeit (im Test ersetzbar).
var UnixZeit = func() int64 { return time.Now().Unix() }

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

// GueltigeDomain: nur Kleinbuchstaben, Ziffern, Punkt und Bindestrich.
func GueltigeDomain(d string) bool {
	if len(d) < 3 || len(d) > 200 || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") || strings.Contains(d, "..") {
		return false
	}
	for _, c := range d {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

// CaddyHostLeer ist die Caddy-Datei ohne aktive Komponente.
const CaddyHostLeer = "# FamilienWölkchen: XMPP nicht aktiv (SPEC.md 10.7). Vom Installer oder Jobausführer geschrieben.\n"

// CaddyText sind die Host-Blöcke von xmpp. und gruppen.xmpp.: Die
// öffentliche Seite beantwortet der PIN-Dienst, Uploads (PUT) und Downloads
// unter /file_share/ Prosody über 127.0.0.1. gruppen.xmpp. braucht Caddy nur
// für das Zertifikat; der Name leitet auf die Seite um.
func CaddyText(domain string) (string, error) {
	if !GueltigeDomain(domain) {
		return "", errors.New("Hauptdomain ungültig")
	}
	return fmt.Sprintf(`# FamilienWölkchen: XMPP (SPEC.md 10.7). Vom Installer oder Jobausführer geschrieben.
https://%[1]s {
	import gemeinsam
	@upload path /file_share/*
	request_body @upload {
		max_size %[4]d
	}
	@sonst not path /file_share/*
	request_body @sonst {
		max_size 16KB
	}
	handle /stil.css {
		import stil
	}
	handle /file_share/* {
		reverse_proxy 127.0.0.1:%[3]d {
			header_up X-Forwarded-For {remote_host}
		}
	}
	handle {
		reverse_proxy unix/%[5]s {
			header_up X-FW-Client-IP {remote_host}
		}
	}
	handle_errors 502 503 504 {
		header Cache-Control "no-store"
		header Retry-After "10"
		import statisch_kopf
		respond "Der XMPP-Server ist gerade nicht erreichbar. Bitte in einer Minute neu laden." 503
	}
}

https://%[2]s {
	import gemeinsam
	redir https://%[1]s/ 302
}
`, Host(domain), GruppenHost(domain), HTTPPort, DateiMax+64*1024, PinSocket), nil
}

// Genutzt ist der belegte Platz im Dateisystem unter mount (Fehler, wenn
// dort kein eigenes Dateisystem eingehängt ist).
func Genutzt(mount string) (int64, error) {
	var s, oben syscall.Statfs_t
	if err := syscall.Statfs(mount, &s); err != nil {
		return 0, err
	}
	if err := syscall.Statfs(filepath.Dir(mount), &oben); err != nil {
		return 0, err
	}
	if s.Fsid == oben.Fsid {
		return 0, errors.New("Speicher von XMPP nicht eingehängt")
	}
	return int64(s.Blocks-s.Bfree) * int64(s.Bsize), nil
}
