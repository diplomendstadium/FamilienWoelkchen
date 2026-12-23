package mail

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func TestMailSicherung(t *testing.T) {
	ctx := context.Background()
	testStore(t) // DKIM-Testschlüssel
	dir := t.TempDir()
	dbp, pf := filepath.Join(dir, "mail.db"), filepath.Join(dir, "postfaecher")
	os.Mkdir(pf, 0o700)
	s, err := OeffneStore(dbp, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	jetzt := time.Date(2026, 5, 4, 12, 0, 0, 0, berlin)
	s.Now = func() time.Time { return jetzt }
	if err := s.Einrichten(ctx); err != nil {
		t.Fatal(err)
	}
	h, _ := s.DomainName(ctx, "example.org")
	a, _ := s.AliasAnlegen(ctx, h.ID, "anna", "manuell")
	p, _ := s.PostfachAnlegen(ctx, a.ID, "{ARGON2ID}test", 50_000_000, 10)
	s.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	s.EinstellungSetzen(ctx, einstellungPort25Aus, "1")
	s.DNSSpeichern(ctx, h.ID, "", true, true)
	// Ein Block läuft morgen ab, einer in einem Monat.
	kurz, _ := s.TestblockAnlegen(ctx, Testblock{DomainID: h.ID, Domain: "example.org", Ablauf: "2026-05-05",
		Sperre: time.Date(2026, 5, 6, 0, 0, 0, 0, berlin).Unix(), Kontingent: 10_000_000}, []NeueTestadresse{{"kurz.test", "{ARGON2ID}k"}})
	s.TestblockAnlegen(ctx, Testblock{DomainID: h.ID, Domain: "example.org", Ablauf: "2026-06-04",
		Sperre: time.Date(2026, 6, 5, 0, 0, 0, 0, berlin).Unix(), Kontingent: 10_000_000}, []NeueTestadresse{{"lang.test", "{ARGON2ID}l"}})
	pk, _ := s.PostfachLogin(ctx, "kurz.test@example.org")
	pl, _ := s.PostfachLogin(ctx, "lang.test@example.org")
	for id, inhalt := range map[int64]string{p.ID: "Mail an Anna", pk.ID: "kurz", pl.ID: "lang"} {
		d := filepath.Join(pf, itoa(id), "Maildir", "cur")
		os.MkdirAll(d, 0o700)
		os.WriteFile(filepath.Join(d, "1714820000.M1P2.host,S=12:2,S"), []byte(inhalt), 0o600)
	}
	s.DB.Close()

	ad := SicherungAdapter{Datenbank: dbp, Postfaecher: pf, OhneDienst: true, Haupt: "example.org", Now: func() time.Time { return jetzt }}
	ds, err := ad.Sichern(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dateien := map[string][]byte{}
	for _, d := range ds {
		dateien[d.Name] = d.Daten
	}
	k := sicherung.Komponente{Name: "mail", Schema: 1}
	if err := ad.Pruefen(k, dateien); err != nil {
		t.Fatalf("Prüfen: %v", err)
	}
	if !strings.Contains(string(dateien["stand.json"]), `"haupt":"example.org"`) {
		t.Errorf("Stand: %s", dateien["stand.json"])
	}
	// Andere Hauptdomain, fremde Pfade und Links werden abgelehnt.
	if err := (SicherungAdapter{Haupt: "familie.test"}).Pruefen(k, dateien); err == nil || !strings.Contains(err.Error(), "Hauptdomain") {
		t.Errorf("fremde Hauptdomain: %v", err)
	}
	for _, kaputt := range []tar.Header{
		{Typeflag: tar.TypeReg, Name: "../boese", Size: 1},
		{Typeflag: tar.TypeReg, Name: "/etc/passwd", Size: 1},
		{Typeflag: tar.TypeReg, Name: "abc/x", Size: 1},
		{Typeflag: tar.TypeSymlink, Name: "1/link", Linkname: "/etc"},
		{Typeflag: tar.TypeReg, Name: "1/a/../../x", Size: 1},
	} {
		var b bytes.Buffer
		tw := tar.NewWriter(&b)
		tw.WriteHeader(&kaputt)
		if kaputt.Size > 0 {
			tw.Write([]byte("x"))
		}
		tw.Close()
		m := map[string][]byte{"mail.db": dateien["mail.db"], "stand.json": dateien["stand.json"], "postfaecher.tar": b.Bytes()}
		if err := ad.Pruefen(k, m); err == nil {
			t.Errorf("Eintrag %q angenommen", kaputt.Name)
		}
	}

	// Wiederherstellung auf einem neuen Server, eine Woche später: Der kurze
	// Block ist abgelaufen.
	ziel := t.TempDir()
	zdb, zpf := filepath.Join(ziel, "mail.db"), filepath.Join(ziel, "postfaecher")
	os.MkdirAll(filepath.Join(zpf, "99"), 0o700) // Rest einer alten Installation
	spaeter := jetzt.Add(7 * 24 * time.Hour)
	zad := SicherungAdapter{Datenbank: zdb, Postfaecher: zpf, OhneDienst: true, Haupt: "example.org", Now: func() time.Time { return spaeter }}
	if err := zad.Wiederherstellen(ctx, dateien); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(zpf, itoa(p.ID), "Maildir", "cur", "1714820000.M1P2.host,S=12:2,S"))
	if err != nil || string(b) != "Mail an Anna" {
		t.Errorf("Mail: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(zpf, itoa(pk.ID))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("abgelaufenes Testpostfach übernommen: %v", err)
	}
	if _, err := os.Stat(filepath.Join(zpf, itoa(pl.ID), "Maildir")); err != nil {
		t.Errorf("gültiges Testpostfach fehlt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(zpf, "99")); !errors.Is(err, os.ErrNotExist) {
		t.Error("alte Postfächer nicht ersetzt")
	}
	// Derselbe Bestand als Vollbackup-Strom.
	priv, e, _ := sicherung.NeuerSchluessel()
	empf, _ := sicherung.ParseEmpfaenger(e)
	id, _ := sicherung.ParseSchluessel(priv)
	klein, gross, frei, err := ad.StromSichern(ctx)
	frei()
	if err != nil || len(klein) != 2 || len(gross) != 1 {
		t.Fatal(err, len(klein), len(gross))
	}
	st, err := sicherung.VorbereitenStrom(empf, sicherung.Manifest{Programmversion: "v0.2", Komponenten: []sicherung.Komponente{k}},
		map[string][]sicherung.Datei{"mail": klein}, map[string][]sicherung.Quelle{"mail": gross})
	if err != nil {
		t.Fatal(err)
	}
	var voll bytes.Buffer
	if err := st.Schreiben(&voll); err != nil || int64(voll.Len()) != st.Laenge {
		t.Fatal(err, voll.Len(), st.Laenge)
	}
	ziel2 := t.TempDir()
	zad2 := SicherungAdapter{Datenbank: filepath.Join(ziel2, "mail.db"), Postfaecher: filepath.Join(ziel2, "pf"), OhneDienst: true,
		Haupt: "example.org", Now: func() time.Time { return spaeter }}
	in, err := sicherung.Leser{Adapter: map[string]sicherung.Adapter{"mail": zad2}}.Lesen(ctx, bytes.NewReader(voll.Bytes()), id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ziel2, "pf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Bestand vor der Bestätigung verändert")
	}
	if err := zad2.WiederherstellenBereit(ctx, in.Dateien["mail"]); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(ziel2, "pf", itoa(p.ID), "Maildir", "cur", "1714820000.M1P2.host,S=12:2,S")); err != nil || string(b) != "Mail an Anna" {
		t.Errorf("Strom: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(ziel2, "pf", itoa(pk.ID))); !errors.Is(err, os.ErrNotExist) {
		t.Error("Strom: abgelaufenes Testpostfach übernommen")
	}

	z, err := OeffneStore(zdb, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	defer z.DB.Close()
	z.Now = func() time.Time { return spaeter }
	if pr := z.Pruefung(ctx); pr == nil || pr.Sicherung != jetzt.Unix() || pr.Seit != spaeter.Unix() {
		t.Fatalf("Prüfzustand: %+v", pr)
	}
	if z.Port25(ctx).Nachgewiesen || z.Port25(ctx).AusSeit != 0 {
		t.Error("Port-25-Nachweis aus der Sicherung übernommen")
	}
	if _, err := z.PostfachLogin(ctx, "kurz.test@example.org"); err != ErrNichtGefunden {
		t.Errorf("abgelaufenes Testpostfach: %v", err)
	}
	if b, _ := z.TestblockNach(ctx, kurz); b.Zustand(spaeter.Unix()) != BlockAbgelaufen || b.Aliase != 1 {
		t.Errorf("abgelaufener Block: %+v", b)
	}
	if al, _ := z.AliasAdresse(ctx, "kurz.test", "example.org"); !al.Gesperrt {
		t.Error("Adresse des abgelaufenen Blocks nicht gesperrt")
	}

	// Prüfzustand: keine Annahme von außen und kein Versand bis zur Freigabe,
	// auch mit (neu erbrachtem) Port-25-Nachweis.
	z.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	v, _ := z.SichtLaden(ctx)
	if got := v.Extern("anna@example.org"); got != Gefunden(antwortNichtAktiv) {
		t.Errorf("Annahme im Prüfzustand: %+v", got)
	}
	u := &MilterUmgebung{S: z, Sicht: func() *Sicht { return v }}
	m := &milterTest{t: t, s: z, u: u}
	if e := senden(t, m.sitzung(u.NeuerMilterAus, 0), "127.0.0.1", testMail{login: "anna@example.org", from: "anna@example.org", rcpt: []string{"x@extern.test"}}); e.code() != 451 {
		t.Errorf("Versand im Prüfzustand: %d", e.code())
	}
	z.PruefungBeenden(ctx)
	v, _ = z.SichtLaden(ctx)
	if got := v.Extern("anna@example.org"); got != Gefunden("DUNNO") {
		t.Errorf("nach Freigabe: %+v", got)
	}
}

func TestMailSicherungZuGross(t *testing.T) {
	testStore(t)
	dir := t.TempDir()
	dbp, pf := filepath.Join(dir, "mail.db"), filepath.Join(dir, "pf")
	s, _ := OeffneStore(dbp, "example.org")
	s.Einrichten(context.Background())
	s.DB.Close()
	os.MkdirAll(filepath.Join(pf, "1"), 0o700)
	os.WriteFile(filepath.Join(pf, "1", "gross"), make([]byte, 4096), 0o600)
	_, err := SicherungAdapter{Datenbank: dbp, Postfaecher: pf, OhneDienst: true, Grenze: 1024}.Sichern(context.Background())
	if !errors.Is(err, sicherung.ErrZuGross) {
		t.Errorf("zu groß: %v", err)
	}
}

// Audit v2.3, H-3: Datenbank und Postfächer kommen gemeinsam zurück.
func TestMailRueckweg(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	ad := SicherungAdapter{Datenbank: filepath.Join(dir, "mail.db"), Postfaecher: filepath.Join(dir, "postfach"), OhneDienst: true}
	os.MkdirAll(filepath.Join(ad.Postfaecher, "2"), 0o700)
	os.WriteFile(ad.Datenbank, []byte("alt"), 0o600)
	r := t.TempDir()
	if err := ad.RueckwegAnlegen(ctx, r); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "neu", "9"), 0o700)
	os.WriteFile(ad.Datenbank, []byte("neu"), 0o600)
	if err := sicherung.OrdnerTauschen(ad.Postfaecher, filepath.Join(dir, "neu")); err != nil {
		t.Fatal(err)
	}
	for range 2 { // wiederholbar
		if err := ad.Zuruecknehmen(ctx, r); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(ad.Datenbank)
		if _, err := os.Stat(filepath.Join(ad.Postfaecher, "2")); err != nil || string(b) != "alt" {
			t.Fatal(string(b), err)
		}
	}
}
