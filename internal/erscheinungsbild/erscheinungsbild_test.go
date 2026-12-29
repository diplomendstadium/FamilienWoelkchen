package erscheinungsbild

import (
	"html/template"
	"strings"
	"testing"
)

func TestNormal(t *testing.T) {
	for in, soll := range map[string]string{"": Matrix, "neon": Neon, "matrix": Matrix, "Matrix": Matrix, "hell": Hell, "dunkel": Dunkel, "Hell": Matrix, "../x": Matrix} {
		if ist := Normal(in); ist != soll {
			t.Errorf("Normal(%q) = %q, erwartet %q", in, ist, soll)
		}
	}
	if Liste[0].Kennung != Standard {
		t.Error("Standard steht nicht vorn")
	}
}

// Der Zeichenregen besteht nur aus leeren Elementen ohne Skript und Text, und
// eine Vorlage bindet ihn mit dem Baustein „regen“ ein.
func TestMitRegen(t *testing.T) {
	var b strings.Builder
	if err := template.Must(MitRegen(template.New("x")).Parse(`<body>{{template "regen"}}<main></main>`)).Execute(&b, nil); err != nil {
		t.Fatal(err)
	}
	if b.String() != "<body>"+Regen+"<main></main>" {
		t.Errorf("%.120s", b.String())
	}
	rest := strings.NewReplacer("<i></i>", "", "<u></u>", "", "<s></s>", "").Replace(strings.TrimSpace(Regen))
	if rest != `<div class="regen" aria-hidden="true"></div>` {
		t.Errorf("unerwarteter Inhalt: %q", rest)
	}
}
