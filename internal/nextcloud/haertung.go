package nextcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Wert ist ein Soll-Wert der Nextcloud-Konfiguration.
type Wert struct {
	Bereich    string // "system" oder App-ID
	Schluessel string
	// Soll ist der normalisierte Sollwert („true“, „false“, Zahl, Text, JSON).
	Soll string
	// Typ für config:system:set (boolean, integer, string); leer bei Apps.
	Typ string
	// Regel ist die Erklärung für Panel und Selbsttest.
	Regel string
}

// Regelgruppen für die Statusanzeige (SPEC.md 10.4: im Adminpanel sichtbar).
const (
	RegelTOTP        = "Zwei-Faktor-Anmeldung (TOTP) für alle Konten"
	RegelLinks       = "Linkfreigaben nur mit Passwort und höchstens 14 Tagen Ablauf"
	RegelFoederation = "Föderation und Lookup-Server abgeschaltet"
	RegelMail        = "Kein Mailversand, kein „Passwort vergessen“"
	RegelAussen      = "Außenkontakte von Nextcloud abgeschaltet"
	RegelPasswort    = "Mindestlängen: Konto 20, Linkpasswort 12 (Bytes)"
	RegelSpeicher    = "Papierkorb und Versionen aus, keine Passwortkopie in Tokens"
	RegelDaten       = "Keine IP-Speicherung (RAM-Cache, Protokolle über die Auswertung)"
	RegelVerschl     = "Keine serverseitige oder Ende-zu-Ende-Verschlüsselung"
)

// SystemSoll sind die Systemwerte (config.php), unabhängig von der Domain.
var SystemSoll = []Wert{
	{"system", "has_internet_connection", "false", "boolean", RegelAussen},
	{"system", "appstoreenabled", "false", "boolean", RegelAussen},
	{"system", "updatechecker", "false", "boolean", RegelAussen},
	{"system", "reference_opengraph", "false", "boolean", RegelAussen},
	{"system", "knowledgebaseenabled", "false", "boolean", RegelAussen},
	{"system", "lookup_server", "", "string", RegelFoederation},
	{"system", "lost_password_link", "disabled", "string", RegelMail},
	{"system", "mail_smtpmode", "null", "string", RegelMail},
	{"system", "auth.storeCryptedPassword", "false", "boolean", RegelSpeicher},
	{"system", "upgrade.disable-web", "true", "boolean", RegelAussen},
	{"system", "twofactor_enforced", "true", "string", RegelTOTP},
	{"system", "twofactor_enforced_groups", "[]", "", RegelTOTP},
	{"system", "twofactor_enforced_excluded_groups", "[]", "", RegelTOTP},
	{"system", "memcache.local", `\OC\Memcache\APCu`, "string", RegelDaten},
	{"system", "memcache.distributed", `\OC\Memcache\Redis`, "string", RegelDaten},
	{"system", "memcache.locking", `\OC\Memcache\Redis`, "string", RegelDaten},
	{"system", "log_type", "syslog", "string", RegelDaten},
	{"system", "syslog_tag", "Nextcloud", "string", RegelDaten},
	{"system", "loglevel", "2", "integer", RegelDaten},
	{"system", "skeletondirectory", "", "string", RegelSpeicher},
	{"system", "templatedirectory", "", "string", RegelSpeicher},
	{"system", "tempdirectory", TmpDir, "string", RegelSpeicher},
	{"system", "enable_previews", "true", "boolean", RegelSpeicher},
	{"system", "preview_max_x", "2048", "integer", RegelSpeicher},
	{"system", "preview_max_y", "2048", "integer", RegelSpeicher},
	{"system", "preview_max_filesize_image", "50", "integer", RegelSpeicher},
	{"system", "enabledPreviewProviders", `["OC\\Preview\\PNG","OC\\Preview\\JPEG","OC\\Preview\\GIF","OC\\Preview\\BMP","OC\\Preview\\TXT","OC\\Preview\\MarkDown"]`, "", RegelSpeicher},
	{"system", "default_phone_region", "DE", "string", RegelDaten},
	{"system", "default_language", "de", "string", RegelDaten},
	{"system", "default_locale", "de_DE", "string", RegelDaten},
	{"system", "maintenance_window_start", "1", "integer", RegelSpeicher},
	{"system", "htaccess.RewriteBase", "/", "string", RegelDaten},
}

