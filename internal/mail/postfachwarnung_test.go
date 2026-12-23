package mail

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

func berlinZeit(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
	if err != nil {
		panic(err)
	}
	return t
}

func TestWarnungFaellig(t *testing.T) {
	const gb = 1_000_000_000
	mittag := berlinZeit("2026-12-06 12:00")
	for _, f := range []struct {
		belegt  int64
		letzte  string
		jetzt   time.Time
		faellig bool
	}{
		{gb / 2, "", mittag, false},                                         // genau 50 %: noch nicht
		{gb/2 + 1, "", mittag, true},                                        // über 50 %: monatlich
		{600_000_000, "2026-12-01", mittag, false},                          // diesen Monat schon
		{600_000_000, "2026-11-30", mittag, true},                           // neuer Monat
		{600_000_000, "", berlinZeit("2026-12-06 07:59"), false},            // nicht vor 8 Uhr
		{900_000_000, "2026-12-05", mittag, true},                           // ab 90 %: täglich
		{900_000_000, "2026-12-06", mittag, false},                          // heute schon
		{1_100_000_000, "2026-12-05", berlinZeit("2026-12-06 08:00"), true}, // voll
	} {
		if g := warnungFaellig(f.belegt, gb, f.letzte, f.jetzt); g != f.faellig {
			t.Errorf("belegt %d, letzte %q, %v: %v, erwartet %v", f.belegt, f.letzte, f.jetzt, g, f.faellig)
		}
	}
	if warnungFaellig(10, 0, "", mittag) {
		t.Error("ohne Kontingent fällig")
	}
}

func TestWarnmailText(t *testing.T) {
	b, text := Warnmail("max@familie.example", 634_200_000, 4212, 1_000_000_000)
	if b != "Dein Postfach ist zu 63 Prozent belegt" {
		t.Errorf("Betreff %q", b)
	}
	for _, want := range []string{"max@familie.example ist zu 63 Prozent", "Belegt: 634 MB von 1 GB", "Gespeicherte Mails: 4.212",
		"Obergrenze dieses Postfachs: 1 GB", "Was passiert, wenn das Postfach voll ist?", "Papierkorb leeren", "täglich"} {
		if !strings.Contains(text, want) {
			t.Errorf("Text ohne %q", want)
		}
	}
	if b, _ := Warnmail("x@y", 950_000_000, 1, 1_000_000_000); b != "Dein Postfach ist fast voll (95 Prozent belegt)" {
		t.Errorf("Betreff %q", b)
	}
	for n, s := range map[int64]string{0: "0,0 MB", 2_500_000: "2,5 MB", 50_000_000: "50 MB", 1_234_567_890: "1.235 MB", 2_000_000_000: "2 GB"} {
		if g := Groesse(n); g != s {
			t.Errorf("Groesse(%d) = %q, erwartet %q", n, g, s)
		}
	}
}

func TestMaildirAblegen(t *testing.T) {
	md := filepath.Join(t.TempDir(), "Maildir")
	if err := MaildirAblegen(md, []byte("x")); err == nil {
		t.Fatal("fehlendes Maildir angenommen")
	}
	for _, d := range []string{"tmp", "new", "cur"} {
		os.MkdirAll(filepath.Join(md, d), 0o700)
	}
	if err := MaildirAblegen(md, []byte("Nachricht")); err != nil {
		t.Fatal(err)
	}
	neu, _ := os.ReadDir(filepath.Join(md, "new"))
	tmp, _ := os.ReadDir(filepath.Join(md, "tmp"))
	if len(neu) != 1 || len(tmp) != 0 {
		t.Fatalf("new %d, tmp %d", len(neu), len(tmp))
	}
}

// lmtpAlle nimmt Zustellungen an beliebige Empfänger an; voll lehnt RCPT
// wie Dovecot bei erschöpftem Kontingent ab.
func lmtpAlle(t *testing.T, voll bool) (string, *[]string) {
	pfad := filepath.Join(t.TempDir(), "lmtp")
	l, err := net.Listen("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var an []string
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			w := func(s string) { c.Write([]byte(s + "\r\n")) }
			w("220 dovecot")
			for {
				z, err := r.ReadString('\n')
				if err != nil {
					break
				}
				z = strings.TrimRight(z, "\r\n")
				switch {
				case strings.HasPrefix(z, "LHLO"), strings.HasPrefix(z, "MAIL FROM"):
					w("250 OK")
				case strings.HasPrefix(z, "RCPT TO:<"):
					if voll {
						w("452 4.2.2 Das Postfach ist voll.")
						continue
					}
					an = append(an, strings.TrimSuffix(strings.TrimPrefix(z, "RCPT TO:<"), ">"))
					w("250 OK")
				case z == "DATA":
					w("354 OK")
					for {
						d, _ := r.ReadString('\n')
						if d == ".\r\n" || d == "" {
							break
						}
					}
					w("250 2.0.0 Saved")
				case z == "QUIT":
					w("221 bye")
				default:
					w("500 " + z)
				}
			}
			c.Close()
		}
	}()
	return pfad, &an
}

