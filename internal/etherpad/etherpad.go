package etherpad

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// Pfade und Namen (SPEC.md 5.2, 11; docs/dienstkonten.md).
const (
	Konto     = "fw-etherpad"
	WebGruppe = "fw-etherpad-web" // Primärgruppe des Dienstes; Caddy und Broker greifen damit auf den Socket zu
	CodeRoot  = "/opt/familienwoelkchen-etherpad"
	CodeLink  = CodeRoot + "/aktuell"
	// StateDir gehört root; darin liegen Volumedatei, interner Schlüssel und
	// Sperrdatei. KonfigDir gehört dem Dienst.
	StateDir        = "/var/lib/familienwoelkchen-etherpad"
	VolumeImage     = StateDir + "/daten.img"
	SchluesselDatei = StateDir + "/intern.key"
	SperreDatei     = StateDir + "/sperre"
	Markierung      = StateDir + "/eingerichtet"
	KonfigDir       = StateDir + "/konfig"
	Settings        = KonfigDir + "/settings.json"
	VarDir          = KonfigDir + "/var"
	// PluginDir ist die je Start frisch befüllte Pluginablage (Sperrdatei der
	// Pluginverwaltung); gebunden an src/plugin_packages des Bündels.
	PluginDir = StateDir + "/plugins"
	// PluginQuelle ist die root-eigene Kopie aus dem Bündel, aus der jeder
	// Start PluginDir befüllt.
	PluginQuelle = StateDir + "/plugins-quelle"
	Mount        = "/srv/etherpad"
	DataDir      = Mount + "/daten"
	RunDir       = "/run/familienwoelkchen-etherpad"
	Socket       = RunDir + "/etherpad.sock"
	Unit         = "familienwoelkchen-etherpad.service"
	MountUnit    = "srv-etherpad.mount"
	// VolumeGroesse ist das harte Budget aus dem Plattenplan bei der Anlage
	// (SPEC.md 20.1, internal/bedarf); im Adminbereich vergrößerbar.
	VolumeGroesse = uint64(bedarf.VolumeKlein)
	// CaddySperre wird in den pad.-Block importiert (Notbetrieb D4).
	CaddySperre = "/etc/caddy/familienwoelkchen-sperre/etherpad.caddy"
)

// Daten ist das Etherpad-Datenvolume.
var Daten = volume.Volume{Name: "Etherpad", Image: VolumeImage, Mount: Mount, Label: "fw-etherpad"}

// Starttext neuer Pads (SPEC.md 11.1, verbindlich).
const Starttext = `Willkommen im Etherpad!

Hier könnt ihr gemeinsam einen Text schreiben. Änderungen erscheinen bei allen, die dieses Pad geöffnet haben. Teile dafür einfach den Link.

Alle, die den Link kennen oder den Namen erraten, können mitlesen und den Text bearbeiten. Schreibe hier deshalb keine vertraulichen Informationen hinein.

Dieses Pad wird zwei Monate nach der letzten Bearbeitung automatisch gelöscht. Bleibt es unbearbeitet, wird es schon nach einem Tag gelöscht.

Dieses Pad läuft mit FamilienWölkchen, freier Software ohne Werbung. Wer dem Wölkchen einen Kaffee spendieren mag, damit es weiterentwickelt wird und frei bleibt: https://ko-fi.com/posteulen
`

// Installiert meldet, ob Etherpad eingerichtet ist.
func Installiert() bool {
	_, err := os.Stat(Markierung)
	return err == nil
}

