// Package labor beschreibt das Laborprofil für Testbuilds (SPEC.md 5.7, 22.3).
//
// Bis einschließlich S7 laufen Tests auf lokalen VMs mit lokaler Test-DNS-Zone,
// lokaler ACME-Testinstanz (Pebble) und Labor-Adressen. Das Laborprofil ersetzt
// dafür genau diese Außenbezüge. Es lässt sich nur in Testbuilds laden; ein
// Releasebuild kennt weder die Option noch einen Ladeweg (labor_release.go).
// Es ändert keine Prüfung, sondern nur deren Gegenstellen.
package labor

// Config ist das Laborprofil.
type Config struct {
	// OeffentlicheNetze sind Labor-Adressbereiche (etwa 198.51.100.0/24), die
	// wie öffentliche Adressen behandelt werden.
	OeffentlicheNetze []string `json:"oeffentliche_netze"`
	// ACMEVerzeichnis ersetzt die Verzeichnisse von Let's Encrypt (Produktion
	// und Staging) durch die lokale ACME-Testinstanz.
	ACMEVerzeichnis string `json:"acme_verzeichnis"`
	// ACMEAPICA ist das PEM der CA, mit der die ACME-Testinstanz ihre API
	// ausliefert.
	ACMEAPICA string `json:"acme_api_ca_pem"`
	// ZertifikatCA ist das PEM der Wurzel, die die ACME-Testinstanz für
	// ausgestellte Zertifikate verwendet.
	ZertifikatCA string `json:"zertifikat_ca_pem"`
	// CAAAussteller ist die Ausstellerkennung für die CAA-Prüfung.
	CAAAussteller string `json:"caa_aussteller"`
	// DNSStubzonen leitet Labor-Zonen an den Labor-Nameserver.
	DNSStubzonen []Stubzone `json:"dns_stubzonen"`
	// DNSVertrauensanker sind DS-Zeilen der Labor-Zonen (DNSSEC).
	DNSVertrauensanker []string `json:"dns_vertrauensanker"`
	// SMTPPruefziele ersetzt die SMTP-Prüfziele für Port 25 ausgehend.
	SMTPPruefziele []string `json:"smtp_pruefziele"`
	// TunnelNetze simuliert die internen WireGuard-Netze für das getrennte
	// Anmeldekontingent der Verwaltung, solange es WireGuard noch nicht gibt (bis S6).
	TunnelNetze []string `json:"tunnel_netze,omitempty"`
	// FreigabeQuelle ersetzt GitHub als Bezugsquelle für U1-Freigaben durch
	// einen Laborserver (Testbuild-Freigaben, nie veröffentlicht). Geprüft
	// wird unverändert mit dem eingebauten Testschlüssel.
	FreigabeQuelle string `json:"freigabe_quelle,omitempty"`
	// OSVURL ersetzt die API von osv.dev für Fehlerfälle des Lückenabgleichs.
	OSVURL string `json:"osv_url,omitempty"`
	// Fehlerinjektion löst im Testbuild gezielt einen Fehler aus
	// (etwa "update-migration"), um Rückwege zu prüfen.
	Fehlerinjektion string `json:"fehlerinjektion,omitempty"`
	// AppArmorBeschwerde lädt die Dienstprofile im Beschwerdemodus: Zugriffe
	// außerhalb des Profils werden nur protokolliert (zum Einfahren im Labor).
	AppArmorBeschwerde bool `json:"apparmor_beschwerde,omitempty"`
}

// Stubzone ist eine an Labor-Nameserver delegierte Zone.
type Stubzone struct {
	Zone   string   `json:"zone"`
	Server []string `json:"server"`
}

var active *Config

// Active liefert das geladene Laborprofil oder nil.
func Active() *Config { return active }
