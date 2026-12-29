package sicherung

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"os"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

func cmp(a, b string) int { return version.Compare(version.MustParse(a), version.MustParse(b)) }

// lesen liest ein Archiv mit dem Betriebsadapter.
func lesen(r io.Reader, id Schluessel) (*Inhalt, error) {
	return Leser{Adapter: map[string]Adapter{"betrieb": Betrieb{}}, NurPruefen: true}.Lesen(context.Background(), r, id)
}

func archiv(t *testing.T, empf Empfaenger, ver string, dateien map[string][]Datei) []byte {
	var buf bytes.Buffer
	m := Manifest{Art: "klein", Erstellt: time.Now().UTC().Format(time.RFC3339), Programmversion: ver, HoechsteFreigabe: ver,
		Komponenten: []Komponente{{Name: "betrieb", Schema: 1}}, Ausschluesse: Ausschluesse}
	if err := Schreiben(&buf, empf, m, dateien); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSichernUndWiederherstellen(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	now := time.Now()
	betriebdb.SetzeEinstellung(ctx, db, "u1.verzoegerung_tage", "7", now)
	betriebdb.SetzeEinstellung(ctx, db, "benachrichtigung.art.platte", "aus", now)
	betriebdb.SetzeEinstellung(ctx, db, "sicherung.empfaenger", "age1geheim", now) // nicht sichern
	betriebdb.SetzeEinstellung(ctx, db, "u1.fehlgeschlagen", "v0.2", now)          // Zustand, nicht sichern
	ds, err := Betrieb{DB: db}.Sichern(ctx)
	if err != nil || strings.Contains(string(ds[0].Daten), "age1") || strings.Contains(string(ds[0].Daten), "fehlgeschlagen") {
		t.Fatal(string(ds[0].Daten), err)
	}
	priv, empf, _ := NeuerSchluessel()
	r, _ := ParseEmpfaenger(empf)
	a := archiv(t, r, "v0.2", map[string][]Datei{"betrieb": ds})
	if bytes.Contains(a, []byte("verzoegerung")) {
		t.Fatal("Archiv nicht verschlüsselt")
	}
	id, _ := ParseSchluessel(priv)
	in, err := lesen(bytes.NewReader(a), id)
	if err != nil {
		t.Fatal(err)
	}
	ziel, _ := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	defer ziel.Close()
	ad := map[string]Adapter{"betrieb": Betrieb{DB: ziel}}
	// Versionsuntergrenze: eine Installation unter der Sicherung lehnt ab.
	if err := PruefeManifest(in.Manifest, ad, "v0.1", "v0.1", cmp); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	if err := PruefeManifest(in.Manifest, ad, "v0.2", "v0.1", cmp); err != nil {
		t.Fatal(err)
	}
	// Mindestversion der installierten Freigabe, und eine fehlende höchste
	// Freigabe umgeht die Grenze nicht (Audit v2.3, M-5).
	if err := PruefeManifest(in.Manifest, ad, "v0.9", "v0.3", cmp); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	ohne := in.Manifest
	ohne.HoechsteFreigabe = ""
	if err := PruefeManifest(ohne, ad, "v0.1", "v0.1", cmp); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	if err := Einspielen(ctx, ad["betrieb"], in.Dateien["betrieb"]); err != nil {
		t.Fatal(err)
	}
	if betriebdb.Einstellung(ctx, ziel, "u1.verzoegerung_tage", "") != "7" || betriebdb.Einstellung(ctx, ziel, "sicherung.empfaenger", "") != "" {
		t.Fatal("Wiederherstellung falsch")
	}
}

func TestFalscherSchluesselUndManipulation(t *testing.T) {
	_, empf, _ := NeuerSchluessel()
	r, _ := ParseEmpfaenger(empf)
	a := archiv(t, r, "v0.1", map[string][]Datei{"betrieb": {{Name: "einstellungen.json", Daten: []byte(`{}`)}}})
	fremd, _, _ := NeuerSchluessel()
	fid, _ := ParseSchluessel(fremd)
	if _, err := lesen(bytes.NewReader(a), fid); !errors.Is(err, ErrSchluessel) {
		t.Fatal(err)
	}
	// Verändertes Chiffrat: age erkennt die Manipulation.
	priv2, empf2, _ := NeuerSchluessel()
	r2, _ := ParseEmpfaenger(empf2)
	id2, _ := ParseSchluessel(priv2)
	a2 := archiv(t, r2, "v0.1", map[string][]Datei{"betrieb": {{Name: "einstellungen.json", Daten: []byte(`{}`)}}})
	a2[len(a2)-20] ^= 1
	if _, err := lesen(bytes.NewReader(a2), id2); err == nil {
		t.Fatal("manipuliertes Archiv angenommen")
	}
	if _, err := ParseEmpfaenger("age1plugin1xyz"); err == nil {
		t.Fatal("Plugin-Empfänger angenommen")
	}
}

// roh baut ein Archiv mit beliebigen tar-Einträgen (Angriffsfälle).
func roh(t *testing.T, empf Empfaenger, eintraege func(tw *tar.Writer)) []byte {
	var buf bytes.Buffer
	enc, _ := age.Encrypt(&buf, empf)
	tw := tar.NewWriter(enc)
	eintraege(tw)
	tw.Close()
	enc.Close()
	return buf.Bytes()
}

func TestTraversalSymlinkUndBombe(t *testing.T) {
	priv, empf, _ := NeuerSchluessel()
	r, _ := ParseEmpfaenger(empf)
	id, _ := ParseSchluessel(priv)
	manifest := []byte(`{"format":"` + Format + `","art":"klein","erstellt":"x","konsistenz":"x","programmversion":"v0.1","hoechste_freigabe":"v0.1","domain":"","komponenten":[{"name":"betrieb","schema":1,"dateien":[]}],"ausschluesse":[],"fristen":{}}`)
	add := func(tw *tar.Writer, name string, typ byte, b []byte, size int64) {
		tw.WriteHeader(&tar.Header{Name: name, Typeflag: typ, Size: size, Mode: 0o600, Linkname: "/etc/shadow"})
		tw.Write(b)
	}
	faelle := map[string]func(tw *tar.Writer){
		"traversal": func(tw *tar.Writer) {
			add(tw, ManifestName, tar.TypeReg, manifest, int64(len(manifest)))
			add(tw, "../../etc/cron.d/x", tar.TypeReg, []byte("x"), 1)
		},
		"absolut": func(tw *tar.Writer) {
			add(tw, ManifestName, tar.TypeReg, manifest, int64(len(manifest)))
			add(tw, "/etc/passwd", tar.TypeReg, []byte("x"), 1)
		},
		"symlink": func(tw *tar.Writer) {
			add(tw, ManifestName, tar.TypeReg, manifest, int64(len(manifest)))
			add(tw, "betrieb/link", tar.TypeSymlink, nil, 0)
		},
		"bombe": func(tw *tar.Writer) {
			add(tw, ManifestName, tar.TypeReg, manifest, int64(len(manifest)))
			z := make([]byte, 1<<20)
			tw.WriteHeader(&tar.Header{Name: "betrieb/gross", Typeflag: tar.TypeReg, Size: MaxDatei + 1, Mode: 0o600})
			for i := 0; i < 2; i++ {
				tw.Write(z)
			}
		},
		"ueberzaehlig": func(tw *tar.Writer) {
			add(tw, ManifestName, tar.TypeReg, manifest, int64(len(manifest)))
			add(tw, "betrieb/extra.json", tar.TypeReg, []byte("{}"), 2)
		},
		"manifest-fehlt": func(tw *tar.Writer) { add(tw, "betrieb/a.json", tar.TypeReg, []byte("{}"), 2) },
		"falsches-format": func(tw *tar.Writer) {
			m := bytes.Replace(manifest, []byte(Format), []byte("familienwoelkchen-sicherung/9"), 1)
			add(tw, ManifestName, tar.TypeReg, m, int64(len(m)))
		},
	}
	for name, f := range faelle {
		if _, err := lesen(bytes.NewReader(roh(t, r, f)), id); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
}

func TestAblageFristUndGrenzen(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	dir := filepath.Join(t.TempDir(), "sicherungen")
	_, empf, _ := NeuerSchluessel()
	r, _ := ParseEmpfaenger(empf)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	gid := osGetgid()
	a, err := Erstellen(ctx, db, dir, gid, r, Manifest{Programmversion: "v0.1"}, []Adapter{Betrieb{DB: db}}, now)
	if err != nil || a.LaeuftAb != now.Add(48*time.Hour).Unix() || !GueltigerDateiname(a.Datei) {
		t.Fatal(a, err)
	}
	if _, err := Holen(ctx, db, dir, a.ID, now.Add(47*time.Hour)); err != nil {
		t.Fatal("vor Ablauf nicht abrufbar")
	}
	// Datei verschwunden oder verkürzt: nicht als bereit melden (N-11).
	p := filepath.Join(dir, a.Datei)
	os.Rename(p, p+".weg")
	if _, err := Holen(ctx, db, dir, a.ID, now); !errors.Is(err, ErrNichtVerfuegbar) {
		t.Fatal("fehlende Datei gemeldet")
	}
	if l, _ := Liste(ctx, db, dir, now); l[0].Zustand != "fehlt" || l[0].Datei != "" {
		t.Fatal(l)
	}
	os.Rename(p+".weg", p)
	// Genau nach 48 Stunden: Zugriff endet, auch wenn die Bereinigung noch nicht lief.
	if _, err := Holen(ctx, db, dir, a.ID, now.Add(48*time.Hour)); !errors.Is(err, ErrNichtVerfuegbar) {
		t.Fatal("nach Ablauf abrufbar")
	}
	l, _ := Liste(ctx, db, dir, now.Add(48*time.Hour))
	if l[0].Zustand != "gesperrt" || l[0].Datei != "" {
		t.Fatal(l)
	}
	g, f, err := Bereinigen(ctx, db, dir, now.Add(48*time.Hour))
	if err != nil || g != 1 || f != 0 {
		t.Fatal(g, f, err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatal("Datei nicht gelöscht")
	}
	// Ablage voll: 512 MiB insgesamt.
	db.Exec(`INSERT INTO backup (kind, state, file, components, bytes, created_at, expires_at) VALUES ('klein','bereit','x',' ',?,?,?)`,
		MaxKleinGesamt-100, now.Unix(), now.Add(time.Hour).Unix())
	if _, err := Erstellen(ctx, db, dir, gid, r, Manifest{Programmversion: "v0.1"}, []Adapter{Betrieb{DB: db}}, now); !errors.Is(err, ErrZuGross) {
		t.Fatal("Ablagegrenze nicht durchgesetzt", err)
	}
}

func osGetgid() int { return os.Getgid() }

// Audit v2.3, K-1: Ein Symlink statt der Ablage ändert kein fremdes Ziel.
func TestAblageFolgtKeinemSymlink(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	_, empf, _ := NeuerSchluessel()
	r, _ := ParseEmpfaenger(empf)
	dienst := t.TempDir()
	os.Chmod(dienst, 0o770) // nicht nur root schreibt hier
	opfer := t.TempDir()
	os.Chmod(opfer, 0o755)
	dir := filepath.Join(dienst, "sicherungen")
	os.Symlink(opfer, dir)
	if _, err := Erstellen(ctx, db, dir, osGetgid(), r, Manifest{Programmversion: "v0.1"}, []Adapter{Betrieb{DB: db}}, time.Now()); !errors.Is(err, sysx.ErrUnsichererPfad) {
		t.Fatalf("Symlink angenommen: %v", err)
	}
	st, _ := os.Stat(opfer)
	if ents, _ := os.ReadDir(opfer); st.Mode().Perm() != 0o755 || len(ents) != 0 {
		t.Fatal("Ziel des Symlinks verändert")
	}
}

func TestAblageVerwaistUndUmzug(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	alt, neu := t.TempDir(), filepath.Join(t.TempDir(), "neu")
	now := time.Now()
	name := func(c string) string { return strings.Repeat(c, 32) + ".age" }
	eintrag := func(n string, bytes int, ab time.Time) {
		if _, err := db.Exec(`INSERT INTO backup (kind, state, file, components, bytes, created_at, expires_at) VALUES ('klein','bereit',?,'',?,?,?)`,
			n, bytes, now.Unix(), ab.Unix()); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(alt, name("a")), []byte("gut"), 0o600)
	eintrag(name("a"), 3, now.Add(time.Hour))
	os.WriteFile(filepath.Join(alt, name("b")), []byte("falsche Größe"), 0o600)
	eintrag(name("b"), 3, now.Add(time.Hour))
	fremd := filepath.Join(t.TempDir(), "fremd")
	os.WriteFile(fremd, []byte("xyz"), 0o600)
	os.Symlink(fremd, filepath.Join(alt, name("c")))
	eintrag(name("c"), 3, now.Add(time.Hour))
	if err := AltbestandUebernehmen(ctx, db, alt, neu, osGetgid(), now); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(neu)
	if len(ents) != 1 || ents[0].Name() != name("a") {
		t.Fatalf("übernommen: %v", ents)
	}
	if b, _ := os.ReadFile(fremd); string(b) != "xyz" {
		t.Fatal("Ziel des Symlinks verändert")
	}
	// Einmalig: Was der Dienst später dort ablegt, bleibt unbeachtet.
	os.WriteFile(filepath.Join(alt, name("b")), []byte("neu"), 0o600)
	AltbestandUebernehmen(ctx, db, alt, neu, osGetgid(), now)
	if ents, _ := os.ReadDir(neu); len(ents) != 1 {
		t.Fatal("zweite Übernahme")
	}
	// Verwaiste Datei: erst nach einer Stunde.
	os.WriteFile(filepath.Join(neu, name("d")), []byte("rest"), 0o600)
	Bereinigen(ctx, db, neu, now)
	if ents, _ := os.ReadDir(neu); len(ents) != 2 {
		t.Fatal("zu früh entfernt")
	}
	if _, f, err := Bereinigen(ctx, db, neu, now.Add(59*time.Minute+2*time.Minute-time.Second)); err != nil || f != 0 {
		t.Fatal(f, err)
	}
	if ents, _ := os.ReadDir(neu); len(ents) != 0 {
		t.Fatalf("Rest nicht entfernt: %v", ents)
	}
}

// Das Impressum der Startseite gehört zur Betriebssicherung (SPEC.md 10.1):
// gesichert als impressum.txt, wiederhergestellt samt neu geschriebener Seite.
func TestImpressumInBetriebssicherung(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	ds, err := Betrieb{DB: db}.Sichern(ctx)
	if err != nil || len(ds) != 1 {
		t.Fatalf("ohne eigenes Impressum nur einstellungen.json erwartet: %v %v", ds, err)
	}
	betriebdb.SetzeEinstellung(ctx, db, impressum.Schluessel, "Familie Beispiel\nMusterweg 1", time.Now())
	ds, err = Betrieb{DB: db}.Sichern(ctx)
	if err != nil || len(ds) != 2 || ds[1].Name != "impressum.txt" || string(ds[1].Daten) != "Familie Beispiel\nMusterweg 1" {
		t.Fatalf("%+v %v", ds, err)
	}
	ziel, _ := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	defer ziel.Close()
	var geschrieben string
	b := Betrieb{DB: ziel, NachImpressum: func(s string) error { geschrieben = s; return nil }}
	dateien := map[string][]byte{}
	for _, d := range ds {
		dateien[d.Name] = d.Daten
	}
	if err := b.Wiederherstellen(ctx, dateien); err != nil {
		t.Fatal(err)
	}
	if betriebdb.Einstellung(ctx, ziel, impressum.Schluessel, "") != "Familie Beispiel\nMusterweg 1" || geschrieben != "Familie Beispiel\nMusterweg 1" {
		t.Fatalf("Impressum nicht wiederhergestellt: %q", geschrieben)
	}
	// Ein manipulierter Text mit Steuerzeichen wird abgelehnt.
	kaputt := map[string][]byte{"einstellungen.json": ds[0].Daten, "impressum.txt": []byte("a\x1bb")}
	if err := b.Wiederherstellen(ctx, kaputt); err == nil {
		t.Fatal("Steuerzeichen im Impressum angenommen")
	}
}

// Die Domain-Abkürzungen gehören zur Betriebssicherung (SPEC.md 6.2); nach
// der Wiederherstellung wird ihre Prüfung angestoßen.
func TestAbkuerzungenInBetriebssicherung(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	liste := `[{"domain":"abd.de","www":true,"ziel":"lernen:einmaleins"}]`
	betriebdb.SetzeEinstellung(ctx, db, abkuerzung.Schluessel, liste, time.Now())
	betriebdb.SetzeEinstellung(ctx, db, abkuerzung.SchluesselPruefung, `{"abd.de":{"zustand":"aktiv","www":true}}`, time.Now())
	ds, err := Betrieb{DB: db}.Sichern(ctx)
	if err != nil || len(ds) != 2 || ds[1].Name != "abkuerzungen.json" || string(ds[1].Daten) != liste {
		t.Fatalf("%+v %v", ds, err)
	}
	ziel, _ := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	defer ziel.Close()
	angestossen := false
	b := Betrieb{DB: ziel, NachAbkuerzungen: func() error { angestossen = true; return nil }}
	dateien := map[string][]byte{ds[0].Name: ds[0].Daten, ds[1].Name: ds[1].Daten}
	if err := b.Wiederherstellen(ctx, dateien); err != nil {
		t.Fatal(err)
	}
	if betriebdb.Einstellung(ctx, ziel, abkuerzung.Schluessel, "") != liste || !angestossen {
		t.Fatal("Abkürzungen nicht wiederhergestellt")
	}
	// Das Prüfergebnis ist Zustand und wird nicht gesichert.
	if betriebdb.Einstellung(ctx, ziel, abkuerzung.SchluesselPruefung, "") != "" {
		t.Fatal("Prüfergebnis übernommen")
	}
	for _, boese := range []string{`[{"domain":"x.de {\n}","ziel":"start"}]`, `[{"domain":"abd.de","ziel":"admin"}]`, `kein json`} {
		if err := b.Wiederherstellen(ctx, map[string][]byte{ds[0].Name: ds[0].Daten, "abkuerzungen.json": []byte(boese)}); err == nil {
			t.Errorf("%q angenommen", boese)
		}
	}
}

// Erscheinungsbild und Schlüssel des Podcast-Proxys kommen mit (v2.9): Der
// Schlüssel steht in lokal gespeicherten Dateien der Nutzer.
func TestErscheinungsbildUndProxySchluessel(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	alt, neu := filepath.Join(dir, "alt.env"), filepath.Join(dir, "neu.env")
	schluessel := "FW_PROXY_SCHLUESSEL=" + strings.Repeat("ab", 32) + "\n"
	os.WriteFile(alt, []byte(schluessel), 0o600)
	fremd := "FW_PROXY_SCHLUESSEL=" + strings.Repeat("cd", 32) + "\n"
	os.WriteFile(neu, []byte(fremd), 0o600)
	db, _ := betriebdb.Open(filepath.Join(dir, "a.db"))
	defer db.Close()
	betriebdb.SetzeEinstellung(ctx, db, "erscheinungsbild", "matrix", time.Now())
	betriebdb.SetzeEinstellung(ctx, db, SchluesselMail, "aus", time.Now())
	ds, err := Betrieb{DB: db, ProxySchluessel: alt}.Sichern(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dateien := map[string][]byte{}
	for _, d := range ds {
		dateien[d.Name] = d.Daten
	}
	ziel, _ := betriebdb.Open(filepath.Join(dir, "b.db"))
	defer ziel.Close()
	bild, proxy := 0, 0
	b := Betrieb{DB: ziel, ProxySchluessel: neu, NachErscheinungsbild: func() error { bild++; return nil }, NachProxySchluessel: func() error { proxy++; return nil }}
	rueck := t.TempDir()
	if err := b.RueckwegAnlegen(ctx, rueck); err != nil {
		t.Fatal(err)
	}
	if err := b.Pruefen(Komponente{Schema: 1}, dateien); err != nil {
		t.Fatal(err)
	}
	if err := b.Wiederherstellen(ctx, dateien); err != nil {
		t.Fatal(err)
	}
	k, _ := os.ReadFile(neu)
	if string(k) != schluessel || bild != 1 || proxy != 1 || betriebdb.Einstellung(ctx, ziel, "erscheinungsbild", "") != "matrix" ||
		betriebdb.Einstellung(ctx, ziel, SchluesselMail, "") != "aus" {
		t.Fatalf("%q %d %d", k, bild, proxy)
	}
	if err := b.Zuruecknehmen(ctx, rueck); err != nil {
		t.Fatal(err)
	}
	if k, _ := os.ReadFile(neu); string(k) != fremd || betriebdb.Einstellung(ctx, ziel, "erscheinungsbild", "") != "" {
		t.Fatalf("Rückweg: %q", k)
	}
	dateien[sProxySchluessel] = []byte("FW_PROXY_SCHLUESSEL=x\nBOESE=1\n")
	if err := b.Pruefen(Komponente{Schema: 1}, dateien); !errors.Is(err, ErrInhalt) {
		t.Fatal("fremder Inhalt angenommen:", err)
	}
}

// Hybride und klassische Schlüssel verschlüsseln und öffnen Archive; Plugins
// und private Schlüssel als Empfänger scheitern (SPEC.md 6.3, 17.1).
func TestSchluesselarten(t *testing.T) {
	privat, empf, err := NeuerSchluessel()
	if err != nil || !Quantensicher(empf) || !strings.HasPrefix(privat, "AGE-SECRET-KEY-PQ-1") {
		t.Fatal("neuer Schlüssel nicht hybrid", err)
	}
	alt, _ := age.GenerateX25519Identity()
	if Quantensicher(alt.Recipient().String()) {
		t.Error("klassisch als quantensicher gewertet")
	}
	for _, p := range [][2]string{{privat, empf}, {alt.String(), alt.Recipient().String()}} {
		r, err := ParseEmpfaenger(" " + p[1] + "\n")
		if err != nil || r.String() != p[1] {
			t.Fatal(err)
		}
		id, err := ParseSchluessel(p[0] + "\n")
		if err != nil || EmpfaengerVon(id) != p[1] {
			t.Fatal(err)
		}
		var b bytes.Buffer
		w, _ := age.Encrypt(&b, r)
		w.Write([]byte("inhalt"))
		w.Close()
		klar, err := age.Decrypt(&b, id)
		if err != nil {
			t.Fatal(err)
		}
		if x, _ := io.ReadAll(klar); string(x) != "inhalt" {
			t.Errorf("%q", x)
		}
		if _, err := ParseEmpfaenger(p[0]); err == nil {
			t.Error("privater Schlüssel als Empfänger angenommen")
		}
	}
	for _, s := range []string{"", "age1pq1abc", empf[:len(empf)-1], "age1yubikey1qqqq", "AGE-SECRET-KEY-PQ-1QQQ"} {
		if _, err := ParseEmpfaenger(s); err == nil {
			t.Errorf("%.20s angenommen", s)
		}
		if _, err := ParseSchluessel(s); err == nil {
			t.Errorf("%.20s als Schlüssel angenommen", s)
		}
	}
	if k := Kurz(empf); len(k) > 60 || !strings.HasPrefix(empf, k[:24]) || Kurz("age1x") != "age1x" {
		t.Error(k)
	}
}
