//go:build fw_testbuild

package labor

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Available meldet, ob dieser Build ein Laborprofil laden kann.
const Available = true

// Load liest das Laborprofil streng und aktiviert es.
func Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c Config
	if err := strictjson.Decode(b, 256<<10, &c); err != nil {
		return fmt.Errorf("Laborprofil: %w", err)
	}
	for _, n := range c.OeffentlicheNetze {
		if _, err := netip.ParsePrefix(n); err != nil {
			return fmt.Errorf("Laborprofil: Netz %q: %w", n, err)
		}
	}
	for _, n := range c.TunnelNetze {
		if _, err := netip.ParsePrefix(n); err != nil {
			return fmt.Errorf("Laborprofil: Tunnelnetz %q: %w", n, err)
		}
	}
	if !strings.HasPrefix(c.ACMEVerzeichnis, "https://") {
		return errors.New("Laborprofil: acme_verzeichnis muss https:// verwenden")
	}
	if !strings.Contains(c.ACMEAPICA, "BEGIN CERTIFICATE") || !strings.Contains(c.ZertifikatCA, "BEGIN CERTIFICATE") {
		return errors.New("Laborprofil: CA-Zertifikate fehlen")
	}
	active = &c
	return nil
}
