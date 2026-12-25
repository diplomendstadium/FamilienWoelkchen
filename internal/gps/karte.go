package gps

// Karte: ein PMTiles-Archiv (Version 3) mit Vektorkacheln auf dem eigenen
// Server. Der Leser unterstützt genau das, was tools/karte erzeugt:
// gzip-Verzeichnisse und gzip-Kacheln im MVT-Format.

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"sort"
	"sync"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// KartenAngabe beschreibt die zur Programmversion gehörende Karte. Sie steht
// im signierten Programm; damit ist die Kartendatei an die Freigabe gebunden.
type KartenAngabe struct {
	// Freigabe ist die Version, bei der die Datei liegt.
	Freigabe string `json:"freigabe"`
	Datei    string `json:"datei"`
	// Stand ist der Tag der OpenStreetMap-Daten.
	Stand  string `json:"stand"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

//go:embed karte.json
var karteJSON []byte

// SollKarte ist die Karte dieser Programmversion.
func SollKarte() KartenAngabe {
	var k KartenAngabe
	if err := strictjson.Decode(karteJSON, 4096, &k); err != nil {
		panic("karte.json: " + err.Error())
	}
	return k
}

// KarteAktuell meldet, ob die eingerichtete Karte soll ist.
func KarteAktuell(soll KartenAngabe, pfad, standPfad string) bool {
	fi, err := os.Stat(pfad)
	if err != nil || fi.Size() != soll.Bytes {
		return false
	}
	b, err := os.ReadFile(standPfad)
	var ist KartenAngabe
	return err == nil && json.Unmarshal(b, &ist) == nil && ist.SHA256 == soll.SHA256
}

const (
	pmKopf       = 127
	maxVerz      = 16 << 20
	maxKachel    = 8 << 20
	maxEintraege = 1 << 20
	blattCache   = 32
)

type pmEintrag struct {
	id, offset  uint64
	laenge, run uint32
}

// Karte ist ein geöffnetes Kartenarchiv.
type Karte struct {
	r                        io.ReaderAt
	wurzel                   []pmEintrag
	blattOff, datenOff       uint64
	blattLaenge, datenLaenge uint64
	MinZoom, MaxZoom         int
	mu                       sync.Mutex
	blaetter                 map[uint64][]pmEintrag
}

// KarteOeffnen öffnet die Kartendatei. Die Datei schließt sich mit der
// letzten Verwendung von selbst (os.File).
func KarteOeffnen(pfad string) (*Karte, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return nil, err
	}
	k, err := karteLesen(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return k, nil
}

var errKarte = errors.New("Kartendatei beschädigt oder unbekanntes Format")

func karteLesen(r io.ReaderAt) (*Karte, error) {
	var h [pmKopf]byte
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return nil, errKarte
	}
	// Magic, Version 3, gzip-Verzeichnisse, gzip-Kacheln, MVT.
	if string(h[:7]) != "PMTiles" || h[7] != 3 || h[97] != 2 || h[98] != 2 || h[99] != 1 {
		return nil, errKarte
	}
	u := func(p int) uint64 { return binary.LittleEndian.Uint64(h[p:]) }
	k := &Karte{r: r, blattOff: u(40), blattLaenge: u(48), datenOff: u(56), datenLaenge: u(64),
		MinZoom: int(h[100]), MaxZoom: int(h[101]), blaetter: map[uint64][]pmEintrag{}}
	if k.MaxZoom > 16 || k.MinZoom > k.MaxZoom {
		return nil, errKarte
	}
	var err error
	k.wurzel, err = k.verzeichnis(u(8), u(16))
	return k, err
}

func (k *Karte) verzeichnis(off, laenge uint64) ([]pmEintrag, error) {
	if laenge == 0 || laenge > maxVerz || off > math.MaxInt64-laenge {
		return nil, errKarte
	}
	zr, err := gzip.NewReader(io.NewSectionReader(k.r, int64(off), int64(laenge)))
	if err != nil {
		return nil, errKarte
	}
	b, err := io.ReadAll(io.LimitReader(zr, maxVerz+1))
	if err != nil || len(b) > maxVerz {
		return nil, errKarte
	}
	rd := bytes.NewReader(b)
	zahl := func() uint64 {
		v, e := binary.ReadUvarint(rd)
		if e != nil {
			err = errKarte
		}
		return v
	}
	n := zahl()
	if err != nil || n == 0 || n > maxEintraege {
		return nil, errKarte
	}
	l := make([]pmEintrag, n)
	var id uint64
	for i := range l {
		id += zahl()
		l[i].id = id
	}
	for i := range l {
		l[i].run = uint32(zahl())
	}
	for i := range l {
		l[i].laenge = uint32(zahl())
	}
	for i := range l {
		o := zahl()
		switch {
		case o > 0:
			l[i].offset = o - 1
		case i > 0:
			l[i].offset = l[i-1].offset + uint64(l[i-1].laenge)
		default:
			return nil, errKarte
		}
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (k *Karte) blatt(e pmEintrag) ([]pmEintrag, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if l, ok := k.blaetter[e.offset]; ok {
		return l, nil
	}
	if e.offset+uint64(e.laenge) > k.blattLaenge {
		return nil, errKarte
	}
	l, err := k.verzeichnis(k.blattOff+e.offset, uint64(e.laenge))
	if err != nil {
		return nil, err
	}
	if len(k.blaetter) >= blattCache {
		clear(k.blaetter)
	}
	k.blaetter[e.offset] = l
	return l, nil
}

// finde sucht den Eintrag einer Kachel.
func (k *Karte) finde(z, x, y int) (pmEintrag, bool, error) {
	if z < k.MinZoom || z > k.MaxZoom || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		return pmEintrag{}, false, nil
	}
	id := kachelID(z, uint64(x), uint64(y))
	l := k.wurzel
	for tiefe := 0; tiefe < 4; tiefe++ {
		i := sort.Search(len(l), func(i int) bool { return l[i].id > id }) - 1
		if i < 0 {
			return pmEintrag{}, false, nil
		}
		e := l[i]
		if e.run > 0 {
			return e, id-e.id < uint64(e.run), nil
		}
		var err error
		if l, err = k.blatt(e); err != nil {
			return pmEintrag{}, false, err
		}
	}
	return pmEintrag{}, false, errKarte
}

// Kachel liefert eine Kachel (gzip, MVT); ok ist falsch außerhalb der Karte.
func (k *Karte) Kachel(z, x, y int) (b []byte, ok bool, err error) {
	e, ok, err := k.finde(z, x, y)
	if err != nil || !ok {
		return nil, false, err
	}
	if e.laenge > maxKachel || e.offset+uint64(e.laenge) > k.datenLaenge {
		return nil, false, errKarte
	}
	b = make([]byte, e.laenge)
	if _, err := k.r.ReadAt(b, int64(k.datenOff+e.offset)); err != nil {
		return nil, false, errKarte
	}
	return b, true, nil
}

// ortZoom ist die höchste vollständige Stufe; Stufe 14 enthält nur noch
// Straßennamen (tools/karte/verkleinern).
const ortZoom = 13

// Enthaelt meldet, ob die Karte den Ort zeigt.
func (k *Karte) Enthaelt(lat, lon float64) bool {
	if k == nil || math.Abs(lat) > 85 {
		return false
	}
	z := min(k.MaxZoom, ortZoom)
	n := float64(int(1) << z)
	r := lat * math.Pi / 180
	x := int((lon + 180) / 360 * n)
	y := int((1 - math.Asinh(math.Tan(r))/math.Pi) / 2 * n)
	_, ok, err := k.finde(z, x, y)
	return ok && err == nil
}

// kachelID ist die Nummer einer Kachel auf der Hilbertkurve (PMTiles v3).
func kachelID(z int, x, y uint64) uint64 {
	id := (uint64(1)<<(2*z) - 1) / 3
	for s := uint64(1) << z >> 1; s > 0; s >>= 1 {
		var rx, ry uint64
		if x&s != 0 {
			rx = 1
		}
		if y&s != 0 {
			ry = 1
		}
		id += s * s * (3*rx ^ ry)
		x &= s - 1
		y &= s - 1
		if ry == 0 {
			if rx == 1 {
				x, y = s-1-x, s-1-y
			}
			x, y = y, x
		}
	}
	return id
}
