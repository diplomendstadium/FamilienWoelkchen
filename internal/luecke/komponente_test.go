package luecke

import (
	"bufio"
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

// osvFake beantwortet Sammelabfragen nach einer Tabelle „Name@Version“ →
// Kennungen und Einzelabfragen nach detail.
func osvFake(t *testing.T, treffer map[string][]string, detail map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
					Version string                `json:"version"`
				} `json:"queries"`
			}
			b, _ := io.ReadAll(r.Body)
			json.Unmarshal(b, &req)
			type vuln struct {
				ID string `json:"id"`
			}
			var ant struct {
				Results []struct {
					Vulns []vuln `json:"vulns,omitempty"`
				} `json:"results"`
			}
			for _, q := range req.Queries {
				var res struct {
					Vulns []vuln `json:"vulns,omitempty"`
				}
				for _, id := range treffer[q.Package.Name+"@"+q.Version] {
					res.Vulns = append(res.Vulns, vuln{id})
				}
				ant.Results = append(ant.Results, res)
			}
			json.NewEncoder(w).Encode(ant)
		case strings.HasPrefix(r.URL.Path, "/v1/vulns/"):
			if d, ok := detail[strings.TrimPrefix(r.URL.Path, "/v1/vulns/")]; ok {
				w.Write([]byte(d))
				return
			}
			w.Write([]byte(`{}`))
		}
	}))
}

func TestUngenutzteGoPakete(t *testing.T) {
	srv := osvFake(t, map[string][]string{
		"golang.org/x/net@0.65.0": {"GO-1", "GO-2"},
		"golang.org/x/sys@0.51.0": {"GO-3"},
		"stdlib@1.27.5":           {"GO-4"},
		"github.com/x/y@1.0.0":    {"GO-5"},
	}, map[string]string{
		"GO-1": `{"database_specific":{"severity":"HIGH"},"affected":[{"package":{"name":"golang.org/x/net","ecosystem":"Go"},"ecosystem_specific":{"imports":[{"path":"golang.org/x/net/html"}]}}]}`,
		"GO-2": `{"database_specific":{"severity":"LOW"},"affected":[{"package":{"name":"golang.org/x/net","ecosystem":"Go"},"ecosystem_specific":{"imports":[{"path":"golang.org/x/net/http2"}]}}]}`,
		"GO-3": `{"affected":[{"package":{"name":"golang.org/x/sys","ecosystem":"Go"},"ecosystem_specific":{"imports":[{"path":"golang.org/x/sys/windows"}]}}]}`,
		"GO-4": `{"affected":[{"package":{"name":"stdlib","ecosystem":"Go"},"ecosystem_specific":{"imports":[{"path":"net/http"}]}}]}`,
		// GO-5 ohne Paketangabe: betrifft das ganze Modul.
		"GO-5": `{"affected":[{"package":{"name":"github.com/x/y","ecosystem":"Go"}}]}`,
	})
	defer srv.Close()
	sbom := []byte(`{"components":[
	{"name":"golang.org/x/net","version":"v0.65.0","purl":"pkg:golang/golang.org/x/net@v0.65.0","properties":[{"name":"familienwoelkchen:go_pakete","value":"golang.org/x/net/http2 golang.org/x/net/idna"}]},
	{"name":"golang.org/x/sys","version":"v0.51.0","purl":"pkg:golang/golang.org/x/sys@v0.51.0","properties":[{"name":"familienwoelkchen:go_pakete","value":"golang.org/x/sys/unix"}]},
	{"name":"stdlib","version":"1.27.5","purl":"pkg:golang/stdlib@1.27.5"},
	{"name":"github.com/x/y","version":"v1.0.0","purl":"pkg:golang/github.com/x/y@v1.0.0","properties":[{"name":"familienwoelkchen:go_pakete","value":"github.com/x/y"}]}]}`)
	qs, err := AusSBOM(sbom)
	if err != nil {
		t.Fatal(err)
	}
	es, err := AbgleichenMit(context.Background(), srv.URL, qs, Optionen{Pakete: GoPakete(sbom)})
	if err != nil {
		t.Fatal(err)
	}
	// x/net: GO-1 (html) ist nicht enthalten, GO-2 (http2) schon; Schwere nur aus GO-2.
	if e := es[0]; e.Zustand != Betroffen || strings.Join(e.IDs, ",") != "GO-2" || strings.Join(e.Ungenutzt, ",") != "GO-1" || e.Schwere != "niedrig" {
		t.Errorf("x/net: %+v", e)
	}
	// x/sys: nur ein Windows-Paket betroffen – kein Fund.
	if e := es[1]; e.Zustand != NichtBetroffen || len(e.IDs) != 0 || e.Ungenutzt[0] != "GO-3" || e.Schwere != "" {
		t.Errorf("x/sys: %+v", e)
	}
	// stdlib ohne Paketliste in der SBOM (ältere Freigabe): vorsichtig betroffen.
	if e := es[2]; e.Zustand != Betroffen || e.IDs[0] != "GO-4" {
		t.Errorf("stdlib: %+v", e)
	}
	// Ganzes Modul betroffen: betroffen.
	if e := es[3]; e.Zustand != Betroffen {
		t.Errorf("ganzes Modul: %+v", e)
	}
	if es[0].Komponente != "alle eigenen Dienste (Go-Netzwerk-Ergänzungen)" {
		t.Error(es[0].Komponente)
	}
}

