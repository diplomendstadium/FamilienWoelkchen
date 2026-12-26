package sicherung

// Vollbackup als Stream (SPEC.md 17.2) und gestreamtes Lesen (SPEC.md 17.5).
//
// Format 2 erweitert Format 1 um große Einträge: Dateibäume wie die
// Nextcloud-Dateien oder die Postfächer liegen als inneres tar in je einem
// Eintrag, der beim Schreiben direkt aus dem Dateisystem erzeugt wird. Ihr
// Manifesteintrag hat die genaue Größe, aber keine Prüfsumme (die wäre erst
// nach dem Stream bekannt); ihre Integrität sichert age (authentifizierte
// Verschlüsselung, ein abgeschnittener Stream fällt am fehlenden letzten
// Block auf). Kleine Einträge tragen weiter SHA-256 im Manifest.
//
// Die Größe des ganzen verschlüsselten Archivs steht vor dem ersten Byte
// fest: Ein Probelauf schreibt statt der Dateiinhalte Nullen gleicher Länge
// in einen Zähler. Ändert sich eine Datei zwischen Probelauf und Stream
// (das verhindern die Schreibsperren), bricht der Stream ab, statt ein
// falsches Archiv zu liefern.
//
// Beim Lesen werden große Einträge sofort geprüft und neben dem Bestand
// bereitgestellt; ersetzt wird erst, wenn das ganze Archiv geprüft ist.

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"filippo.io/age"
	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// FormatVoll ist die Formatversion von Archiven mit großen Einträgen.
const FormatVoll = "familienwoelkchen-sicherung/2"

// MaxGross begrenzt einen großen Eintrag (Dateien, Postfächer) eines
// Vollbackups. Der Wert liegt weit über jeder unterstützten Platte und hält
// Summen sicher unter dem Zahlenbereich (Audit v2.3, M-7).
const MaxGross = 1 << 44 // 16 TiB

// PlatzReserve bleibt beim Bereitstellen auf dem Zieldateisystem frei.
const PlatzReserve = 256 << 20

// Quelle ist eine große Datei einer Komponente, die erst beim Schreiben
// entsteht.
type Quelle struct {
	Name string
	// Schreiben schreibt den Inhalt nach w; mit trocken stehen Nullen statt
	// der Dateiinhalte (gleiche Länge, für die Größenbestimmung).
	Schreiben func(w io.Writer, trocken bool) error
}

// StromAdapter ist ein Adapter mit großen Dateibäumen.
type StromAdapter interface {
	Adapter
	// Gross meldet die großen Dateien der Komponente.
	Gross(datei string) bool
	// StromSichern sperrt Schreibzugriffe und liefert einen konsistenten
	// Stand. freigeben hebt die Sperren auf; es ist nie nil und muss immer
	// aufgerufen werden, auch nach einem Fehler.
	StromSichern(ctx context.Context) (klein []Datei, gross []Quelle, freigeben func(), err error)
	// BereitDir ist ein Verzeichnis im Dateisystem, in dem eine große Datei
	// bereitgestellt wird (für die Platzprüfung).
	BereitDir(datei string) string
	// Bereitstellen liest eine große Datei vollständig und prüft sie; ohne
	// nurPruefen entpackt es sie neben den Bestand, ohne ihn zu ändern.
	Bereitstellen(ctx context.Context, datei string, r io.Reader, nurPruefen bool) error
	// PruefenKlein prüft die kleinen Dateien.
	PruefenKlein(k Komponente, klein map[string][]byte) error
	// WiederherstellenBereit ersetzt den Bestand durch die kleinen Dateien
	// und das Bereitgestellte.
	WiederherstellenBereit(ctx context.Context, klein map[string][]byte) error
	// Verwerfen entfernt Bereitgestelltes.
	Verwerfen()
}

// zaehler zählt geschriebene Bytes.
type zaehler struct{ n int64 }

func (z *zaehler) Write(b []byte) (int, error) { z.n += int64(len(b)); return len(b), nil }

// genau lässt höchstens rest Bytes durch und zählt sie.
type genau struct {
	w    io.Writer
	rest int64
}

var errVeraendert = errors.New("SICHERUNG_VERAENDERT: Daten haben sich während des Vollbackups verändert")

func (g *genau) Write(b []byte) (int, error) {
	if int64(len(b)) > g.rest {
		return 0, errVeraendert
	}
	n, err := g.w.Write(b)
	g.rest -= int64(n)
	return n, err
}

// Strom ist ein vorbereitetes Vollbackup mit bekannter Länge.
type Strom struct {
	// Laenge ist die genaue Größe der verschlüsselten Ausgabe.
	Laenge   int64
	empf     *age.X25519Recipient
	m        Manifest
	manifest []byte
	klein    map[string][]Datei
	gross    map[string][]Quelle
}

