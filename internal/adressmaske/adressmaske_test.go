package adressmaske

import (
	"strings"
	"testing"
)

func TestHTMLOhneZusammenhaengendeAdresse(t *testing.T) {
	h := string(HTML("1x1", "beispiel.de"))
	if strings.Contains(h, "@") || strings.Contains(h, "1x1@beispiel.de") || strings.Contains(h, "&#64;") {
		t.Fatalf("Adresse im Quelltext erkennbar: %s", h)
	}
	if !strings.Contains(h, "1x1 [at] beispiel [punkt] de") || !strings.Contains(h, `aria-hidden="true"`) {
		t.Fatalf("ausgeschriebene Form fehlt: %s", h)
	}
	// Domain steht im Quelltext vor dem lokalen Teil (Anzeige umgekehrt).
	if strings.Index(h, "beispiel.de") > strings.Index(h, ">1x1<") {
		t.Fatalf("Reihenfolge: %s", h)
	}
}

func TestTextMaskiertUndEscaped(t *testing.T) {
	h := string(Text("Kontakt: info@beispiel.de, <b>x</b> & post.stelle@mail.beispiel.org."))
	if strings.Contains(h, "@") || strings.Contains(h, "<b>") {
		t.Fatalf("nicht maskiert oder nicht escaped: %s", h)
	}
	for _, w := range []string{"info [at] beispiel [punkt] de", "post.stelle [at] mail [punkt] beispiel [punkt] org", "&lt;b&gt;x&lt;/b&gt; &amp; "} {
		if !strings.Contains(h, w) {
			t.Fatalf("%q fehlt: %s", w, h)
		}
	}
	if Text("ohne Adresse <x>") != "ohne Adresse &lt;x&gt;" {
		t.Fatal(Text("ohne Adresse <x>"))
	}
	// Ein einzelnes @ ohne Domain bleibt Text.
	if !strings.Contains(string(Text("Treffen @ 10 Uhr")), "@") {
		t.Fatal("einzelnes @ verändert")
	}
}
