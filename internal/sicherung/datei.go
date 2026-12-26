package sicherung

// Große Einzeldateien im Vollbackup, etwa Datenbankauszüge: Sie entstehen in
// einem Arbeitsordner auf der Platte und gehen von dort in den Strom, statt
// ganz im Arbeitsspeicher zu liegen (SPEC.md 17.2). Beim Lesen landen sie
// ebenso in einem Arbeitsordner.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	// VollArbeit nimmt Datenbankauszüge während eines Vollbackups auf (root,
	// 0700); danach und nach einem Abbruch wird er geleert.
	VollArbeit = "/var/lib/familienwoelkchen/vollbackup"
	// BereitOrdner nimmt große Dateien einer Wiederherstellung auf, die nicht
	// neben ihrem Bestand liegen.
	BereitOrdner = "/var/lib/familienwoelkchen/wiederherstellung-bereit"
)

// ArbeitsDatei liefert den Pfad einer neuen Datei in dir und legt dir an.
func ArbeitsDatei(dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, name)
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return p, nil
}

// BereitDatei ist ArbeitsDatei für eine Wiederherstellung. Nur geprüfte Dateien
// bekommen einen eigenen Namen: Eine Prüfung darf einer laufenden
// Wiederherstellung nichts wegnehmen.
func BereitDatei(dir, name string, nurPruefen bool) (string, error) {
	if nurPruefen {
		b := make([]byte, 8)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		name = "pruefen-" + hex.EncodeToString(b) + "-" + name
	}
	return ArbeitsDatei(dir, name)
}

// DateiQuelle ist eine Datei als großer Eintrag des Vollbackups. Ihre Größe
// steht beim Anlegen fest; ändert sie sich, bricht der Strom ab.
func DateiQuelle(name, pfad string) (Quelle, error) {
	st, err := os.Stat(pfad)
	if err != nil {
		return Quelle{}, err
	}
	if !st.Mode().IsRegular() {
		return Quelle{}, errVeraendert
	}
	size := st.Size()
	return Quelle{Name: name, Schreiben: func(w io.Writer, trocken bool) error {
		if trocken {
			_, err := io.CopyN(w, nullen{}, size)
			return err
		}
		f, err := os.OpenFile(pfad, os.O_RDONLY|oNoFollow, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		n, err := io.Copy(w, io.LimitReader(f, size))
		if err == nil && n != size {
			err = errVeraendert
		}
		return err
	}}, nil
}

// DateiBereitstellen schreibt eine große Datei nach pfad (0600, root).
func DateiBereitstellen(pfad string, r io.Reader) error {
	f, err := os.OpenFile(pfad, os.O_CREATE|os.O_EXCL|os.O_WRONLY|oNoFollow, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(pfad)
	}
	return err
}
