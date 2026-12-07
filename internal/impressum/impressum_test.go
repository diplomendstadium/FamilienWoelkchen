package impressum

import (
	"strings"
	"testing"
)

func TestPruefen(t *testing.T) {
	for _, f := range []struct{ ein, aus string }{
		{"", ""},
		{"  \r\n", ""},
		{Standard, ""},
		{Standard + "\n\n", ""},
		{"Familie Muster\r\nMusterweg 1  \r\n\r\nPrivat.", "Familie Muster\nMusterweg 1\n\nPrivat."},
		{"<b>Fett</b> & Co.", "<b>Fett</b> & Co."},
	} {
		got, err := Pruefen(f.ein)
		if err != nil || got != f.aus {
			t.Errorf("Pruefen(%q) = %q, %v; erwartet %q", f.ein, got, err, f.aus)
		}
	}
	for _, schlecht := range []string{"a\x00b", "a\x1bb", "a​b", "a b", string([]byte{0xff}), strings.Repeat("ä", Max+1)} {
		if _, err := Pruefen(schlecht); err == nil {
			t.Errorf("Pruefen(%.20q) nimmt an", schlecht)
		}
	}
	if _, err := Pruefen(strings.Repeat("ä", Max)); err != nil {
		t.Errorf("4000 Zeichen abgelehnt: %v", err)
	}
}

func TestAbsaetze(t *testing.T) {
	a := Absaetze("Eins\nZwei\n\n\n\nDrei")
	if len(a) != 2 || len(a[0]) != 2 || a[1][0] != "Drei" {
		t.Fatalf("%q", a)
	}
	if s := Absaetze(""); len(s) != 3 || !strings.HasPrefix(s[0][0], "Dies ist ein privates") || s[1][0] != "Unbeteiligte Dritte bitten wir, einfach weiterzugehen." {
		t.Fatalf("Standardtext: %q", s)
	}
}
