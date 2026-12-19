package main

// Dienste der Tor-Freigaben (SPEC.md 10.6): die Ablage (Konto fw-torablage),
// der Abgleich der Onion-Instanz (Konto fw-toronion) und die Aufträge des
// Jobausführers.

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
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// brokerOnions spricht die Onion-Operationen des Brokers an.
type brokerOnions struct{}

func (brokerOnions) aufruf(ctx context.Context, op string, args any) (broker.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	r, err := broker.Call(ctx, op, args)
	if err != nil {
		return r, err
	}
	if !r.OK {
		return r, errors.New(r.Meldung)
	}
	return r, nil
}

func (b brokerOnions) Anlegen(ctx context.Context, id string) (string, error) {
	r, err := b.aufruf(ctx, "onion.anlegen", map[string]string{"id": id})
	if err != nil {
		return "", err
	}
	d, _ := r.Daten.(map[string]any)
	adr, _ := d["adresse"].(string)
	return adr, nil
}

func (b brokerOnions) Entfernen(ctx context.Context, id string) error {
	_, err := b.aufruf(ctx, "onion.entfernen", map[string]string{"id": id})
	return err
}

func (b brokerOnions) Liste(ctx context.Context) ([]string, error) {
	r, err := b.aufruf(ctx, "onion.liste", nil)
	if err != nil {
		return nil, err
	}
	d, _ := r.Daten.(map[string]any)
	l, ok := d["ids"].([]any)
	if !ok {
		return nil, errors.New("Antwort des Brokers unlesbar")
	}
	ids := make([]string, 0, len(l))
	for _, x := range l {
		if s, ok := x.(string); ok {
			ids = append(ids, s)
		}
	}
	return ids, nil
}

// torablageCmd startet die Ablage: Onion-Seite über den Socket von systemd,
// API über einen eigenen Socket (Gruppe fw-torablage, Zusatzgruppe der
// Verwaltung).
func torablageCmd(stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Die Ablage der Tor-Freigaben läuft nie als root.")
		return 2
	}
	logger := log.New(stderr, "", 0)
	daten := filepath.Join(tordateien.Mount, "daten")
	vol := volume.Volume{Name: "Tor-Freigaben", Image: tordateien.VolumeImage, Mount: tordateien.Mount}
	a, err := tordateien.Oeffnen(tordateien.Optionen{
		DB: filepath.Join(tordateien.AblageDir, "freigaben.db"), Dir: daten, Onions: brokerOnions{},
		Platz: vol.Frei, Logf: logger.Printf,
	})
	if err != nil {
		fmt.Fprintln(stderr, "Datenbank der Tor-Freigaben nicht nutzbar:", err)
		return 1
	}
	defer a.Schliessen()
	onion, err := verwaltung.SystemdListener()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	os.Remove(tordateien.APISocket)
	api, err := net.Listen("unix", tordateien.APISocket)
	if err != nil {
		fmt.Fprintln(stderr, "API-Socket:", err)
		return 1
	}
	if err := os.Chmod(tordateien.APISocket, 0o660); err != nil {
		fmt.Fprintln(stderr, "API-Socket:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go a.Laufen(ctx)
	apiSrv := &http.Server{Handler: a.API(), ConnContext: tordateien.PeerConnContext,
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	// Downloads bis 1 GB über Tor dauern; nur Kopf und Leerlauf sind begrenzt.
	onionSrv := &http.Server{Handler: a.Onion(), ReadHeaderTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0)}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		apiSrv.Shutdown(c)
		onionSrv.Shutdown(c)
	}()
	fehler := make(chan error, 2)
	go func() { fehler <- apiSrv.Serve(api) }()
	go func() { fehler <- onionSrv.Serve(onion) }()
	if err := <-fehler; err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(stderr, "Ablage der Tor-Freigaben beendet:", err)
		return 1
	}
	return 0
}

