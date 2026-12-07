package broker

// Cache des lokalen Resolvers leeren (SPEC.md 6.1, 15.1): Vor „DNS jetzt
// prüfen“ bittet der Maildienst den Broker, die Einträge einer eingetragenen
// Maildomain samt Unternamen aus unbound zu entfernen. Der Broker erreicht
// unbound-control nur über den lokalen Socket /run/unbound.ctl (Gruppe
// unbound, broker.service); eine Netzadresse hat die Steuerung nicht. Den
// Namen prüft er formal, weil nur der Maildienst weiß, welche Domains
// eingetragen sind, und nur er die Operation aufrufen darf.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// UnboundLeeren entfernt die Einträge unter name und alle negativen
// Antworten aus dem Cache von unbound (im Test ersetzbar).
var UnboundLeeren = func(ctx context.Context, name string) error {
	for _, args := range [][]string{{"flush_zone", name}, {"flush_negative"}} {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "unbound-control", Args: args, Timeout: 30 * time.Second})
		if err != nil {
			return err
		}
		if r.ExitCode != 0 {
			return errors.New("unbound-control " + args[0] + ": " + sysx.Short(append(r.Stderr, r.Stdout...)))
		}
	}
	return nil
}

func init() {
	operations["dns.cache_leeren"] = operation{allowed: []string{"root", "fw-maild"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Domain string `json:"domain"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			name, err := mail.CacheName(a.Domain)
			if err != nil || name != a.Domain {
				return nil, errors.New("strictjson: keine eingetragene Maildomain")
			}
			return nil, UnboundLeeren(ctx, name)
		}}
}
