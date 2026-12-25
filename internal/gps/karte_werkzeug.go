package gps

// Zugriffe für das Kartenwerkzeug des Herausgebers (tools/karte/verkleinern).

import (
	"encoding/binary"
	"errors"
)

// ErsteKachel ist die Nummer der ersten Kachel einer Zoomstufe.
func ErsteKachel(z int) uint64 { return kachelID(z, 0, 0) }

// Alle ruft f für jede Kachel in der Reihenfolge ihrer Nummern auf.
func (k *Karte) Alle(f func(id uint64, run uint32, b []byte) error) error {
	var gehe func(l []pmEintrag, tiefe int) error
	gehe = func(l []pmEintrag, tiefe int) error {
		for _, e := range l {
			if e.run == 0 {
				b, err := k.blatt(e)
				if err != nil || tiefe > 3 {
					return errors.Join(err, errKarte)
				}
				if err := gehe(b, tiefe+1); err != nil {
					return err
				}
				continue
			}
			b := make([]byte, e.laenge)
			if _, err := k.r.ReadAt(b, int64(k.datenOff+e.offset)); err != nil {
				return errKarte
			}
			if err := f(e.id, e.run, b); err != nil {
				return err
			}
		}
		return nil
	}
	return gehe(k.wurzel, 0)
}

// KopfFuer liefert den Kopf dieser Karte mit neuen Längen; auf ihn folgen
// Wurzelverzeichnis, Metadaten, Blattverzeichnisse und Kacheln.
func (k *Karte) KopfFuer(wurzel, metadaten, blaetter int, daten, adressiert, eintraege, inhalte uint64) ([]byte, error) {
	h := make([]byte, pmKopf)
	if _, err := k.r.ReadAt(h, 0); err != nil {
		return nil, errKarte
	}
	p := uint64(pmKopf)
	for i, l := range []uint64{uint64(wurzel), uint64(metadaten), uint64(blaetter), daten} {
		binary.LittleEndian.PutUint64(h[8+16*i:], p)
		binary.LittleEndian.PutUint64(h[16+16*i:], l)
		p += l
	}
	for i, n := range []uint64{adressiert, eintraege, inhalte} {
		binary.LittleEndian.PutUint64(h[72+8*i:], n)
	}
	h[96] = 0 // Reihenfolge der Daten nicht zugesichert
	return h, nil
}
