package sicherung

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"os"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

func cmp(a, b string) int { return version.Compare(version.MustParse(a), version.MustParse(b)) }

func archiv(t *testing.T, empf *age.X25519Recipient, ver string, dateien map[string][]Datei) []byte {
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
	in, err := Lesen(bytes.NewReader(a), id)
	if err != nil {
		t.Fatal(err)
	}
	ziel, _ := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	defer ziel.Close()
	ad := map[string]Adapter{"betrieb": Betrieb{DB: ziel}}
	// Versionsuntergrenze: eine Installation unter der Sicherung lehnt ab.
	if err := PruefeWiederherstellung(in, ad, "v0.1", cmp); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	if err := PruefeWiederherstellung(in, ad, "v0.2", cmp); err != nil {
		t.Fatal(err)
	}
	if err := ad["betrieb"].Wiederherstellen(ctx, in.Dateien["betrieb"]); err != nil {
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
	if _, err := Lesen(bytes.NewReader(a), fid); !errors.Is(err, ErrSchluessel) {
		t.Fatal(err)
	}
	// Verändertes Chiffrat: age erkennt die Manipulation.
	priv2, empf2, _ := NeuerSchluessel()
	r2, _ := ParseEmpfaenger(empf2)
	id2, _ := ParseSchluessel(priv2)
	a2 := archiv(t, r2, "v0.1", map[string][]Datei{"betrieb": {{Name: "einstellungen.json", Daten: []byte(`{}`)}}})
	a2[len(a2)-20] ^= 1
	if _, err := Lesen(bytes.NewReader(a2), id2); err == nil {
		t.Fatal("manipuliertes Archiv angenommen")
	}
	if _, err := ParseEmpfaenger("age1plugin1xyz"); err == nil {
		t.Fatal("Plugin-Empfänger angenommen")
	}
}

// roh baut ein Archiv mit beliebigen tar-Einträgen (Angriffsfälle).
func roh(t *testing.T, empf *age.X25519Recipient, eintraege func(tw *tar.Writer)) []byte {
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
		if _, err := Lesen(bytes.NewReader(roh(t, r, f)), id); err == nil {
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
	uid, gid := osGetuid(), osGetgid()
	a, err := Erstellen(ctx, db, dir, uid, gid, r, Manifest{Programmversion: "v0.1"}, []Adapter{Betrieb{DB: db}}, now)
	if err != nil || a.LaeuftAb != now.Add(48*time.Hour).Unix() || !GueltigerDateiname(a.Datei) {
		t.Fatal(a, err)
	}
	if _, err := Holen(ctx, db, a.ID, now.Add(47*time.Hour)); err != nil {
		t.Fatal("vor Ablauf nicht abrufbar")
	}
	// Genau nach 48 Stunden: Zugriff endet, auch wenn die Bereinigung noch nicht lief.
	if _, err := Holen(ctx, db, a.ID, now.Add(48*time.Hour)); !errors.Is(err, ErrNichtVerfuegbar) {
		t.Fatal("nach Ablauf abrufbar")
	}
	l, _ := Liste(ctx, db, now.Add(48*time.Hour))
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
	if _, err := Erstellen(ctx, db, dir, uid, gid, r, Manifest{Programmversion: "v0.1"}, []Adapter{Betrieb{DB: db}}, now); !errors.Is(err, ErrZuGross) {
		t.Fatal("Ablagegrenze nicht durchgesetzt", err)
	}
}

func osGetuid() int { return os.Getuid() }
func osGetgid() int { return os.Getgid() }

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
	liste := `[{"domain":"abd.de","www":true,"ziel":"werkzeug:einmaleins"}]`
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
