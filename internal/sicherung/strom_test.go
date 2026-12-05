package sicherung

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

// baumAdapter ist ein Stromadapter über einem Verzeichnis (Test).
type baumAdapter struct {
	quelle, ziel string
	bereit       *string
	verworfen    *int
}

func (baumAdapter) Name() string                                { return "baum" }
func (baumAdapter) Titel() string                               { return "Baum" }
func (baumAdapter) Schema() int                                 { return 1 }
func (baumAdapter) Sichern(context.Context) ([]Datei, error)    { return nil, errors.New("nur Strom") }
func (baumAdapter) Pruefen(Komponente, map[string][]byte) error { return errors.New("nur Strom") }
func (baumAdapter) Wiederherstellen(context.Context, map[string][]byte) error {
	return errors.New("nur Strom")
}
func (baumAdapter) Gross(d string) bool       { return d == "baum.tar" }
func (a baumAdapter) BereitDir(string) string { return a.ziel }
func (a baumAdapter) StromSichern(context.Context) ([]Datei, []Quelle, func(), error) {
	return []Datei{{Name: "stand.json", Daten: []byte(`{"a":1}`)}},
		[]Quelle{{Name: "baum.tar", Schreiben: func(w io.Writer, trocken bool) error { return BaumTar(w, a.quelle, nil, trocken, 0) }}},
		func() {}, nil
}
func (a baumAdapter) Bereitstellen(_ context.Context, d string, r io.Reader, nur bool) error {
	b := filepath.Join(a.ziel, "bereit")
	if !nur {
		os.RemoveAll(b)
		os.Mkdir(b, 0o700)
		*a.bereit = b
	}
	return BaumLesen(r, func(e BaumEintrag) error {
		if nur {
			return nil
		}
		z := filepath.Join(b, filepath.FromSlash(e.Name))
		if e.Dir {
			return VerzeichnisAnlegen(b, z, 0o700, -1, -1)
		}
		if err := VerzeichnisAnlegen(b, filepath.Dir(z), 0o700, -1, -1); err != nil {
			return err
		}
		return DateiAnlegen(z, e, 0o600, -1, -1)
	})
}
func (baumAdapter) PruefenKlein(k Komponente, klein map[string][]byte) error {
	if string(klein["stand.json"]) != `{"a":1}` || len(klein) != 1 {
		return ErrInhalt
	}
	return nil
}
func (baumAdapter) WiederherstellenBereit(context.Context, map[string][]byte) error { return nil }
func (a baumAdapter) Verwerfen() {
	*a.verworfen++
	os.RemoveAll(filepath.Join(a.ziel, "bereit"))
}

