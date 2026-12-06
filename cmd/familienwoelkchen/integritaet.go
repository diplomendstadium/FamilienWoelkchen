package main

// Integritätsprüfung (SPEC.md 16.5): täglich nach der Wartung und nach jedem
// Start, dazu die Erkennung unerwarteter Neustarts. Befunde werden zu
// Sicherheitsereignissen; Einzelheiten zeigt der Root-Befehl
// „familienwoelkchen integritaet“.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

// Einstellungen des Zeitplans.
const (
	keyIntegritaetTag = "integritaet.tag"
	keyBootID         = "system.boot_id"
	// keyNeustartBoot ist die Boot-ID, in der FamilienWölkchen selbst einen
	// Neustart nach Updates angestoßen hat.
	keyNeustartBoot = "system.neustart_boot_id"
	// Täglich ab 05:40 Uhr: nach Wartung (04:00) und Lückenabgleich, vor dem
	// Selbsttest (06:00).
	integritaetMinute = 5*60 + 40
	// maxBefundeErgebnis begrenzt das gespeicherte Jobergebnis (64 KiB).
	maxBefundeErgebnis = 150
)

// integritaetCodes ordnet Befundarten den Ereigniscodes zu (feste Regeln).
var integritaetCodes = map[string]string{
	integritaet.Paketdatei: "INTEGRITAET_PAKETDATEI", integritaet.Freigabe: "INTEGRITAET_FREIGABE",
	integritaet.FremdeSUID: "INTEGRITAET_SUID", integritaet.UID0: "INTEGRITAET_UID0", integritaet.Preload: "INTEGRITAET_PRELOAD",
	integritaet.Prozess: "INTEGRITAET_PROZESS", integritaet.Kernel: "INTEGRITAET_KERNEL", integritaet.Gastagent: "HOSTER_GASTAGENT",
	integritaet.PruefFehler: "INTEGRITAET_FEHLER",
}

// neuerPruefer verbindet die Prüfung mit dpkg und der installierten Freigabe.
func neuerPruefer() *integritaet.Pruefer {
	return &integritaet.Pruefer{
		Dpkg:     integritaet.DpkgVerify,
		Freigabe: install.FreigabeAbweichungen,
	}
}

type integritaetErgebnis struct {
	integritaet.Ergebnis
	Weitere int `json:"weitere,omitempty"`
}

func integritaetAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	p := neuerPruefer()
	p.Fortschritt = func(i int) { l.js.Fortschritt(ctx, j.ID, i, i*1000/4) }
	p.Herzschlag = func() { l.js.Herzschlag(context.Background(), j.ID) }
	e, err := p.Pruefen(ctx, time.Now())
	if errors.Is(ctx.Err(), context.Canceled) {
		return job.Cancelled, "", ""
	}
	if err != nil {
		l.ev.RecordParam(ctx, "INTEGRITAET_FEHLER", "system", "")
		return job.Failed, "INTEGRITAET_SPEICHERN", ""
	}
	arten := e.Arten()
	for art, code := range integritaetCodes {
		if _, ok := arten[art]; ok {
			l.ev.RecordParam(ctx, code, "system", "")
		} else {
			l.ev.ResolveParam(ctx, code, "system", "")
		}
	}
	// Änderungen bleiben offen, bis der Betreiber sie als behoben markiert.
	for _, bereich := range arten[integritaet.Aenderung] {
		l.ev.RecordParam(ctx, "INTEGRITAET_AENDERUNG", "system", bereich)
	}
	out := integritaetErgebnis{Ergebnis: e}
	if len(out.Befunde) > maxBefundeErgebnis {
		out.Weitere = len(out.Befunde) - maxBefundeErgebnis
		out.Befunde = out.Befunde[:maxBefundeErgebnis]
	}
	b, err := json.Marshal(out)
	if err != nil || len(b) > 65536 {
		return job.Failed, "INTEGRITAET_ERGEBNIS_ZU_GROSS", ""
	}
	return job.Succeeded, "", string(b)
}

