package main

// Dienst der Lernspiele (SPEC.md 10.5): läuft unter fw-lernen ohne
// Netzwerkzugang. systemd übergibt den Websocket (nur Caddy verbindet) und
// den HMAC-Schlüssel der Einladungscodes (LoadCredential); den Socket für
// Adminbereich und Jobausführer legt der Dienst selbst an.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

func lernenDienstCmd(stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Der Dienst der Lernspiele läuft nie als root.")
		return 2
	}
	k, err := lernen.LiesKonfig(lernen.KonfigPfad)
	if err != nil {
		fmt.Fprintln(stderr, "Konfiguration der Lernspiele unlesbar:", err)
		return 1
	}
	credDir := os.Getenv("CREDENTIALS_DIRECTORY")
	schluessel, err := readLimited(filepath.Join(credDir, lernen.SchluesselCredential), 256)
	if credDir == "" || err != nil || len(schluessel) < 32 {
		fmt.Fprintln(stderr, "Schlüssel der Einladungscodes fehlt (LoadCredential)")
		return 1
	}
	st, err := lernen.Oeffnen(lernen.DBPfad, schluessel)
	if err != nil {
		fmt.Fprintln(stderr, "Datenbank der Lernspiele nicht nutzbar:", err)
		return 1
	}
	defer st.Schliessen()
	logger := log.New(stderr, "", 0)
	srv, err := lernen.NeuerServer(lernen.Konfig{Hauptdomain: k.Hauptdomain, Argon2: konto.DefaultParams,
		Argon2Lock: verwaltung.Argon2Lock, Logf: logger.Printf}, st)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ln, err := verwaltung.SystemdListener()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	rpc, err := lokalrpc.Lauschen(lernen.RPCSocket, "", srv.Ops())
	if err != nil {
		fmt.Fprintln(stderr, "Verwaltungssocket:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go rpc.Bedienen(ctx)
	go srv.Pflege(ctx)
	if err := srv.Bedienen(ctx, ln); err != nil {
		fmt.Fprintln(stderr, "Lernspiele beendet:", err)
		return 1
	}
	return 0
}

// --- Aufträge der Lernspiele (Jobausführer, root) -------------------------

const keyLernenTag = "lernen.tag"

// Im Test ersetzbar.
var (
	lernenInstallation = install.LoadState
	lernenAnwenden     = install.LernenAnwenden
	lernenZertifikat   = install.LernenZertifikatPruefen
	lernenAnwaehlen    = install.LernenAnwaehlen
	lernenAbwaehlen    = install.LernenAbwaehlen
	lernenGewaehlt     = lernen.Gewaehlt
	lernenVorher       = func() lernen.Pruefung { return lernen.LiesPruefung(lernen.PruefungPfad) }
	// lernenCacheLeeren entfernt alte Antworten für lernen. aus unbound, damit
	// ein gerade gesetzter DNS-Eintrag sofort zählt (wie bei den Abkürzungen).
	lernenCacheLeeren = func(ctx context.Context, domain string) error {
		return brokerOp(ctx, "dns.cache_leeren", map[string]string{"domain": lernen.Host(domain)})
	}
)

// lernenEreignisse hält LERNEN_DNS offen, solange die gewählten Lernspiele
// auf ihr DNS warten.
func lernenEreignisse(ctx context.Context, l *laufzeit, p lernen.Pruefung) {
	if lernenGewaehlt() && !p.Aktiv {
		l.ev.Record(ctx, "LERNEN_DNS", "lernen")
	} else {
		l.ev.Resolve(ctx, "LERNEN_DNS", "lernen")
	}
}

// lernenAbkuerzungen stößt die Prüfung der Domain-Abkürzungen an, wenn sich
// die Erreichbarkeit der Lernspiele geändert hat (Ziele unter lernen.).
func lernenAbkuerzungen(ctx context.Context, l *laufzeit, vorher, nachher bool) {
	if vorher != nachher {
		l.js.Anlegen(ctx, "abkuerzungen", "root")
	}
}

func lernenErgebnis(p lernen.Pruefung) string {
	b, _ := json.Marshal(p)
	return string(b)
}

func lernenPruefenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := lernenInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "LERNEN_FEHLER", ""
	}
	vorher := lernenVorher().Aktiv
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	lernenCacheLeeren(ctx, st.Inputs.Domain)
	p, err := lernenAnwenden(ctx, st, true)
	if err != nil {
		l.ev.Record(ctx, "LERNEN_FEHLER", "lernen")
		return job.Failed, "LERNEN_FEHLER", ""
	}
	l.ev.Resolve(ctx, "LERNEN_FEHLER", "lernen")
	l.js.Fortschritt(ctx, j.ID, 2, 0)
	if p.Aktiv {
		p.Zertifikat = lernenZertifikat(ctx, st, 90*time.Second)
	}
	lernenEreignisse(ctx, l, p)
	lernenAbkuerzungen(ctx, l, vorher, p.Aktiv)
	return job.Succeeded, "", lernenErgebnis(p)
}

func lernenAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := lernenInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "LERNEN_FEHLER", ""
	}
	vorher := lernenVorher().Aktiv
	lernenCacheLeeren(ctx, st.Inputs.Domain)
	p, err := lernenAnwaehlen(ctx, st, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) })
	if err != nil {
		l.ev.Record(ctx, "LERNEN_FEHLER", "lernen")
		return job.Failed, "LERNEN_FEHLER", ""
	}
	l.ev.Resolve(ctx, "LERNEN_FEHLER", "lernen")
	l.ev.Resolve(ctx, "LERNEN_ABGEWAEHLT", "lernen")
	l.ev.Record(ctx, "LERNEN_GEWAEHLT", "lernen")
	lernenEreignisse(ctx, l, p)
	lernenAbkuerzungen(ctx, l, vorher, p.Aktiv)
	return job.Succeeded, "", lernenErgebnis(p)
}

func lernenAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := lernenInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "LERNEN_FEHLER", ""
	}
	vorher := lernenVorher().Aktiv
	if err := lernenAbwaehlen(ctx, st, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }); err != nil {
		l.ev.Record(ctx, "LERNEN_FEHLER", "lernen")
		return job.Failed, "LERNEN_FEHLER", ""
	}
	l.ev.Resolve(ctx, "LERNEN_FEHLER", "lernen")
	l.ev.Resolve(ctx, "LERNEN_GEWAEHLT", "lernen")
	l.ev.Resolve(ctx, "LERNEN_DNS", "lernen")
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "lernen")
	l.ev.Record(ctx, "LERNEN_ABGEWAEHLT", "lernen")
	lernenAbkuerzungen(ctx, l, vorher, false)
	return job.Succeeded, "", ""
}

// lernenPlanen prüft einmal täglich, solange die gewählten Lernspiele auf
// ihr DNS warten (etwa nach dem Update auf v1.8); der erste Lauf folgt
// gleich nach der Installation, damit der Hinweis bald erscheint.
func lernenPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string) {
	if betriebdb.Einstellung(ctx, l.db, keyLernenTag, "") == tag {
		return
	}
	if !lernenGewaehlt() || lernenVorher().Aktiv {
		return
	}
	if _, err := l.js.Anlegen(ctx, "lernen-pruefen", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
		betriebdb.SetzeEinstellung(ctx, l.db, keyLernenTag, tag, now)
	}
}
