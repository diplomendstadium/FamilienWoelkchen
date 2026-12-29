package xmpp

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ZaehlerModul ist das eigene Prosody-Modul für die Statistik: Es zählt je
// Tag die gesendeten Nachrichten der eigenen Konten (Einzel- und
// Gruppenchat) und die Zahl der Konten mit Anmeldung, ohne Absender,
// Empfänger oder Inhalte (SPEC.md 10.7). Prosody selbst führt keine solchen
// Zähler.
//
//go:embed mod_fw_zaehler.lua
var ZaehlerModul []byte

// ZaehlerDatei ist der Dateiname des Moduls in ModulDir.
const ZaehlerDatei = "mod_fw_zaehler.lua"

// ZaehlerStore ist der Name des Speichers, in dem das Modul die Tageswerte
// ablegt (Prosody-SQL-Tabelle „prosody“, user = Tag JJJJ-MM-TT).
const ZaehlerStore = "fw_zaehler"

// GeraeteModul ist das eigene Prosody-Modul für alte OMEMO-Geräte: Es hält
// je Gerät den Tag der letzten Aktivität fest und entfernt Geräte ohne
// Aktivität seit GeraeteTage Tagen samt Schlüsselbündel (SPEC.md 10.7).
//
//go:embed mod_fw_geraete.lua
var GeraeteModul []byte

// GeraeteDatei ist der Dateiname des Moduls in ModulDir.
const GeraeteDatei = "mod_fw_geraete.lua"

// StanzaIDModul ist das eigene Prosody-Modul der Gruppenkomponente: Es gibt
// jeder Gruppennachricht eine stabile ID (XEP-0359), auf die sich Reaktionen
// beziehen, ohne ein Archiv zu führen (SPEC.md 10.7).
//
//go:embed mod_fw_stanzaid.lua
var StanzaIDModul []byte

// StanzaIDDatei ist der Dateiname des Moduls in ModulDir.
const StanzaIDDatei = "mod_fw_stanzaid.lua"

// Module sind die eigenen Prosody-Module (Dateiname → Inhalt).
func Module() map[string][]byte {
	return map[string][]byte{ZaehlerDatei: ZaehlerModul, GeraeteDatei: GeraeteModul, StanzaIDDatei: StanzaIDModul}
}

