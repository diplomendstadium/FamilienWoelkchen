// Package progress zeigt lange Vorgänge im Terminal an (SPEC.md Abschnitt 9.6).
//
// Die Animation bewegt sich nur, wenn der ausführende Job ein Lebenszeichen
// (Fortschritt oder Heartbeat) meldet; ein bloßer Anzeigetimer allein bewegt sie
// nicht. Bleibt das Lebenszeichen aus, steht die Animation still und die Anzeige
// meldet das sichtbar. Prozentwerte laufen nie rückwärts und erreichen 100 % erst
// nach erfolgreichem Abschluss. Eine Restzeit erscheint nur mit belastbarer
// Grundlage (gemessene Schrittdauern oder gemessene Rate) und ist als Schätzung
// gekennzeichnet; sonst steht „Restzeit unbekannt“.
//
// Ohne interaktives Terminal schreibt die Anzeige stattdessen strukturierte
// Statusereignisse (eine JSON-Zeile je Ereignis) ohne Animation und ohne
// Zeilenüberschreibung.
package progress

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Step beschreibt einen Schritt des Gesamtvorgangs.
type Step struct {
	Name string
	// Expected ist die gemessene typische Dauer (0 = keine belastbare Grundlage).
	Expected time.Duration
	// Max ist die dokumentierte erwartete Höchstdauer; danach erscheint
	// „dauert länger als erwartet“ (0 = keine Angabe).
	Max time.Duration
	// WaitHint erklärt, ob Abwarten bei Überschreitung sinnvoll ist.
	WaitHint string
}

// Display ist die Anzeige eines Vorgangs.
type Display struct {
	mu       sync.Mutex
	out      io.Writer
	title    string
	steps    []Step
	tty      bool
	ascii    bool
	width    int
	start    time.Time
	cur      int // 0-basiert, -1 vor dem ersten Schritt
	curStart time.Time
	sub      subProgress
	activity string
	lastBeat time.Time
	frame    int
	shownPct float64
	stale    bool
	slowShow bool
	done     bool
	paused   bool
	stop     chan struct{}
	stopped  chan struct{}
	now      func() time.Time
	// StaleAfter ist die Frist ohne Lebenszeichen bis zum Hinweis.
	StaleAfter time.Duration
}

type subProgress struct {
	done, total int64
	unit        string
	since       time.Time
	startDone   int64
}

// Options steuert die Ausgabeart.
type Options struct {
	// Out ist das Ziel; Standard os.Stdout.
	Out io.Writer
	// ForceNonInteractive erzwingt strukturierte Ereignisse.
	ForceNonInteractive bool
}

// New erzeugt eine Anzeige für die angegebenen Schritte.
func New(title string, steps []Step, opt Options) *Display {
	out := opt.Out
	if out == nil {
		out = os.Stdout
	}
	d := &Display{
		out: out, title: title, steps: steps, cur: -1,
		now: time.Now, StaleAfter: 15 * time.Second,
		stop: make(chan struct{}), stopped: make(chan struct{}),
	}
	if f, ok := out.(*os.File); ok && !opt.ForceNonInteractive && isTerminal(f) {
		d.tty = true
		d.width = termWidth(f)
	}
	d.ascii = !utf8Capable()
	return d
}

// Interactive meldet, ob eine Terminalanzeige läuft.
func (d *Display) Interactive() bool { return d.tty }

// Start beginnt die Anzeige.
func (d *Display) Start() {
	d.mu.Lock()
	d.start = d.now()
	d.lastBeat = d.start
	d.mu.Unlock()
	if d.tty {
		go d.loop()
	} else {
		close(d.stopped)
	}
	d.event(map[string]any{"ereignis": "start", "vorgang": d.title, "schritte": len(d.steps)})
}

// Begin startet Schritt i (0-basiert).
func (d *Display) Begin(i int, activity string) {
	d.mu.Lock()
	if i < d.cur {
		i = d.cur // nie rückwärts
	}
	d.cur = i
	d.curStart = d.now()
	d.lastBeat = d.curStart
	d.sub = subProgress{}
	d.activity = activity
	d.stale, d.slowShow = false, false
	d.frame++
	name := d.steps[i].Name
	d.mu.Unlock()
	d.event(map[string]any{"ereignis": "schritt", "nr": i + 1, "von": len(d.steps), "name": name, "taetigkeit": activity})
	d.redraw()
}

// Activity setzt die verständlich benannte aktuelle Tätigkeit und gilt als Lebenszeichen.
func (d *Display) Activity(s string) {
	d.mu.Lock()
	d.activity = s
	d.beatLocked()
	d.mu.Unlock()
	d.event(map[string]any{"ereignis": "taetigkeit", "taetigkeit": s})
	d.redraw()
}

// Sub meldet messbaren Teilfortschritt innerhalb des Schritts.
func (d *Display) Sub(done, total int64, unit string) {
	d.mu.Lock()
	if d.sub.unit != unit || d.sub.total != total {
		d.sub = subProgress{unit: unit, total: total, since: d.now(), startDone: done}
	}
	if done > d.sub.done {
		d.sub.done = done
	}
	d.beatLocked()
	d.mu.Unlock()
	d.redraw()
}

