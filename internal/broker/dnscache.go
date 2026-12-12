package broker

// Cache des lokalen Resolvers leeren (SPEC.md 6.1, 15.1): Vor „DNS jetzt
// prüfen“ bittet der Maildienst den Broker, die Einträge einer eingetragenen
// Maildomain samt Unternamen aus unbound zu entfernen; ebenso der
// Jobausführer vor der Prüfung einer Domain-Abkürzung. Der Broker spricht
// dafür das Steuerprotokoll von unbound direkt über den lokalen Socket
// /run/unbound.ctl (Gruppe unbound, broker.service); eine Netzadresse hat die
// Steuerung nicht. unbound-control selbst scheidet aus: Es fragt beim Start
// die Netzschnittstellen ab (Netlink), was die Sandbox des Brokers zu Recht
// verbietet. Den Namen prüft der Broker formal, weil nur der Maildienst weiß,
// welche Domains eingetragen sind, und nur er die Operation aufrufen darf.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// UnboundSocket ist der Steuersocket von unbound (control-interface).
var UnboundSocket = "/run/unbound.ctl"

// unboundBefehl sendet einen Befehl im Steuerprotokoll von unbound
// („UBCT1 BEFEHL“ ohne TLS, wie unbound-control über einen lokalen Socket)
// und verlangt eine Antwort, die mit „ok“ beginnt.
func unboundBefehl(ctx context.Context, befehl string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", UnboundSocket)
	if err != nil {
		return err
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	}
	if _, err := io.WriteString(c, "UBCT1 "+befehl+"\n"); err != nil {
		return err
	}
	antwort, err := io.ReadAll(io.LimitReader(c, 64<<10))
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(antwort, []byte("ok")) {
		zeile, _, _ := bytes.Cut(antwort, []byte("\n"))
		return errors.New("unbound: " + string(bytes.TrimSpace(zeile)))
	}
	return nil
}

// UnboundLeeren entfernt die Einträge unter name und alle negativen
// Antworten aus dem Cache von unbound (im Test ersetzbar).
var UnboundLeeren = func(ctx context.Context, name string) error {
	for _, befehl := range []string{"flush_zone " + name, "flush_negative"} {
		if err := unboundBefehl(ctx, befehl); err != nil {
			return err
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
