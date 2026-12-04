package main

// Tägliche Reputationsprüfung (SPEC.md 16.3, A26): öffentliche IPv4-Adresse
// gegen die feste Quellenliste aus internal/reputation, über den lokalen
// rekursiven Resolver (SPEC.md 6.1).

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/reputation"
)

const (
	keyReputationTag    = "reputation.letzter_tag"
	keyReputationTermin = "reputation.termin"
	// reputationResolver ist der lokale unbound (im Test ersetzbar).
	reputationResolver = "127.0.0.1:53"
)

var reputationAbfrage = reputation.LokalerResolver(reputationResolver)

// reputationPlanen legt den Tagesauftrag an: fester zufälliger Zeitpunkt
// zwischen 05:00 und 05:30 Uhr, wie der Lückenabgleich nach der Wartung um
// 04:00 Uhr (keine Kollision; beide Aufträge sind nicht exklusiv).
func reputationPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string, minute int) {
	if betriebdb.Einstellung(ctx, l.db, keyReputationTag, "") == tag {
		return
	}
	termin, _ := strconv.Atoi(betriebdb.Einstellung(ctx, l.db, keyReputationTermin, ""))
	if termin < lueckeFensterMin || termin > lueckeFensterMin+30 || betriebdb.Einstellung(ctx, l.db, keyReputationTermin+"_tag", "") != tag {
		termin = lueckeFensterMin + rand.IntN(31)
		betriebdb.SetzeEinstellung(ctx, l.db, keyReputationTermin, strconv.Itoa(termin), now)
		betriebdb.SetzeEinstellung(ctx, l.db, keyReputationTermin+"_tag", tag, now)
	}
	if minute >= termin {
		if _, err := l.js.Anlegen(ctx, "reputation", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
			betriebdb.SetzeEinstellung(ctx, l.db, keyReputationTag, tag, now)
		}
	}
}

// reputationAusfuehren prüft und speichert; Ereignisse je Liste.
func reputationAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := install.LoadState()
	if err != nil || st == nil || st.Inputs.IPv4 == "" {
		return job.Failed, "REPUTATION_KEINE_ADRESSE", ""
	}
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	now := time.Now()
	es := reputation.Pruefen(ctx, reputationAbfrage, reputation.Quellen, []string{st.Inputs.IPv4}, now)
	l.js.Fortschritt(ctx, j.ID, 1, 500)
	if _, err := reputation.Speichern(ctx, l.db, es, now); err != nil {
		return job.Failed, "REPUTATION_SPEICHERN", ""
	}
	reputationMelden(ctx, l, es)
	z := reputation.Zusammenfassen(es)
	return job.Succeeded, "", fmt.Sprintf(`{"gelistet":%d,"unbekannt":%d,"nicht_gelistet":%d}`, z.Gelistet, z.Unbekannt, z.Sauber)
}

// reputationMelden: gelistet vermerkt das Ereignis der Liste, nicht
// gelistet behebt es; unbekannt lässt den bisherigen Stand stehen.
func reputationMelden(ctx context.Context, l *laufzeit, es []reputation.Ergebnis) {
	gelistet := map[string]bool{}
	sauber := map[string]bool{}
	for _, e := range es {
		switch e.Zustand {
		case reputation.Gelistet:
			gelistet[e.Quelle] = true
		case reputation.NichtGelistet:
			sauber[e.Quelle] = true
		}
	}
	for _, q := range reputation.Quellen {
		switch {
		case gelistet[q.Name]:
			l.ev.RecordParam(ctx, "REPUTATION_GELISTET", "system", q.Name)
		case sauber[q.Name]:
			l.ev.ResolveParam(ctx, "REPUTATION_GELISTET", "system", q.Name)
		}
	}
	if z := reputation.Zusammenfassen(es); len(es) > 0 && z.Gelistet+z.Sauber == 0 {
		l.ev.RecordParam(ctx, "REPUTATION_PRUEFUNG_FEHLER", "system", "")
	} else {
		l.ev.ResolveParam(ctx, "REPUTATION_PRUEFUNG_FEHLER", "system", "")
	}
}