// toronionAbgleichCmd läuft als fw-toronion vor dem Start, beim Neuladen
// und nach dem Stopp der Onion-Instanz.
// Mit einer PID (ExecReload, $MAINPID) lädt er Tor danach per SIGHUP neu.
func toronionAbgleichCmd(args []string, stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Der Abgleich der Onion-Instanz läuft nie als root.")
		return 2
	}
	pid := 0
	if len(args) == 1 {
		n, err := strconv.Atoi(args[0])
		if err != nil || n <= 1 {
			fmt.Fprintln(stderr, "Aufruf: familienwoelkchen toronion-abgleich [PID]")
			return 2
		}
		pid = n
	} else if len(args) > 1 {
		fmt.Fprintln(stderr, "Aufruf: familienwoelkchen toronion-abgleich [PID]")
		return 2
	}
	if err := tordateien.OnionAbgleich(tordateien.OnionDienstDir, tordateien.OnionSchluesselDir); err != nil {
		fmt.Fprintln(stderr, "Abgleich der Onion-Dienste:", err)
		return 1
	}
	if pid > 0 {
		if err := syscall.Kill(pid, syscall.SIGHUP); err != nil {
			fmt.Fprintln(stderr, "Tor neu laden:", err)
			return 1
		}
	}
	return 0
}

// --- Aufträge der Tor-Freigaben (Jobausführer, root) ----------------------

const keyTorDateienTag = "tordateien.tag"

// Im Test ersetzbar.
var (
	torDateienInstallation = install.LoadState
	torDateienAnwenden     = install.TorDateienAnwenden
	torDateienZertifikat   = install.TorDateienZertifikatPruefen
	torDateienAnwaehlen    = install.TorDateienAnwaehlen
	torDateienAbwaehlen    = install.TorDateienAbwaehlen
	torDateienGewaehlt     = tordateien.Gewaehlt
	torDateienVorher       = func() tordateien.Pruefung { return tordateien.LiesPruefung(tordateien.PruefungPfad) }
	torDateienCacheLeeren  = func(ctx context.Context, domain string) error {
		return brokerOp(ctx, "dns.cache_leeren", map[string]string{"domain": tordateien.Host(domain)})
	}
	torDateienVergroessern = func(ctx context.Context, um uint64) error { return install.TorDateienDaten.Vergroessern(ctx, um) }
)

// torDateienWahl ist die Wahl der übrigen Komponenten (für die RAM-Prüfung
// beim Wählen im Adminbereich).
func torDateienWahl(st *install.State) map[string]bool {
	return map[string]bool{
		"etherpad":   st.Inputs.Etherpad,
		"lernspiele": lernen.Gewaehlt(),
		"dnsfilter":  st.Inputs.DNSFilter,
		"tor":        install.TorWahlAktuell(st.Inputs.Tor),
	}
}

// torDateienEreignisse hält TORDATEIEN_DNS offen, solange die gewählte
// Komponente auf ihr DNS wartet, und TORDATEIEN_UPDATE_AUS, solange ein
// Update sie mangels Voraussetzung nicht eingeschaltet hat.
func torDateienEreignisse(ctx context.Context, l *laufzeit, p tordateien.Pruefung) {
	gewaehlt := torDateienGewaehlt()
	if gewaehlt && !p.Aktiv {
		l.ev.Record(ctx, "TORDATEIEN_DNS", "tordateien")
	} else {
		l.ev.Resolve(ctx, "TORDATEIEN_DNS", "tordateien")
	}
	if !gewaehlt && p.Grund != "" {
		l.ev.Record(ctx, "TORDATEIEN_UPDATE_AUS", "tordateien")
	} else {
		l.ev.Resolve(ctx, "TORDATEIEN_UPDATE_AUS", "tordateien")
	}
}

func torDateienErgebnis(p tordateien.Pruefung) string {
	b, _ := json.Marshal(p)
	return string(b)
}

func torDateienPruefenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := torDateienInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	torDateienCacheLeeren(ctx, st.Inputs.Domain)
	p, err := torDateienAnwenden(ctx, st, true)
	if err != nil {
		l.ev.Record(ctx, "TORDATEIEN_FEHLER", "tordateien")
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	l.ev.Resolve(ctx, "TORDATEIEN_FEHLER", "tordateien")
	l.js.Fortschritt(ctx, j.ID, 2, 0)
	if p.Aktiv {
		p.Zertifikat = torDateienZertifikat(ctx, st, 90*time.Second)
	}
	torDateienEreignisse(ctx, l, p)
	return job.Succeeded, "", torDateienErgebnis(p)
}

func torDateienAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := torDateienInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	torDateienCacheLeeren(ctx, st.Inputs.Domain)
	trotz := planUnterschreiten(ctx, l, "tordateien-anwahl")
	p, err := torDateienAnwaehlen(ctx, st, torDateienWahl(st), trotz, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) })
	if err != nil {
		l.ev.Record(ctx, "TORDATEIEN_FEHLER", "tordateien")
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	l.ev.Resolve(ctx, "TORDATEIEN_FEHLER", "tordateien")
	l.ev.Resolve(ctx, "TORDATEIEN_ABGEWAEHLT", "tordateien")
	l.ev.Record(ctx, "TORDATEIEN_GEWAEHLT", "tordateien")
	if trotz {
		planUnterschrittenMelden(ctx, l, "torfreigaben")
	}
	torDateienEreignisse(ctx, l, p)
	return job.Succeeded, "", torDateienErgebnis(p)
}

func torDateienAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := torDateienInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	if err := torDateienAbwaehlen(ctx, st, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }); err != nil {
		l.ev.Record(ctx, "TORDATEIEN_FEHLER", "tordateien")
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	for _, c := range []string{"TORDATEIEN_FEHLER", "TORDATEIEN_GEWAEHLT", "TORDATEIEN_DNS", "TORDATEIEN_UPDATE_AUS"} {
		l.ev.Resolve(ctx, c, "tordateien")
	}
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "tordateien")
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "verwaltung-tordateien")
	l.ev.Record(ctx, "TORDATEIEN_ABGEWAEHLT", "tordateien")
	return job.Succeeded, "", ""
}

func torDateienVergroessernAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	um, err := strconv.ParseUint(betriebdb.Einstellung(ctx, l.db, broker.SchluesselTorVergroessern, ""), 10, 64)
	// Die Wahl gilt genau einmal, auch wenn der Auftrag scheitert.
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselTorVergroessern, "", time.Now())
	if err != nil || um == 0 || !torDateienGewaehlt() {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	vorher, err := broker.TorDateienBelegung()
	if err != nil {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	// Seit der Wahl kann Platz verbraucht worden sein: neu prüfen.
	frei, err := broker.TorDateienPlatteFrei()
	if err != nil || frei < um+bedarf.BleibtFrei() {
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 1, 0)
	if err := torDateienVergroessern(ctx, um); err != nil {
		l.ev.Record(ctx, "TORDATEIEN_FEHLER", "tordateien")
		return job.Failed, "TORDATEIEN_FEHLER", ""
	}
	nachher := vorher.Groesse + um
	if b, err := broker.TorDateienBelegung(); err == nil {
		nachher = b.Groesse
	}
	e, _ := json.Marshal(VergroesserungErgebnis{Vorher: vorher.Groesse, Nachher: nachher})
	return job.Succeeded, "", string(e)
}

// torDateienPlanen prüft einmal täglich, solange die gewählte Komponente auf
// ihr DNS wartet, und hält die Ereignisse aktuell.
func torDateienPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string) {
	if betriebdb.Einstellung(ctx, l.db, keyTorDateienTag, "") == tag {
		return
	}
	p := torDateienVorher()
	if !torDateienGewaehlt() || p.Aktiv {
		torDateienEreignisse(ctx, l, p)
		betriebdb.SetzeEinstellung(ctx, l.db, keyTorDateienTag, tag, now)
		return
	}
	if _, err := l.js.Anlegen(ctx, "tordateien-pruefen", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
		betriebdb.SetzeEinstellung(ctx, l.db, keyTorDateienTag, tag, now)
	}
}
