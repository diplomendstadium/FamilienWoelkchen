package protokoll

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

func TestParseUndBewerten(t *testing.T) {
	z, ok := Parse([]byte(`<27>Nov 30 12:00:01 caddy[812]: {"level":"error","logger":"tls.obtain","msg":"could not get certificate","identifier":"familie.test"}` + "\n"))
	if !ok || z.Dienst != "caddy" || Bewerte(z) != "TLS_ZERTIFIKAT_FEHLER" {
		t.Fatalf("%+v %q", z, Bewerte(z))
	}
	z, ok = Parse([]byte(`<30>Nov 30 12:00:01 chronyd[500]: Can't synchronise: no selectable sources`))
	if !ok || z.Dienst != "chrony" || Bewerte(z) != "ZEIT_NICHT_SYNCHRON" {
		t.Fatalf("%+v", z)
	}
	z, ok = Parse([]byte(`<38>Nov 30 12:00:01 sshd-session[1200]: Connection closed by 203.0.113.7 port 50000`))
	if !ok || z.Dienst != "ssh" || Bewerte(z) != "" {
		t.Fatalf("%+v", z)
	}
	for _, bad := range []string{"", "kein syslog", "<999999>x", "<1>"} {
		if _, ok := Parse([]byte(bad)); ok {
			t.Errorf("angenommen: %q", bad)
		}
	}
	if z, _ := Parse([]byte(`<14>Nov 30 12:00:01 irgendwas[1]: x`)); z.Dienst != "system" {
		t.Fatal(z.Dienst)
	}
}

func TestBereinigenGegenTerminalsteuerung(t *testing.T) {
	in := "a\x1b]0;titel\x07b\x1b[2Jc\r\n‮D\xff"
	out := Bereinigen([]byte(in))
	for _, bad := range []string{"\x1b", "\x07", "\r", "\n", "‮", "\xff"} {
		if strings.Contains(out, bad) {
			t.Fatalf("%q enthält %q", out, bad)
		}
	}
	if !strings.Contains(out, `\u001b`) || !strings.Contains(out, `\xff`) {
		t.Fatal(out)
	}
}

type fakeBroker struct {
	mu   sync.Mutex
	ops  []string
	fehl bool
}

func (b *fakeBroker) call(_ context.Context, op string, args any) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if m, ok := args.(map[string]string); ok {
		op += ":" + m["code"] + m["zustand"]
	}
	b.ops = append(b.ops, op)
	if b.fehl && strings.HasPrefix(op, "diagnose.melden:beginn") {
		return errors.New("aus")
	}
	return nil
}

func (b *fakeBroker) has(s string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, o := range b.ops {
		if o == s {
			return true
		}
	}
	return false
}

func diagnoseServer(t *testing.T, d *Dienst) string {
	p := filepath.Join(t.TempDir(), "d.sock")
	ln, err := ListenDiagnose(p)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go d.BedieneDiagnose(ctx, ln)
	return p
}