// AppSoll sind die App-Werte (oc_appconfig).
var AppSoll = []Wert{
	{"core", "shareapi_allow_links", "true", "", RegelLinks},
	{"core", "shareapi_enforce_links_password", "true", "", RegelLinks},
	{"core", "shareapi_enforce_links_password_excluded_groups", "", "", RegelLinks},
	{"core", "shareapi_enable_link_password_by_default", "true", "", RegelLinks},
	{"core", "shareapi_default_expire_date", "true", "", RegelLinks},
	{"core", "shareapi_enforce_expire_date", "true", "", RegelLinks},
	{"core", "shareapi_expire_after_n_days", "14", "", RegelLinks},
	{"core", "shareapi_allow_federation_on_public_shares", "false", "", RegelFoederation},
	{"core", "encryption_enabled", "false", "", RegelVerschl},
	{"core", "backgroundjobs_mode", "cron", "", RegelSpeicher},
	{"files_sharing", "outgoing_server2server_share_enabled", "false", "", RegelFoederation},
	{"files_sharing", "incoming_server2server_share_enabled", "false", "", RegelFoederation},
	{"files_sharing", "outgoing_server2server_group_share_enabled", "false", "", RegelFoederation},
	{"files_sharing", "incoming_server2server_group_share_enabled", "false", "", RegelFoederation},
	{"files_sharing", "lookupServerEnabled", "false", "", RegelFoederation},
	{"files_sharing", "lookupServerUploadEnabled", "false", "", RegelFoederation},
	{"password_policy", "minLength", "20", "", RegelPasswort},
	{"password_policy", "minLength_sharing", "12", "", RegelPasswort},
	{"password_policy", "passwordContexts", `["account","sharing"]`, "", RegelPasswort},
	{"password_policy", "enforceHaveIBeenPwned", "false", "", RegelAussen},
	{"activity", "enable_email", "false", "", RegelMail},
}

// AppsAn müssen aktiviert sein; AppsAus dürfen nicht aktiv sein.
var (
	AppsAn  = []string{"twofactor_totp", "twofactor_backupcodes", "password_policy", "files_sharing", "notes"}
	AppsAus = map[string]string{
		"nextcloud_announcements": RegelAussen, "weather_status": RegelAussen, "updatenotification": RegelAussen,
		"survey_client": RegelAussen, "firstrunwizard": RegelAussen, "support": RegelAussen, "app_api": RegelAussen,
		"recommendations": RegelAussen, "federation": RegelFoederation, "sharebymail": RegelMail,
		"files_trashbin": RegelSpeicher, "files_versions": RegelSpeicher, "encryption": RegelVerschl,
		"end_to_end_encryption": RegelVerschl, "files_external": RegelDaten, "suspicious_login": RegelDaten,
		"admin_audit": RegelDaten, "user_ldap": RegelDaten, "twofactor_nextcloud_notification": RegelTOTP,
	}
)

// DomainSoll sind die Werte, die von der Domain abhängen.
func DomainSoll(domain string) []Wert {
	h := "cloud." + domain
	return []Wert{
		{"system", "trusted_domains", `["` + h + `"]`, "", RegelDaten},
		{"system", "overwrite.cli.url", "https://" + h, "string", RegelDaten},
		{"system", "overwriteprotocol", "https", "string", RegelDaten},
		{"system", "overwritehost", h, "string", RegelDaten},
	}
}