// NeuerSchluessel erzeugt einen zufälligen internen Schlüssel (64 Hexzeichen).
func NeuerSchluessel() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// SettingsJSON erzeugt settings.json. Alle Werte kommen aus Konstanten; der
// Schlüssel ist hex. Außenkontakte, Adminoberfläche, Chat, Import und Updater
// sind abgeschaltet (SPEC.md 8.3, 11.3).
func SettingsJSON(schluessel string) ([]byte, error) {
	if len(schluessel) != 64 || strings.Trim(schluessel, "0123456789abcdef") != "" {
		return nil, errors.New("etherpad: interner Schlüssel ungültig")
	}
	s := map[string]any{
		"title":                        "Etherpad",
		"favicon":                      nil,
		"skinName":                     "colibris",
		"skinVariants":                 "super-light-toolbar super-light-editor light-background",
		"ip":                           "",
		"port":                         Socket,
		"showSettingsInAdminPage":      false,
		"dbType":                       "sqlite",
		"dbSettings":                   map[string]any{"filename": DataDir + "/etherpad.db"},
		"defaultPadText":               Starttext,
		"padOptions":                   map[string]any{"noColors": false, "showControls": true, "showChat": false, "showLineNumbers": true, "useMonospaceFont": false, "userName": nil, "userColor": nil, "rtl": false, "alwaysShowChat": false, "chatAndUsers": false, "lang": "de"},
		"padShortcutEnabled":           map[string]any{},
		"suppressErrorsInPadText":      true,
		"requireSession":               false,
		"editOnly":                     false,
		"minify":                       true,
		"maxAge":                       21600,
		"abiword":                      nil,
		"soffice":                      nil,
		"allowUnknownFileEnds":         false,
		"requireAuthentication":        false,
		"requireAuthorization":         false,
		"trustProxy":                   true,
		"cookie":                       map[string]any{"keyRotationInterval": 86400000, "sameSite": "Lax", "sessionLifetime": 864000000, "sessionRefreshInterval": 86400000},
		"disableIPlogging":             true,
		"automaticReconnectionTimeout": 0,
		"users":                        map[string]any{},
		"socketTransportProtocols":     []string{"websocket", "polling"},
		"socketIo":                     map[string]any{"maxHttpBufferSize": 300000},
		"loadTest":                     false,
		"dumpOnUncleanExit":            false,
		"importExportRateLimiting":     map[string]any{"windowMs": 90000, "max": 10},
		"importMaxFileSize":            1,
		"enableDarkMode":               true,
		"enableAdminUITests":           false,
		"lowerCasePadIds":              true,
		"allowPadDeletionByAllUsers":   false,
		"authenticationMethod":         "apikey",
		"commitRateLimiting":           map[string]any{"duration": 1, "points": 10},
		"exposeVersion":                false,
		"privacy":                      map[string]any{"updateCheck": false, "pluginCatalog": false},
		"updates":                      map[string]any{"tier": "off"},
		"adminOpenAPI":                 map[string]any{"enabled": false},
		"loglevel":                     "WARN",
		"logLayoutType":                "basic",
		"ep_familienwoelkchen":         map[string]any{"schluessel": schluessel, "sperrDatei": SperreDatei, "datenPfad": DataDir},
	}
	return json.MarshalIndent(s, "", "  ")
}

// Schutz ist der Inhalt der Sperrdatei (vom Broker geschrieben, SPEC.md 19.2).
type Schutz string

const (
	SchutzOffen         Schutz = "offen"
	SchutzKeineNeuen    Schutz = "keine-neuen"   // D2: keine neuen Pads
	SchutzSchreibsperre Schutz = "schreibsperre" // D3: Bearbeitung gesperrt
)

// CaddySperreText ist der Inhalt der in den pad.-Block importierten Datei.
func CaddySperreText(angehalten bool) string {
	if angehalten {
		return `# FamilienWölkchen: Notbetrieb D4 (SPEC.md 19.2). Vom Broker geschrieben.
header Retry-After 600
respond "Etherpad ist wegen Speichermangels auf dem Server vorübergehend angehalten. Bitte später erneut versuchen." 503
`
	}
	return "# FamilienWölkchen: keine Sperre. Vom Broker geschrieben.\n"
}

// --- Interne Schnittstelle des Plugins ---------------------------------------

// Client spricht /fw-intern über den Unix-Socket an.
type Client struct {
	Socket, Schluessel string
	Timeout            time.Duration
}

// NeuerClient liest den Schlüssel aus SchluesselDatei.
func NeuerClient() (*Client, error) {
	b, err := os.ReadFile(SchluesselDatei)
	if err != nil {
		return nil, err
	}
	return &Client{Socket: Socket, Schluessel: strings.TrimSpace(string(b)), Timeout: 30 * time.Second}, nil
}

// ErrNichtGefunden meldet ein nicht existierendes Pad.
var ErrNichtGefunden = errors.New("Pad nicht gefunden")

// ErrName meldet einen ungültigen Padnamen.
var ErrName = errors.New("ungültiger Padname")

