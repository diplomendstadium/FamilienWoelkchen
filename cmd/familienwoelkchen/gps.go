package main

// Dienst und Aufträge von GPS (SPEC.md 10.8): der Ortungsdienst (Konto
// fw-ortung) und die Aufträge des Jobausführers.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

// ortungCmd startet den Ortungsdienst: Empfang und Freigabelinks am Socket
// von systemd (Caddy), die API der Verwaltung an einem eigenen Socket.
func ortungCmd(stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Der Ortungsdienst läuft nie als root.")
		return 2
	}
	credDir := os.Getenv("CREDENTIALS_DIRECTORY")
	key, err := readLimited(filepath.Join(credDir, "geraete"), 256)
	if credDir == "" || err != nil {
		fmt.Fprintln(stderr, "Schlüssel der Gerätepasswörter fehlt (LoadCredential)")
		return 1
	}
	logger := log.New(stderr, "", 0)
	sp, err := gps.SpeicherOeffnen(gps.OrtungDB, key, nil)
	if err != nil {
		fmt.Fprintln(stderr, "Datenbank des Ortungsdienstes nicht nutzbar:", err)
		return 1
	}
	defer sp.Schliessen()
	o := gps.NeueOrtung(sp, gps.KartePfad, logger.Printf)
	web, err := verwaltung.SystemdListener()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	os.Remove(gps.APISocket)
	api, err := net.Listen("unix", gps.APISocket)
	if err == nil {
		err = os.Chmod(gps.APISocket, 0o660)
	}
	if err != nil {
		fmt.Fprintln(stderr, "API-Socket:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go o.Laufen(ctx)
	server := func(h http.Handler) *http.Server {
		return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second,
			IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	}
	webSrv, apiSrv := server(o.Oeffentlich()), server(o.API())
	apiSrv.ConnContext = tordateien.PeerConnContext
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		webSrv.Shutdown(c)
		apiSrv.Shutdown(c)
	}()
	fehler := make(chan error, 2)
	go func() { fehler <- webSrv.Serve(web) }()
	go func() { fehler <- apiSrv.Serve(api) }()
	if err := <-fehler; err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(stderr, "Ortungsdienst beendet:", err)
		return 1
	}
	return 0
}

// --- Aufträge (Jobausführer, root) -------------------------------------------

const (
	keyGPSTag   = "gps.tag"
	keyGPSKarte = "gps.karte_versuch"
)

// Im Test ersetzbar.
var (
	gpsInstallation = install.LoadState
	gpsAnwenden     = install.GPSAnwenden
	gpsZertifikat   = install.GPSZertifikatPruefen
	gpsAnwaehlen    = install.GPSAnwaehlen
	gpsAbwaehlen    = install.GPSAbwaehlen
	gpsKarteLaden   = install.GPSKarteLaden
	gpsGewaehlt     = gps.Gewaehlt
	gpsKarteAktuell = func() bool { return gps.KarteAktuell(gps.SollKarte(), gps.KartePfad, gps.KarteStandPfad) }
	gpsVorher       = func() gps.Pruefung { return gps.LiesPruefung(gps.PruefungPfad) }
	gpsCacheLeeren  = func(ctx context.Context, domain string) error {
		return brokerOp(ctx, "dns.cache_leeren", map[string]string{"domain": gps.Host(domain)})
	}
)

// gpsEreignisse hält GPS_DNS und GPS_UPDATE_AUS aktuell.
func gpsEreignisse(ctx context.Context, l *laufzeit, p gps.Pruefung) {
	gewaehlt := gpsGewaehlt()
	for code, offen := range map[string]bool{"GPS_DNS": gewaehlt && !p.Aktiv, "GPS_UPDATE_AUS": !gewaehlt && p.Grund != ""} {
		if offen {
			l.ev.Record(ctx, code, "gps")
		} else {
			l.ev.Resolve(ctx, code, "gps")
		}
	}
}

func gpsErgebnis(p gps.Pruefung) string {
	b, _ := json.Marshal(p)
	return string(b)
}

func gpsPruefenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := gpsInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "GPS_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	gpsCacheLeeren(ctx, st.Inputs.Domain)
	p, err := gpsAnwenden(ctx, st, true)
	if err != nil {
		l.ev.Record(ctx, "GPS_FEHLER", "gps")
		return job.Failed, "GPS_FEHLER", ""
	}
	l.ev.Resolve(ctx, "GPS_FEHLER", "gps")
	l.js.Fortschritt(ctx, j.ID, 1, 0)
	if p.Aktiv {
		p.Zertifikat = gpsZertifikat(ctx, st, 90*time.Second)
	}
	gpsEreignisse(ctx, l, p)
	return job.Succeeded, "", gpsErgebnis(p)
}

