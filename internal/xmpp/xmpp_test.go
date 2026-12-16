package xmpp

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLuaString(t *testing.T) {
	for in, want := range map[string]string{
		"anna@xmpp.familie.test": `"anna@xmpp.familie.test"`,
		`a"); os.exit(`:          `"a\034\041\059\032os.exit\040"`,
		"zeile\nzwei":            `"zeile\010zwei"`,
		"ü":                      `"\195\188"`,
	} {
		if got := LuaString(in); got != want {
			t.Errorf("LuaString(%q) = %s, erwartet %s", in, got, want)
		}
	}
}

func TestNamen(t *testing.T) {
	for _, gut := range []string{"anna", "a.b", "max_1", "k-9", "abc"} {
		if err := NamePruefen(gut); err != nil {
			t.Errorf("%q abgelehnt: %v", gut, err)
		}
	}
	for _, schlecht := range []string{"ab", "Anna", ".anna", "anna.", "an..na", "123", "a b", "admin", "root", "postmaster",
		strings.Repeat("a", 21), "anna@x", "ännä"} {
		if NamePruefen(schlecht) == nil {
			t.Errorf("%q angenommen", schlecht)
		}
	}
	if Grundform("a.n.n.a") != Grundform("anna") {
		t.Error("Punkte zählen in der Grundform")
	}
	if PasswortPruefen("kurz") == nil || PasswortPruefen(strings.Repeat("x", 12)) != nil {
		t.Error("Passwortlänge falsch geprüft")
	}
	v, err := Vorschlag()
	if err != nil || PasswortPruefen(v) != nil || len(strings.Fields(strings.ReplaceAll(v, "-", " "))) < 5 {
		t.Errorf("Vorschlag %q: %v", v, err)
	}
}

func TestKonfig(t *testing.T) {
	for _, foed := range []bool{true, false} {
		k, err := Konfig(KonfigDaten{Domain: "familie.test", Foederation: foed, UploadGesamt: UploadGesamt(1e9)})
		if err != nil {
			t.Fatal(err)
		}
		for _, muss := range []string{`VirtualHost "xmpp.familie.test"`, `Component "gruppen.xmpp.familie.test" "muc"`,
			`Component "upload.xmpp.familie.test" "http_file_share"`, "allow_registration = false", "s2s_secure_auth = true",
			"c2s_require_encryption = true", `"fw_zaehler"`, "restrict_room_creation", `storage = "sql"`, "http_file_share_size_limit = 20000000"} {
			if !strings.Contains(k, muss) {
				t.Errorf("Föderation %v: %q fehlt", foed, muss)
			}
		}
		for _, nie := range []string{`"mam"`, `"register"`, `"http_files"`} {
			if strings.Contains(k, nie) {
				t.Errorf("Föderation %v: %q enthalten", foed, nie)
			}
		}
		if aus := strings.Contains(k, `modules_disabled = { "s2s" }`); aus == foed {
			t.Errorf("Föderation %v: s2s-Schalter falsch", foed)
		}
	}
	if _, err := Konfig(KonfigDaten{Domain: `x"; os.execute("id`}); err == nil {
		t.Error("ungültige Domain angenommen")
	}
	if g := UploadGesamt(1e9); g >= 1e9 || g < 700e6 {
		t.Errorf("UploadGesamt(1 GB) = %d", g)
	}
}

func TestCaddyText(t *testing.T) {
	c, err := CaddyText("familie.test")
	if err != nil {
		t.Fatal(err)
	}
	for _, muss := range []string{"xmpp.familie.test {", "gruppen.xmpp.familie.test {", "/file_share/*", "127.0.0.1:5280",
		"unix/" + PinSocket, ClientIPHeader} {
		if !strings.Contains(c, muss) {
			t.Errorf("%q fehlt:\n%s", muss, c)
		}
	}
	if _, err := CaddyText("kaputt domain"); err == nil {
		t.Error("ungültige Domain angenommen")
	}
}