// Heartbeat ist ein Lebenszeichen ohne messbaren Fortschritt.
func (d *Display) Heartbeat() {
	d.mu.Lock()
	d.beatLocked()
	d.mu.Unlock()
}

func (d *Display) beatLocked() {
	d.lastBeat = d.now()
	d.frame++
	if d.stale {
		d.stale = false
	}
}

// Println gibt eine Meldung aus, die nicht von der Anzeige überschrieben wird.
func (d *Display) Println(s string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tty {
		fmt.Fprint(d.out, "\r\033[2K")
		fmt.Fprintln(d.out, s)
		d.drawLocked()
		return
	}
	d.eventLocked(map[string]any{"ereignis": "meldung", "text": s})
}

// Pause hält die Terminalanzeige an, damit ein Dialog (etwa die einmalige
// Ausgabe von Zugangsdaten) ungestört im Terminal steht. Resume setzt fort.
func (d *Display) Pause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tty && !d.paused {
		d.paused = true
		fmt.Fprint(d.out, "\r\033[2K")
	}
}

// Resume setzt die angehaltene Anzeige fort.
func (d *Display) Resume() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.paused {
		d.paused = false
		d.lastBeat = d.now()
		d.drawLocked()
	}
}

// Finish beendet die Anzeige mit Ergebnis und Gesamtdauer.
func (d *Display) Finish(ok bool, summary string) {
	d.mu.Lock()
	if d.done {
		d.mu.Unlock()
		return
	}
	d.done = true
	if ok {
		d.shownPct = 100
	}
	d.mu.Unlock()
	if d.tty {
		close(d.stop)
		<-d.stopped
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	total := d.now().Sub(d.start)
	if d.tty {
		fmt.Fprint(d.out, "\r\033[2K")
		if ok {
			d.drawFinalLocked()
		}
		fmt.Fprintf(d.out, "%s nach %s: %s\n", resultWord(ok), formatDur(total), summary)
		return
	}
	d.eventLocked(map[string]any{"ereignis": "ende", "erfolg": ok, "dauer_s": int(total.Seconds()), "zusammenfassung": summary})
}

func resultWord(ok bool) string {
	if ok {
		return "Erfolgreich abgeschlossen"
	}
	return "Abgebrochen"
}

func (d *Display) loop() {
	defer close(d.stopped)
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
			d.redraw()
		}
	}
}