// gpsKarte lädt die Karte und hält GPS_KARTE aktuell. schritt ist der
// Schritt des Auftrags, in dem der Fortschritt erscheint.
func gpsKarte(ctx context.Context, l *laufzeit, j job.Job, schritt int) bool {
	l.js.Fortschritt(ctx, j.ID, schritt, 0)
	soll, zuletzt := gps.SollKarte().Bytes, int64(0)
	err := gpsKarteLaden(ctx, func(n int64) {
		if n-zuletzt >= soll/100 {
			zuletzt = n
			l.js.Fortschritt(ctx, j.ID, schritt, int(n*1000/soll))
		}
	})
	betriebdb.SetzeEinstellung(context.Background(), l.db, keyGPSKarte, time.Now().UTC().Format("2006-01-02T15"), time.Now())
	if err != nil {
		log.Printf("Karte für GPS nicht geladen: %v", err)
		l.ev.Record(context.Background(), "GPS_KARTE", "gps")
		return false
	}
	l.ev.Resolve(ctx, "GPS_KARTE", "gps")
	return true
}

func gpsKarteAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	if !gpsGewaehlt() || !gpsKarte(ctx, l, j, 0) {
		return job.Failed, "GPS_KARTE", ""
	}
	return job.Succeeded, "", ""
}

func gpsAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := gpsInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "GPS_FEHLER", ""
	}
	gpsCacheLeeren(ctx, st.Inputs.Domain)
	trotz := planUnterschreiten(ctx, l, "gps-anwahl")
	p, err := gpsAnwaehlen(ctx, st, aktuelleWahl(st), trotz, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) })
	if err != nil {
		l.ev.Record(ctx, "GPS_FEHLER", "gps")
		return job.Failed, "GPS_FEHLER", ""
	}
	l.ev.Resolve(ctx, "GPS_FEHLER", "gps")
	l.ev.Resolve(ctx, "GPS_ABGEWAEHLT", "gps")
	l.ev.Record(ctx, "GPS_GEWAEHLT", "gps")
	if trotz {
		planUnterschrittenMelden(ctx, l, gps.KomponentenID)
	}
	gpsEreignisse(ctx, l, p)
	// Ohne Karte läuft GPS mit Links weiter; der Zeitplan holt sie nach.
	gpsKarte(ctx, l, j, 3)
	return job.Succeeded, "", gpsErgebnis(p)
}

func gpsAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := gpsInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "GPS_FEHLER", ""
	}
	if err := gpsAbwaehlen(ctx, st, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }); err != nil {
		l.ev.Record(ctx, "GPS_FEHLER", "gps")
		return job.Failed, "GPS_FEHLER", ""
	}
	for _, c := range []string{"GPS_FEHLER", "GPS_GEWAEHLT", "GPS_DNS", "GPS_KARTE", "GPS_UPDATE_AUS"} {
		l.ev.Resolve(ctx, c, "gps")
	}
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "gps")
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "verwaltung-gps")
	l.ev.Record(ctx, "GPS_ABGEWAEHLT", "gps")
	return job.Succeeded, "", ""
}

// gpsPlanen lädt eine fehlende oder neue Karte (höchstens ein Versuch je
// Stunde) und prüft täglich, solange GPS auf sein DNS wartet.
func gpsPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string) {
	if stunde := now.UTC().Format("2006-01-02T15"); gpsGewaehlt() && !gpsKarteAktuell() && betriebdb.Einstellung(ctx, l.db, keyGPSKarte, "") != stunde {
		if _, err := l.js.Anlegen(ctx, "gps-karte", "zeitplan"); err == nil {
			betriebdb.SetzeEinstellung(ctx, l.db, keyGPSKarte, stunde, now)
		}
	}
	if betriebdb.Einstellung(ctx, l.db, keyGPSTag, "") == tag {
		return
	}
	p := gpsVorher()
	if !gpsGewaehlt() || p.Aktiv {
		gpsEreignisse(ctx, l, p)
		betriebdb.SetzeEinstellung(ctx, l.db, keyGPSTag, tag, now)
		return
	}
	if _, err := l.js.Anlegen(ctx, "gps-pruefen", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
		betriebdb.SetzeEinstellung(ctx, l.db, keyGPSTag, tag, now)
	}
}
