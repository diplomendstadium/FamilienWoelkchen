package broker

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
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

func TestMailAutoconfig(t *testing.T) {
	dir := t.TempDir()
	altP, altK, altR := AutoconfigPfad, MailKonfigPfad, CaddyNeuLaden
	t.Cleanup(func() { AutoconfigPfad, MailKonfigPfad, CaddyNeuLaden = altP, altK, altR })
	AutoconfigPfad, MailKonfigPfad = filepath.Join(dir, "hosts.caddy"), filepath.Join(dir, "mail.json")
	neu := 0
	CaddyNeuLaden = func(context.Context) error { neu++; return nil }

	// Ohne Mailserver: abgelehnt.
	if r := call(t, "fw-maild", "mail.autoconfig", map[string][]string{"domains": {}}); r.Code != CodeFailed {
		t.Errorf("ohne Mail: %+v", r)
	}
	os.WriteFile(MailKonfigPfad, []byte(`{"domain":"example.org"}`), 0o644)
	for _, c := range []struct {
		caller string
		args   any
		code   string
	}{
		{"fw-admin", map[string][]string{"domains": {"familie.test"}}, CodeForbidden},
		{"fw-mail", map[string][]string{"domains": {"familie.test"}}, CodeForbidden},
		{"fw-maild", map[string][]string{"domains": {"example.org"}}, CodeBadRequest},
		{"fw-maild", map[string][]string{"domains": {"x.test {\n}\nevil.test"}}, CodeBadRequest},
		{"fw-maild", map[string]any{"domains": []string{"familie.test"}, "pfad": "/etc"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, "mail.autoconfig", c.args); r.Code != c.code {
			t.Errorf("%s %v: %s", c.caller, c.args, r.Code)
		}
	}
	if _, err := os.Stat(AutoconfigPfad); !os.IsNotExist(err) || neu != 0 {
		t.Fatal("abgelehnte Anfrage hat geschrieben")
	}
	if r := call(t, "fw-maild", "mail.autoconfig", map[string][]string{"domains": {"zweite.test", "familie.test"}}); r.Code != CodeOK {
		t.Fatalf("gültig: %+v", r)
	}
	b, _ := os.ReadFile(AutoconfigPfad)
	if !strings.Contains(string(b), "https://autoconfig.familie.test, https://autoconfig.zweite.test {") || neu != 1 {
		t.Errorf("Hostliste (%d):\n%s", neu, b)
	}
	// Gleiche Liste: kein Neuladen; leere Liste: nur Kommentar.
	call(t, "fw-maild", "mail.autoconfig", map[string][]string{"domains": {"familie.test", "zweite.test"}})
	call(t, "root", "mail.autoconfig", map[string][]string{"domains": {}})
	b, _ = os.ReadFile(AutoconfigPfad)
	if string(b) != mail.AutoconfigLeer || neu != 2 {
		t.Errorf("leer (%d):\n%s", neu, b)
	}
}

// „DNS jetzt prüfen“ (SPEC.md 15.1, T49): nur der Maildienst leert den
// Cache, und nur für Namen, die eine Maildomain sein können.
func TestDNSCacheLeeren(t *testing.T) {
	alt := UnboundLeeren
	t.Cleanup(func() { UnboundLeeren = alt })
	var geleert []string
	UnboundLeeren = func(_ context.Context, name string) error { geleert = append(geleert, name); return nil }
	for _, c := range []struct {
		caller, domain, code string
	}{
		{"fw-admin", "familie.test", CodeForbidden},
		{"fw-mail", "familie.test", CodeForbidden},
		{"fw-dns", "familie.test", CodeForbidden},
		{"fw-maild", "", CodeBadRequest},
		{"fw-maild", ".", CodeBadRequest},
		{"fw-maild", "org", CodeBadRequest},
		{"fw-maild", "localhost", CodeBadRequest},
		{"fw-maild", "1.0.0.127.in-addr.arpa", CodeBadRequest},
		{"fw-maild", "irgendwas.onion", CodeBadRequest},
		{"fw-maild", "Familie.TEST", CodeBadRequest}, // nur die gespeicherte Form
		{"fw-maild", "familie.test flush_infra all", CodeBadRequest},
		{"fw-maild", "-c.familie.test", CodeBadRequest},
	} {
		if r := call(t, c.caller, "dns.cache_leeren", map[string]string{"domain": c.domain}); r.Code != c.code {
			t.Errorf("%s %q: %s", c.caller, c.domain, r.Code)
		}
	}
	if len(geleert) != 0 {
		t.Fatalf("abgelehnte Anfrage hat geleert: %v", geleert)
	}
	if r := call(t, "fw-maild", "dns.cache_leeren", map[string]string{"domain": "familie.test"}); r.Code != CodeOK {
		t.Fatalf("gültig: %+v", r)
	}
	if r := call(t, "root", "dns.cache_leeren", map[string]string{"domain": "xn--mller-kva.example"}); r.Code != CodeOK {
		t.Fatalf("IDN: %+v", r)
	}
	if strings.Join(geleert, " ") != "familie.test xn--mller-kva.example" {
		t.Errorf("geleert: %v", geleert)
	}
}

// TestUnboundSteuerprotokoll: Der Broker spricht das Steuerprotokoll von
// unbound über den Unix-Socket (ohne unbound-control) und wertet „ok“ und
// „error“ aus.
func TestUnboundSteuerprotokoll(t *testing.T) {
	dir := t.TempDir()
	alt := UnboundSocket
	t.Cleanup(func() { UnboundSocket = alt })
	UnboundSocket = filepath.Join(dir, "unbound.ctl")
	l, err := net.Listen("unix", UnboundSocket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var befehle []string
	var mu sync.Mutex
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			zeile, _ := bufio.NewReader(c).ReadString('\n')
			mu.Lock()
			befehle = append(befehle, zeile)
			mu.Unlock()
			if strings.Contains(zeile, "kaputt.example") {
				io.WriteString(c, "error: zone kaputt\n")
			} else {
				io.WriteString(c, "ok removed 2 rrsets, 1 messages and 0 key entries\n")
			}
			c.Close()
		}
	}()
	if err := UnboundLeeren(context.Background(), "familie.example"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	got := strings.Join(befehle, "")
	mu.Unlock()
	if got != "UBCT1 flush_zone familie.example\nUBCT1 flush_negative\n" {
		t.Fatalf("Befehle: %q", got)
	}
	if err := UnboundLeeren(context.Background(), "kaputt.example"); err == nil || !strings.Contains(err.Error(), "zone kaputt") {
		t.Fatalf("Fehlerantwort nicht erkannt: %v", err)
	}
	UnboundSocket = filepath.Join(dir, "fehlt.ctl")
	if err := UnboundLeeren(context.Background(), "familie.example"); err == nil {
		t.Fatal("fehlender Socket nicht gemeldet")
	}
}
