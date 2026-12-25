package u1

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fremdeQuelle struct{ Quelle }

func TestLadenGross(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2.6/karte.pmtiles" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("Karte"))
	}))
	defer srv.Close()
	ctx, q := context.Background(), Labor{Basis: srv.URL + "/"}
	var b bytes.Buffer
	if err := ladenGross(ctx, q, "v2.6", "karte.pmtiles", 5, &b); err != nil || b.String() != "Karte" {
		t.Fatal(err, b.String())
	}
	if err := ladenGross(ctx, q, "v2.6", "karte.pmtiles", 4, &b); !errors.Is(err, ErrZuGross) {
		t.Error(err)
	}
	if err := ladenGross(ctx, q, "v2.6", "fehlt", 5, &b); !errors.Is(err, ErrUnerreicht) {
		t.Error(err)
	}
	// Ungültige Namen gehen nie ins Netz.
	for _, f := range [][2]string{{"main", "karte.pmtiles"}, {"v2.6", "../x"}} {
		for _, quelle := range []Quelle{q, GitHub{}} {
			if err := ladenGross(ctx, quelle, f[0], f[1], 5, &b); err == nil || errors.Is(err, ErrUnerreicht) {
				t.Error(f, err)
			}
		}
	}
	if err := ladenGross(ctx, fremdeQuelle{}, "v2.6", "x", 5, &b); !errors.Is(err, ErrUnerreicht) {
		t.Error(err)
	}
}
