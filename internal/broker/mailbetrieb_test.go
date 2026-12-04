package broker

import (
	"context"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
)

func TestMailPlattenstufen(t *testing.T) {
	alt, altE := MailSteuerung, mailEingerichtet
	t.Cleanup(func() { MailSteuerung, mailEingerichtet = alt, altE })
	var aufrufe []string
	MailSteuerung = func(_ context.Context, verb string) error { aufrufe = append(aufrufe, verb); return nil }
	ctx := context.Background()

	// Ohne Mailserver: nichts steuern, Units nicht ausgefallen.
	mailEingerichtet = func() bool { return false }
	mailAnwenden(ctx, platte.D0, platte.D4)
	if len(aufrufe) != 0 || !mailAbsichtlichGestoppt("postfix.service") || mailAbsichtlichGestoppt("caddy.service") {
		t.Fatalf("ohne Mail: %v", aufrufe)
	}
	mailEingerichtet = func() bool { return true }
	mailAnwenden(ctx, platte.D0, platte.D3)
	mailAnwenden(ctx, platte.D3, platte.D4)
	mailAnwenden(ctx, platte.D4, platte.D4) // Brokerstart im Notbetrieb
	mailAnwenden(ctx, platte.D4, platte.D2)
	mailAnwenden(ctx, platte.D2, platte.D0)
	if got := len(aufrufe); got != 3 || aufrufe[0] != "stop" || aufrufe[1] != "stop" || aufrufe[2] != "start" {
		t.Errorf("Aufrufe: %v", aufrufe)
	}
	if mailAbsichtlichGestoppt("dovecot.service") {
		t.Error("Dovecot ohne Notbetrieb als absichtlich gestoppt")
	}
	for _, u := range []string{"postfix.service", "dovecot.service", "familienwoelkchen-maild.service"} {
		if unitParam[u] == "" {
			t.Errorf("%s nicht überwacht", u)
		}
	}
}