func dial(t *testing.T, p, dienst string) (net.Conn, *bufio.Reader, string) {
	c, err := net.Dial("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte(`{"dienst":"` + dienst + `"}` + "\n"))
	r := bufio.NewReader(c)
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	l, _ := r.ReadString('\n')
	return c, r, l
}

func TestDiagnoseNurRootMitEreignis(t *testing.T) {
	br := &fakeBroker{}
	var uid atomic.Uint32
	uid.Store(1000)
	d := &Dienst{Broker: br.call, UID: func(*net.UnixConn) (uint32, error) { return uid.Load(), nil }}
	p := diagnoseServer(t, d)
	if _, _, l := dial(t, p, "caddy"); !strings.HasPrefix(l, "FEHLER") {
		t.Fatal("Nicht-root angenommen:", l)
	}
	uid.Store(0)
	if _, _, l := dial(t, p, "../etc"); !strings.HasPrefix(l, "FEHLER") {
		t.Fatal("unbekannter Dienst angenommen")
	}
	c, r, l := dial(t, p, "caddy")
	if l != "OK\n" || !br.has("diagnose.melden:beginn") {
		t.Fatal(l, br.ops)
	}
	// Eine zweite gleichzeitige Diagnose wird abgelehnt.
	if _, _, l2 := dial(t, p, "ssh"); !strings.HasPrefix(l2, "FEHLER") {
		t.Fatal("zweite Sitzung")
	}
	// Nur Zeilen des gewählten Dienstes, terminalsicher.
	d.Empfangen([]byte("<38>Nov 30 12:00:01 sshd[1]: fremd"))
	d.Empfangen([]byte("<14>Nov 30 12:00:02 caddy[2]: hallo \x1b[31mrot"))
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	l, _ = r.ReadString('\n')
	if !strings.Contains(l, "caddy[2]: hallo") || strings.Contains(l, "\x1b") || strings.Contains(l, "fremd") {
		t.Fatalf("%q", l)
	}
	c.Close()
	for i := 0; i < 50 && !br.has("diagnose.melden:ende"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !br.has("diagnose.melden:ende") {
		t.Fatal("Ende nicht gemeldet")
	}
}

func TestDiagnoseOhneBrokerVerweigert(t *testing.T) {
	br := &fakeBroker{fehl: true}
	d := &Dienst{Broker: br.call, UID: func(*net.UnixConn) (uint32, error) { return 0, nil }}
	p := diagnoseServer(t, d)
	if _, _, l := dial(t, p, "caddy"); !strings.HasPrefix(l, "FEHLER") {
		t.Fatal("Abgriff ohne vermerktes Ereignis")
	}
}

func TestEreignisseBegrenzt(t *testing.T) {
	br := &fakeBroker{}
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	d := &Dienst{Broker: br.call, Now: func() time.Time { return now }}
	for i := 0; i < 100; i++ {
		d.Empfangen([]byte(`<30>Nov 30 12:00:01 chronyd[500]: Can't synchronise: no selectable sources`))
	}
	time.Sleep(100 * time.Millisecond)
	n := 0
	br.mu.Lock()
	for _, o := range br.ops {
		if o == "ereignis.melden:ZEIT_NICHT_SYNCHRON" {
			n++
		}
	}
	br.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d Meldungen statt einer je Minute", n)
	}
	// Überlast: mehr als MaxZeilenSek Zeilen je Sekunde werden verworfen und gemeldet.
	for i := 0; i < MaxZeilenSek+10; i++ {
		d.Empfangen([]byte(`<14>Nov 30 12:00:01 x[1]: y`))
	}
	now = now.Add(2 * time.Second)
	d.Empfangen([]byte(`<14>Nov 30 12:00:03 x[1]: y`))
	time.Sleep(100 * time.Millisecond)
	if !br.has("ereignis.melden:PROTOKOLL_UEBERLAST") {
		t.Fatal("Überlast nicht gemeldet")
	}
}

func TestDiagnoseEndetNachHoechstdauer(t *testing.T) {
	alt := SitzungMax
	SitzungMax = 300 * time.Millisecond
	defer func() { SitzungMax = alt }()
	br := &fakeBroker{}
	d := &Dienst{Broker: br.call, UID: func(*net.UnixConn) (uint32, error) { return 0, nil }}
	p := diagnoseServer(t, d)
	c, r, l := dial(t, p, "system")
	if l != "OK\n" {
		t.Fatal(l)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	rest, _ := io.ReadAll(r)
	if !strings.Contains(string(rest), "nach 60 Minuten beendet") {
		t.Fatalf("%q", rest)
	}
	for i := 0; i < 50 && !br.has("diagnose.melden:ende"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !br.has("diagnose.melden:ende") {
		t.Fatal("Ende nicht gemeldet")
	}
}

// TestDiagnoseZuordnung: Prosody (Kennung prosody) gehört zu „diagnose xmpp“,
// die Onion-Instanz der Tor-Freigaben zu „diagnose tor“; jeder Zieldienst ist
// ein gültiger Diagnosedienst (v2.2).
func TestDiagnoseZuordnung(t *testing.T) {
	for ident, want := range map[string]string{"prosody": "xmpp", "toronion": "tor", "tor": "tor", "familienwoelkchen": "familienwoelkchen", "lua5.4": "system"} {
		z, ok := Parse([]byte("<30>Nov 30 12:00:01 " + ident + "[9]: x"))
		if !ok || z.Dienst != want {
			t.Fatalf("%s: %+v", ident, z)
		}
		if _, ok := ereignis.DiagnoseDienste[want]; !ok {
			t.Fatalf("%s ist kein Diagnosedienst", want)
		}
	}
}
