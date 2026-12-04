package protokoll

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"time"
)

// Zählung aus den Postfix-Zustellzeilen (SPEC.md 15.4). Angenommen heißt
// abschließend über LMTP in ein Postfach zugestellt, versendet heißt
// abschließend von einer Gegenstelle angenommen. Beides wird hier nur im RAM
// zu Summen je Adresse verdichtet und an den Maildienst übergeben, der nur
// Summen bekannter Aliase speichert. Postfix schreibt status=sent je
// Empfänger genau einmal; Wiederholungsversuche erhöhen nichts doppelt. Eine
// Nachricht zählt für ihren Absender einmal als versendet.

// Grenzen des flüchtigen Zustands.
const (
	maxWarteschlange = 10000
	qidAlter         = 2 * time.Hour
	maxSummen        = 5000
)

type qEintrag struct {
	von      string
	gezaehlt bool
	zeit     time.Time
}

// Zustellzaehler verdichtet Zustellzeilen.
type Zustellzaehler struct {
	mu       sync.Mutex
	absender map[string]*qEintrag
	ein, aus map[string]int64
}

// Summen sind die seit dem letzten Abholen gezählten Zustellungen.
type Summen struct {
	Ein map[string]int64 `json:"ein"`
	Aus map[string]int64 `json:"aus"`
}

// feld liest den Wert von „name=<…>“ (ohne spitze Klammern).
func feld(msg []byte, name string) (string, bool) {
	i := bytes.Index(msg, []byte(name+"=<"))
	if i < 0 || (i > 0 && msg[i-1] != ' ') {
		return "", false
	}
	rest := msg[i+len(name)+2:]
	j := bytes.IndexByte(rest, '>')
	if j < 0 || j > 320 {
		return "", false
	}
	return strings.ToLower(string(rest[:j])), true
}

// queueID liest die Kennung vor dem ersten Doppelpunkt.
func queueID(msg []byte) (string, []byte, bool) {
	i := bytes.Index(msg, []byte(": "))
	if i < 5 || i > 32 {
		return "", nil, false
	}
	for _, c := range msg[:i] {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return "", nil, false
		}
	}
	return string(msg[:i]), msg[i+2:], true
}

// Zeile wertet eine Postfix-Zeile aus; kennung ist z. B. „postfix/lmtp“.
func (z *Zustellzaehler) Zeile(kennung string, nachr []byte, now time.Time) {
	qid, rest, ok := queueID(nachr)
	if !ok {
		return
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.absender == nil {
		z.absender, z.ein, z.aus = map[string]*qEintrag{}, map[string]int64{}, map[string]int64{}
	}
	switch kennung {
	case "postfix/qmgr":
		if bytes.Equal(rest, []byte("removed")) {
			delete(z.absender, qid)
			return
		}
		von, ok := feld(rest, "from")
		if !ok || von == "" {
			return
		}
		if e, ok := z.absender[qid]; ok {
			e.zeit = now
			return
		}
		z.aufraeumen(now)
		if len(z.absender) < maxWarteschlange {
			z.absender[qid] = &qEintrag{von: von, zeit: now}
		}
	case "postfix/lmtp", "postfix/smtp":
		if !bytes.Contains(rest, []byte(" status=sent ")) {
			return
		}
		if kennung == "postfix/lmtp" {
			an, ok := feld(rest, "orig_to")
			if !ok {
				an, ok = feld(rest, "to")
			}
			if ok && an != "" && (len(z.ein) < maxSummen || z.ein[an] > 0) {
				z.ein[an]++
			}
		}
		if e, ok := z.absender[qid]; ok && !e.gezaehlt {
			e.gezaehlt = true
			if len(z.aus) < maxSummen || z.aus[e.von] > 0 {
				z.aus[e.von]++
			}
		}
	}
}

func (z *Zustellzaehler) aufraeumen(now time.Time) {
	if len(z.absender) < maxWarteschlange/2 {
		return
	}
	for k, e := range z.absender {
		if now.Sub(e.zeit) > qidAlter {
			delete(z.absender, k)
		}
	}
}

// Abholen liefert die Summen und setzt sie zurück.
func (z *Zustellzaehler) Abholen() (Summen, bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	s := Summen{Ein: z.ein, Aus: z.aus}
	leer := len(z.ein) == 0 && len(z.aus) == 0
	z.ein, z.aus = map[string]int64{}, map[string]int64{}
	return s, !leer
}

// Zurueckgeben addiert nicht übergebene Summen wieder (Maildienst nicht
// erreichbar); die Grenzen gelten weiter.
func (z *Zustellzaehler) Zurueckgeben(s Summen) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.ein == nil {
		z.ein, z.aus = map[string]int64{}, map[string]int64{}
	}
	for k, n := range s.Ein {
		if len(z.ein) < maxSummen || z.ein[k] > 0 {
			z.ein[k] += n
		}
	}
	for k, n := range s.Aus {
		if len(z.aus) < maxSummen || z.aus[k] > 0 {
			z.aus[k] += n
		}
	}
}

// Weitergeben übergibt die Summen regelmäßig, bis ctx endet. Scheitert die
// Übergabe, bleiben die Summen (begrenzt) für den nächsten Versuch.
func (z *Zustellzaehler) Weitergeben(ctx context.Context, takt time.Duration, ziel func(context.Context, Summen) error) {
	t := time.NewTicker(takt)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s, ok := z.Abholen()
		if !ok {
			continue
		}
		teile := s.Teile(MaxTeil)
		for i, t := range teile {
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ziel(c, t)
			cancel()
			if err != nil {
				for _, r := range teile[i:] {
					z.Zurueckgeben(r)
				}
				break
			}
		}
	}
}

// MaxTeil begrenzt die Adressbytes je Übergabe (lokaler Socket: 8 KiB je
// Anfrage einschließlich JSON-Rahmen).
const MaxTeil = 5000

// Teile zerlegt die Summen in Stücke mit höchstens max Adressbytes.
func (s Summen) Teile(max int) []Summen {
	var out []Summen
	cur, groesse := Summen{Ein: map[string]int64{}, Aus: map[string]int64{}}, 0
	add := func(m map[string]int64, ein bool) {
		for k, n := range m {
			if groesse+len(k)+24 > max && groesse > 0 {
				out = append(out, cur)
				cur, groesse = Summen{Ein: map[string]int64{}, Aus: map[string]int64{}}, 0
			}
			if ein {
				cur.Ein[k] = n
			} else {
				cur.Aus[k] = n
			}
			groesse += len(k) + 24
		}
	}
	add(s.Ein, true)
	add(s.Aus, false)
	if groesse > 0 {
		out = append(out, cur)
	}
	return out
}