// fakeProsody beantwortet eine Zeile je Verbindung wie mod_admin_shell.
func fakeProsody(t *testing.T, antwort func(zeile string) (string, bool)) (pfad string, zeilen func() []string) {
	t.Helper()
	pfad = filepath.Join(t.TempDir(), "admin.sock")
	ln, err := net.Listen("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var gesehen []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				dec := xml.NewDecoder(c)
				var eingabe strings.Builder
				drin := false
				for {
					tok, err := dec.Token()
					if err != nil {
						return
					}
					switch v := tok.(type) {
					case xml.StartElement:
						drin = v.Name.Local == "repl-input"
					case xml.CharData:
						if drin {
							eingabe.Write(v)
						}
					case xml.EndElement:
						if v.Name.Local == "repl-input" {
							mu.Lock()
							gesehen = append(gesehen, eingabe.String())
							mu.Unlock()
							text, ok := antwort(eingabe.String())
							typ := ""
							if !ok {
								typ = " type='error'"
							}
							var esc strings.Builder
							xml.EscapeText(&esc, []byte(text))
							io.WriteString(c, "<stream:stream xmlns='xmpp:prosody.im/admin' xmlns:stream='http://etherx.jabber.org/streams'>"+
								"<repl-output>ausgabe</repl-output><repl-result"+typ+">"+esc.String()+"</repl-result>")
							return
						}
					}
				}
			}(c)
		}
	}()
	return pfad, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, gesehen...) }
}

func TestAdminShell(t *testing.T) {
	alt := AdminSocketPfad
	t.Cleanup(func() { AdminSocketPfad = alt })
	var zeilen func() []string
	AdminSocketPfad, zeilen = fakeProsody(t, func(z string) (string, bool) {
		switch {
		case strings.Contains(z, "vorhanden"):
			return "User exists", false
		case strings.HasPrefix(z, "user:delete"):
			return "No such user", false
		}
		return "OK: erledigt", true
	})
	ctx := context.Background()
	if err := KontoAnlegen(ctx, "anna", "xmpp.familie.test", `ge"heim<&>`); err != nil {
		t.Fatal(err)
	}
	if err := KontoAnlegen(ctx, "vorhanden", "xmpp.familie.test", "x"); !errors.Is(err, ErrKontoVorhanden) {
		t.Errorf("vorhanden: %v", err)
	}
	if err := KontoLoeschen(ctx, "weg", "xmpp.familie.test"); !errors.Is(err, ErrKeinKonto) {
		t.Errorf("löschen: %v", err)
	}
	if err := KontoAnlegen(ctx, "../x", "xmpp.familie.test", "x"); err == nil {
		t.Error("ungültiger Name an Prosody gegeben")
	}
	if err := Erreichbar(ctx); err != nil {
		t.Error(err)
	}
	z := zeilen()
	if len(z) != 4 || z[0] != `user:create("anna@xmpp.familie.test", "ge\034heim\060\038\062")` {
		t.Fatalf("Zeilen: %q", z)
	}
}

// testDienst ist ein Dienst mit Register in einem Temp-Verzeichnis und
// Prosody als Speicher.
type fakeKonten struct {
	mu      sync.Mutex
	konten  map[string]string
	daten   [][]string
	fehlBei string
}

