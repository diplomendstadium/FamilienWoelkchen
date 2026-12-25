// verkleinern bereitet einen Ausschnitt der Protomaps-Karte (Stufe 0 bis 14)
// für GPS auf (SPEC.md 10.8): Stufe 0 bis 13 bleibt ohne die ungenutzte Ebene
// „pois“; Stufe 14 behält nur Straßen mit Namen für die Beschriftung. So
// zeigt die Karte Namen kleiner Straßen, ohne sich zu verdoppeln.
//
//	go run ./tools/karte/verkleinern EINGABE.pmtiles AUSGABE.pmtiles
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

const (
	namenZoom = 14
	blatt     = 4096
	maxWurzel = 16384 - 127
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "Aufruf: verkleinern EINGABE.pmtiles AUSGABE.pmtiles")
		os.Exit(2)
	}
	if err := lauf(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type feld struct {
	nr, typ uint64
	wert    uint64
	b       []byte
}

var errPB = errors.New("Kachel unlesbar")

func felder(b []byte, f func(feld) error) error {
	for len(b) > 0 {
		k, n := binary.Uvarint(b)
		if n <= 0 {
			return errPB
		}
		b = b[n:]
		x := feld{nr: k >> 3, typ: k & 7}
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return errPB
		}
		b = b[n:]
		switch x.typ {
		case 0:
			x.wert = v
		case 2:
			if v > uint64(len(b)) {
				return errPB
			}
			x.b, b = b[:v], b[v:]
		default:
			return errPB
		}
		if err := f(x); err != nil {
			return err
		}
	}
	return nil
}

func anhaengen(z []byte, x feld) []byte {
	z = binary.AppendUvarint(z, x.nr<<3|x.typ)
	if x.typ == 0 {
		return binary.AppendUvarint(z, x.wert)
	}
	z = binary.AppendUvarint(z, uint64(len(x.b)))
	return append(z, x.b...)
}

// kachel filtert die Ebenen einer Kachel; leer heißt: Kachel entfällt.
func kachel(b []byte, namen bool) ([]byte, error) {
	var out []byte
	err := felder(b, func(x feld) error {
		if x.nr != 3 || x.typ != 2 {
			return nil
		}
		var name string
		if err := felder(x.b, func(y feld) error {
			if y.nr == 1 {
				name = string(y.b)
			}
			return nil
		}); err != nil {
			return err
		}
		if name == "pois" || (namen && name != "roads") {
			return nil
		}
		if namen {
			var err error
			if x.b, err = nurBenannte(x.b); err != nil || x.b == nil {
				return err
			}
		}
		out = anhaengen(out, x)
		return nil
	})
	return out, err
}

// behalten sind die Angaben, die der Stil für Straßennamen braucht.
var behalten = map[string]bool{"name": true, "kind": true, "kind_detail": true, "min_zoom": true}