// norm bringt einen Wert aus config:list in die Vergleichsform.
func norm(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	case string:
		switch x {
		case "yes", "1", "true":
			return "true"
		case "no", "0", "false":
			return "false"
		}
		return x
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// zahl liefert eine Zahl aus config:list als Text.
func zahl(v any) string {
	switch x := v.(type) {
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	case string:
		return x
	}
	return norm(v)
}

// sollNorm normalisiert einen Sollwert genauso.
func sollNorm(s string) string {
	if strings.HasPrefix(s, "[") || strings.HasPrefix(s, "{") {
		var v any
		if json.Unmarshal([]byte(s), &v) == nil {
			return norm(v)
		}
	}
	return norm(s)
}

// Abweichung ist ein Unterschied zum Soll-Zustand (ohne Werte, die
// Geheimnisse enthalten könnten).
type Abweichung struct {
	Regel  string `json:"regel"`
	Objekt string `json:"objekt"` // etwa „system/appstoreenabled“ oder „App files_trashbin“
}

// Konfig ist die gelesene Konfiguration.
type Konfig struct {
	System map[string]any            `json:"system"`
	Apps   map[string]map[string]any `json:"apps"`
	An     []string
}

// LeseKonfig liest config:list und app:list.
func (o Occ) LeseKonfig(ctx context.Context) (Konfig, error) {
	var k Konfig
	out, err := o.Ausfuehren(ctx, "config:list", "--output=json")
	if err != nil {
		return k, err
	}
	if err := json.Unmarshal(jsonTeil(out), &k); err != nil {
		return k, fmt.Errorf("config:list unlesbar")
	}
	out, err = o.Ausfuehren(ctx, "app:list", "--output=json")
	if err != nil {
		return k, err
	}
	var al struct {
		Enabled map[string]any `json:"enabled"`
	}
	if err := json.Unmarshal(jsonTeil(out), &al); err != nil {
		return k, fmt.Errorf("app:list unlesbar")
	}
	for a := range al.Enabled {
		k.An = append(k.An, a)
	}
	sort.Strings(k.An)
	return k, nil
}

// Vergleichen liefert alle Abweichungen vom Soll-Zustand.
func Vergleichen(k Konfig, domain string) []Abweichung {
	var ab []Abweichung
	pruef := func(w Wert, ist any, vorhanden bool) {
		soll := sollNorm(w.Soll)
		got := norm(ist)
		if w.Typ == "integer" {
			// Zahlen ohne Umdeutung von 0/1 als Wahrheitswert vergleichen.
			soll, got = w.Soll, zahl(ist)
		}
		if !vorhanden {
			got = ""
		}
		if got != soll {
			ab = append(ab, Abweichung{w.Regel, w.Bereich + "/" + w.Schluessel})
		}
	}
	for _, w := range append(append([]Wert{}, SystemSoll...), DomainSoll(domain)...) {
		v, ok := k.System[w.Schluessel]
		pruef(w, v, ok)
	}
	for _, w := range AppSoll {
		v, ok := k.Apps[w.Bereich][w.Schluessel]
		pruef(w, v, ok)
	}
	for _, a := range AppsAn {
		if !slices.Contains(k.An, a) {
			ab = append(ab, Abweichung{RegelFuerApp(a), "App " + a + " nicht aktiv"})
		}
	}
	for _, a := range k.An {
		if r, ok := AppsAus[a]; ok {
			ab = append(ab, Abweichung{r, "App " + a + " aktiv"})
		}
	}
	return ab
}

// RegelFuerApp ordnet eine Pflicht-App ihrer Regel zu.
func RegelFuerApp(a string) string {
	switch a {
	case "twofactor_totp", "twofactor_backupcodes":
		return RegelTOTP
	case "password_policy":
		return RegelPasswort
	case "files_sharing":
		return RegelLinks
	}
	return "Notizen (Notes)"
}

// Regeln sind alle Regelgruppen in Anzeigereihenfolge.
var Regeln = []string{RegelTOTP, RegelLinks, RegelFoederation, RegelRollen, RegelMail, RegelAussen, RegelPasswort, RegelSpeicher, RegelDaten, RegelVerschl}

// Pruefen liest die Konfiguration und vergleicht sie mit dem Soll.
func (o Occ) Pruefen(ctx context.Context, domain string) ([]Abweichung, error) {
	k, err := o.LeseKonfig(ctx)
	if err != nil {
		return nil, err
	}
	return Vergleichen(k, domain), nil
}

// Anwenden setzt den Soll-Zustand (wiederholbar). Apps werden vor den
// Werten geschaltet, damit deren Standardwerte überschrieben werden.
func (o Occ) Anwenden(ctx context.Context, domain string) error {
	k, err := o.LeseKonfig(ctx)
	if err != nil {
		return err
	}
	for _, a := range k.An {
		if _, aus := AppsAus[a]; aus {
			if _, err := o.Ausfuehren(ctx, "app:disable", a); err != nil {
				return err
			}
		}
	}
	for _, a := range AppsAn {
		if !slices.Contains(k.An, a) && a != "notes" {
			if _, err := o.Ausfuehren(ctx, "app:enable", a); err != nil {
				return err
			}
		}
	}
	if _, err := o.Ausfuehren(ctx, "twofactorauth:enforce", "--on"); err != nil {
		return err
	}
	for _, w := range append(append([]Wert{}, SystemSoll...), DomainSoll(domain)...) {
		if strings.HasPrefix(w.Schluessel, "twofactor_enforced") {
			continue // über twofactorauth:enforce gesetzt
		}
		if err := o.setzeSystem(ctx, w); err != nil {
			return err
		}
	}
	// Valkey nur über den Unix-Socket (SPEC.md 10.2).
	if _, err := o.Ausfuehren(ctx, "config:system:set", "redis", "host", "--value=/run/valkey/valkey.sock"); err != nil {
		return err
	}
	if _, err := o.Ausfuehren(ctx, "config:system:set", "redis", "port", "--value=0", "--type=integer"); err != nil {
		return err
	}
	for _, w := range AppSoll {
		v := w.Soll
		switch v {
		case "true":
			v = "yes"
		case "false":
			v = "no"
		}
		if _, err := o.Ausfuehren(ctx, "config:app:set", w.Bereich, w.Schluessel, "--value="+v); err != nil {
			return err
		}
	}
	return nil
}

func (o Occ) setzeSystem(ctx context.Context, w Wert) error {
	if strings.HasPrefix(w.Soll, "[") {
		// Listen werden Eintrag für Eintrag gesetzt; vorher löschen.
		var l []string
		if err := json.Unmarshal([]byte(w.Soll), &l); err != nil {
			return err
		}
		o.Ausfuehren(ctx, "config:system:delete", w.Schluessel)
		for i, v := range l {
			if _, err := o.Ausfuehren(ctx, "config:system:set", w.Schluessel, fmt.Sprint(i), "--value="+v); err != nil {
				return err
			}
		}
		return nil
	}
	args := []string{"config:system:set", w.Schluessel, "--value=" + w.Soll}
	if w.Typ != "" {
		args = append(args, "--type="+w.Typ)
	}
	_, err := o.Ausfuehren(ctx, args...)
	return err
}

// RegelSchluessel ordnet Regelgruppen den Ereignisparametern zu.
var RegelSchluessel = map[string]string{
	RegelTOTP: "totp", RegelLinks: "links", RegelFoederation: "foederation", RegelMail: "mail", RegelAussen: "aussen",
	RegelPasswort: "passwort", RegelSpeicher: "speicher", RegelDaten: "daten", RegelVerschl: "verschluesselung",
	RegelRollen: "rollen", "Notizen (Notes)": "notizen",
}

// RegelRollen betrifft Administratoren und Gruppenadmins.
const RegelRollen = "Kein Nextcloud-Administrator, hausmeister nur Gruppenadmin der Familie"

// RollenPruefen vergleicht den Rollenzustand mit dem Soll.
func RollenPruefen(r Rollen) []Abweichung {
	var ab []Abweichung
	if len(r.Admins) > 0 {
		ab = append(ab, Abweichung{RegelRollen, "Konten in der Gruppe admin"})
	}
	for _, g := range r.Gruppenadmins {
		if g != Hausmeister+"@"+Gruppe {
			ab = append(ab, Abweichung{RegelRollen, "weiterer Gruppenadmin"})
			break
		}
	}
	if r.TokensMitPasswort > 0 {
		ab = append(ab, Abweichung{RegelSpeicher, "Passwortkopie in Sitzungstokens"})
	}
	return ab
}