func TestKandidatPruefen(t *testing.T) {
	srv := osvFake(t, map[string][]string{
		"basic-ftp@5.3.2": nil,
		"tedious@20.1.0":  {"GHSA-a"},
		"qs@6.18.0":       {"GHSA-neu"},
	}, nil)
	defer srv.Close()
	es := []Ergebnis{
		{Abfrage: Abfrage{"npm", "basic-ftp", "5.3.1"}, Zustand: Betroffen, IDs: []string{"GHSA-b"}},
		{Abfrage: Abfrage{"npm", "tedious", "20.0.0"}, Zustand: Betroffen, IDs: []string{"GHSA-a"}},
		{Abfrage: Abfrage{"npm", "mssql", "12.8.4"}, Zustand: Betroffen, IDs: []string{"GHSA-c"}},
		{Abfrage: Abfrage{"npm", "ws", "8.23.1"}, Zustand: Betroffen, IDs: []string{"GHSA-d"}},
		{Abfrage: Abfrage{"npm", "qs", "6.17.1"}, Zustand: Betroffen, IDs: []string{"GHSA-e"}},
		{Abfrage: Abfrage{"npm", "ok", "1.0.0"}, Zustand: NichtBetroffen},
	}
	kqs := []Abfrage{{"npm", "basic-ftp", "5.3.2"}, {"npm", "tedious", "20.1.0"}, {"npm", "ws", "8.23.1"}, {"npm", "qs", "6.18.0"}, {"npm", "ok", "1.0.0"}}
	if err := KandidatPruefen(context.Background(), srv.URL, es, kqs, "v1.11"); err != nil {
		t.Fatal(err)
	}
	want := []string{"v1.11", "", "v1.11", "", "v1.11", ""}
	for i, e := range es {
		if e.BehobenIn != want[i] {
			t.Errorf("%s: %q statt %q", e.Name, e.BehobenIn, want[i])
		}
	}
	if Klasse(es) != "version" || Klasse(es[:1]) != "update" || Klasse(es[5:]) != "" {
		t.Error("Klasse")
	}
	// Fehler beim Abfragen: nichts gilt als behoben.
	es2 := []Ergebnis{{Abfrage: Abfrage{"npm", "basic-ftp", "5.3.1"}, Zustand: Betroffen, IDs: []string{"GHSA-b"}}}
	if err := KandidatPruefen(context.Background(), "http://192.0.2.1:9", es2[:0], kqs, "v1.11"); err != nil {
		t.Fatal("ohne Fund keine Abfrage erwartet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := KandidatPruefen(ctx, "http://192.0.2.1:9", es2, kqs, "v1.11"); err == nil || es2[0].BehobenIn != "" {
		t.Fatal(err, es2)
	}
}

func TestAbhilfe(t *testing.T) {
	e := Ergebnis{Zustand: Betroffen, BehobenIn: "v1.11"}
	if txt, up := Abhilfe(e, "v1.11", true); !up || !strings.Contains(txt, "Per Update auf dem Server") || !strings.Contains(txt, "v1.11") {
		t.Error(txt)
	}
	e.BehobenIn = ""
	if txt, up := Abhilfe(e, "v1.11", true); up || !strings.Contains(txt, "Neue Version von FamilienWölkchen nötig") || !strings.Contains(txt, "Auch die bereitliegende Freigabe v1.11") {
		t.Error(txt)
	}
	if txt, up := Abhilfe(e, "v1.11", false); up || !strings.Contains(txt, "ließ sich nicht prüfen") {
		t.Error(txt)
	}
	if txt, up := Abhilfe(e, "", false); up || !strings.Contains(txt, "Neue Version von FamilienWölkchen nötig") {
		t.Error(txt)
	}
}

// Jedes Go-Modul aus go.mod hat eine ausdrückliche Zuordnung; ein neues
// Modul fällt so beim Test auf und bekommt eine Komponente.
func TestKomponenteVollstaendig(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	im := false
	n := 0
	for sc.Scan() {
		z := strings.TrimSpace(sc.Text())
		switch {
		case z == "require (":
			im = true
		case z == ")":
			im = false
		case im && z != "":
			n++
			m := strings.Fields(z)[0]
			if k := Komponente("Go", m, ""); strings.HasPrefix(k, "Programm FamilienWölkchen") {
				t.Errorf("Go-Modul %s ohne Komponente", m)
			}
		}
	}
	if n < 20 {
		t.Fatalf("go.mod nicht gelesen (%d Module)", n)
	}
	for name, want := range map[string]string{
		"stdlib":                          "alle eigenen Dienste (Go-Standardbibliothek)",
		"github.com/AdguardTeam/dnsproxy": "DNS-Filter der VPN-Geräte",
		"github.com/robfig/cron/v3":       "DNS-Filter der VPN-Geräte",
		"github.com/emersion/go-smtp":     "Mailserver (Prüfung eingehender Mails, Absenderkorrektur)",
		"modernc.org/sqlite":              "Datenbanken der eigenen Dienste (SQLite)",
		"golang.org/x/netzwerk":           "Programm FamilienWölkchen (eigene Dienste)",
	} {
		if k := Komponente("Go", name, ""); k != want {
			t.Errorf("%s: %q", name, k)
		}
	}
	if Komponente("npm", "basic-ftp", "5.0.0") != "Etherpad (Pads)" {
		t.Error("npm")
	}
	if k := Komponente("npm", "@noble/hashes", "2.5.1"); !strings.HasPrefix(k, "Tor-Freigaben") {
		t.Error("typage:", k)
	}
	if Komponente("npm", "@noble/hashes", "1.4.0") != "Etherpad (Pads)" {
		t.Error("noble in Etherpad")
	}
}

func TestDetailsSpeichernUndMail(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	es := []Ergebnis{
		{Abfrage: Abfrage{"npm", "basic-ftp", "5.3.1"}, Zustand: Betroffen, IDs: []string{"GHSA-5pm8-86m8-9m6r"}, Schwere: "hoch", BehobenIn: "v1.11"},
		{Abfrage: Abfrage{"Go", "golang.org/x/net", "0.65.0"}, Zustand: Betroffen, IDs: []string{"GO-2026-1"}, Schwere: "mittel", Ungenutzt: []string{"GO-2026-2"}},
		{Abfrage: Abfrage{"Go", "golang.org/x/sys", "0.51.0"}, Zustand: NichtBetroffen, Ungenutzt: []string{"GO-2026-3"}},
	}
	if _, err := SpeichernMit(ctx, db, es, Pruefstand{Kandidat: "v1.11", Geprueft: true, Klasse: Klasse(es)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	l, _, ps, err := LesenMit(ctx, db)
	if err != nil || ps.Kandidat != "v1.11" || !ps.Geprueft || ps.Klasse != "version" || len(l) != 3 {
		t.Fatal(l, ps, err)
	}
	m := map[string]Ergebnis{}
	for _, e := range l {
		m[e.Name] = e
	}
	if m["basic-ftp"].BehobenIn != "v1.11" || m["basic-ftp"].Komponente != "Etherpad (Pads)" || m["golang.org/x/net"].Ungenutzt[0] != "GO-2026-2" ||
		m["golang.org/x/sys"].Ungenutzt[0] != "GO-2026-3" || m["golang.org/x/net"].BehobenIn != "" {
		t.Fatalf("%+v", m)
	}
	z := strings.Join(Mailzeilen(ctx, db), "\n")
	for _, want := range []string{"- Etherpad (Pads): npm-Paket basic-ftp 5.3.1 – GHSA-5pm8-86m8-9m6r (Schwere hoch)", "Per Update auf dem Server: Die bereitliegende Freigabe v1.11",
		"golang.org/x/net 0.65.0 – GO-2026-1", "Neue Version von FamilienWölkchen nötig: Auch die bereitliegende Freigabe v1.11"} {
		if !strings.Contains(z, want) {
			t.Errorf("Mail ohne %q:\n%s", want, z)
		}
	}
	if strings.Contains(z, "GO-2026-2") || strings.Contains(z, "x/sys") {
		t.Errorf("ungenutzte Kennungen in der Mail:\n%s", z)
	}
	// Sehr viele Angaben passen nicht in die Einstellung: gekürzt, aber lesbar.
	var viele []Ergebnis
	for i := 0; i < 200; i++ {
		viele = append(viele, Ergebnis{Abfrage: Abfrage{"npm", "paket-" + strings.Repeat("x", 20), string(rune('a'+i%26)) + "1.0." + string(rune('0'+i%10))},
			Zustand: Betroffen, IDs: []string{"GHSA-1"}, BehobenIn: "v1.11", Ungenutzt: []string{"GHSA-2"}})
	}
	if txt := detailsText(viele, Pruefstand{Kandidat: "v1.11"}); len(txt) > 4096 || !strings.Contains(txt, `"gekuerzt":true`) || !json.Valid([]byte(txt)) {
		t.Fatalf("%d %s", len(txt), txt[:80])
	}
}
