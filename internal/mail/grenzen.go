package mail

import (
	"context"
	"sync"
	"time"
)

// Grenzen im laufenden Betrieb (SPEC.md 15.4, 16.4): Ereignisse für
// erreichte Alias-, Versand- und Kontingentgrenzen sowie das Gesamtbudget
// der Warteschlange. Ist es erschöpft, lehnen beide Milter neue Mails
// vorübergehend ab, statt sie anzunehmen und später zu verlieren.

// Takte der Überwachung.
const (
	WarteschlangeTakt = 2 * time.Minute
	KontingentTakt    = time.Hour
	KontingentStart   = 3 * time.Minute
	meldeAbstand      = 10 * time.Minute
	kontingentWarnung = 90 // Prozent
)

type melder struct {
	mu      sync.Mutex
	letztes map[string]time.Time
}

// melden gibt einen Ereigniscode höchstens alle 10 Minuten an den Broker.
func (d *Dienst) melden(code string) {
	d.meld.mu.Lock()
	if d.meld.letztes == nil {
		d.meld.letztes = map[string]time.Time{}
	}
	if t, ok := d.meld.letztes[code]; ok && time.Since(t) < meldeAbstand {
		d.meld.mu.Unlock()
		return
	}
	d.meld.letztes[code] = time.Now()
	d.meld.mu.Unlock()
	d.ereignis(code)
}

// ereignis gibt einen Ereigniscode ungedrosselt an den Broker (Anlage,
// Ablauf und Löschung von Testadressen-Blöcken).
func (d *Dienst) ereignis(code string) {
	broker := d.Broker
	if broker == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := broker(ctx, "ereignis.melden", map[string]string{"code": code}, nil); err != nil {
			d.Logf("Ereignis %s nicht gemeldet: %v", code, err)
		}
	}()
}

// WarteschlangePruefen misst die Warteschlange und setzt die Sperre.
// Warteschlange ist die letzte Messung der Postfix-Warteschlange (SPEC.md
// 18: Status je Komponente).
type Warteschlange struct {
	Bytes    int64 `json:"bytes"`
	Mails    int64 `json:"mails"`
	Gemessen int64 `json:"gemessen,omitempty"`
}

func (d *Dienst) WarteschlangePruefen(ctx context.Context) {
	if d.Broker == nil {
		return
	}
	var b Warteschlange
	if err := d.Broker(ctx, "mail.warteschlange", struct{}{}, &b); err != nil {
		// Ohne Messung bleibt der letzte Zustand; Postfix' eigene Grenzen
		// (queue_minfree) greifen weiter.
		d.Logf("Warteschlange nicht gemessen: %v", err)
		return
	}
	b.Gemessen = d.S.jetzt()
	d.schlange.Store(&b)
	voll := b.Bytes >= QueueBudget
	if voll && !d.voll.Load() {
		d.Logf("Warteschlange voll (%d MiB): neue Mails werden vorübergehend abgelehnt", b.Bytes>>20)
	}
	d.voll.Store(voll)
	if voll {
		d.melden("MAIL_WARTESCHLANGE")
	}
}

// KontingentePruefen meldet Postfächer über 90 Prozent Belegung an den
// Betreiber und verschickt fällige Warnmails an die Postfächer selbst.
func (d *Dienst) KontingentePruefen(ctx context.Context) {
	ps, err := d.S.Postfaecher(ctx)
	if err != nil || len(ps) == 0 {
		return
	}
	as := make([]PostfachAnsicht, len(ps))
	for i, p := range ps {
		as[i] = postfachAnsicht(p)
	}
	d.belegung(ctx, as)
	for _, a := range as {
		if a.BelegungBekannt && a.Kontingent > 0 && a.Belegt*100 >= a.Kontingent*kontingentWarnung {
			d.melden("MAIL_KONTINGENT")
			break
		}
	}
	d.PostfachWarnungen(ctx, ps, as)
}
