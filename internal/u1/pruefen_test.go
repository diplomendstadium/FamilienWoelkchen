package u1

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// fakeWerk prüft wie releaseverify, ersetzt aber die SSHSIG-Kryptografie durch
// eine Markierung (die echte Signaturprüfung testet releaseverify selbst).
type fakeWerk struct{}

func sigFuer(man []byte) []byte { return []byte("signiert:" + manifest.SHA256Hex(man)) }

func (fakeWerk) VerifyManifest(_ context.Context, man, sig []byte) (*manifest.Manifest, error) {
	if len(man) > manifest.MaxBytes {
		return nil, &releaseverify.Error{Code: releaseverify.CodeInputTooLarge, Err: errors.New("groß")}
	}
	if !bytes.Equal(sig, sigFuer(man)) {
		return nil, &releaseverify.Error{Code: releaseverify.CodeSignature, Err: errors.New("Signatur")}
	}
	m, err := manifest.Parse(man)
	if err != nil {
		return nil, &releaseverify.Error{Code: releaseverify.CodeManifest, Err: err}
	}
	return m, nil
}

func (f fakeWerk) Verify(ctx context.Context, c releaseverify.Candidate, st releaseverify.State, mode releaseverify.Mode) (*releaseverify.Result, error) {
	m, err := f.VerifyManifest(ctx, c.Manifest, c.Signature)
	if err != nil {
		return nil, err
	}
	if !st.HighestVersion.IsZero() && !version.Less(st.HighestVersion, m.Version) {
		return nil, &releaseverify.Error{Code: releaseverify.CodeDowngrade, Err: errors.New("nicht höher")}
	}
	if err := m.VerifyPayload(c.PayloadDir); err != nil {
		return nil, &releaseverify.Error{Code: releaseverify.CodePayload, Err: err}
	}
	pub, _ := m.Published()
	return &releaseverify.Result{Manifest: m, ManifestSHA256: manifest.SHA256Hex(c.Manifest), Published: pub}, nil
}

// fakeQuelle liefert Dateien aus dem Speicher.
type fakeQuelle struct {
	tags     []string
	dateien  map[string]map[string][]byte
	abbruch  string // Datei, deren Download nach der Hälfte abbricht
	tagsFehl bool
}

func (q *fakeQuelle) Name() string { return "Test" }
func (q *fakeQuelle) Tags(context.Context) ([]string, error) {
	if q.tagsFehl {
		return nil, ErrUnerreicht
	}
	return q.tags, nil
}
func (q *fakeQuelle) Laden(_ context.Context, tag, datei string, max int64, w io.Writer) error {
	b, ok := q.dateien[tag][datei]
	if !ok {
		return fmt.Errorf("%w: 404", ErrUnerreicht)
	}
	if int64(len(b)) > max {
		return ErrZuGross
	}
	if datei == q.abbruch {
		w.Write(b[:len(b)/2])
		return fmt.Errorf("%w: Verbindung abgebrochen", ErrUnerreicht)
	}
	_, err := w.Write(b)
	return err
}

func freigabe(t *testing.T, q *fakeQuelle, v string, publiziert string, kaputt func(map[string][]byte)) {
	dir := t.TempDir()
	k := testutil.NewKey(t, "test")
	man := testutil.Release{Version: v, Anchor: k.Public, UpdateFrom: "v0.1", PublishedAt: publiziert}.Build(t, dir)
	files := map[string][]byte{manifest.EigenesManifest(): man, manifest.EigeneSignatur(): sigFuer(man)}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		files[e.Name()] = b
	}
	if kaputt != nil {
		kaputt(files)
	}
	q.dateien[v] = files
	q.tags = append(q.tags, v)
}

func umgebung(t *testing.T) (*Pruefer, *fakeQuelle, *time.Time) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	if _, err := Abgleichen(context.Background(), db, version.MustParse("v0.1"), "aa", now.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	q := &fakeQuelle{dateien: map[string]map[string][]byte{}}
	p := &Pruefer{DB: db, Ev: ereignis.New(db, func() time.Time { return now }), Quelle: q, Verifier: fakeWerk{},
		Dir: t.TempDir(), Now: func() time.Time { return now }}
	return p, q, &now
}

func offen(t *testing.T, p *Pruefer) map[string]bool {
	rows, _ := p.Ev.List(context.Background())
	m := map[string]bool{}
	for _, r := range rows {
		if r.Behoben == 0 {
			m[r.Code+"/"+r.Param] = true
		}
	}
	return m
}

