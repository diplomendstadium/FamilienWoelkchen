// Package lernen ist der Dienst der Lernspiele (SPEC.md 10.5): 1x1-Trainer
// und Erdkundig unter https://lernen.HAUPTDOMAIN/ mit gemeinsamen Konten für
// Kinder, Einladungscodes, Spielständen und Bestenlisten auf dem Server.
//
// Der Dienst läuft als eigenes Konto fw-lernen mit eigener SQLite-Datenbank.
// Caddy erreicht ihn über einen Unix-Socket (Weboberfläche und JSON-Schnitt-
// stelle der Spiele), der Adminbereich über einen zweiten Socket mit fester
// Operationsliste (lokalrpc). Spiellogik läuft im Browser; der Server nimmt
// nur einzelne Antworten an, prüft sie gegen feste Aufgaben- und Fragen-IDs
// und Plausibilitätsgrenzen und berechnet Abzeichen, Kronen und Bestenlisten
// selbst. Ohne Konto spielen die Seiten wie bisher nur im Browser.
package lernen

import (
	"time"
)

// Feste Namen und Pfade.
const (
	SystemKonto = "fw-lernen"
	Unit        = "familienwoelkchen-lernen.service"
	SocketUnit  = "familienwoelkchen-lernen.socket"
	StateDir    = "/var/lib/familienwoelkchen-lernen"
	DBPfad      = StateDir + "/lernen.db"
	// SchluesselPfad ist der HMAC-Schlüssel der Einladungscodes (nur root
	// liest; der Dienst erhält ihn über LoadCredential). Er liegt getrennt
	// von der Datenbank und gehört nicht in die Sicherung: Ohne ihn sind
	// offene Codes nach einer Wiederherstellung auf neuem Server ungültig.
	SchluesselPfad = "/etc/familienwoelkchen/geheim/lernen-codes.key"
	// SchluesselLaenge ist die Mindestlänge des Schlüssels in Bytes.
	SchluesselLaenge = 32
	// SchluesselCredential ist der Name unter $CREDENTIALS_DIRECTORY.
	SchluesselCredential = "codeschluessel"
	RunDir               = "/run/familienwoelkchen-lernen"
	// WebSocket legt systemd an (lernen.socket); nur Caddy darf verbinden.
	WebSocket = "/run/familienwoelkchen-web/lernen.sock"
	// RPCSocket erreichen root (Broker, Jobausführer) und die Gruppe
	// RPCGruppe (Adminbereich); jede Operation prüft zusätzlich das Konto.
	RPCSocket = RunDir + "/rpc.sock"
	RPCGruppe = "fw-lernen-rpc"
	// WahlDir enthält Wahl und DNS-Prüfung der Komponente (nur root schreibt).
	WahlDir      = "/etc/familienwoelkchen/lernen"
	WahlPfad     = WahlDir + "/wahl.json"
	PruefungPfad = WahlDir + "/pruefung.json"
	// KonfigPfad nennt die Hauptdomain (Installer schreibt).
	KonfigPfad = "/etc/familienwoelkchen/lernen.json"
	// CaddyDir enthält die vom Installer und Jobausführer geschriebenen
	// Caddy-Dateien: den Host lernen.HAUPTDOMAIN und die Weiterleitungen
	// der früheren Adressen unter /werkzeuge/.
	CaddyDir       = "/etc/caddy/familienwoelkchen-lernen"
	CaddyHost      = CaddyDir + "/host.caddy"
	CaddyUmleitung = CaddyDir + "/umleitung.caddy"
	// Unterdomain ist der Name der Lernspiele unter der Hauptdomain.
	Unterdomain = "lernen"
)

// Kontaktadressen der Spiele (Aliase der Hauptdomain, SPEC.md 15.1).
const (
	AliasEinmaleins = "1x1"
	AliasErdkundig  = "erdkundig"
)

// Fristen (SPEC.md 8.1, 10.5).
const (
	// CodeGueltig: Einladungscodes gelten acht Wochen ab Erstellung.
	CodeGueltig = 8 * 7 * 24 * time.Hour
	// LoeschFrist: Ein selbst gelöschtes Konto bleibt so lange deaktiviert;
	// eine Anmeldung in dieser Zeit hebt die Löschung auf.
	LoeschFrist = 24 * time.Hour
	// InaktivMonate: Konten ohne gespielten Tag werden danach gelöscht.
	InaktivMonate = 12
	// SitzungLeerlauf: Eine Anmeldung gilt 12 Stunden ab der letzten Interaktion.
	SitzungLeerlauf = 12 * time.Hour
	// StatistikMonate begrenzt die Tagessummen der Statistik.
	StatistikMonate = 13
)

// Grenzen.
const (
	PasswortMin    = 6
	PasswortMax    = 128
	StapelMax      = 500
	BezeichnungMax = 40
	// UebungstagMin: ein Kalendertag zählt ab so vielen Antworten in einer App.
	UebungstagMin = 10
	// TagesMax begrenzt angenommene Antworten je Konto, App und Tag.
	TagesMax = 2000
	// KontenMax begrenzt den Bestand (eine Instanz für eine Familie und eine Klasse).
	KontenMax = 2000
	// OffeneCodesMax begrenzt unverbrauchte Codes.
	OffeneCodesMax = 5000
)

// Apps der Lernspiele.
const (
	AppEinmaleins = "einmaleins"
	AppErdkundig  = "erdkundig"
)

// Apps in fester Reihenfolge.
var Apps = []string{AppEinmaleins, AppErdkundig}

// AppName ist der Anzeigename einer App (leer für Unbekanntes).
func AppName(app string) string {
	switch app {
	case AppEinmaleins:
		return "1x1-Trainer"
	case AppErdkundig:
		return "Erdkundig"
	}
	return ""
}

// Berlin ist die Zeitzone für Kalendertage (SPEC.md 1).
var Berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}
	return l
}()

// Tag ist der Kalendertag (Europe/Berlin) als JJJJ-MM-TT.
func Tag(t time.Time) string { return t.In(Berlin).Format("2006-01-02") }

// Vortag liefert den Kalendertag davor.
func Vortag(tag string) string {
	t, err := time.ParseInLocation("2006-01-02", tag, Berlin)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}
