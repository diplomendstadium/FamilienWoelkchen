package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

// Der stündliche Zertifikatsabgleich für Prosody: Solange Caddy noch kein
// Zertifikat ausgestellt hat, endet er ohne Fehler (sonst stünde systemd bis
// zum nächsten Lauf auf „degraded“); ein kurzer Ausfall wird wiederholt, ein
// bleibender Fehler endet mit Exitcode 1.
func TestXMPPZertAbgleichen(t *testing.T) {
	altA, altV, altP := xmppZertAbgleich, xmppZertVersuche, xmppZertPause
	t.Cleanup(func() { xmppZertAbgleich, xmppZertVersuche, xmppZertPause = altA, altV, altP })
	xmppZertPause = 0
	ungueltig := errors.New("kein gültiges Zertifikat für xmpp.familie.test (Zertifikat ist abgelaufen)")
	fehlt := fmt.Errorf("Caddy hat noch kein Zertifikat: %w", mail.ErrNochKeinZertifikat)

	for _, f := range []struct {
		name    string
		folge   []error
		neu     bool
		rc      int
		aufrufe int
		ausgabe string
	}{
		{"übernommen", []error{nil}, true, 0, 1, "Neue Zertifikate für xmpp.familie.test übernommen."},
		{"unverändert", []error{nil}, false, 0, 1, ""},
		{"noch kein Zertifikat", []error{fehlt}, false, 0, 1, "Hinweis: Caddy hat noch kein Zertifikat"},
		{"kurzer Ausfall", []error{ungueltig, ungueltig, nil}, false, 0, 3, ""},
		{"bleibender Fehler", []error{ungueltig, ungueltig, ungueltig, ungueltig, nil}, false, 1, 4, "kein gültiges Zertifikat"},
	} {
		t.Run(f.name, func(t *testing.T) {
			n := 0
			xmppZertAbgleich = func(_ context.Context, domain string) (bool, error) {
				if domain != "familie.test" {
					t.Fatalf("Domain %q", domain)
				}
				err := f.folge[n]
				n++
				return f.neu && err == nil, err
			}
			var out, errOut bytes.Buffer
			rc := xmppZertAbgleichen(context.Background(), "familie.test", &out, &errOut)
			if rc != f.rc || n != f.aufrufe {
				t.Fatalf("Exitcode %d nach %d Aufrufen, erwartet %d nach %d", rc, n, f.rc, f.aufrufe)
			}
			if ges := out.String() + errOut.String(); !strings.Contains(ges, f.ausgabe) || (f.ausgabe == "" && ges != "") {
				t.Fatalf("Ausgabe %q", ges)
			}
		})
	}
}