func testDienst(t *testing.T) (*Dienst, *fakeKonten, *time.Time) {
	t.Helper()
	reg, err := OeffneRegister(filepath.Join(t.TempDir(), "register.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	f := &fakeKonten{konten: map[string]string{}}
	jetzt := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	d := NeuerDienst("familie.test", reg, func(_ context.Context, args ...string) ([]byte, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.daten = append(f.daten, args)
		if args[0] == "uebersicht" {
			return []byte(`{"konten":[],"tage":{}}`), nil
		}
		return []byte("{}"), nil
	})
	d.Jetzt = func() time.Time { return jetzt }
	d.Argon2Sperre = ""
	d.Anlegen = func(_ context.Context, name, host, pw string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if name == f.fehlBei {
			return errors.New("Prosody weg")
		}
		if _, ok := f.konten[name]; ok {
			return ErrKontoVorhanden
		}
		f.konten[name] = pw
		return nil
	}
	d.Passwort = func(_ context.Context, name, host, pw string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if _, ok := f.konten[name]; !ok {
			return ErrKeinKonto
		}
		f.konten[name] = pw
		return nil
	}
	d.Loeschen = func(_ context.Context, name, host string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.konten, name)
		return nil
	}
	return d, f, &jetzt
}

func TestKontenUndBloecke(t *testing.T) {
	ctx := context.Background()
	d, f, _ := testDienst(t)
	z, err := d.KontoAnlegen(ctx, "anna")
	if err != nil || z.Adresse != "anna@xmpp.familie.test" || f.konten["anna"] != z.Passwort {
		t.Fatalf("%+v %v", z, err)
	}
	var e *Eingabefehler
	if _, err := d.KontoAnlegen(ctx, "a.nna"); !errors.As(err, &e) {
		t.Errorf("Grundform doppelt: %v", err)
	}
	b, zs, err := d.BlockAnlegen(ctx, "Klasse 5b", 3, "2027-01-31")
	if err != nil || len(zs) != 3 || b.Konten != 3 {
		t.Fatalf("Block: %+v %d %v", b, len(zs), err)
	}
	if len(f.daten) != 1 || f.daten[0][0] != "kontakte" || f.daten[0][2] != "Klasse 5b" || len(f.daten[0]) != 6 {
		t.Errorf("Kontakte: %q", f.daten)
	}
	if _, _, err := d.BlockAnlegen(ctx, "zu groß", BlockMax+1, "2027-01-31"); !errors.As(err, &e) {
		t.Errorf("Blockgröße: %v", err)
	}
	if _, _, err := d.BlockAnlegen(ctx, "zu spät", 1, "2028-12-31"); !errors.As(err, &e) {
		t.Errorf("Ablauf: %v", err)
	}
	// Scheitert Prosody mitten im Block, bleibt nichts übrig.
	vorher := len(f.konten)
	f.fehlBei = "*"
	d.Anlegen = func(orig func(context.Context, string, string, string) error) func(context.Context, string, string, string) error {
		n := 0
		return func(ctx context.Context, name, host, pw string) error {
			if n++; n == 2 {
				return errors.New("Prosody weg")
			}
			return orig(ctx, name, host, pw)
		}
	}(d.Anlegen)
	if _, _, err := d.BlockAnlegen(ctx, "halb", 3, "2027-01-31"); err == nil {
		t.Fatal("halber Block angenommen")
	}
	if len(f.konten) != vorher {
		t.Errorf("Rückbau unvollständig: %d statt %d Konten", len(f.konten), vorher)
	}
	bl, _ := d.Reg.Bloecke(ctx)
	if len(bl) != 1 {
		t.Errorf("Blöcke: %+v", bl)
	}
	// Neue Passwörter, Verlängern, Löschen.
	_, neu, err := d.BlockZugaengeNeu(ctx, b.ID)
	if err != nil || len(neu) != 3 || neu[0].Passwort == zs[0].Passwort {
		t.Errorf("neu verschlüsseln: %v", err)
	}
	if err := d.BlockVerlaengern(ctx, b.ID, "2027-06-30"); err != nil {
		t.Error(err)
	}
	if err := d.BlockLoeschen(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Reg.Anzahl(ctx); n != 1 || len(f.konten) != 1 {
		t.Errorf("nach Blocklöschung %d Konten im Register, %d in Prosody", n, len(f.konten))
	}
	if err := d.KontoEntfernen(ctx, "anna"); err != nil || len(f.konten) != 0 {
		t.Errorf("Konto löschen: %v", err)
	}
	if last := f.daten[len(f.daten)-1]; last[0] != "uploads-loeschen" || last[2] != "anna" {
		t.Errorf("Uploads nicht gelöscht: %q", last)
	}
}

func TestBlockAblauf(t *testing.T) {
	ctx := context.Background()
	d, f, jetzt := testDienst(t)
	if _, _, err := d.BlockAnlegen(ctx, "kurz", 2, "2026-12-17"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Taeglich(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if len(f.konten) != 2 {
		t.Fatal("Block vor Ablauf gelöscht")
	}
	*jetzt = jetzt.AddDate(0, 0, 2)
	if _, err := d.Taeglich(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Reg.Anzahl(ctx); n != 0 || len(f.konten) != 0 {
		t.Errorf("abgelaufener Block nicht gelöscht: %d/%d", n, len(f.konten))
	}
}

func TestPIN(t *testing.T) {
	ctx := context.Background()
	d, f, jetzt := testDienst(t)
	var ereignisse []string
	d.Ereignis = func(_ context.Context, code string, _ map[string]string) { ereignisse = append(ereignisse, code) }
	var fe *Fehler
	if _, err := d.PINKonto(ctx, "egal", "berta", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodeGeschlossen {
		t.Fatalf("ohne PIN: %v", err)
	}
	var e *Eingabefehler
	if err := d.PINSetzen(ctx, "kurz", 14, 10); !errors.As(err, &e) {
		t.Errorf("kurze PIN: %v", err)
	}
	if err := d.PINSetzen(ctx, "sommerfest", 14, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PINKonto(ctx, "falsch!!", "berta", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodePINFalsch {
		t.Fatalf("falsche PIN: %v", err)
	}
	if _, err := d.PINKonto(ctx, "sommerfest", "berta", "kurz"); !errors.As(err, &fe) || fe.Code != CodePasswort {
		t.Errorf("kurzes Passwort: %v", err)
	}
	if _, err := d.PINKonto(ctx, "sommerfest", "admin", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodeName {
		t.Errorf("reservierter Name: %v", err)
	}
	z, err := d.PINKonto(ctx, "sommerfest", "berta", "ein langes passwort")
	if err != nil || z.Adresse != "berta@xmpp.familie.test" || f.konten["berta"] != "ein langes passwort" {
		t.Fatalf("PIN-Konto: %+v %v", z, err)
	}
	if k, _ := d.Reg.KontoNach(ctx, "berta"); k.Herkunft != HerkunftPIN {
		t.Errorf("Herkunft %q", k.Herkunft)
	}
	if _, err := d.PINKonto(ctx, "sommerfest", "carla", "ein langes passwort"); err != nil {
		t.Fatal(err)
	}
	// Höchstzahl erreicht: geschlossen.
	if _, err := d.PINKonto(ctx, "sommerfest", "dora", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodeGeschlossen {
		t.Errorf("nach Höchstzahl: %v", err)
	}
	// Sammelmeldung: am Folgetag zwei neue Konten für gestern, danach nichts.
	*jetzt = jetzt.Add(24 * time.Hour)
	tage, err := d.Taeglich(ctx, 0)
	if err != nil || len(tage) != 1 || tage["2026-12-16"] != 2 {
		t.Errorf("Sammelmeldung: %v %v", tage, err)
	}
	if tage, _ := d.Taeglich(ctx, 0); len(tage) != 0 {
		t.Errorf("doppelt gemeldet: %v", tage)
	}
	// Globale Grenze je Stunde, danach Sperre nach 100 Fehlversuchen.
	if err := d.PINSetzen(ctx, "herbstfest", 14, 10); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < PINFehlStunde; i++ {
		d.PINKonto(ctx, "falsch!!", "x"+string(rune('a'+i))+"yz", "ein langes passwort")
	}
	if _, err := d.PINKonto(ctx, "herbstfest", "emil", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodeAusgelastet {
		t.Errorf("nach %d Fehlversuchen in der Stunde: %v", PINFehlStunde, err)
	}
	for i := 0; i < PINFehlGesamt/PINFehlStunde; i++ {
		*jetzt = jetzt.Add(61 * time.Minute)
		for k := 0; k < PINFehlStunde; k++ {
			d.PINKonto(ctx, "falsch!!", "fritz", "ein langes passwort")
		}
	}
	*jetzt = jetzt.Add(61 * time.Minute)
	if _, err := d.PINKonto(ctx, "herbstfest", "emil", "ein langes passwort"); !errors.As(err, &fe) || fe.Code != CodeGeschlossen {
		t.Errorf("nach 100 Fehlversuchen: %v", err)
	}
	if len(ereignisse) != 1 || ereignisse[0] != "XMPP_PIN_GESPERRT" {
		t.Errorf("Ereignisse: %v", ereignisse)
	}
}

func TestMaxKonten(t *testing.T) {
	ctx := context.Background()
	d, _, _ := testDienst(t)
	for i := 0; i < MaxKonten/BlockMax; i++ {
		if _, _, err := d.BlockAnlegen(ctx, "b"+string(rune('a'+i)), BlockMax, "2027-01-31"); err != nil {
			t.Fatal(err)
		}
	}
	rest := MaxKonten % BlockMax
	if _, _, err := d.BlockAnlegen(ctx, "zu viel", rest+1, "2027-01-31"); err == nil {
		t.Error("über die Höchstzahl angelegt")
	}
	if _, _, err := d.BlockAnlegen(ctx, "rest", rest, "2027-01-31"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.KontoAnlegen(ctx, "einer"); err == nil {
		t.Error("Konto über die Höchstzahl angelegt")
	}
}