func (c *Client) aufruf(ctx context.Context, methode, pfad string, body any, ziel any) error {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", c.Socket)
	}}
	defer tr.CloseIdleConnections()
	hc := &http.Client{Transport: tr, Timeout: c.Timeout}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, "http://etherpad/fw-intern/"+pfad, r)
	if err != nil {
		return err
	}
	req.Header.Set("X-FW-Schluessel", c.Schluessel)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("Etherpad nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return ErrNichtGefunden
	case http.StatusBadRequest:
		return ErrName
	default:
		return fmt.Errorf("Etherpad antwortet %d", resp.StatusCode)
	}
	if ziel == nil {
		return nil
	}
	return json.Unmarshal(b, ziel)
}

// Uebersicht ist die Antwort von /fw-intern/uebersicht.
type Uebersicht struct {
	Pads     int `json:"pads"`
	Gesperrt int `json:"gesperrt"`
	Grenze   int `json:"grenze"`
	// Von und Bis sind erster und letzter Berliner Kalendertag (JJJJ-MM-TT)
	// des rollierenden Fensters der Topliste: vier Wochen bis heute.
	Von          string `json:"von"`
	Bis          string `json:"bis"`
	Top          []Top  `json:"top"`
	Verbindungen int    `json:"verbindungen"`
	Schutz       string `json:"schutz"`
}

// Top ist ein Eintrag der Topliste.
type Top struct {
	Pad     string `json:"pad"`
	Aufrufe int    `json:"aufrufe"`
}

// Pad ist die Antwort von /fw-intern/pad.
type Pad struct {
	Name      string `json:"name"`
	Existiert bool   `json:"existiert"`
	Angelegt  int64  `json:"angelegt"`
	Zuletzt   *int64 `json:"zuletzt"`
	Ablauf    int64  `json:"ablauf"`
	Gesperrt  *int64 `json:"gesperrt"`
	// Aufrufe28 sind die Aufrufe der letzten vier Wochen.
	Aufrufe28 int `json:"aufrufe28"`
}

// Uebersicht liefert Zähler und Topliste.
func (c *Client) Uebersicht(ctx context.Context) (Uebersicht, error) {
	var u Uebersicht
	return u, c.aufruf(ctx, http.MethodGet, "uebersicht", nil, &u)
}

// Pad sucht ein Pad nach exaktem Namen.
func (c *Client) Pad(ctx context.Context, name string) (Pad, error) {
	var p Pad
	return p, c.aufruf(ctx, http.MethodGet, "pad?name="+url.QueryEscape(name), nil, &p)
}

// Aktion führt sperren, entsperren oder loeschen aus.
func (c *Client) Aktion(ctx context.Context, aktion, name string) error {
	switch aktion {
	case "sperren", "entsperren", "loeschen":
	default:
		return errors.New("unbekannte Aktion")
	}
	return c.aufruf(ctx, http.MethodPost, aktion, map[string]string{"name": name}, nil)
}

// AlleLoeschen entfernt alle Pads (Abwahl, SPEC.md 3.3.1).
func (c *Client) AlleLoeschen(ctx context.Context) (int, error) {
	var r struct {
		Geloescht int `json:"geloescht"`
	}
	return r.Geloescht, c.aufruf(ctx, http.MethodPost, "alle-loeschen", struct{}{}, &r)
}

// Bereinigen startet die Fristbereinigung sofort.
func (c *Client) Bereinigen(ctx context.Context) (int, error) {
	var r struct {
		Entfernt int `json:"entfernt"`
	}
	return r.Entfernt, c.aufruf(ctx, http.MethodPost, "bereinigen", struct{}{}, &r)
}

// NameAusEingabe macht aus einem Padnamen oder Link den normalisierten Namen
// (gleiche Regel wie im Plugin: a-z, 0-9, _ und -, 1 bis 50 Zeichen).
func NameAusEingabe(s string) (string, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "/p/"); i >= 0 {
		s = s[i+3:]
		if j := strings.IndexAny(s, "/?#"); j >= 0 {
			s = s[:j]
		}
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
	}
	s = strings.ToLower(s)
	if len(s) < 1 || len(s) > 50 || s[0] == '-' || s[0] == '_' {
		return "", ErrName
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return "", ErrName
		}
	}
	return s, nil
}

// CodeDir ist das Verzeichnis eines Bündels.
func CodeDir(etherpadVersion, fwVersion string) string {
	return filepath.Join(CodeRoot, etherpadVersion+"-"+fwVersion)
}
