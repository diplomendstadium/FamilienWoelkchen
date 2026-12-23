package broker

// Autoconfig weiterer Maildomains (S8, SPEC.md 15.2): Der Maildienst meldet
// die Domains, deren Name autoconfig.DOMAIN nachweislich auf diesen Server
// zeigt; der Broker schreibt daraus die Hostliste, die das Caddyfile
// importiert, und lädt Caddy neu. Caddy bestellt das Zertifikat danach über
// TLS-ALPN-01. Der Broker hat kein Netz und prüft die Liste deshalb nur
// formal und gegen die festen Hosts des Servers.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

var (
	// AutoconfigPfad und MailKonfigPfad sind im Test ersetzbar.
	AutoconfigPfad = mail.AutoconfigHosts
	MailKonfigPfad = mail.KonfigPfad
	// CaddyNeuLaden lädt Caddy neu (im Test ersetzbar).
	CaddyNeuLaden = func(ctx context.Context) error {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", "caddy.service"}, Timeout: 2 * time.Minute})
		if err != nil {
			return err
		}
		if r.ExitCode != 0 {
			return errors.New("Caddy nicht neu geladen: " + sysx.Short(r.Stderr))
		}
		return nil
	}
)

// festeHosts sind die Namen, die das Caddyfile schon bedient.
func festeHosts(haupt string) []string {
	out := []string{haupt}
	for _, p := range []string{"www", "admin", "mail", "vpn", "cloud", "pad", "lernen", "tor", "xmpp"} {
		out = append(out, p+"."+haupt)
	}
	return out
}

func init() {
	operations["mail.autoconfig"] = operation{allowed: []string{"root", "fw-maild"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Domains []string `json:"domains"`
			}
			if err := strictjson.Decode(raw, MaxRequest, &a); err != nil {
				return nil, err
			}
			b, err := os.ReadFile(MailKonfigPfad)
			if err != nil {
				return nil, errors.New("Mailserver nicht eingerichtet")
			}
			var k mail.Konfig
			if json.Unmarshal(b, &k) != nil || k.Domain == "" {
				return nil, errors.New("Mailkonfiguration unlesbar")
			}
			ds, err := mail.AutoconfigDomains(a.Domains, k.Domain, festeHosts(k.Domain))
			if err != nil {
				return nil, errors.New("strictjson: " + err.Error())
			}
			// Eigentümer ist der Broker selbst (root ohne Capabilities).
			ch, err := sysx.WriteFileAtomic(AutoconfigPfad, []byte(mail.AutoconfigHostsText(ds)), 0o644, os.Getuid(), os.Getgid())
			if err != nil {
				return nil, err
			}
			if ch {
				if err := CaddyNeuLaden(ctx); err != nil {
					return nil, err
				}
			}
			return map[string]any{"domains": ds, "geaendert": ch}, nil
		}}
}