func schreibeBaum(t *testing.T, dir string, dateien map[string]int) {
	t.Helper()
	for n, size := range dateien {
		p := filepath.Join(dir, filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(p), 0o700)
		b := bytes.Repeat([]byte{byte(len(n))}, size)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func stromArchiv(t *testing.T, a baumAdapter, empf *age.X25519Recipient) ([]byte, *Strom) {
	t.Helper()
	klein, gross, frei, err := a.StromSichern(context.Background())
	defer frei()
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Erstellt: time.Now().UTC().Format(time.RFC3339), Programmversion: "v0.2",
		Komponenten: []Komponente{{Name: "betrieb", Schema: 1}, {Name: "baum", Schema: 1}}}
	s, err := VorbereitenStrom(empf, m, map[string][]Datei{"baum": klein, "betrieb": {{Name: "einstellungen.json", Daten: []byte(`{}`)}}},
		map[string][]Quelle{"baum": gross})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := s.Schreiben(&buf); err != nil {
		t.Fatal(err)
	}
	if int64(buf.Len()) != s.Laenge {
		t.Fatalf("Länge %d, angekündigt %d", buf.Len(), s.Laenge)
	}
	return buf.Bytes(), s
}

// Die angekündigte Länge stimmt für leere, kleine, blockgenaue und
// mehrblockige Bestände, auch mit langen Namen und Umlauten (PAX-Köpfe).
func TestStromLaenge(t *testing.T) {
	_, e, _ := NeuerSchluessel()
	empf, _ := ParseEmpfaenger(e)
	for _, baum := range []map[string]int{
		{},
		{"a": 0},
		{"a/b/c.txt": 1, "x": 511, "y": 512},
		{"blockgenau": 64<<10 - 1600},
		{"groß/" + strings.Repeat("ä", 120) + ".jpg": 200 << 10, "z": 64 << 10},
	} {
		dir := t.TempDir()
		schreibeBaum(t, dir, baum)
		stromArchiv(t, baumAdapter{quelle: dir, ziel: t.TempDir()}, empf)
	}
	for _, l := range []int64{0, 1, 64 << 10, 64<<10 + 1, 3 << 20} {
		var buf bytes.Buffer
		w, _ := age.Encrypt(&buf, empf)
		w.Write(make([]byte, l))
		w.Close()
		if n, _ := AgeLaenge(empf, l); n != int64(buf.Len()) {
			t.Fatalf("AgeLaenge(%d) = %d, tatsächlich %d", l, n, buf.Len())
		}
	}
}

func TestStromRundlauf(t *testing.T) {
	priv, e, _ := NeuerSchluessel()
	empf, _ := ParseEmpfaenger(e)
	id, _ := ParseSchluessel(priv)
	dir := t.TempDir()
	schreibeBaum(t, dir, map[string]int{"1/cur/m1": 70 << 10, "1/new/m2": 10, "2/x": 0})
	os.Symlink("/etc/passwd", filepath.Join(dir, "link")) // wird nicht gesichert
	var bereit string
	verworfen := 0
	a := baumAdapter{quelle: dir, ziel: t.TempDir(), bereit: &bereit, verworfen: &verworfen}
	b, s := stromArchiv(t, a, empf)
	if s.Manifest().Format != FormatVoll || s.Manifest().Art != "voll" {
		t.Fatal(s.Manifest())
	}
	ad := map[string]Adapter{"baum": a, "betrieb": Betrieb{}}
	ctx := context.Background()
	// Nur prüfen: nichts bereitgestellt.
	in, err := Leser{Adapter: ad, NurPruefen: true}.Lesen(ctx, bytes.NewReader(b), id)
	if err != nil || bereit != "" {
		t.Fatal(err, bereit)
	}
	in, err = Leser{Adapter: ad, Frei: func(string) (int64, error) { return 1 << 40, nil }}.Lesen(ctx, bytes.NewReader(b), id)
	if err != nil {
		t.Fatal(err)
	}
	if string(in.Dateien["baum"]["stand.json"]) != `{"a":1}` || in.Dateien["baum"]["baum.tar"] != nil {
		t.Fatal(in.Dateien)
	}
	if got, _ := os.ReadFile(filepath.Join(bereit, "1/cur/m1")); len(got) != 70<<10 {
		t.Fatal(len(got))
	}
	if _, err := os.Lstat(filepath.Join(bereit, "link")); err == nil {
		t.Fatal("Link übernommen")
	}

	// Abgeschnitten: wird erkannt, Bereitgestelltes verworfen.
	for _, kurz := range []int{len(b) - 1, len(b) - 17, len(b) / 2} {
		v := verworfen
		if _, err := (Leser{Adapter: ad, Frei: func(string) (int64, error) { return 1 << 40, nil }}).Lesen(ctx, bytes.NewReader(b[:kurz]), id); err == nil {
			t.Fatalf("abgeschnitten bei %d angenommen", kurz)
		}
		if kurz > len(b)/2 && verworfen != v+1 {
			t.Fatal("nicht verworfen")
		}
	}
	// Zu wenig Platz.
	if _, err := (Leser{Adapter: ad, Frei: func(string) (int64, error) { return 1 << 20, nil }}).Lesen(ctx, bytes.NewReader(b), id); !errors.Is(err, ErrPlatz) {
		t.Fatal(err)
	}
	// Versionsprüfung vor dem Bereitstellen.
	stop := errors.New("zu alt")
	bereit = ""
	if _, err := (Leser{Adapter: ad, Manifest: func(Manifest) error { return stop }}).Lesen(ctx, bytes.NewReader(b), id); err != stop || bereit != "" {
		t.Fatal(err)
	}
	// Unbekannte Komponente.
	if _, err := (Leser{Adapter: map[string]Adapter{"baum": a}, NurPruefen: true}).Lesen(ctx, bytes.NewReader(b), id); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
}

// Ändert sich eine Datei zwischen Probelauf und Stream, bricht der Stream ab.
func TestStromVeraendert(t *testing.T) {
	_, e, _ := NeuerSchluessel()
	empf, _ := ParseEmpfaenger(e)
	for _, neu := range []int{0, 700} { // andere Zahl von 512-Byte-Blöcken
		dir := t.TempDir()
		schreibeBaum(t, dir, map[string]int{"a": 200})
		a := baumAdapter{quelle: dir, ziel: t.TempDir()}
		klein, gross, _, _ := a.StromSichern(context.Background())
		s, err := VorbereitenStrom(empf, Manifest{Programmversion: "v0.2", Komponenten: []Komponente{{Name: "baum", Schema: 1}}},
			map[string][]Datei{"baum": klein}, map[string][]Quelle{"baum": gross})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "a"), make([]byte, neu), 0o600)
		var buf bytes.Buffer
		if err := s.Schreiben(&buf); err == nil || int64(buf.Len()) >= s.Laenge {
			t.Fatalf("Änderung auf %d Byte nicht erkannt (%v)", neu, err)
		}
	}
}

// Innere Archive mit Links, Geräten oder Pfaden nach außen werden abgelehnt.
func TestBaumLesenAngriffe(t *testing.T) {
	for _, h := range []tar.Header{
		{Name: "../x", Typeflag: tar.TypeReg},
		{Name: "/etc/x", Typeflag: tar.TypeReg},
		{Name: "a/../../x", Typeflag: tar.TypeReg},
		{Name: "a//b", Typeflag: tar.TypeReg},
		{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
		{Name: "h", Typeflag: tar.TypeLink, Linkname: "x"},
		{Name: "d", Typeflag: tar.TypeChar},
		{Name: "a\\b", Typeflag: tar.TypeReg},
	} {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		tw.WriteHeader(&h)
		tw.Close()
		if err := BaumLesen(&buf, func(BaumEintrag) error { return nil }); err == nil {
			t.Fatalf("%q angenommen", h.Name)
		}
	}
	// Ein Ordner im Ziel, der schon als Datei existiert, wird nicht verfolgt.
	w := t.TempDir()
	os.Symlink("/tmp", filepath.Join(w, "x"))
	if err := VerzeichnisAnlegen(w, filepath.Join(w, "x", "y"), 0o700, -1, -1); err == nil {
		t.Fatal("Link als Ordner verfolgt")
	}
}