func (d *Display) redraw() {
	if !d.tty {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done || d.paused {
		return
	}
	fmt.Fprint(d.out, "\r\033[2K")
	d.drawLocked()
}

// drawLocked zeichnet die Statuszeile(n). Zusatzhinweise (keine Rückmeldung,
// dauert länger) erscheinen als eigene Zeile über der Statuszeile, damit sie in
// schmalen Terminals nicht abgeschnitten werden.
func (d *Display) drawLocked() {
	if d.cur < 0 {
		return
	}
	now := d.now()
	step := d.steps[d.cur]
	sinceBeat := now.Sub(d.lastBeat)
	if sinceBeat >= d.StaleAfter && !d.stale {
		d.stale = true
		fmt.Fprintf(d.out, "%s Keine Rückmeldung seit %s im Schritt %d von %d (%s), verstrichen insgesamt %s. "+
			"Der Vorgang wird nicht abgebrochen. Abhilfe: einige Minuten abwarten; kommt weiter keine Rückmeldung, "+
			"mit Strg+C abbrechen und den Aufruf wiederholen – er setzt an der unterbrochenen Stelle fort.\n",
			d.mark("!"), formatDur(sinceBeat), d.cur+1, len(d.steps), step.Name, formatDur(now.Sub(d.start)))
	}
	if step.Max > 0 && now.Sub(d.curStart) > step.Max && !d.stale && !d.slowShow {
		d.slowShow = true
		hint := step.WaitHint
		if hint == "" {
			hint = "Abwarten ist sinnvoll, solange sich die Anzeige bewegt."
		}
		fmt.Fprintf(d.out, "%s Schritt %d (%s) dauert länger als erwartet (erwartet höchstens %s). %s\n",
			d.mark("i"), d.cur+1, step.Name, formatDur(step.Max), hint)
	}
	pct := d.percentLocked(now)
	if pct < d.shownPct {
		pct = d.shownPct
	}
	if pct > 99 && !d.done {
		pct = 99
	}
	d.shownPct = pct
	spin := d.spinner()
	if d.stale {
		spin = d.mark("?")
	}
	barW := 20
	if d.width > 0 && d.width < 60 {
		barW = 10
	}
	line := fmt.Sprintf("%s %s %3.0f %% Schritt %d von %d: %s | %s (Schritt %s) | %s",
		spin, d.bar(pct, barW), pct, d.cur+1, len(d.steps), d.activityLocked(),
		formatDur(now.Sub(d.start)), formatDur(now.Sub(d.curStart)), d.etaLocked(now))
	fmt.Fprint(d.out, truncate(line, d.width))
}

func (d *Display) drawFinalLocked() {
	fmt.Fprintf(d.out, "%s %s 100 %% Schritt %d von %d\n", d.mark("*"), d.bar(100, 20), len(d.steps), len(d.steps))
}

func (d *Display) activityLocked() string {
	a := d.activity
	if a == "" {
		a = d.steps[d.cur].Name
	}
	if d.sub.total > 0 {
		a += fmt.Sprintf(" (%s von %s)", fmtAmount(d.sub.done, d.sub.unit), fmtAmount(d.sub.total, d.sub.unit))
	}
	return a
}

// percentLocked gewichtet Schritte mit gemessener Dauer; ohne Messwerte zählen
// alle Schritte gleich. Teilfortschritt fließt nur ein, wenn er messbar ist.
func (d *Display) percentLocked(now time.Time) float64 {
	weights := make([]float64, len(d.steps))
	allKnown := true
	for _, s := range d.steps {
		if s.Expected <= 0 {
			allKnown = false
		}
	}
	var total float64
	for i, s := range d.steps {
		w := 1.0
		if allKnown {
			w = s.Expected.Seconds()
		}
		weights[i] = w
		total += w
	}
	var done float64
	for i := 0; i < d.cur; i++ {
		done += weights[i]
	}
	frac := 0.0
	if d.sub.total > 0 {
		frac = float64(d.sub.done) / float64(d.sub.total)
	} else if allKnown && d.steps[d.cur].Expected > 0 {
		frac = now.Sub(d.curStart).Seconds() / d.steps[d.cur].Expected.Seconds()
		if frac > 0.95 {
			frac = 0.95
		}
	}
	done += weights[d.cur] * frac
	return 100 * done / total
}

// etaLocked liefert eine gekennzeichnete Schätzung oder „Restzeit unbekannt“.
func (d *Display) etaLocked(now time.Time) string {
	var rest time.Duration
	for i := d.cur + 1; i < len(d.steps); i++ {
		if d.steps[i].Expected <= 0 {
			return "Restzeit unbekannt"
		}
		rest += d.steps[i].Expected
	}
	cur := d.steps[d.cur]
	switch {
	case d.sub.total > 0 && d.sub.done > d.sub.startDone:
		el := now.Sub(d.sub.since)
		rate := float64(d.sub.done-d.sub.startDone) / el.Seconds()
		if rate <= 0 || el < 3*time.Second {
			return "Restzeit unbekannt"
		}
		rest += time.Duration(float64(d.sub.total-d.sub.done) / rate * float64(time.Second))
	case cur.Expected > 0:
		left := cur.Expected - now.Sub(d.curStart)
		if left < 0 {
			left = 0
		}
		rest += left
	default:
		return "Restzeit unbekannt"
	}
	return "noch etwa " + roundDur(rest) + " (Schätzung)"
}

func (d *Display) spinner() string {
	if d.ascii {
		return string(`|/-\`[d.frame%4])
	}
	frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	return string(frames[d.frame%len(frames)])
}

func (d *Display) mark(s string) string { return "[" + s + "]" }

func (d *Display) bar(pct float64, w int) string {
	n := int(pct / 100 * float64(w))
	full, empty := "█", "░"
	if d.ascii {
		full, empty = "#", "."
	}
	return "[" + strings.Repeat(full, n) + strings.Repeat(empty, w-n) + "]"
}

func (d *Display) event(m map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.eventLocked(m)
}

func (d *Display) eventLocked(m map[string]any) {
	if d.tty {
		return
	}
	m["verstrichen_s"] = int(d.now().Sub(d.start).Seconds())
	b, _ := json.Marshal(m)
	fmt.Fprintln(d.out, string(b))
}

func formatDur(t time.Duration) string {
	t = t.Round(time.Second)
	h := int(t.Hours())
	m := int(t.Minutes()) % 60
	s := int(t.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func roundDur(t time.Duration) string {
	switch {
	case t < time.Minute:
		return "1 Minute"
	case t < 90*time.Minute:
		return fmt.Sprintf("%d Minuten", int(t.Minutes()+0.5))
	default:
		return fmt.Sprintf("%.1f Stunden", t.Hours())
	}
}

func fmtAmount(n int64, unit string) string {
	if unit == "B" {
		switch {
		case n >= 1<<30:
			return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
		case n >= 1<<20:
			return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
		case n >= 1<<10:
			return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
		}
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func truncate(s string, w int) string {
	if w <= 0 || utf8.RuneCountInString(s) < w {
		return s
	}
	r := []rune(s)
	return string(r[:w-1])
}

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil && os.Getenv("TERM") != ""
}

func termWidth(f *os.File) int {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 {
		return 80
	}
	return int(ws.Col)
}

// utf8Capable prüft TERM und Locale; bei TERM=dumb oder ohne UTF-8-Locale
// fällt die Anzeige auf ASCII zurück.
func utf8Capable() bool {
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v = strings.ToLower(v)
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return false
}
