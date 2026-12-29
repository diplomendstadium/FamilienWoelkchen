package main

import (
	"bufio"
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func TestSicherungsschluessel(t *testing.T) {
	ctx := context.Background()
	st, err := ereignis.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	lauf := func(befehl, eigener, eingabe string) (int, string) {
		var out bytes.Buffer
		rc := sicherungsschluessel(ctx, st, befehl, eigener, bufio.NewReader(strings.NewReader(eingabe)), &out, &out)
		return rc, out.String()
	}
	hinterlegt := func() string { return betriebdb.Einstellung(ctx, st.DB(), keyEmpfaenger, "") }

	// Ohne beide Bestätigungen ändert sich nichts.
	for _, ein := range []string{"", "ja\n", "sicherung\n", "sicherung\nnein\n"} {
		if rc, _ := lauf("neu", "", ein); rc == 0 || hinterlegt() != "" {
			t.Errorf("Eingabe %q: rc %d, hinterlegt %q", ein, rc, hinterlegt())
		}
	}
	rc, out := lauf("neu", "", "sicherung\nnotiert\n")
	privat := regexp.MustCompile(`AGE-SECRET-KEY-PQ-1[0-9A-Z]+`).FindString(out)
	id, err := age.ParseHybridIdentity(privat)
	if rc != 0 || err != nil || id.Recipient().String() != hinterlegt() {
		t.Fatalf("rc %d, %v, hinterlegt %q", rc, err, hinterlegt())
	}
	if o, _ := st.Offen(ctx, "SICHERUNG_SCHLUESSEL_GEAENDERT"); len(o) != 1 {
		t.Errorf("%d Ereignisse", len(o))
	}
	if _, out := lauf("zeigen", "", ""); !strings.Contains(out, hinterlegt()) {
		t.Error("vollständiger Empfänger fehlt")
	}
	_, eigener, _ := sicherung.NeuerSchluessel()
	if rc, _ := lauf("eintragen", eigener, "nein\n"); rc == 0 || hinterlegt() == eigener {
		t.Error("ohne Bestätigung eingetragen")
	}
	if rc, _ := lauf("eintragen", eigener, "sicherung\n"); rc != 0 || hinterlegt() != eigener {
		t.Errorf("rc %d, hinterlegt %q", rc, hinterlegt())
	}
	// Klassische Schlüssel gelten weiter, mit Hinweis.
	klassisch, _ := age.GenerateX25519Identity()
	if rc, out := lauf("eintragen", klassisch.Recipient().String(), "sicherung\n"); rc != 0 || hinterlegt() != klassisch.Recipient().String() || !strings.Contains(out, "klassisch") {
		t.Errorf("klassischer Schlüssel: rc %d", rc)
	}
	// Falsche Aufrufe scheitern vor jeder Änderung, auch ein privater Schlüssel.
	for _, a := range [][]string{nil, {"weg"}, {"neu", "x"}, {"eintragen"}, {"eintragen", privat}, {"eintragen", "age1pq1abc"}} {
		var b bytes.Buffer
		if rc := sicherungsschluesselCmd(a, &b, &b); rc != 2 || strings.Contains(b.String(), privat) {
			t.Errorf("%d Argumente: rc %d", len(a), rc)
		}
	}
}
