package konto

import (
	"context"
	"encoding/base32"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// testParams hält Tests schnell; Produktionswerte prüft TestDefaultParams.
var testParams = Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

func TestPolicy(t *testing.T) {
	cases := []struct {
		pw   string
		want error
	}{
		{strings.Repeat("a", 19), ErrZuKurz},
		{strings.Repeat("a", 20), nil},
		{strings.Repeat("ä", 20), nil}, // 20 Codepoints, 40 Bytes
		{strings.Repeat("ä", 19) + "", ErrZuKurz},
		{strings.Repeat("😀", 20), nil},
		{strings.Repeat("a", 1024), nil},
		{strings.Repeat("a", 1025), ErrZuLang},
		{strings.Repeat("a", 25) + "\xff", ErrKeinUTF8},
		{"Leer zeichen sind erlaubt !!", nil},
	}
	for _, c := range cases {
		if got := CheckPolicy(c.pw); got != c.want {
			t.Errorf("CheckPolicy(%q…) = %v, erwartet %v", c.pw[:min(len(c.pw), 8)], got, c.want)
		}
	}
}

func TestHashVerify(t *testing.T) {
	h, err := Hash("richtig-richtig-richtig", testParams)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("Prüfwertformat: %s", h)
	}
	h2, _ := Hash("richtig-richtig-richtig", testParams)
	if h == h2 {
		t.Fatal("Salt nicht zufällig")
	}
	if ok, err := Verify("richtig-richtig-richtig", h); !ok || err != nil {
		t.Fatal("richtiges Passwort abgelehnt", err)
	}
	if ok, _ := Verify("richtig-richtig-richtiG", h); ok {
		t.Fatal("falsches Passwort angenommen")
	}
	if ok, _ := Verify(strings.Repeat("x", 2000), h); ok {
		t.Fatal("übergroße Eingabe angenommen")
	}
	// Manipulierte oder zu schwache Parameter gelten als ungültig.
	for _, bad := range []string{
		strings.Replace(h, "m=19456", "m=1024", 1),
		strings.Replace(h, "t=2", "t=1", 1),
		strings.Replace(h, "m=19456", "m=9999999", 1),
		strings.Replace(h, "argon2id", "argon2i", 1),
		"klartext",
	} {
		if _, err := Verify("richtig-richtig-richtig", bad); err == nil {
			t.Errorf("Prüfwert %q akzeptiert", bad)
		}
	}
}

func TestDummyVerifier(t *testing.T) {
	d, err := DummyVerifier(testParams)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := ParamsOf(d); err != nil || p != testParams {
		t.Fatal("Parameter", p, err)
	}
	if ok, err := Verify("irgendein-passwort-xxxxxx", d); ok || err != nil {
		t.Fatal("Dummy passt oder ist unlesbar", err)
	}
}

func TestDefaultParams(t *testing.T) {
	if DefaultParams.MemoryKiB != 65536 || DefaultParams.Time != 3 || DefaultParams.Threads != 1 {
		t.Fatalf("Standardparameter weichen von SPEC.md 7.2 ab: %+v", DefaultParams)
	}
}

func TestGeneratePassword(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		p, err := GeneratePassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(p) != 39 || CheckPolicy(p) != nil || seen[p] {
			t.Fatalf("Initialpasswort ungeeignet: %d Zeichen", len(p))
		}
		if strings.ContainsAny(strings.ReplaceAll(p, "-", ""), "0O1lI-") {
			t.Fatal("verwechselbare Zeichen")
		}
		seen[p] = true
	}
}