// nurBenannte schreibt die Ebene neu: nur Linien mit Namen, nur die nötigen
// Angaben.
func nurBenannte(b []byte) ([]byte, error) {
	var schluessel []string
	var werte [][]byte
	if err := felder(b, func(x feld) error {
		switch x.nr {
		case 3:
			schluessel = append(schluessel, string(x.b))
		case 4:
			werte = append(werte, x.b)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	kNeu, wNeu := map[uint64]uint64{}, map[uint64]uint64{}
	var kopf, ks, ws, linien []byte
	err := felder(b, func(x feld) error {
		if x.nr == 1 || x.nr == 5 || x.nr == 15 {
			kopf = anhaengen(kopf, x)
		}
		if x.nr != 2 {
			return nil
		}
		var tags, rest []byte
		if err := felder(x.b, func(y feld) error {
			if y.nr == 2 {
				tags = y.b
			} else if y.nr != 1 { // Kennungen entfallen
				rest = anhaengen(rest, y)
			}
			return nil
		}); err != nil {
			return err
		}
		var paare [][2]uint64
		benannt := false
		for len(tags) > 0 {
			k, n := binary.Uvarint(tags)
			if n <= 0 {
				return errPB
			}
			v, m := binary.Uvarint(tags[n:])
			if m <= 0 || k >= uint64(len(schluessel)) || v >= uint64(len(werte)) {
				return errPB
			}
			tags = tags[n+m:]
			if behalten[schluessel[k]] {
				paare = append(paare, [2]uint64{k, v})
				benannt = benannt || schluessel[k] == "name"
			}
		}
		if !benannt {
			return nil
		}
		var t []byte
		for _, p := range paare {
			k, ok := kNeu[p[0]]
			if !ok {
				k = uint64(len(kNeu))
				kNeu[p[0]] = k
				ks = anhaengen(ks, feld{nr: 3, typ: 2, b: []byte(schluessel[p[0]])})
			}
			v, ok := wNeu[p[1]]
			if !ok {
				v = uint64(len(wNeu))
				wNeu[p[1]] = v
				ws = anhaengen(ws, feld{nr: 4, typ: 2, b: werte[p[1]]})
			}
			t = binary.AppendUvarint(binary.AppendUvarint(t, k), v)
		}
		linien = anhaengen(linien, feld{nr: 2, typ: 2, b: append(anhaengen(nil, feld{nr: 2, typ: 2, b: t}), rest...)})
		return nil
	})
	if err != nil || len(linien) == 0 {
		return nil, err
	}
	return append(append(append(kopf, linien...), ks...), ws...), nil
}

type eintrag struct {
	id, off uint64
	laenge  uint32
	run     uint32
}

func verzeichnis(l []eintrag) []byte {
	b := binary.AppendUvarint(nil, uint64(len(l)))
	var vor uint64
	for _, e := range l {
		b = binary.AppendUvarint(b, e.id-vor)
		vor = e.id
	}
	for _, e := range l {
		b = binary.AppendUvarint(b, uint64(e.run))
	}
	for _, e := range l {
		b = binary.AppendUvarint(b, uint64(e.laenge))
	}
	for i, e := range l {
		if i > 0 && e.off == l[i-1].off+uint64(l[i-1].laenge) {
			b = binary.AppendUvarint(b, 0)
		} else {
			b = binary.AppendUvarint(b, e.off+1)
		}
	}
	return packen(b)
}

func packen(b []byte) []byte {
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	w.Write(b)
	w.Close()
	return z.Bytes()
}

func lauf(ein, aus string) error {
	k, err := gps.KarteOeffnen(ein)
	if err != nil {
		return err
	}
	if k.MaxZoom != namenZoom {
		return fmt.Errorf("Eingabe endet bei Stufe %d, erwartet %d", k.MaxZoom, namenZoom)
	}
	tmp, err := os.CreateTemp("", "kacheln")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := bufio.NewWriterSize(tmp, 1<<20)

	type auftrag struct {
		id, run uint64
		roh     []byte
		fertig  chan []byte
	}
	grenze := gps.ErsteKachel(namenZoom)
	arbeit, folge := make(chan *auftrag, 256), make(chan *auftrag, 256)
	var mu sync.Mutex
	var fehler error
	scheitern := func(e error) {
		mu.Lock()
		if fehler == nil {
			fehler = e
		}
		mu.Unlock()
	}
	for range runtime.NumCPU() {
		go func() {
			for a := range arbeit {
				a.fertig <- func() []byte {
					zr, err := gzip.NewReader(bytes.NewReader(a.roh))
					if err != nil {
						scheitern(err)
						return nil
					}
					b, err := io.ReadAll(zr)
					if err == nil {
						b, err = kachel(b, a.id >= grenze)
					}
					if err != nil {
						scheitern(err)
						return nil
					}
					if len(b) == 0 && a.id >= grenze {
						return nil
					}
					return packen(b)
				}()
			}
		}()
	}
	go func() {
		defer close(folge)
		defer close(arbeit)
		if err := k.Alle(func(id uint64, run uint32, b []byte) error {
			a := &auftrag{id: id, run: uint64(run), roh: b, fertig: make(chan []byte, 1)}
			arbeit <- a
			folge <- a
			return nil
		}); err != nil {
			scheitern(err)
		}
	}()
	var l []eintrag
	var off, adressiert uint64
	gesehen := map[[32]byte]eintrag{}
	for a := range folge {
		b := <-a.fertig
		if b == nil {
			continue
		}
		adressiert += a.run
		h := sha256.Sum256(b)
		e, da := gesehen[h]
		if !da {
			e = eintrag{off: off, laenge: uint32(len(b))}
			gesehen[h] = e
			if _, err := w.Write(b); err != nil {
				return err
			}
			off += uint64(len(b))
		}
		e.id, e.run = a.id, uint32(a.run)
		if n := len(l); n > 0 && l[n-1].off == e.off && l[n-1].id+uint64(l[n-1].run) == e.id {
			l[n-1].run += e.run
			continue
		}
		l = append(l, e)
	}
	if fehler != nil {
		return fehler
	}
	if err := w.Flush(); err != nil {
		return err
	}
	var blaetter []byte
	wurzel := l
	if len(l) > blatt {
		wurzel = nil
		for i := 0; i < len(l); i += blatt {
			b := verzeichnis(l[i:min(i+blatt, len(l))])
			wurzel = append(wurzel, eintrag{id: l[i].id, off: uint64(len(blaetter)), laenge: uint32(len(b))})
			blaetter = append(blaetter, b...)
		}
	}
	wb := verzeichnis(wurzel)
	if len(wb) > maxWurzel {
		return errors.New("Wurzelverzeichnis zu groß")
	}
	meta := packen([]byte(`{"name":"FamilienWoelkchen Deutschland","attribution":"© OpenStreetMap contributors (ODbL), Protomaps","type":"baselayer","version":"1"}`))
	kopf, err := k.KopfFuer(len(wb), len(meta), len(blaetter), off, adressiert, uint64(len(l)), uint64(len(gesehen)))
	if err != nil {
		return err
	}
	f, err := os.Create(aus)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, b := range [][]byte{kopf, wb, meta, blaetter} {
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(f, tmp); err != nil {
		return err
	}
	return f.Close()
}
