package main

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestRestoreArgs(t *testing.T) {
	for _, f := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"--archiv", "a.age"}, true},
		{[]string{"--archiv", "-", "--pruefen"}, true},
		{[]string{"--archiv", "-", "--ja"}, true},
		{[]string{"--archiv", "-", "--pruefen", "--ja"}, false},
		{[]string{"--archiv"}, false},
		{[]string{"--archiv", "a", "--archiv", "b"}, false},
		{[]string{"a.age"}, false},
		{nil, false},
	} {
		if _, ok := restoreArgs(f.args); ok != f.ok {
			t.Errorf("%v: %v", f.args, ok)
		}
	}
}

// Der Schlüssel steht vor dem Archiv; das Archiv folgt unverändert.
func TestSchluesselVorspann(t *testing.T) {
	key := "AGE-SECRET-KEY-1QQQQ"
	r := bufio.NewReader(strings.NewReader("# created: 2026-12-05\n# public key: age1xyz\n" + key + "\nage-encryption.org/v1\nREST"))
	k, err := schluesselVorspann(r)
	rest, _ := io.ReadAll(r)
	if err != nil || k != key || string(rest) != "age-encryption.org/v1\nREST" {
		t.Fatalf("%q %v %q", k, err, rest)
	}
	for _, kaputt := range []string{"age-encryption.org/v1\n", "", strings.Repeat("#\n", 3000)} {
		if _, err := schluesselVorspann(bufio.NewReader(strings.NewReader(kaputt))); err == nil {
			t.Errorf("%q angenommen", kaputt[:min(len(kaputt), 20)])
		}
	}
}
