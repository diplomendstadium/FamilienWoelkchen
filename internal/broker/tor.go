package broker

// Tor-Modus im Broker (S7, SPEC.md 3.3.1, 14): Wahl und Abwahl im
// Adminbereich, Überwachung des Tor-Dienstes. Die Wahl steht in einer Datei,
// die Adapter und DNS-Filter lesen; der Broker ändert sie atomar, stößt den
// Abgleich des Adapters an und startet oder stoppt Tor.

import (
	"context"
	"encoding/json"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// Im Test ersetzbar.
var (
	TorWahlPfad = tor.WahlPfad
	// TorSystemctl steuert die Tor-Unit (enable/disable --now, reset-failed).
	TorSystemctl = func(ctx context.Context, args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
		return err
	}
	// VPNAufruf spricht den Socket des WireGuard-Adapters an.
	VPNAufruf = func(ctx context.Context, op string, args, aus any) error {
		return lokalrpc.Aufruf(ctx, vpn.Socket, op, args, aus)
	}
)

// torAbsichtlichGestoppt: Bei abgewähltem Tor-Modus ist der gestoppte
// Tor-Dienst kein Ausfall.
func torAbsichtlichGestoppt(u string) bool {
	return u == tor.Unit && !tor.LiesWahl(TorWahlPfad).Gewaehlt
}

func init() {
	FixedUnits = append(FixedUnits, tor.Unit)
	unitParam[tor.Unit] = "tor"
	operations["tor.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			out := map[string]any{"gewaehlt": tor.LiesWahl(TorWahlPfad).Gewaehlt, "dienst": UnitZustand(ctx, tor.Unit)}
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var st dnsfilter.Status
			if err := DNSAufruf(ctx, "status", nil, &st); err == nil {
				out["pfad"] = st.Tor
			}
			var u vpn.Uebersicht
			if err := VPNAufruf(ctx, "status", nil, &u); err == nil {
				out["adapter"] = true
			}
			return out, nil
		}}
	// tor.waehlen wählt den Tor-Modus an oder ab. Abwahl: zuerst die Wahl
	// ändern und den Adapter abgleichen lassen (Tor-Geräte verlieren jeden
	// Pfad, ihre Verbindungen werden getrennt), dann Tor stoppen. Wiederwahl:
	// Tor starten, dann die Wahl ändern; die Geräte erhalten ihren Pfad mit
	// dem Abgleich (SPEC.md 3.3.1: nie stilles Umschalten auf direkten Verkehr).
	operations["tor.waehlen"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Aktiv bool `json:"aktiv"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			abgleichen := func() {
				c, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				// Ohne Antwort übernimmt der Adapter die Wahl beim nächsten
				// Takt (höchstens 15 Sekunden); bis dahin schließt Tors Stopp.
				VPNAufruf(c, "abgleichen", nil, nil)
			}
			if a.Aktiv {
				TorSystemctl(ctx, "reset-failed", tor.Unit)
				if err := TorSystemctl(ctx, "enable", "--now", tor.Unit); err != nil {
					return nil, err
				}
				if err := tor.SchreibeWahl(TorWahlPfad, true); err != nil {
					return nil, err
				}
				abgleichen()
			} else {
				if err := tor.SchreibeWahl(TorWahlPfad, false); err != nil {
					return nil, err
				}
				abgleichen()
				if err := TorSystemctl(ctx, "disable", "--now", tor.Unit); err != nil {
					return nil, err
				}
				TorSystemctl(ctx, "reset-failed", tor.Unit)
			}
			if st, err := events(); err == nil {
				if a.Aktiv {
					st.Resolve(ctx, "TOR_ABGEWAEHLT", "tor")
				} else {
					st.Record(ctx, "TOR_ABGEWAEHLT", "tor")
					st.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "tor")
				}
			}
			return nil, nil
		}}
}
