package lernen

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestVorschau startet den Dienst zum Ansehen im Browser unter
// http://localhost:PORT/ (nur mit FW_LERNEN_VORSCHAU=PORT). Host und Origin
// werden auf lernen.example.org umgeschrieben; ein Stapel mit Codes steht in
// der Testausgabe.
func TestVorschau(t *testing.T) {
	port := os.Getenv("FW_LERNEN_VORSCHAU")
	if port == "" {
		t.Skip("nur mit FW_LERNEN_VORSCHAU=PORT")
	}
	dir := t.TempDir()
	st, err := Oeffnen(filepath.Join(dir, "lernen.db"), schluessel())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NeuerServer(Konfig{Hauptdomain: "example.org", Argon2: testParams, Logf: t.Logf}, st)
	if err != nil {
		t.Fatal(err)
	}
	_, codes, _ := st.StapelAnlegen(context.Background(), "Vorschau", 5)
	for _, c := range codes {
		t.Log("Code:", CodeAnzeige(c))
	}
	os.WriteFile(filepath.Join(os.TempDir(), "fw-lernen-vorschau-codes.txt"), []byte(codes[0]+"\n"+codes[1]+"\n"+codes[2]+"\n"), 0o600)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "lernen.example.org"
		if r.Header.Get("Origin") != "" {
			r.Header.Set("Origin", "https://lernen.example.org")
		}
		r.Header.Set(ClientIPHeader, "127.0.0.1")
		s.serve(w, r)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	go s.Pflege(ctx)
	srv := &http.Server{Handler: h}
	go func() { <-ctx.Done(); srv.Close() }()
	srv.Serve(ln)
}
