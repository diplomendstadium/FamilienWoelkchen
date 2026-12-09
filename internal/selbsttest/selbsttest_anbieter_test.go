package selbsttest

import (
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

func TestAnbieterPruefung(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for _, f := range []struct {
		u    vpn.Uebersicht
		soll string
	}{
		{vpn.Uebersicht{AnbieterFehler: "unlesbar"}, Problem},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: false, Handshake: now.Unix()}}}, Problem},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true}}}, Hinweis},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true, Handshake: now.Add(-11 * time.Minute).Unix()}}}, Hinweis},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true, Handshake: now.Add(-2 * time.Minute).Unix()}}}, OK},
		// Mehrere: eine gestörte neben einer guten ist ein Hinweis, keine
		// nutzbare ein Problem.
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true, Handshake: now.Unix()}, {Nr: 2, Frei: false}}}, Hinweis},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true, Handshake: now.Unix()}, {Nr: 2, Frei: true, Gestoert: true}}}, Hinweis},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: false}, {Nr: 2, Frei: false}}}, Problem},
		{vpn.Uebersicht{Anbieter: []vpn.AnbieterAnsicht{{Nr: 1, Frei: true, Handshake: now.Unix()}, {Nr: 2, Frei: true, Handshake: now.Unix()}}}, OK},
	} {
		if p := anbieterPruefung(f.u, now); p.Status != f.soll {
			t.Errorf("%+v: %v statt %v", f.u, p.Status, f.soll)
		}
	}
}