// TestRFC6238 prüft die Codeerzeugung gegen den Testvektor aus RFC 6238
// Anhang B (SHA-1, Geheimnis „12345678901234567890“, T = 59 s → 94287082,
// sechs Stellen: 287082).
func TestRFC6238(t *testing.T) {
	s := Seed(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890")))
	r := s.CheckCode("287082", time.Unix(59, 0))
	if !r.OK || r.Step != 1 {
		t.Fatalf("RFC-6238-Vektor nicht erkannt: %+v", r)
	}
	r = s.CheckCode("287 082", time.Unix(59+30, 0)) // ein Schritt Toleranz, Leerzeichen erlaubt
	if !r.OK || r.Step != 1 {
		t.Fatalf("Toleranz von einem Schritt fehlt: %+v", r)
	}
	if r := s.CheckCode("287082", time.Unix(59+60, 0)); r.OK || r.SkewSteps != -2 {
		t.Fatalf("zwei Schritte Abweichung akzeptiert oder nicht erkannt: %+v", r)
	}
	for _, bad := range []string{"", "28708", "2870822", "abcdef", "28708x"} {
		if s.CheckCode(bad, time.Unix(59, 0)).OK {
			t.Fatalf("%q akzeptiert", bad)
		}
	}
}

func TestSeedURLAndQR(t *testing.T) {
	s, err := NewSeed()
	if err != nil || len(s) != 32 {
		t.Fatal("Seed", err, len(s))
	}
	u, err := s.URL("FamilienWölkchen admin", "hausmeister")
	if err != nil {
		t.Fatal(err)
	}
	k, err := otp.NewKeyFromURL(u)
	if err != nil || k.Secret() != string(s) || k.Period() != 30 || k.Digits() != otp.DigitsSix || k.Algorithm() != otp.AlgorithmSHA1 {
		t.Fatalf("otpauth-URI: %s", u)
	}
	code, _ := totp.GenerateCode(string(s), time.Now())
	if !s.CheckCode(code, time.Now()).OK {
		t.Fatal("eigener Code abgelehnt")
	}
	png, err := s.QRPNG("FamilienWölkchen admin", "hausmeister")
	if err != nil || len(png) < 100 || string(png[1:4]) != "PNG" {
		t.Fatal("QR-Code", err)
	}
	if !strings.Contains(s.Grouped(), " ") {
		t.Fatal("Gruppierung")
	}
}

func TestSeal(t *testing.T) {
	k, _ := NewSealKey()
	k2, err := ParseSealKey(k.Encode())
	if err != nil || k2 != k {
		t.Fatal("Schlüsselkodierung")
	}
	s, _ := NewSeed()
	sealed, err := k.Seal(s, "admin:1")
	if err != nil || strings.Contains(sealed, string(s)) {
		t.Fatal("Seal")
	}
	if got, err := k.Open(sealed, "admin:1"); err != nil || got != s {
		t.Fatal("Open", err)
	}
	if _, err := k.Open(sealed, "mail:1"); err == nil {
		t.Fatal("Seed eines anderen Zugangs geöffnet")
	}
	other, _ := NewSealKey()
	if _, err := other.Open(sealed, "admin:1"); err == nil {
		t.Fatal("fremder Schlüssel öffnet Seed")
	}
}

func TestCodes(t *testing.T) {
	codes, err := NewCodes()
	if err != nil || len(codes) != 10 {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if NormalizeCode(c) == "" || seen[c] || len(NormalizeCode(c)) != 28 {
			t.Fatalf("Code %q", c)
		}
		seen[c] = true
		low := strings.ToLower(strings.ReplaceAll(c, "-", " "))
		if CodeVerifier(low) != CodeVerifier(c) {
			t.Fatal("Normalisierung")
		}
	}
	if NormalizeCode("123456") != "" || NormalizeCode(codes[0]+"A") != "" {
		t.Fatal("falsche Form akzeptiert")
	}
}

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "verwaltung.db")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, p
}

func TestStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	s, p := openTest(t)
	h1, _ := Hash("initial-initial-initial", testParams)
	if err := s.Create(ctx, "hausmeister", h1); err != nil {
		t.Fatal(err)
	}
	// Wiederholung rotiert nichts (T04).
	h2, _ := Hash("anderes-anderes-anderes", testParams)
	if err := s.Create(ctx, "hausmeister", h2); err != ErrExists {
		t.Fatal("zweites Anlegen:", err)
	}
	c, _ := s.Get(ctx, "hausmeister")
	if c.PasswordHash != h1 || !c.MustChange || c.HasTOTP() || c.Version != 1 {
		t.Fatalf("Ausgangszustand %+v", c)
	}
	// Erneutes Öffnen migriert nicht erneut.
	s2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	s2.Close()

	v, err := s.SetPassword(ctx, c.ID, c.Version, h2)
	if err != nil || v != 2 {
		t.Fatal(err)
	}
	if _, err := s.SetPassword(ctx, c.ID, c.Version, h2); err != ErrChanged {
		t.Fatal("veraltete Version akzeptiert")
	}
	k, _ := NewSealKey()
	seed, _ := NewSeed()
	sealed, _ := k.Seal(seed, "x")
	codes, _ := NewCodes()
	var vers []string
	for _, cd := range codes {
		vers = append(vers, CodeVerifier(cd))
	}
	v, err = s.ActivateTOTP(ctx, c.ID, v, sealed, 100, vers)
	if err != nil || v != 3 {
		t.Fatal(err)
	}
	// Replay: derselbe und ältere Schritte werden abgelehnt.
	for _, st := range []int64{100, 99} {
		if ok, _ := s.AcceptStep(ctx, c.ID, v, st); ok {
			t.Fatalf("Schritt %d erneut akzeptiert", st)
		}
	}
	if ok, _ := s.AcceptStep(ctx, c.ID, v, 101); !ok {
		t.Fatal("neuer Schritt abgelehnt")
	}
	if ok, _ := s.ConsumeCode(ctx, c.ID, v, codes[0]); !ok {
		t.Fatal("Code abgelehnt")
	}
	if ok, _ := s.ConsumeCode(ctx, c.ID, v, codes[0]); ok {
		t.Fatal("Code zweimal verbraucht")
	}
	if n, _ := s.RemainingCodes(ctx, c.ID); n != 9 {
		t.Fatal("Restcodes", n)
	}
	// Ersetzen macht alle alten Codes ungültig.
	newCodes, _ := NewCodes()
	vers = vers[:0]
	for _, cd := range newCodes {
		vers = append(vers, CodeVerifier(cd))
	}
	if err := s.ReplaceCodes(ctx, c.ID, v, vers); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.ConsumeCode(ctx, c.ID, v, codes[1]); ok {
		t.Fatal("alter Code nach Ersetzung gültig")
	}
	if n, _ := s.RemainingCodes(ctx, c.ID); n != 10 {
		t.Fatal("Restcodes nach Ersetzung", n)
	}
	// Notfallzurücksetzung: alles ungültig, Erstwechsel erzwungen.
	h3, _ := Hash("notfall-notfall-notfall", testParams)
	if err := s.Reset(ctx, "hausmeister", h3); err != nil {
		t.Fatal(err)
	}
	c, _ = s.Get(ctx, "hausmeister")
	if !c.MustChange || c.HasTOTP() || c.Version != v+1 || c.PasswordHash != h3 || c.LastStep != -1 {
		t.Fatalf("nach Reset %+v", c)
	}
	if n, _ := s.RemainingCodes(ctx, c.ID); n != 0 {
		t.Fatal("Codes nach Reset", n)
	}
	if ok, _ := s.ConsumeCode(ctx, c.ID, c.Version, newCodes[0]); ok {
		t.Fatal("Code nach Reset gültig")
	}
	// Ohne erledigten Erstwechsel kein Faktor.
	if _, err := s.ActivateTOTP(ctx, c.ID, c.Version, sealed, 1, vers); err != ErrChanged {
		t.Fatal("Faktor vor Erstwechsel aktiviert")
	}
}

// TestConcurrentCodeUse verbraucht denselben Code parallel aus zwei
// Prozessverbindungen; genau ein Versuch darf gelingen (T05).
func TestConcurrentCodeUse(t *testing.T) {
	ctx := context.Background()
	s, p := openTest(t)
	h, _ := Hash("initial-initial-initial", testParams)
	s.Create(ctx, "hausmeister", h)
	c, _ := s.Get(ctx, "hausmeister")
	v, _ := s.SetPassword(ctx, c.ID, c.Version, h)
	codes, _ := NewCodes()
	var vers []string
	for _, cd := range codes {
		vers = append(vers, CodeVerifier(cd))
	}
	k, _ := NewSealKey()
	seed, _ := NewSeed()
	sealed, _ := k.Seal(seed, "x")
	v, _ = s.ActivateTOTP(ctx, c.ID, v, sealed, 1, vers)
	other, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for round := 0; round < 5; round++ {
		var wins atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			st := s
			if i%2 == 1 {
				st = other
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				ok, err := st.ConsumeCode(ctx, c.ID, v, codes[round])
				if err != nil {
					t.Error(err)
				}
				if ok {
					wins.Add(1)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatalf("Runde %d: Code %d-mal verbraucht", round, wins.Load())
		}
	}
	// Dasselbe für TOTP-Schritte.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		st := s
		if i%2 == 1 {
			st = other
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := st.AcceptStep(ctx, c.ID, v, 500); ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("TOTP-Schritt %d-mal akzeptiert", wins.Load())
	}
}