func TestPostfachWarnungen(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	jetzt := berlinZeit("2026-12-06 10:00")
	d.S.Now = func() time.Time { return jetzt }
	ds, err := d.S.Domains(ctx)
	if err != nil || len(ds) == 0 {
		t.Fatal(ds, err)
	}
	a, err := d.S.AliasAnlegen(ctx, ds[0].ID, "max", "manuell")
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.S.PostfachAnlegen(ctx, a.ID, "", 1_000_000_000, 50)
	if err != nil {
		t.Fatal(err)
	}
	var abgelegt []string
	belegt := int64(600_000_000)
	d.Broker = func(_ context.Context, op string, args, aus any) error {
		switch op {
		case "mail.belegung":
			// Sammelpostfach (ID 1) übervoll: bekommt trotzdem keine Warnmail.
			return json.Unmarshal([]byte(`{"1":{"bytes":2000000000,"mails":9},"`+strconv.FormatInt(p.ID, 10)+`":{"bytes":`+strconv.FormatInt(belegt, 10)+`,"mails":4212}}`), aus)
		case "mail.warnung.ablegen":
			b, _ := json.Marshal(args)
			abgelegt = append(abgelegt, string(b))
		}
		return nil
	}
	var an *[]string
	d.LMTP, an = lmtpAlle(t, false)
	d.KontingentePruefen(ctx)
	if len(*an) != 1 || (*an)[0] != p.Login {
		t.Fatalf("Empfänger %v, erwartet nur %s", *an, p.Login)
	}
	// Monatlich: am selben und am nächsten Tag keine zweite Mail.
	d.KontingentePruefen(ctx)
	jetzt = jetzt.Add(24 * time.Hour)
	d.KontingentePruefen(ctx)
	if len(*an) != 1 {
		t.Fatalf("monatliche Warnung %d-mal", len(*an))
	}
	// Ab 90 Prozent täglich.
	belegt = 920_000_000
	d.KontingentePruefen(ctx)
	d.KontingentePruefen(ctx)
	if len(*an) != 2 {
		t.Fatalf("tägliche Warnung %d-mal", len(*an))
	}
	// Volles Postfach: Ablage am Kontingent vorbei über den Broker.
	jetzt = jetzt.Add(24 * time.Hour)
	belegt = 1_000_000_000
	d.LMTP, _ = lmtpAlle(t, true)
	d.KontingentePruefen(ctx)
	if len(abgelegt) != 1 {
		t.Fatalf("Ablage %d-mal", len(abgelegt))
	}
	var arg struct {
		ID         int64  `json:"id"`
		Login      string `json:"login"`
		Kontingent int64  `json:"kontingent"`
	}
	if err := strictjson.Decode([]byte(abgelegt[0]), 1024, &arg); err != nil || arg.ID != p.ID || arg.Login != p.Login || arg.Kontingent != 1_000_000_000 {
		t.Fatalf("Ablage %s %v", abgelegt[0], err)
	}
	// Entferntes Postfach: Eintrag verschwindet.
	if err := d.S.WarnungenBereinigen(ctx, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if v := d.S.Einstellung(ctx, einstellungWarnung+strconv.FormatInt(p.ID, 10), ""); v != "" {
		t.Errorf("Eintrag bleibt: %q", v)
	}
}

// Audit v2.3, M-11: Der Helfer erzeugt die Mail selbst und misst die Belegung.
func TestWarnmailAblegen(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "7", "Maildir")
	for _, d := range []string{"cur", "new", "tmp"} {
		os.MkdirAll(filepath.Join(md, d), 0o700)
	}
	os.WriteFile(filepath.Join(md, "cur", "1.M1P1.host,S=950:2,S"), make([]byte, 950), 0o600)
	jetzt := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	if err := WarnmailAblegen(dir, "example.org", 7, "anna@example.org", 10_000, jetzt); err == nil {
		t.Error("Warnung trotz leerem Postfach")
	}
	if err := WarnmailAblegen(dir, "example.org", 7, "anna@example.org\r\nX: y", 1000, jetzt); err == nil {
		t.Error("Kopfzeile eingeschleust")
	}
	if err := WarnmailAblegen(dir, "example.org", 7, "anna@example.org", 1000, jetzt); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(md, "new"))
	if len(ents) != 1 {
		t.Fatalf("abgelegt: %v", ents)
	}
	b, _ := os.ReadFile(filepath.Join(md, "new", ents[0].Name()))
	if !strings.Contains(string(b), "To: anna@example.org\r\n") || !strings.Contains(string(b), "<"+BenachrichtigungLokalteil+"@") {
		t.Errorf("Mail:\n%s", b)
	}
}
