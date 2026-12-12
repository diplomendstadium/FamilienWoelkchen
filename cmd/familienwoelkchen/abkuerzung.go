package main

// Domain-Abkürzungen (SPEC.md 6.2): Der Auftrag „abkuerzungen“ prüft für jede
// eingetragene Domain über den lokalen validierenden Resolver, dass A und
// AAAA auf diesen Server zeigen, legt das Ergebnis ab und schreibt die
// Weiterleitungen für Caddy. Er läuft nach jeder Änderung im Adminbereich,
// auf Wunsch („Jetzt prüfen“) und täglich; eine Domain, deren DNS nicht mehr
// passt, verliert ihre Weiterleitung, damit Caddy keine aussichtslosen
// Zertifikatsanfragen stellt.

import (
	"context"
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
)

const keyAbkuerzungTag = "abkuerzungen.tag"

var (
	// abkuerzungAufloeser ist der lokale Resolver (im Test ersetzbar).
	abkuerzungAufloeser abkuerzung.Aufloeser = abkuerzung.LokalerResolver(reputationResolver)
	// abkuerzungInstallation liest den Installationszustand (im Test ersetzbar).
	abkuerzungInstallation = install.LoadState
	// abkuerzungSchreiben schreibt die Caddy-Datei (im Test ersetzbar).
	abkuerzungSchreiben = install.AbkuerzungenSchreiben
	// abkuerzungCacheLeeren entfernt alte Antworten aus unbound, damit eine
	// gerade geänderte DNS-Einstellung sofort zählt (im Test ersetzbar).
	abkuerzungCacheLeeren = func(ctx context.Context, d string) error {
		return brokerOp(ctx, "dns.cache_leeren", map[string]string{"domain": d})
	}
	// abkuerzungLernenAktiv: Ziele unter lernen. gelten nur bei aktiven
	// Lernspielen (im Test ersetzbar).
	abkuerzungLernenAktiv = lernen.Aktiv
)

func abkuerzungenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := abkuerzungInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "ABKUERZUNG_FEHLER", ""
	}
	v6 := ""
	if st.Inputs.UseIPv6 {
		v6 = st.Inputs.IPv6
	}
	// Ändert der Betreiber die Liste während der Prüfung, legt der Broker
	// keinen zweiten Auftrag an; deshalb wird danach erneut gelesen.
	for range 3 {
		roh := betriebdb.Einstellung(ctx, l.db, abkuerzung.Schluessel, "")
		liste := abkuerzung.Laden(roh)
		vorher := abkuerzung.LadePruefung(betriebdb.Einstellung(ctx, l.db, abkuerzung.SchluesselPruefung, ""))
		lernenAktiv := abkuerzungLernenAktiv()
		l.js.Fortschritt(ctx, j.ID, 0, 0)
		neu := map[string]abkuerzung.Pruefung{}
		verloren := false
		for _, e := range liste {
			if ctx.Err() != nil {
				return job.Cancelled, "", ""
			}
			for _, h := range e.Hosts() {
				abkuerzungCacheLeeren(ctx, h)
			}
			qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			befund := abkuerzung.DNSPruefen(qctx, abkuerzungAufloeser, e, st.Inputs.IPv4, v6)
			cancel()
			p := abkuerzung.Pruefung{Zustand: abkuerzung.Aktiv, WWW: e.WWW, Geprueft: time.Now().Unix(), Befund: befund}
			switch {
			case abkuerzung.PruefeZiel(e.Ziel, st.Inputs.Etherpad) != nil, abkuerzung.IstLernziel(e.Ziel) && !lernenAktiv:
				p.Zustand = abkuerzung.ZielWeg
			case len(befund) > 0:
				p.Zustand = abkuerzung.DNS
				if abkuerzung.ZustandVon(e, vorher).Zustand == abkuerzung.Aktiv {
					verloren = true
				}
			}
			neu[e.Domain] = p
		}
		l.js.Fortschritt(ctx, j.ID, 1, 0)
		if _, err := abkuerzungSchreiben(ctx, abkuerzung.CaddyText(liste, neu, st.Inputs.Domain, st.Inputs.Etherpad)); err != nil {
			l.ev.RecordParam(ctx, "ABKUERZUNG_FEHLER", "system", "")
			return job.Failed, "ABKUERZUNG_FEHLER", ""
		}
		l.ev.ResolveParam(ctx, "ABKUERZUNG_FEHLER", "system", "")
		if err := betriebdb.SetzeEinstellung(ctx, l.db, abkuerzung.SchluesselPruefung, abkuerzung.PruefungText(neu), time.Now()); err != nil {
			return job.Failed, "ABKUERZUNG_FEHLER", ""
		}
		offen := false
		for _, p := range neu {
			offen = offen || p.Zustand == abkuerzung.DNS
		}
		switch {
		case verloren:
			l.ev.RecordParam(ctx, "ABKUERZUNG_DNS", "system", "")
		case !offen:
			l.ev.ResolveParam(ctx, "ABKUERZUNG_DNS", "system", "")
		}
		if betriebdb.Einstellung(ctx, l.db, abkuerzung.Schluessel, "") == roh {
			break
		}
	}
	return job.Succeeded, "", ""
}

// abkuerzungenPlanen legt die tägliche Prüfung an, wenn es Abkürzungen gibt.
func abkuerzungenPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string, minute int) {
	if minute < selbsttestMinute || betriebdb.Einstellung(ctx, l.db, keyAbkuerzungTag, "") == tag {
		return
	}
	if len(abkuerzung.Laden(betriebdb.Einstellung(ctx, l.db, abkuerzung.Schluessel, ""))) == 0 {
		return
	}
	if _, err := l.js.Anlegen(ctx, "abkuerzungen", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
		betriebdb.SetzeEinstellung(ctx, l.db, keyAbkuerzungTag, tag, now)
	}
}
