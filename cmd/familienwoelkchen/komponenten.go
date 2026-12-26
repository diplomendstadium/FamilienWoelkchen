package main

// Aufträge aus dem Adminbereich, die Komponenten ändern (SPEC.md 3.3.1,
// 10.3): Etherpad wieder wählen und das Nextcloud-Volume vergrößern.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// AnwahlErgebnis ist das Ergebnis eines Auftrags „etherpad-anwahl“: die
// nicht bestandenen Punkte der Vorprüfung in Klartext, damit der Adminbereich
// sie ohne Terminal zeigen kann.
type AnwahlErgebnis struct {
	Befunde []string `json:"befunde,omitempty"`
}

// installerAufruf startet den installierten Installer ohne Rückfragen und
// liefert Exitcode und Ausgabe (höchstens 256 KiB). Austauschbar für Tests.
var installerAufruf = func(ctx context.Context, beat func(), args ...string) (int, string, error) {
	cmd := exec.CommandContext(ctx, install.BinLink, args...)
	cmd.Env = []string{"PATH=" + sysx.SafePath, "LC_ALL=C.UTF-8", "LANG=C.UTF-8", "DEBIAN_FRONTEND=noninteractive", "HOME=/root", install.JobUmgebung}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return -1, "", err
	}
	cmd.Stderr = cmd.Stdout
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if err := cmd.Start(); err != nil {
		return -1, "", err
	}
	var b strings.Builder
	sc := bufio.NewScanner(io.LimitReader(out, 64<<20))
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		beat()
		if b.Len() < 256<<10 {
			b.WriteString(sc.Text())
			b.WriteByte('\n')
		}
	}
	io.Copy(io.Discard, out)
	err = cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), b.String(), nil
	}
	if err != nil {
		return -1, b.String(), err
	}
	return 0, b.String(), nil
}

// vorpruefungsBefunde liest aus dem Bericht der Vorprüfung (preflight.Report.Print)
// die Fehler samt Beobachtung und Abhilfe; OK, Hinweise und Warnungen bleiben
// weg. Höchstens 40 Zeilen.
func vorpruefungsBefunde(ausgabe string) []string {
	var l []string
	drin := false
	for _, z := range strings.Split(ausgabe, "\n") {
		t := strings.TrimSpace(z)
		switch {
		case strings.HasPrefix(z, "  [FEHLER]"), strings.HasPrefix(z, "  [NICHT GEPRÜFT]"):
			drin = true
			l = append(l, t)
		case strings.HasPrefix(z, "  ["), !strings.HasPrefix(z, "    "):
			drin = false
		case drin && t != "":
			l = append(l, t)
		}
		if len(l) >= 40 {
			break
		}
	}
	return l
}

// anwahlMoeglich: Die Installation ist fertig, oder eine frühere Wiederwahl
// brach ab (Etherpad gewählt, Netz und Zugänge waren schon eingerichtet); dann
// wiederholt die Wahl den Installer, der dort fortsetzt.
func anwahlMoeglich(st *install.State) bool {
	if st.Phase == install.PhaseComplete {
		return true
	}
	return st.Inputs.Etherpad && st.Steps["netz"] == "erledigt" && st.Steps["zugaenge"] == "erledigt"
}

// abbruchBefunde liest aus der Ausgabe eines abgebrochenen Installers Schritt,
// Ursache und Abhilfe (install.failStep); höchstens 20 Zeilen.
func abbruchBefunde(ausgabe string) []string {
	var l []string
	drin := false
	for _, z := range strings.Split(ausgabe, "\n") {
		t := strings.TrimSpace(z)
		switch {
		case strings.HasPrefix(t, "Die Einrichtung wurde im Schritt"):
			drin = true
		case strings.HasPrefix(t, "Die Installation ist als unvollständig markiert"):
			drin = false
		}
		if drin && t != "" && len(l) < 20 {
			l = append(l, t)
		}
	}
	return l
}

func etherpadAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job, beat func()) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	schritt(0)
	st, err := install.LoadState()
	if err != nil || st == nil || !anwahlMoeglich(st) {
		return job.Failed, "INSTALLATION_UNVOLLSTAENDIG", ""
	}
	if st.Inputs.Etherpad && etherpad.Installiert() {
		return job.Succeeded, "", ""
	}
	args := []string{"install", "--mit-etherpad", "--nicht-interaktiv", "--ohne-netzaenderung"}
	trotz := planUnterschreiten(ctx, l, "etherpad-anwahl")
	if trotz {
		args = append(args, "--plattenplan-unterschreiten")
	}
	code, ausgabe, err := installerAufruf(ctx, beat, args...)
	if err != nil {
		return job.Failed, "ETHERPAD_ANWAHL_FEHLER", ""
	}
	switch code {
	case install.ExitOK:
	case install.ExitPreflight:
		b, _ := json.Marshal(AnwahlErgebnis{Befunde: vorpruefungsBefunde(ausgabe)})
		return job.Failed, "ETHERPAD_VORPRUEFUNG", string(b)
	case install.ExitUpdateNetz:
		return job.Failed, "ETHERPAD_NETZAENDERUNG", ""
	default:
		b, _ := json.Marshal(AnwahlErgebnis{Befunde: abbruchBefunde(ausgabe)})
		return job.Failed, "ETHERPAD_ANWAHL_FEHLER", string(b)
	}
	schritt(1)
	st, err = install.LoadState()
	if err != nil || st == nil || !st.Inputs.Etherpad || st.Phase != install.PhaseComplete || !etherpad.Installiert() {
		return job.Failed, "ETHERPAD_ANWAHL_FEHLER", ""
	}
	l.ev.Record(ctx, "ETHERPAD_GEWAEHLT", "etherpad")
	if trotz {
		planUnterschrittenMelden(ctx, l, "etherpad")
	}
	return job.Succeeded, "", ""
}

