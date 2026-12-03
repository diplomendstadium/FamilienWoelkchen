package verwaltung

import (
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"
)

// TestQRJS vergleicht den QR-Code-Erzeuger der VPN-Oberfläche (web/qr.js)
// Modul für Modul mit einer etablierten Go-Bibliothek: Für jede Eingabe muss
// eine der acht Masken dasselbe Bild ergeben (Daten, Fehlerkorrektur,
// Verschränkung, Format- und Versionsinformation).
func TestQRJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node nicht installiert")
	}
	dir := t.TempDir()
	js, _ := webFS.ReadFile("web/qr.js")
	os.WriteFile(filepath.Join(dir, "qr.js"), js, 0o600)
	os.WriteFile(filepath.Join(dir, "lauf.js"), []byte(`const fs = require("fs");
require("./qr.js");
const flach = (m) => m.map((z) => z.map((b) => (b ? "1" : "0")).join("")).join("");
const texte = JSON.parse(fs.readFileSync(0, "utf8"));
process.stdout.write(JSON.stringify(texte.map((t) => {
  const b = FWQR.utf8(t), r = [];
  for (let m = 0; m < 8; m++) r.push(flach(FWQR.matrix(b, m)));
  r.push(flach(FWQR.matrix(b)));
  return r;
})));`), 0o600)
	r := rand.New(rand.NewSource(1))
	var texte []string
	for _, n := range []int{1, 14, 40, 100, 200, 300, 380, 450, 600, 1000, 1500, 2300} {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(32 + r.Intn(95))
		}
		texte = append(texte, string(b))
	}
	texte = append(texte, "[Interface]\n# Gerät „Küche“\nPrivateKey = x\n")
	in, _ := json.Marshal(texte)
	cmd := exec.Command(node, filepath.Join(dir, "lauf.js"))
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(string(in))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var ergebnis [][]string
	if err := json.Unmarshal(out, &ergebnis); err != nil {
		t.Fatal(err)
	}
	for i, s := range texte {
		c, err := qr.Encode(s, qr.M, qr.Unicode)
		if err != nil {
			t.Fatal(err)
		}
		n := c.Bounds().Dx()
		var b strings.Builder
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				if v, _, _, _ := c.At(x, y).RGBA(); v == 0 {
					b.WriteByte('1')
				} else {
					b.WriteByte('0')
				}
			}
		}
		passt, auto := false, false
		for _, x := range ergebnis[i][:8] {
			passt = passt || x == b.String()
			auto = auto || x == ergebnis[i][8]
		}
		if !passt || !auto {
			t.Errorf("Eingabe %d (Länge %d): passt=%v, Auswahl gültig=%v", i, len(s), passt, auto)
		}
	}
}
