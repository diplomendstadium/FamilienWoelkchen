package luecke

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

func TestSBOM(t *testing.T) {
	b := []byte(`{"components":[{"name":"stdlib","version":"1.27.4","purl":"pkg:golang/stdlib@1.27.4"},
	{"name":"golang.org/x/net","version":"v0.1.0","purl":"pkg:golang/golang.org/x/net@v0.1.0"},
	{"name":"x; rm -rf /","version":"1","purl":"pkg:golang/x"},{"name":"@scope/paket","version":"1.2.3","purl":"pkg:npm/%40scope/paket@1.2.3"},
	{"name":"etherpad","version":"3.3.22","purl":"pkg:github/ether/etherpad-lite@3.3.22"},{"name":"fremd","version":"1","purl":"pkg:pypi/fremd@1"}]}`)
	qs, err := AusSBOM(b)
	if err != nil || len(qs) != 4 || qs[1].Version != "0.1.0" || qs[0].Oekosystem != "Go" ||
		qs[2] != (Abfrage{"npm", "@scope/paket", "1.2.3"}) || qs[3] != (Abfrage{"npm", "ep_etherpad-lite", "3.3.22"}) {
		t.Fatal(qs, err)
	}
}

// Seit v2.6 nennt die SBOM ein npm-Paket zweimal in derselben Version; der
// Abgleich brach daran beim Speichern ab.
func TestSBOMDoppelt(t *testing.T) {
	b := []byte(`{"components":[{"name":"stdlib","version":"1.27.5","purl":"pkg:golang/stdlib@1.27.5"},
	{"name":"require-from-string","version":"2.0.2","purl":"pkg:npm/require-from-string@2.0.2"},
	{"name":"require-from-string","version":"2.0.2","purl":"pkg:npm/require-from-string@2.0.2"},
	{"name":"require-from-string","version":"1.2.1","purl":"pkg:npm/require-from-string@1.2.1"}]}`)
	qs, err := AusSBOM(b)
	if err != nil || len(qs) != 3 {
		t.Fatal(qs, err)
	}
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var es []Ergebnis
	for _, q := range qs {
		es = append(es, Ergebnis{Abfrage: q, Zustand: NichtBetroffen})
	}
	if _, err := Speichern(context.Background(), db, es, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestAbgleich(t *testing.T) {
	var gesendet string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/querybatch":
			b, _ := io.ReadAll(r.Body)
			gesendet = string(b)
			w.Write([]byte(`{"results":[{"vulns":[{"id":"GO-2024-0001"}]},{}]}`))
		case strings.HasPrefix(r.URL.Path, "/v1/vulns/"):
			w.Write([]byte(`{"database_specific":{"severity":"HIGH"}}`))
		}
	}))
	defer srv.Close()
	qs := []Abfrage{{"Go", "golang.org/x/net", "0.1.0"}, {"Go", "stdlib", "1.27.4"}}
	es, err := Abgleichen(context.Background(), srv.URL, qs)
	if err != nil || es[0].Zustand != Betroffen || es[0].Schwere != "hoch" || es[1].Zustand != NichtBetroffen {
		t.Fatal(es, err)
	}
	// Übertragen werden nur Ökosystem, Name und Version.
	var req struct{ Queries []map[string]any }
	json.Unmarshal([]byte(gesendet), &req)
	for _, q := range req.Queries {
		if len(q) != 2 || q["version"] == nil || q["package"] == nil {
			t.Fatalf("Zusatzfelder: %v", q)
		}
		if p := q["package"].(map[string]any); len(p) != 2 {
			t.Fatalf("Zusatzfelder: %v", p)
		}
	}
	if strings.Contains(gesendet, "familie") {
		t.Fatal("Instanzdaten übertragen")
	}
}

func TestFehlerSindKeineEntwarnung(t *testing.T) {
	qs := []Abfrage{{"Go", "stdlib", "1.27.4"}}
	for name, h := range map[string]http.HandlerFunc{
		"500":            func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"kaputt":         func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"results":`)) },
		"unvollstaendig": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"results":[]}`)) },
		"weitere Seite": func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"results":[{"next_page_token":"x"}]}`))
		},
	} {
		srv := httptest.NewServer(h)
		es, _ := Abgleichen(context.Background(), srv.URL, qs)
		srv.Close()
		if len(es) != 1 || es[0].Zustand != Fehler {
			t.Errorf("%s: %+v", name, es)
		}
	}
	// Zeitüberschreitung bzw. nicht erreichbar.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	es, err := Abgleichen(ctx, "http://192.0.2.1:9", qs)
	if err == nil || es[0].Zustand != Fehler {
		t.Fatal(es, err)
	}
}

func TestSpeichernMeldetNeueKennungen(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	now := time.Now()
	e := []Ergebnis{{Abfrage: Abfrage{"Go", "x", "1"}, Zustand: Betroffen, IDs: []string{"GO-1"}, Schwere: "hoch"}}
	if neu, _ := Speichern(ctx, db, e, now); !neu {
		t.Fatal("neu erwartet")
	}
	if neu, _ := Speichern(ctx, db, e, now); neu {
		t.Fatal("nicht neu erwartet")
	}
	l, _, _ := Lesen(ctx, db)
	if len(l) != 1 || l[0].IDs[0] != "GO-1" {
		t.Fatal(l)
	}
	_ = os.Remove
}

// Ein npm-Paket in mehreren Versionen (Etherpad-Bündel) wird je Version
// gespeichert (S7-Laborbefund: zuvor scheiterte das Speichern am Schlüssel).
func TestSpeichernMehrereVersionen(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	e := []Ergebnis{
		{Abfrage: Abfrage{"npm", "entities", "2.2.0"}, Zustand: NichtBetroffen},
		{Abfrage: Abfrage{"npm", "entities", "4.5.0"}, Zustand: NichtBetroffen},
	}
	if _, err := Speichern(ctx, db, e, time.Now()); err != nil {
		t.Fatal(err)
	}
	l, _, _ := Lesen(ctx, db)
	if len(l) != 2 || l[0].Version != "2.2.0" || l[1].Version != "4.5.0" {
		t.Fatal(l)
	}
}
