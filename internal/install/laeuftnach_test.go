package install

import (
	"context"
	"testing"
	"time"
)

// Eine Installation brach im Labor ab, weil Caddy beim Abschluss gerade
// asynchron neu geladen wurde und is-active „reloading“ ausgab.
func TestLaeuftNach(t *testing.T) {
	folge := func(z ...string) func(string) string {
		i := 0
		return func(string) string {
			if i >= len(z) {
				return z[len(z)-1]
			}
			i++
			return z[i-1]
		}
	}
	ctx := context.Background()
	for name, f := range map[string]struct {
		z  []string
		ok bool
	}{
		"läuft":                 {[]string{"active"}, true},
		"wird neu geladen":      {[]string{"reloading"}, true},
		"startet, dann läuft":   {[]string{"activating", "activating", "active"}, true},
		"Neustart nach Absturz": {[]string{"activating", "active"}, true},
		"gescheitert":           {[]string{"failed"}, false},
		"gestoppt":              {[]string{"inactive"}, false},
		"startet und scheitert": {[]string{"activating", "failed"}, false},
		"startet nie fertig":    {[]string{"activating"}, false},
		"unbekannter Unit-Name": {[]string{""}, false},
	} {
		if got := LaeuftNach(ctx, "caddy.service", folge(f.z...), 20*time.Millisecond, time.Millisecond); got != f.ok {
			t.Errorf("%s: %v, erwartet %v", name, got, f.ok)
		}
	}
}