// VergroesserungErgebnis ist das Ergebnis eines Auftrags „nextcloud-vergroessern“.
type VergroesserungErgebnis struct {
	Vorher  uint64 `json:"vorher"`
	Nachher uint64 `json:"nachher"`
}

func nextcloudVergroessernAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	schritt(0)
	um, err := strconv.ParseUint(betriebdb.Einstellung(ctx, l.db, broker.SchluesselVergroessern, ""), 10, 64)
	// Die Wahl gilt genau einmal, auch wenn der Auftrag scheitert.
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselVergroessern, "", time.Now())
	if err != nil || um == 0 || !nextcloud.Installiert() {
		return job.Failed, "VERGROESSERUNG_UNGUELTIG", ""
	}
	// Seit der Wahl kann Platz verbraucht worden sein: neu rechnen.
	v, err := broker.Vergroesserbar()
	if err != nil || v.Grund != "" || um > v.Wahl.Max {
		return job.Failed, "VERGROESSERUNG_KEIN_PLATZ", ""
	}
	schritt(1)
	if err := nextcloud.Vergroessern(ctx, um); err != nil {
		return job.Failed, "VERGROESSERUNG_FEHLER", ""
	}
	nachher := v.Groesse + um
	if b, err := nextcloud.LeseBelegung(nextcloud.VolumeImage); err == nil {
		nachher = b.Groesse
	}
	e, _ := json.Marshal(VergroesserungErgebnis{Vorher: v.Groesse, Nachher: nachher})
	return job.Succeeded, "", string(e)
}

// planUnterschreiten liest und löscht die im Adminbereich bestätigte
// Unterschreitung des Plattenplans; sie gilt genau für einen Auftrag der Art
// art (SPEC.md 3.3.1).
func planUnterschreiten(ctx context.Context, l *laufzeit, art string) bool {
	v := betriebdb.Einstellung(ctx, l.db, broker.SchluesselPlanUnterschreiten, "")
	if v != "" {
		betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselPlanUnterschreiten, "", time.Now())
	}
	return v == art
}

// planUnterschrittenMelden hält nach einer Wahl trotz Platzmangel das
// Ereignis offen; plattenplanPruefen löst es, sobald wieder genug frei ist.
func planUnterschrittenMelden(ctx context.Context, l *laufzeit, komponente string) {
	l.ev.RecordParam(ctx, "PLATTENPLAN_UNTERSCHRITTEN", "system", komponente)
}

// plattenplanFrei ist austauschbar (Tests).
var plattenplanFrei = broker.TorDateienPlatteFrei

// plattenplanPruefen löst „Plattenplan unterschritten“, sobald neben den
// Volumes wieder der Rest des Plans frei ist (Festplatte vergrößert,
// Komponente abgewählt).
func plattenplanPruefen(ctx context.Context, l *laufzeit) {
	if frei, err := plattenplanFrei(); err == nil && frei >= bedarf.Rest() {
		for _, k := range []string{"etherpad", "torfreigaben", "xmpp", "gps", "nextcloud"} {
			l.ev.ResolveParam(ctx, "PLATTENPLAN_UNTERSCHRITTEN", "system", k)
		}
	}
}

// etherpadVergroessern ist austauschbar (Tests).
var etherpadVergroessern = func(ctx context.Context, um uint64) error { return etherpad.Daten.Vergroessern(ctx, um) }

// etherpadVergroessernAusfuehren vergrößert Etherpads Speicherbereich im
// laufenden Betrieb (Auftrag „etherpad-vergroessern“, v2.1).
func etherpadVergroessernAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	um, err := strconv.ParseUint(betriebdb.Einstellung(ctx, l.db, broker.SchluesselEtherpadVergroessern, ""), 10, 64)
	// Die Wahl gilt genau einmal, auch wenn der Auftrag scheitert.
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselEtherpadVergroessern, "", time.Now())
	if err != nil || um == 0 || !etherpad.Installiert() {
		return job.Failed, "ETHERPAD_FEHLER", ""
	}
	vorher, err := broker.EtherpadBelegung()
	if err != nil {
		return job.Failed, "ETHERPAD_FEHLER", ""
	}
	// Seit der Wahl kann Platz verbraucht worden sein: neu prüfen.
	if frei, err := broker.TorDateienPlatteFrei(); err != nil || frei < bedarf.NeuesVolume(um) {
		return job.Failed, "VERGROESSERUNG_KEIN_PLATZ", ""
	}
	l.js.Fortschritt(ctx, j.ID, 1, 0)
	if err := etherpadVergroessern(ctx, um); err != nil {
		l.ev.Record(ctx, "ETHERPAD_FEHLER", "etherpad")
		return job.Failed, "ETHERPAD_FEHLER", ""
	}
	nachher := vorher.Groesse + um
	if b, err := broker.EtherpadBelegung(); err == nil {
		nachher = b.Groesse
	}
	e, _ := json.Marshal(VergroesserungErgebnis{Vorher: vorher.Groesse, Nachher: nachher})
	return job.Succeeded, "", string(e)
}