func modulPruefwert() string {
	h := sha256.New()
	for _, n := range []string{ZaehlerDatei, GeraeteDatei, StanzaIDDatei} {
		h.Write([]byte(n + "\x00"))
		h.Write(Module()[n])
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// KonfigDaten sind die Eingaben der Prosody-Konfiguration.
type KonfigDaten struct {
	// IPv6: Der Server hat öffentliches IPv6; sonst lauscht Prosody nur auf IPv4.
	IPv6        bool
	Domain      string
	Foederation bool
	// UploadGesamt begrenzt alle Uploads zusammen (Bytes).
	UploadGesamt uint64
}

// UploadGesamt lässt vom Volume ein Viertel, höchstens 256 MB, für die
// Datenbank frei.
func UploadGesamt(volume uint64) uint64 {
	rest := min(volume/4, 256_000_000)
	if volume <= rest {
		return 0
	}
	return volume - rest
}

// Konfig erzeugt prosody.cfg.lua. Alle Werte sind fest oder geprüft; die
// Domain enthält nur Kleinbuchstaben, Ziffern, Punkt und Bindestrich.
func Konfig(d KonfigDaten) (string, error) {
	if !GueltigeDomain(d.Domain) {
		return "", errors.New("Hauptdomain ungültig")
	}
	if d.UploadGesamt < DateiMax {
		return "", errors.New("Speicher für Uploads zu klein")
	}
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("-- FamilienWölkchen: Prosody-Konfiguration (SPEC.md 10.7). Vom Installer und")
	w("-- Jobausführer geschrieben; Änderungen gehen beim nächsten Abgleich verloren.")
	w("")
	w("pidfile = %q", PIDDatei)
	w("admin_socket = %q", AdminSocket)
	w("-- Prosody setzt sonst umask 027; der Broker (Gruppe prosody) braucht Schreibrecht am Admin-Socket.")
	w(`umask = "007"`)
	w("data_path = %q", DatenDir)
	w("plugin_paths = { %q }", ModulDir)
	w("certificates = %q", TLSDir)
	w("-- Nur Warnungen und Fehler ins Journal; keine Adressen im Normalbetrieb.")
	w(`log = { { levels = { min = "warn" }, to = "stdout" } }`)
	w("admins = { }")
	w("")
	// Prüfwert der eigenen Module: Ändert ein Update ein Modul, ändert sich
	// die Konfiguration, und Prosody startet neu (lädt das Modul neu).
	w("-- Eigene Module: %s", modulPruefwert())
	w("-- Nur Kernmodule (dazu Zähl- und Gerätemodul). Aus bleiben: Registrierung über die")
	w("-- App, Nachrichtenarchiv (MAM), Anrufhilfen (TURN/STUN), Proxys, Weboberflächen.")
	w("modules_enabled = {")
	for _, m := range []string{"roster", "saslauth", "tls", "disco", "carbons", "pep", "blocklist", "vcard4", "vcard_legacy",
		"private", "bookmarks", "smacks", "csi_simple", "cloud_notify", "ping", "time", "limits", "account_activity",
		"admin_shell", "fw_zaehler", "fw_geraete"} {
		w("\t%q;", m)
	}
	w("}")
	w("fw_geraete_tage = %d", GeraeteTage)
	if d.Foederation {
		w("modules_disabled = { }")
	} else {
		w("-- Föderation aus: kein Kontakt zu anderen XMPP-Servern.")
		w(`modules_disabled = { "s2s" }`)
	}
	w("allow_registration = false")
	w(`authentication = "internal_hashed"`)
	w("c2s_require_encryption = true")
	w("s2s_require_encryption = true")
	w("s2s_secure_auth = true")
	w(`ssl = { protocol = "tlsv1_2+" }`)
	w(`storage = "sql"`)
	w(`sql = { driver = "SQLite3", database = "prosody.sqlite" }`)
	w("")
	if !d.IPv6 {
		w("-- Server ohne IPv6: nur auf IPv4 lauschen.")
		w(`interfaces = { "0.0.0.0" }`)
	}
	w("c2s_ports = { %d }", PortC2S)
	w("c2s_direct_tls_ports = { %d }", PortC2STLS)
	w("s2s_ports = { %d }", PortS2S)
	w("-- HTTP nur für Caddy (Uploads unter /file_share/).")
	w("http_ports = { %d }", HTTPPort)
	w(`http_interfaces = { "127.0.0.1" }`)
	w("https_ports = { }")
	w(`trusted_proxies = { "127.0.0.1" }`)
	w(`limits = { c2s = { rate = "10kb/s", burst = "2s" }, s2sin = { rate = "30kb/s", burst = "2s" } }`)
	w("-- Push für iOS-Apps: nur ein inhaltsloses „Es gibt etwas Neues“.")
	w("push_notification_with_body = false")
	w("push_notification_with_sender = false")
	w("")
	w("VirtualHost %q", Host(d.Domain))
	w("")
	w("-- Gruppenchats: nur Mitglieder, Räume legen nur eigene Konten an, Verlauf")
	w("-- nur im Arbeitsspeicher (ohne Archivmodul). fw_stanzaid gibt Nachrichten die")
	w("-- IDs, auf die sich Reaktionen beziehen.")
	w("Component %q %q", GruppenHost(d.Domain), "muc")
	w(`	modules_enabled = { "fw_stanzaid" }`)
	w(`	restrict_room_creation = "local"`)
	w("	muc_room_default_members_only = true")
	w("	muc_room_default_public = false")
	w("	muc_room_default_persistent = true")
	w("	muc_room_default_history_length = %d", RaumVerlauf)
	w("	max_history_messages = %d", RaumVerlaufMax)
	w("")
	w("-- Bild- und Dateiupload: %d Tage, %d MB je Datei, %d MB je Konto und Tag.", UploadTage, DateiMax/1_000_000, TagMax/1_000_000)
	w("Component %q %q", UploadHost(d.Domain), "http_file_share")
	w("	http_file_share_size_limit = %d", DateiMax)
	w("	http_file_share_daily_quota = %d", TagMax)
	w("	http_file_share_global_quota = %d", d.UploadGesamt)
	w("	http_file_share_expires_after = %d", UploadTage*24*3600)
	w("	http_host = %q", Host(d.Domain))
	w("	http_external_url = %q", "https://"+Host(d.Domain)+"/")
	return b.String(), nil
}
