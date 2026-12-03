package broker

// VPN und DNS-Filter (S6): Überwachung der beiden Dienste, Veröffentlichung
// der Plattenstufe für sie und die Auswahl der Sperrlisten im Adminbereich
// (SPEC.md 3.3.1, 13, 19.2).

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// StufePfad ist die veröffentlichte Plattenstufe (für Tests änderbar).
var StufePfad = platte.StufeDatei

// DNSAufruf spricht den Socket des DNS-Filters an (für Tests ersetzbar).
var DNSAufruf = func(ctx context.Context, op string, args, aus any) error {
	return lokalrpc.Aufruf(ctx, dnsfilter.Socket, op, args, aus)
}

// stufeVeroeffentlichen schreibt die Stufe für VPN-Adapter und DNS-Filter
// (Gruppe fw-broker, nur lesbar). Fehler sind unkritisch: Ohne Datei gilt
// dort D0, die Schutzwirkung der Stufen liegt beim Broker.
func stufeVeroeffentlichen(s platte.Stufe) {
	tmp := StufePfad + ".neu"
	if err := os.WriteFile(tmp, []byte(s.String()+"\n"), 0o640); err != nil {
		return
	}
	os.Chmod(tmp, 0o640)
	if err := os.Rename(tmp, StufePfad); err != nil {
		os.Remove(tmp)
	}
}

func init() {
	for u, p := range map[string]string{vpn.Unit: "tunnel", dnsfilter.Unit: "dns"} {
		FixedUnits = append(FixedUnits, u)
		unitParam[u] = p
	}
	operations["dns.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var st dnsfilter.Status
			if err := DNSAufruf(ctx, "status", nil, &st); err != nil {
				return map[string]any{"erreichbar": false}, nil
			}
			return map[string]any{"erreichbar": true, "filter_aktiv": st.FilterAktiv, "regeln": st.Regeln}, nil
		}}
	// dns.filter wählt die Sperrlisten an oder ab (SPEC.md 3.3.1): eine
	// Entscheidung des Betreibers für alle Geräte, daher im Adminbereich.
	operations["dns.filter"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Aktiv bool `json:"aktiv"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			if err := DNSAufruf(ctx, "filter.waehlen", map[string]bool{"aktiv": a.Aktiv}, nil); err != nil {
				return nil, errors.New("DNS-Filter nicht erreichbar")
			}
			if st, err := events(); err == nil {
				if a.Aktiv {
					st.Resolve(ctx, "DNS_FILTER_ABGEWAEHLT", "dns")
				} else {
					st.Record(ctx, "DNS_FILTER_ABGEWAEHLT", "dns")
				}
			}
			return nil, nil
		}}
}
