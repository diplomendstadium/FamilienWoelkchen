package main

// Aufträge „nextcloud-anwahl“ und „nextcloud-abwahl“ (v2.1, SPEC.md 3.3.1).

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

// NextcloudAnwahlErgebnis ergänzt das Ergebnis einer erfolgreichen Wahl:
// Fehlt der Zugang „hausmeister“, nennt der Adminbereich den Root-Befehl.
type NextcloudAnwahlErgebnis struct {
	Befunde          []string `json:"befunde,omitempty"`
	HausmeisterFehlt bool     `json:"hausmeister_fehlt,omitempty"`
}

// Austauschbar für Tests.
var (
	ncMem              = preflight.MemTotal
	ncInstalliertJetzt = nextcloud.Installiert
	ncHausmeisterDa    = func(ctx context.Context) (bool, error) {
		return nextcloud.Occ{}.KontoVorhanden(ctx, nextcloud.Hausmeister)
	}
	ncAbwaehlen = install.NextcloudAbwaehlen
	ncZustand   = install.LoadState
	ncWeitere   = install.WeitereWahl
)

// aktuelleWahl ist die Wahl der Komponenten im Betrieb (für die RAM-Rechnung).
func aktuelleWahl(st *install.State) map[string]bool {
	w := map[string]bool{"nextcloud": st.Inputs.Nextcloud(), "etherpad": st.Inputs.Etherpad, "dnsfilter": st.Inputs.DNSFilter,
		"tor": install.TorWahlAktuell(st.Inputs.Tor)}
	w["lernspiele"], w["torfreigaben"], w["xmpp"] = ncWeitere()
	return w
}

func nextcloudAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job, beat func()) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	schritt(0)
	gb, err := strconv.Atoi(betriebdb.Einstellung(ctx, l.db, broker.SchluesselNextcloudGB, ""))
	// Die Wahl gilt genau einmal, auch wenn der Auftrag scheitert.
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselNextcloudGB, "", time.Now())
	st, lerr := ncZustand()
	if lerr != nil || st == nil || st.Phase != install.PhaseComplete {
		return job.Failed, "INSTALLATION_UNVOLLSTAENDIG", ""
	}
	if st.Inputs.Nextcloud() && ncInstalliertJetzt() {
		return job.Succeeded, "", ""
	}
	if err != nil || gb <= 0 {
		return job.Failed, "NEXTCLOUD_ANWAHL_FEHLER", ""
	}
	// Arbeitsspeicher wie bei der Erstinstallation (SPEC.md 3.3.1).
	wahl := aktuelleWahl(st)
	wahl["nextcloud"] = true
	if mem, err := ncMem(); err != nil {
		return job.Failed, "NEXTCLOUD_ANWAHL_FEHLER", ""
	} else if b, v, ok := bedarf.RAMPasst(wahl, mem); !ok {
		e, _ := json.Marshal(NextcloudAnwahlErgebnis{Befunde: []string{
			"Zu wenig Arbeitsspeicher: Die bisherige Wahl braucht zusammen mit Nextcloud etwa " + strconv.Itoa(b) + " MiB mit Reserve; vorhanden sind " + strconv.Itoa(v) + " MiB.",
			"Abhilfe: eine andere Komponente abwählen (etwa Etherpad) oder einen Server mit mehr Arbeitsspeicher nehmen."}})
		return job.Failed, "NEXTCLOUD_RAM", string(e)
	}
	code, ausgabe, err := installerAufruf(ctx, beat, "install", "--mit-nextcloud", "--nextcloud-gb", strconv.Itoa(gb), "--nicht-interaktiv", "--ohne-netzaenderung")
	if err != nil {
		return job.Failed, "NEXTCLOUD_ANWAHL_FEHLER", ""
	}
	switch code {
	case install.ExitOK:
	case install.ExitPreflight:
		b, _ := json.Marshal(AnwahlErgebnis{Befunde: vorpruefungsBefunde(ausgabe)})
		return job.Failed, "NEXTCLOUD_VORPRUEFUNG", string(b)
	case install.ExitUpdateNetz:
		return job.Failed, "NEXTCLOUD_NETZAENDERUNG", ""
	default:
		b, _ := json.Marshal(AnwahlErgebnis{Befunde: abbruchBefunde(ausgabe)})
		return job.Failed, "NEXTCLOUD_ANWAHL_FEHLER", string(b)
	}
	schritt(1)
	st, err = ncZustand()
	if err != nil || st == nil || !st.Inputs.Nextcloud() || st.Phase != install.PhaseComplete || !ncInstalliertJetzt() {
		return job.Failed, "NEXTCLOUD_ANWAHL_FEHLER", ""
	}
	l.ev.Record(ctx, "NEXTCLOUD_GEWAEHLT", "nextcloud")
	var e NextcloudAnwahlErgebnis
	if da, err := ncHausmeisterDa(ctx); err == nil && !da {
		e.HausmeisterFehlt = true
	}
	b, _ := json.Marshal(e)
	return job.Succeeded, "", string(b)
}

func nextcloudAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }
	schritt(0)
	st, err := ncZustand()
	if err != nil || st == nil || !st.Inputs.Nextcloud() || st.Phase != install.PhaseComplete {
		return job.Failed, "NEXTCLOUD_NICHT_GEWAEHLT", ""
	}
	if err := ncAbwaehlen(ctx, schritt); err != nil {
		return job.Failed, "NEXTCLOUD_ABWAHL_FEHLER", ""
	}
	l.ev.Record(ctx, "NEXTCLOUD_ABGEWAEHLT", "nextcloud")
	plattenplanPruefen(ctx, l)
	return job.Succeeded, "", ""
}
