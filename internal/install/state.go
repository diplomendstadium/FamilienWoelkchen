package install

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Feste Pfade der Installation.
const (
	EtcDir       = "/etc/familienwoelkchen"
	StateDir     = "/var/lib/familienwoelkchen"
	StateFile    = StateDir + "/installation.json"
	BackupDir    = StateDir + "/sicherung"
	ReleasesDir  = StateDir + "/freigaben"
	OptDir       = "/opt/familienwoelkchen"
	BinLink      = "/usr/local/sbin/familienwoelkchen"
	RunInstall   = "/run/familienwoelkchen-install"
	LaborFile    = EtcDir + "/testlabor.json"
	ChangeFile   = RunInstall + "/netz-aenderung"
	ConfirmFile  = RunInstall + "/ssh-bestaetigt"
	RollbackUnit = "familienwoelkchen-netz-rollback"
)

// Phasen der Installation (SPEC.md 9.5).
const (
	PhaseIncomplete = "unvollstaendig"
	PhaseComplete   = "fertig"
)

// State ist der persistente Installationszustand.
type State struct {
	Schema         int               `json:"schema"`
	Phase          string            `json:"phase"`
	Version        string            `json:"version"`
	ManifestSHA256 string            `json:"manifest_sha256"`
	BuildKind      string            `json:"build_kind"`
	Inputs         StoredInputs      `json:"eingaben"`
	Steps          map[string]string `json:"schritte"`
	NewPackages    []string          `json:"neu_installierte_pakete"`
	NftWasEnabled  bool              `json:"nftables_vorher_aktiv"`
	HSTS           bool              `json:"hsts"`
	SMTPOutV4      bool              `json:"port25_ausgehend_ipv4"`
	SMTPOutV6      bool              `json:"port25_ausgehend_ipv6"`
	PTROK          bool              `json:"reverse_dns_ok"`
	// VPNULA ist das zufällige ULA-/48 der Tunnelnetze (ab S6); es bleibt
	// über Wiederholungen und Reparaturen gleich.
	VPNULA    string `json:"vpn_ula,omitempty"`
	UpdatedAt string `json:"aktualisiert"`
}

// StoredInputs sind die festgelegten Einrichtungseingaben.
type StoredInputs struct {
	Domain    string `json:"domain"`
	IPv4      string `json:"ipv4"`
	IPv6      string `json:"ipv6"` // Adresse oder leer
	UseIPv6   bool   `json:"ipv6_aktiv"`
	Etherpad  bool   `json:"etherpad"`
	DNSFilter bool   `json:"dnsfilter"`
	Tor       bool   `json:"tor"`
	SSHPort   int    `json:"ssh_port"`
	Contact   string `json:"zertifikatskontakt"`
	Profil    string `json:"profil"`
	// NextcloudBytes ist die bei der Installation gewählte Größe des
	// Nextcloud-Volumes (SPEC.md 10.3); 0 = noch nicht gewählt.
	NextcloudBytes uint64 `json:"nextcloud_bytes,omitempty"`
	// OhneNextcloud: Nextcloud ist nicht gewählt (seit v2.1 wählbar). Das
	// Feld ist verneint, damit Installationen aus früheren Versionen, in
	// denen Nextcloud Pflicht war, sie behalten.
	OhneNextcloud bool `json:"ohne_nextcloud,omitempty"`
}

// Nextcloud meldet, ob Nextcloud gewählt ist.
func (si StoredInputs) Nextcloud() bool { return !si.OhneNextcloud }

// LoadState liest den Zustand; ohne Datei liefert es nil.
func LoadState() (*State, error) {
	b, err := os.ReadFile(StateFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("Installationszustand unlesbar: %w", err)
	}
	if s.Steps == nil {
		s.Steps = map[string]string{}
	}
	return &s, nil
}

// Save schreibt den Zustand atomar.
func (s *State) Save() error {
	s.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(StateDir, 0o700); err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(StateFile, append(b, '\n'), 0o600, 0, 0)
	return err
}

//go:embed vorlagen
var vorlagen embed.FS

func file(name string) []byte {
	b, err := vorlagen.ReadFile("vorlagen/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

func render(name string, data any) ([]byte, error) {
	t, err := template.New(name).Option("missingkey=error").Parse(string(file(name)))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// put schreibt eine Datei nach einmaliger Sicherung des Ursprungszustands.
func put(path string, data []byte, mode os.FileMode) (bool, error) {
	if err := sysx.BackupOnce(path, BackupDir); err != nil {
		return false, fmt.Errorf("Sicherung von %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return false, err
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			return false, err
		}
	}
	return sysx.WriteFileAtomic(path, data, mode, 0, 0)
}