func kopf(name string, size int64) *tar.Header {
	return &tar.Header{Name: name, Mode: 0o600, Size: size, Typeflag: tar.TypeReg, ModTime: time.Unix(0, 0), Format: tar.FormatPAX}
}

// kopfLaenge ist die Länge des tar-Kopfs eines Eintrags.
func kopfLaenge(h *tar.Header) (int64, error) {
	var z zaehler
	if err := tar.NewWriter(&z).WriteHeader(h); err != nil {
		return 0, err
	}
	return z.n, nil
}

// AgeLaenge ist die Größe der age-Ausgabe für l Bytes Klartext: Kopf,
// 16 Byte Nonce, je angefangene 64 KiB ein Block mit 16 Byte Tag
// (mindestens ein Block).
func AgeLaenge(empf *age.X25519Recipient, l int64) (int64, error) {
	var z zaehler
	w, err := age.Encrypt(&z, empf)
	if err != nil {
		return 0, err
	}
	if err := w.Close(); err != nil {
		return 0, err
	}
	kopf := z.n - 16 - 16
	bloecke := (l + 64<<10 - 1) / (64 << 10)
	if bloecke == 0 {
		bloecke = 1
	}
	return kopf + 16 + l + 16*bloecke, nil
}

// VorbereitenStrom bestimmt Manifest und genaue Länge eines Vollbackups. Die
// Komponenten stehen in m.Komponenten; jede hat kleine und große Dateien.
func VorbereitenStrom(empf *age.X25519Recipient, m Manifest, klein map[string][]Datei, gross map[string][]Quelle) (*Strom, error) {
	m.Format, m.Art = FormatVoll, "voll"
	s := &Strom{empf: empf, klein: klein, gross: gross}
	var tarLaenge int64
	eintrag := func(name string, size int64) error {
		k, err := kopfLaenge(kopf(name, size))
		if err != nil {
			return err
		}
		tarLaenge += k + (size+511)/512*512
		return nil
	}
	bekannt := map[string]bool{}
	for i := range m.Komponenten {
		k := &m.Komponenten[i]
		if !komponenteRe.MatchString(k.Name) || bekannt[k.Name] {
			return nil, fmt.Errorf("Komponentenname %q ungültig", k.Name)
		}
		bekannt[k.Name] = true
		k.Dateien = nil
		namen := map[string]bool{}
		for _, d := range klein[k.Name] {
			if !dateiRe.MatchString(d.Name) || namen[d.Name] {
				return nil, fmt.Errorf("Dateiname %q ungültig", d.Name)
			}
			namen[d.Name] = true
			h := sha256.Sum256(d.Daten)
			k.Dateien = append(k.Dateien, DateiEintrag{d.Name, int64(len(d.Daten)), hex.EncodeToString(h[:])})
			if err := eintrag(Pfad(k.Name, d.Name), int64(len(d.Daten))); err != nil {
				return nil, err
			}
		}
		for _, q := range gross[k.Name] {
			if !dateiRe.MatchString(q.Name) || namen[q.Name] {
				return nil, fmt.Errorf("Dateiname %q ungültig", q.Name)
			}
			namen[q.Name] = true
			var z zaehler
			if err := q.Schreiben(&z, true); err != nil {
				return nil, err
			}
			k.Dateien = append(k.Dateien, DateiEintrag{Name: q.Name, Groesse: z.n})
			if err := eintrag(Pfad(k.Name, q.Name), z.n); err != nil {
				return nil, err
			}
		}
	}
	for n := range klein {
		if !bekannt[n] {
			return nil, fmt.Errorf("Komponente %q fehlt im Manifest", n)
		}
	}
	for n := range gross {
		if !bekannt[n] {
			return nil, fmt.Errorf("Komponente %q fehlt im Manifest", n)
		}
	}
	mb, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return nil, err
	}
	if err := eintrag(ManifestName, int64(len(mb))); err != nil {
		return nil, err
	}
	tarLaenge += 1024 // Endmarke
	s.m, s.manifest = m, mb
	if s.Laenge, err = AgeLaenge(empf, tarLaenge); err != nil {
		return nil, err
	}
	return s, nil
}

// Manifest ist das Manifest des vorbereiteten Stroms.
func (s *Strom) Manifest() Manifest { return s.m }