func stand(t *testing.T, p *Pruefer) Stand {
	s, _, err := LeseStand(context.Background(), p.DB)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGueltigeFreigabeWirdKandidat(t *testing.T) {
	ctx := context.Background()
	p, q, now := umgebung(t)
	// Eine sehr alte, aber gültige Freigabe wird angenommen; die Wartezeit zählt ab jetzt.
	freigabe(t, q, "v0.2", "2020-01-01T00:00:00Z", nil)
	q.tags = append(q.tags, "latest", "v0.02", "../v9.9", "v0.1")
	e, err := p.Pruefen(ctx, stand(t, p))
	if err != nil || len(e.Neu) != 1 || len(e.Abgelehnt) != 0 {
		t.Fatal(e, err)
	}
	ks, _ := Kandidaten(ctx, p.DB)
	if len(ks) != 1 || !ks[0].ErstmalsGeprueft.Equal(*now) || ks[0].Veroeffentlicht.Year() != 2020 {
		t.Fatal(ks)
	}
	if s := stand(t, p); s.Hoechste.String() != "v0.2" || s.Installiert.String() != "v0.1" || s.LetzterZustand != "ok" {
		t.Fatal(s)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "v0.2", manifest.EigenesManifest())); err != nil {
		t.Fatal("Kandidat nicht abgelegt")
	}
	if !offen(t, p)["U1_FREIGABE_GEFUNDEN/"] {
		t.Fatal("kein Ereignis")
	}
	// Ein späterer Lauf ändert das erste Sichten nicht.
	*now = now.Add(48 * time.Hour)
	p.Pruefen(ctx, stand(t, p))
	if ks2, _ := Kandidaten(ctx, p.DB); !ks2[0].ErstmalsGeprueft.Equal(ks[0].ErstmalsGeprueft) {
		t.Fatal("erstes Sichten verändert")
	}
}

func TestAbgelehnteFreigabenAendernNichts(t *testing.T) {
	ctx := context.Background()
	p, q, _ := umgebung(t)
	freigabe(t, q, "v0.5", "", func(f map[string][]byte) { f[manifest.EigeneSignatur()] = []byte("gefälscht") })
	freigabe(t, q, "v0.4", "", func(f map[string][]byte) { f["README.md"] = []byte("manipuliert") })
	freigabe(t, q, "v0.3", "", func(f map[string][]byte) {
		f[manifest.EigenesManifest()] = bytes.Repeat([]byte("x"), manifest.MaxBytes+1)
	})
	e, err := p.Pruefen(ctx, stand(t, p))
	if err != nil || len(e.Neu) != 0 {
		t.Fatal(e, err)
	}
	if e.Abgelehnt["v0.5"] != releaseverify.CodeSignature || e.Abgelehnt["v0.4"] != releaseverify.CodePayload || e.Abgelehnt["v0.3"] != releaseverify.CodeInputTooLarge {
		t.Fatal(e.Abgelehnt)
	}
	if s := stand(t, p); s.Hoechste.String() != "v0.1" {
		t.Fatal("Höchststand durch abgelehnte Freigabe verändert:", s.Hoechste)
	}
	o := offen(t, p)
	if !o["U1_FREIGABE_ABGELEHNT/signatur"] || !o["U1_FREIGABE_ABGELEHNT/nutzlast"] || !o["U1_FREIGABE_ABGELEHNT/groesse"] {
		t.Fatal(o)
	}
	ents, _ := os.ReadDir(p.Dir)
	if len(ents) != 0 {
		t.Fatal("Reste abgelehnter Freigaben:", ents)
	}
}

func TestAbgebrochenerDownloadUndNichtErreichbar(t *testing.T) {
	ctx := context.Background()
	p, q, _ := umgebung(t)
	freigabe(t, q, "v0.2", "", nil)
	q.abbruch = "SPEC.md"
	e, _ := p.Pruefen(ctx, stand(t, p))
	if len(e.Neu) != 0 || e.Fehler == "" || offen(t, p)["U1_FREIGABE_ABGELEHNT/nutzlast"] {
		t.Fatal("abgebrochener Download falsch behandelt", e)
	}
	// Nächster Lauf lädt neu und nimmt die Freigabe an.
	q.abbruch = ""
	if e, _ := p.Pruefen(ctx, stand(t, p)); len(e.Neu) != 1 {
		t.Fatal(e)
	}
	// Quelle dreimal nicht erreichbar: Hinweis.
	q.tagsFehl = true
	for i := 0; i < 3; i++ {
		p.Pruefen(ctx, stand(t, p))
	}
	if !offen(t, p)["U1_PRUEFUNG_FEHLGESCHLAGEN/"] || stand(t, p).FehlgeschlagenInFolge != 3 {
		t.Fatal("wiederholter Fehler nicht gemeldet")
	}
}

func TestWiederholungAeltererFreigabe(t *testing.T) {
	ctx := context.Background()
	p, q, _ := umgebung(t)
	freigabe(t, q, "v0.3", "", nil)
	p.Pruefen(ctx, stand(t, p))
	// Eine danach angebotene niedrigere Freigabe wird nicht einmal geladen.
	freigabe(t, q, "v0.2", "", nil)
	e, _ := p.Pruefen(ctx, stand(t, p))
	if len(e.Neu) != 0 || len(e.Abgelehnt) != 0 || stand(t, p).Hoechste.String() != "v0.3" {
		t.Fatal(e)
	}
	_ = releasekey.ReleaseNamespace
}
