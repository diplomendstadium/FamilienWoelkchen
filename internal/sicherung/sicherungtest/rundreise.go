// Package sicherungtest spielt Adapter durch echte Archive (nur Tests).
package sicherungtest

import (
	"bytes"
	"context"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// Archiv sichert a in ein kleines Archiv oder ein Vollbackup. aendern (darf nil
// sein) verändert die kleinen Dateien vorher.
func Archiv(t *testing.T, a sicherung.Adapter, voll bool, aendern func([]sicherung.Datei) []sicherung.Datei) ([]byte, string) {
	t.Helper()
	ctx := context.Background()
	privat, e, err := sicherung.NeuerSchluessel()
	if err != nil {
		t.Fatal(err)
	}
	empf, err := sicherung.ParseEmpfaenger(e)
	if err != nil {
		t.Fatal(err)
	}
	m := sicherung.Manifest{Programmversion: "v2.9", Komponenten: []sicherung.Komponente{{Name: a.Name(), Schema: a.Schema()}}}
	var buf bytes.Buffer
	sa, strom := a.(sicherung.StromAdapter)
	if !voll || !strom {
		ds, err := a.Sichern(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if aendern != nil {
			ds = aendern(ds)
		}
		if err := sicherung.Schreiben(&buf, empf, m, map[string][]sicherung.Datei{a.Name(): ds}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes(), privat
	}
	klein, gross, frei, err := sa.StromSichern(ctx)
	defer frei()
	if err != nil {
		t.Fatal(err)
	}
	if aendern != nil {
		klein = aendern(klein)
	}
	s, err := sicherung.VorbereitenStrom(empf, m, map[string][]sicherung.Datei{a.Name(): klein}, map[string][]sicherung.Quelle{a.Name(): gross})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Schreiben(&buf); err != nil || int64(buf.Len()) != s.Laenge {
		t.Fatal(err, buf.Len(), s.Laenge)
	}
	return buf.Bytes(), privat
}

// Lesen prüft ein Archiv mit dem Zieladapter und stellt es bereit.
func Lesen(t *testing.T, archiv []byte, privat string, ziel sicherung.Adapter, nurPruefen bool) (*sicherung.Inhalt, error) {
	t.Helper()
	id, err := sicherung.ParseSchluessel(privat)
	if err != nil {
		t.Fatal(err)
	}
	return sicherung.Leser{Adapter: map[string]sicherung.Adapter{ziel.Name(): ziel}, NurPruefen: nurPruefen,
		Frei: func(string) (int64, error) { return 1 << 40, nil }}.Lesen(context.Background(), bytes.NewReader(archiv), id)
}

// Einspielen liest ein Archiv und ersetzt den Bestand des Zieladapters.
func Einspielen(t *testing.T, archiv []byte, privat string, ziel sicherung.Adapter) error {
	t.Helper()
	if _, err := Lesen(t, archiv, privat, ziel, true); err != nil {
		return err
	}
	in, err := Lesen(t, archiv, privat, ziel, false)
	if err != nil {
		return err
	}
	return sicherung.Einspielen(context.Background(), ziel, in.Dateien[ziel.Name()])
}