// Schreiben verschlüsselt das Vollbackup nach w. Es schreibt genau Laenge
// Bytes oder bricht mit einem Fehler ab; dann fehlt der letzte age-Block und
// das Archiv ist als unvollständig erkennbar.
func (s *Strom) Schreiben(w io.Writer) error {
	enc, err := age.Encrypt(w, s.empf)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(enc)
	add := func(name string, b []byte) error {
		if err := tw.WriteHeader(kopf(name, int64(len(b)))); err != nil {
			return err
		}
		_, err := tw.Write(b)
		return err
	}
	if err := add(ManifestName, s.manifest); err != nil {
		return err
	}
	for _, k := range s.m.Komponenten {
		for _, d := range s.klein[k.Name] {
			if err := add(Pfad(k.Name, d.Name), d.Daten); err != nil {
				return err
			}
		}
		for _, q := range s.gross[k.Name] {
			var size int64 = -1
			for _, d := range k.Dateien {
				if d.Name == q.Name {
					size = d.Groesse
				}
			}
			if err := tw.WriteHeader(kopf(Pfad(k.Name, q.Name), size)); err != nil {
				return err
			}
			g := &genau{w: tw, rest: size}
			if err := q.Schreiben(g, false); err != nil {
				return err
			}
			if g.rest != 0 {
				return errVeraendert
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return enc.Close()
}

// PlatzFrei liefert den für root verfügbaren Platz im Dateisystem von dir.
func PlatzFrei(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// Leser liest ein Archiv (Format 1 oder 2) als Strom.
type Leser struct {
	Adapter map[string]Adapter
	// Manifest prüft das Manifest, bevor etwas bereitgestellt wird
	// (Versionen, unterstützte Komponenten); nil: nicht prüfen.
	Manifest func(Manifest) error
	// NurPruefen prüft alles, ohne etwas bereitzustellen.
	NurPruefen bool
	// Frei liefert den freien Platz (Standard PlatzFrei).
	Frei func(dir string) (int64, error)
}

// ErrPlatz meldet zu wenig freien Platz zum Bereitstellen.
var ErrPlatz = errors.New("SICHERUNG_PLATZ: zu wenig freier Platz zum Wiederherstellen")

// Lesen entschlüsselt und prüft ein Archiv. Kleine Dateien liegen danach im
// Inhalt; große sind bei Stromadaptern bereitgestellt (ohne NurPruefen).
// Schlägt etwas fehl, wird alles Bereitgestellte verworfen und nichts am
// Bestand geändert. Nach Erfolg ruft der Aufrufer für jede Komponente
// WiederherstellenBereit oder Verwerfen auf.
func (l Leser) Lesen(ctx context.Context, r io.Reader, schluessel *age.X25519Identity) (in *Inhalt, err error) {
	dec, err := age.Decrypt(r, schluessel)
	if err != nil {
		return nil, ErrSchluessel
	}
	frei := l.Frei
	if frei == nil {
		frei = PlatzFrei
	}
	tr := tar.NewReader(dec)
	in = &Inhalt{Dateien: map[string]map[string][]byte{}}
	var bereit []StromAdapter
	defer func() {
		if err != nil {
			for _, a := range bereit {
				a.Verwerfen()
			}
			in = nil
		}
	}()
	h, err := tr.Next()
	if err != nil || h.Name != ManifestName || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > 1<<20 {
		return nil, ErrFormat
	}
	mb, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
	if err != nil || int64(len(mb)) != h.Size {
		return nil, ErrFormat
	}
	d := json.NewDecoder(bytes.NewReader(mb))
	d.DisallowUnknownFields()
	if err := d.Decode(&in.Manifest); err != nil {
		return nil, ErrFormat
	}
	m := in.Manifest
	if m.Format != Format && m.Format != FormatVoll {
		return nil, ErrVersion
	}
	if _, err := version.Parse(m.Programmversion); err != nil {
		return nil, ErrVersion
	}
	// Erwartete Einträge aus dem Manifest.
	erwartet := map[string]DateiEintrag{}
	for _, k := range m.Komponenten {
		if !komponenteRe.MatchString(k.Name) {
			return nil, ErrFormat
		}
		for _, f := range k.Dateien {
			p := Pfad(k.Name, f.Name)
			if !dateiRe.MatchString(f.Name) || f.Groesse < 0 {
				return nil, ErrFormat
			}
			if _, dup := erwartet[p]; dup {
				return nil, ErrFormat
			}
			if f.SHA256 == "" && m.Format != FormatVoll {
				return nil, ErrFormat
			}
			erwartet[p] = f
		}
	}
	if len(erwartet) > MaxEintraege {
		return nil, ErrGroesse
	}
	if l.Manifest != nil {
		if err := l.Manifest(m); err != nil {
			return nil, err
		}
	}
	// Größen aus dem Manifest prüfen, bevor etwas gelesen wird. Kleine Einträge
	// liegen im Arbeitsspeicher.
	maxKlein := int64(MaxEntpackt)
	if m.Format != FormatVoll {
		maxKlein = MaxKleinesArchiv
	}
	var summeKlein int64
	gross := map[string]int64{} // je Ablageordner
	for _, k := range m.Komponenten {
		sa, strom := l.Adapter[k.Name].(StromAdapter)
		for _, f := range k.Dateien {
			if strom && sa.Gross(f.Name) {
				if f.Groesse > MaxGross {
					return nil, ErrGroesse
				}
				gross[sa.BereitDir(f.Name)] += f.Groesse
				continue
			}
			if f.Groesse > MaxDatei {
				return nil, ErrGroesse
			}
			if summeKlein += f.Groesse; summeKlein > maxKlein {
				return nil, ErrGroesse
			}
		}
	}
	if !l.NurPruefen {
		for dir, n := range gross {
			if f, err := frei(dir); err != nil || f-PlatzReserve < n {
				return nil, ErrPlatz
			}
		}
	}
	gesehen := map[string]bool{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrFormat
		}
		if h.Typeflag != tar.TypeReg {
			return nil, ErrPfad
		}
		k, datei, ok := strings.Cut(h.Name, "/")
		if !ok || !komponenteRe.MatchString(k) || !dateiRe.MatchString(datei) {
			return nil, ErrPfad
		}
		e, ok := erwartet[h.Name]
		if !ok || gesehen[h.Name] || h.Size != e.Groesse {
			return nil, ErrInhalt
		}
		gesehen[h.Name] = true
		sa, strom := l.Adapter[k].(StromAdapter)
		if strom && sa.Gross(datei) {
			if !l.NurPruefen {
				if f, err := frei(sa.BereitDir(datei)); err != nil || f-PlatzReserve < h.Size {
					return nil, ErrPlatz
				}
				bereit = append(bereit, sa)
			}
			sum := sha256.New()
			rd := io.TeeReader(tr, sum)
			if err := sa.Bereitstellen(ctx, datei, rd, l.NurPruefen); err != nil {
				return nil, err
			}
			// Rest des Eintrags (Auffüllung des inneren Archivs) muss leer sein.
			rest, err := io.ReadAll(rd)
			if err != nil || len(bytes.Trim(rest, "\x00")) != 0 {
				return nil, ErrInhalt
			}
			if e.SHA256 != "" && hex.EncodeToString(sum.Sum(nil)) != e.SHA256 {
				return nil, ErrInhalt
			}
			continue
		}
		if e.SHA256 == "" || h.Size > MaxDatei {
			return nil, ErrGroesse
		}
		b, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if err != nil || int64(len(b)) != h.Size {
			return nil, ErrFormat
		}
		s := sha256.Sum256(b)
		if hex.EncodeToString(s[:]) != e.SHA256 {
			return nil, ErrInhalt
		}
		if in.Dateien[k] == nil {
			in.Dateien[k] = map[string][]byte{}
		}
		in.Dateien[k][datei] = b
	}
	// age prüft beim Lesen bis EOF den letzten Block; ohne ihn ist der
	// Stream abgeschnitten.
	if _, err := io.Copy(io.Discard, dec); err != nil {
		return nil, ErrInhalt
	}
	if len(gesehen) != len(erwartet) {
		return nil, ErrInhalt
	}
	for _, k := range m.Komponenten {
		a, ok := l.Adapter[k.Name]
		if !ok {
			return nil, fmt.Errorf("%w: Komponente %q wird von dieser Version nicht unterstützt", ErrVersion, k.Name)
		}
		switch x := a.(type) {
		case StromAdapter:
			err = x.PruefenKlein(k, in.Dateien[k.Name])
		case KleinAdapter:
			err = x.Pruefen(k, in.Dateien[k.Name])
		default:
			err = ErrVersion
		}
		if err != nil {
			return nil, err
		}
	}
	return in, nil
}

// PruefeManifest prüft Versionsgrenzen und unterstützte Komponenten
// (SPEC.md 17.5), bevor etwas gelesen oder bereitgestellt wird.
func PruefeManifest(m Manifest, adapter map[string]Adapter, installiert, minimum string, vergleiche func(a, b string) int) error {
	// Älteren Sicherungen fehlt die höchste Freigabe; dann zählt die
	// Programmversion allein.
	for _, v := range []string{m.HoechsteFreigabe, m.Programmversion} {
		if v != "" && vergleiche(installiert, v) < 0 {
			return fmt.Errorf("%w: Die Sicherung stammt von %s; zuerst auf mindestens diese Version aktualisieren", ErrVersion, v)
		}
	}
	if m.Programmversion == "" || minimum == "" || vergleiche(m.Programmversion, minimum) < 0 {
		return fmt.Errorf("%w: Diese Version stellt Sicherungen erst ab %s wieder her", ErrVersion, minimum)
	}
	if len(m.Komponenten) == 0 {
		return ErrInhalt
	}
	for _, k := range m.Komponenten {
		a, ok := adapter[k.Name]
		if !ok {
			return fmt.Errorf("%w: Komponente %q wird von dieser Version nicht unterstützt", ErrVersion, k.Name)
		}
		if k.Schema != a.Schema() {
			return ErrVersion
		}
	}
	return nil
}