// integritaetPlanen legt die tägliche Prüfung an und erkennt einen neuen
// Start: dann sofort prüfen und einen Start ohne Update-Neustart melden.
// Muss vor dem Zurücksetzen von keyNeustart laufen.
func integritaetPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string, minute int) {
	if boot := bootID(); boot != "" {
		alt := betriebdb.Einstellung(ctx, l.db, keyBootID, "")
		if boot != alt {
			if alt != "" && betriebdb.Einstellung(ctx, l.db, keyNeustartBoot, "") != alt {
				l.ev.RecordParam(ctx, "SYSTEM_NEUSTART_UNERWARTET", "system", "")
			}
			if _, err := l.js.Anlegen(ctx, "integritaet", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
				betriebdb.SetzeEinstellung(ctx, l.db, keyBootID, boot, now)
			}
		}
	}
	if minute >= integritaetMinute && betriebdb.Einstellung(ctx, l.db, keyIntegritaetTag, "") != tag {
		if _, err := l.js.Anlegen(ctx, "integritaet", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
			betriebdb.SetzeEinstellung(ctx, l.db, keyIntegritaetTag, tag, now)
		}
	}
}

// bootID ist die Kennung des laufenden Starts (leer, wenn nicht lesbar);
// Variable, damit Tests Neustarts nachstellen können.
var bootID = func() string {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// neustartVormerken hält fest, dass der folgende Neustart geplant ist.
func neustartVormerken(ctx context.Context, l *laufzeit) {
	if b := bootID(); b != "" {
		betriebdb.SetzeEinstellung(ctx, l.db, keyNeustartBoot, b, time.Now())
	}
}

// integritaetCmd startet die Prüfung und zeigt alle Befunde (nur root).
func integritaetCmd(stdout, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Integritätsprüfung läuft nur als root (sudo).")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := broker.Call(ctx, "job.starten", map[string]string{"art": "integritaet"})
	if err != nil || !r.OK {
		fmt.Fprintln(stderr, "Die Integritätsprüfung konnte nicht gestartet werden: Systembroker nicht erreichbar.")
		return 1
	}
	var start struct {
		ID int64 `json:"id"`
	}
	b, _ := json.Marshal(r.Daten)
	json.Unmarshal(b, &start)
	j, ok := folgeJob(ctx, stdout, start.ID)
	if !ok {
		return 1
	}
	if j.Zustand != job.Succeeded {
		fmt.Fprintf(stdout, "Integritätsprüfung %s (%s).\n", job.ZustandText[j.Zustand], j.Fehlercode)
		return 1
	}
	var erg integritaetErgebnis
	json.Unmarshal([]byte(j.Ergebnis), &erg)
	return integritaetAusgeben(stdout, erg)
}

func integritaetAusgeben(w io.Writer, erg integritaetErgebnis) int {
	if erg.Neu {
		fmt.Fprintln(w, "Die Ausgangslage für die Änderungserkennung wurde angelegt.")
	}
	if len(erg.Befunde) == 0 {
		fmt.Fprintln(w, "Keine Auffälligkeiten gefunden.")
		return 0
	}
	ernst := false
	for _, b := range erg.Befunde {
		art := b.Art
		if b.Bereich != "" {
			art += " (" + b.Bereich + ")"
		}
		fmt.Fprintf(w, "[%s] %s – %s\n", art, b.Pfad, b.Text)
		ernst = ernst || (b.Art != integritaet.Aenderung && b.Art != integritaet.PruefFehler)
	}
	if erg.Weitere > 0 {
		fmt.Fprintf(w, "… und %d weitere Befunde.\n", erg.Weitere)
	}
	fmt.Fprintln(w, "\nÄnderungen (AENDERUNG) werden einmal gemeldet und dann als neuer Stand übernommen.")
	if ernst {
		fmt.Fprintln(w, "Mindestens ein Befund deutet auf eine Kompromittierung hin; siehe Ereignisse im Adminbereich.")
		return 3
	}
	return 0
}
