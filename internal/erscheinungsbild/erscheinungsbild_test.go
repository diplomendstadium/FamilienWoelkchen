package erscheinungsbild

import "testing"

func TestNormal(t *testing.T) {
	for in, soll := range map[string]string{"": Neon, "neon": Neon, "matrix": Matrix, "Matrix": Neon, "hell": Hell, "dunkel": Dunkel, "Hell": Neon, "../x": Neon} {
		if ist := Normal(in); ist != soll {
			t.Errorf("Normal(%q) = %q, erwartet %q", in, ist, soll)
		}
	}
	if Liste[0].Kennung != Standard {
		t.Error("Standard steht nicht vorn")
	}
}
