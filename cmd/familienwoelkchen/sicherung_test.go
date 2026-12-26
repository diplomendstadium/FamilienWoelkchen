package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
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

// Die Wiederherstellung läuft als Auftrag „restore“ (v2.2): Sie schließt
// Updates und Sicherungen aus, hält die Ausfallmeldungen ruhig, schreibt
// ihren Herzschlag und wird nach einem Abbruch ohne Abschluss beendet.
func TestRestoreAuftrag(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()

	id, err := restoreAnmelden(ctx, l)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := l.js.Holen(ctx, id)
	if j.Zustand != job.Running || j.Art != "restore" {
		t.Fatalf("Auftrag: %+v", j)
	}
	if ja, err := l.js.DiensteUnterbrochen(ctx); err != nil || !ja {
		t.Fatalf("Dienstüberwachung nicht ruhig: %v %v", ja, err)
	}
	if _, err := l.js.Anlegen(ctx, "wartung", "zeitplan"); !errors.Is(err, job.ErrBelegt) {
		t.Fatalf("Wartung während der Wiederherstellung: %v", err)
	}
	if _, err := restoreAnmelden(ctx, l); !errors.Is(err, job.ErrBelegt) {
		t.Fatalf("zweite Wiederherstellung: %v", err)
	}
	// Der Jobausführer übernimmt den Auftrag nicht.
	if _, err := l.js.Naechster(ctx); !errors.Is(err, job.ErrNichtDa) {
		t.Fatalf("Jobausführer greift zu: %v", err)
	}

	// Herzschlag im Takt.
	alt := restoreHerzTakt
	restoreHerzTakt = 10 * time.Millisecond
	t.Cleanup(func() { restoreHerzTakt = alt })
	db.Exec(`UPDATE job SET heartbeat_at = 1 WHERE id = ?`, id)
	stop := restoreHerzschlag(l, id)
	deadline := time.Now().Add(5 * time.Second)
	for {
		j, _ = l.js.Holen(ctx, id)
		if j.Herzschlag > 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	if j.Herzschlag <= 1 {
		t.Fatal("kein Herzschlag")
	}

	// Frischer Herzschlag: bleibt; älter als die Frist: beendet.
	restoreVerwaist(ctx, l, time.Unix(j.Herzschlag, 0).Add(job.HerzschlagFrist))
	if j, _ = l.js.Holen(ctx, id); j.Zustand != job.Running {
		t.Fatalf("frischer Auftrag beendet: %s", j.Zustand)
	}
	restoreVerwaist(ctx, l, time.Unix(j.Herzschlag, 0).Add(job.HerzschlagFrist+time.Second))
	if j, _ = l.js.Holen(ctx, id); j.Zustand != job.Failed {
		t.Fatalf("verwaister Auftrag: %s", j.Zustand)
	}
	if _, err := l.js.Anlegen(ctx, "wartung", "zeitplan"); err != nil {
		t.Fatalf("Wartung nach dem verwaisten Auftrag: %v", err)
	}
}

// Wie die Schlüsseldatei gespeichert ist, darf nachts beim Umzug keine Rolle
// spielen: ohne Zeilenumbruch am Ende, mit Leerzeilen, Windows-Zeilen, Kennung
// oder als UTF-16.
func TestSchluesselVorspannEditoren(t *testing.T) {
	key, _, err := sicherung.NeuerSchluessel()
	if err != nil {
		t.Fatal(err)
	}
	const archiv = "age-encryption.org/v1\n-> X25519 abc\nAGE-SECRET-KEY-1NICHTDIESER"
	utf16 := "\xff\xfe"
	for _, c := range key + "\r\n" {
		utf16 += string(c) + "\x00"
	}
	for name, vor := range map[string]string{
		"üblich": key + "\n", "ohne Umbruch": key, "Leerzeilen": "\n\n" + key + "\n\n \n", "Windows": key + "\r\n",
		"Kennung": "\ufeff" + key, "age-keygen": "# created: heute\n# public key: age1x\n" + key + "\n",
		"beschriftet": "Mein Schlüssel: " + key + " (nicht verlieren)\n", "UTF-16": utf16,
	} {
		r := bufio.NewReader(strings.NewReader(vor + archiv))
		k, err := schluesselVorspann(r)
		rest, _ := io.ReadAll(r)
		if err != nil || k != key || string(rest) != archiv {
			t.Errorf("%s: %q, %v, Rest %.30q", name, k, err, rest)
		}
		// Schlüssel allein, das Archiv ist eine Datei auf dem Server.
		if k, err := schluesselVorspann(bufio.NewReader(strings.NewReader(vor))); err != nil || k != key {
			t.Errorf("%s allein: %q, %v", name, k, err)
		}
	}
	for name, ein := range map[string]string{"leer": "", "nur Archiv": archiv, "Archiv zuerst": archiv + "\n" + key, "öffentlicher": "age1abc\n" + archiv} {
		if k, err := schluesselVorspann(bufio.NewReader(strings.NewReader(ein))); err == nil {
			t.Errorf("%s: %q angenommen", name, k)
		}
	}
}
