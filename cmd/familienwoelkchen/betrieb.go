package main

// Befehle des Betriebs (S3): Überwachungsdienst, Jobausführer, vorangestellte
// Protokollauswertung, Selbsttest und Live-Diagnose.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/metrik"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/protokoll"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/selbsttest"
)

func brokerOp(ctx context.Context, op string, args any) error {
	r, err := broker.Call(ctx, op, args)
	if err != nil {
		return err
	}
	if !r.OK {
		return errors.New(r.Code)
	}
	return nil
}

// --- Überwachung (fw-monitor) ---------------------------------------------

// monitorCmd misst alle fünf Sekunden CPU, RAM und Platte, meldet
// Minutenwerte, prüft jede Minute die Dienste und alle zehn Minuten fällige
// Benachrichtigungen. Ein Ausfall der Überwachung blockiert keine
// Datenverarbeitung (SPEC.md 5.3).
func monitorCmd(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var s metrik.Sammler
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	letzteDienste, letzteBenachr := time.Time{}, time.Now().Add(-9*time.Minute)
	call := func(op string, args any) {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := brokerOp(c, op, args); err != nil && ctx.Err() == nil {
			fmt.Fprintf(stderr, "%s: %v\n", op, err)
		}
	}
	for {
		now := time.Now()
		cpu, err1 := metrik.LeseCPU("/proc/stat")
		ram, err2 := metrik.LeseRAM("/proc/meminfo")
		if err1 == nil && err2 == nil {
			if w, ok := s.Stichprobe(now, cpu, ram); ok {
				call("metrik.melden", w)
			}
		}
		call("platte.pruefen", nil)
		if now.Sub(letzteDienste) >= time.Minute {
			letzteDienste = now
			call("dienste.pruefen", nil)
		}
		if now.Sub(letzteBenachr) >= 10*time.Minute {
			letzteBenachr = now
			call("benachrichtigung.pruefen", nil)
		}
		select {
		case <-ctx.Done():
			return 0
		case <-tick.C:
		}
	}
}

// --- Jobausführer (root, bei Bedarf gestartet) ------------------------------

func jobsCmd(stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "nur als root")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		fmt.Fprintln(stderr, "Betriebsspeicher:", err)
		return 1
	}
	defer db.Close()
	ev := ereignis.New(db, nil)
	js := &job.Store{DB: db}
	// Verwaiste Jobs (Absturz, Neustart) anhand ihres Checkpoints beenden.
	verwaist, err := js.Verwaist(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, j := range verwaist {
		js.Abschluss(ctx, j.ID, job.Failed, "JOB_UNTERBROCHEN", "")
		ev.RecordParam(ctx, "JOB_UNTERBROCHEN", "system", j.Art)
	}
	for ctx.Err() == nil {
		j, err := js.Naechster(ctx)
		if errors.Is(err, job.ErrNichtDa) {
			return 0
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		ausfuehren(ctx, js, ev, j)
	}
	return 0
}

type jobFortschritt struct {
	ctx context.Context
	js  *job.Store
	id  int64
	n   int
}

func (f *jobFortschritt) Schritt(i int) { f.js.Fortschritt(f.ctx, f.id, i, i*1000/f.n) }
func (f *jobFortschritt) Herzschlag()   { f.js.Herzschlag(f.ctx, f.id) }
func (f *jobFortschritt) Abbruch() bool { return f.js.AbbruchGewuenscht(f.ctx, f.id) }

func ausfuehren(ctx context.Context, js *job.Store, ev *ereignis.Store, j job.Job) {
	jctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	// Herzschlag alle zwei Sekunden, solange der Ausführer lebt.
	stopBeat := make(chan struct{})
	defer close(stopBeat)
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stopBeat:
				return
			case <-t.C:
				js.Herzschlag(context.Background(), j.ID)
			}
		}
	}()
	fail := func(code string) {
		js.Abschluss(context.Background(), j.ID, job.Failed, code, "")
		ev.RecordParam(context.Background(), "JOB_FEHLGESCHLAGEN", "system", j.Art)
	}
	switch j.Art {
	case "selbsttest":
		if err := js.Setze(jctx, j.ID, job.Running); err != nil {
			fail("JOB_ZUSTAND")
			return
		}
		fp := &jobFortschritt{ctx: jctx, js: js, id: j.ID, n: len(job.Arten[j.Art].Schritte)}
		erg, err := selbsttest.Ausfuehren(jctx, fp)
		if errors.Is(err, context.Canceled) && fp.Abbruch() {
			js.Abschluss(context.Background(), j.ID, job.Cancelled, "", "")
			return
		}
		if err != nil {
			fail("SELBSTTEST_FEHLER")
			return
		}
		cur, _ := js.Holen(jctx, j.ID)
		if cur.Zustand == job.CancelRequested {
			js.Abschluss(context.Background(), j.ID, job.Cancelled, "", "")
			return
		}
		js.Setze(jctx, j.ID, job.Verifying)
		b, err := json.Marshal(erg)
		if err != nil || len(b) > 65536 {
			fail("SELBSTTEST_ERGEBNIS_ZU_GROSS")
			return
		}
		if erg.Anzahl(selbsttest.Problem) > 0 {
			ev.RecordParam(jctx, "SELBSTTEST_PROBLEME", "system", "")
		} else {
			ev.ResolveParam(jctx, "SELBSTTEST_PROBLEME", "system", "")
		}
		if erg.ZertifikatTage >= 0 && erg.ZertifikatTage < 14 {
			ev.RecordParam(jctx, "ZERTIFIKAT_LAEUFT_AB", "system", "")
		} else if erg.ZertifikatTage >= 14 {
			ev.ResolveParam(jctx, "ZERTIFIKAT_LAEUFT_AB", "system", "")
		}
		js.Abschluss(context.Background(), j.ID, job.Succeeded, "", string(b))
	default:
		fail("JOB_ART_UNBEKANNT")
	}
}

// --- Selbsttest im Terminal (root) ------------------------------------------

func selbsttestCmd(stdout, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Der Selbsttest im Terminal läuft nur als root (sudo). Im Adminbereich gibt es dafür einen Knopf.")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := broker.Call(ctx, "job.starten", map[string]string{"art": "selbsttest"})
	if err != nil || !r.OK {
		fmt.Fprintln(stderr, "Der Selbsttest konnte nicht gestartet werden: Systembroker nicht erreichbar.")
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
		fmt.Fprintf(stdout, "Selbsttest %s (%s).\n", job.ZustandText[j.Zustand], j.Fehlercode)
		return 1
	}
	var erg selbsttest.Ergebnis
	json.Unmarshal([]byte(j.Ergebnis), &erg)
	for _, p := range erg.Pruefungen {
		fmt.Fprintf(stdout, "[%s] %s – %s\n    %s\n", selbsttest.StatusText[p.Status], p.Bereich, p.Titel, p.Text)
		if p.Schritt != "" {
			fmt.Fprintf(stdout, "    Nächster Schritt: %s\n", p.Schritt)
		}
	}
	fmt.Fprintf(stdout, "\n%d in Ordnung, %d Hinweise, %d Probleme, %d nicht prüfbar.\n",
		erg.Anzahl(selbsttest.OK), erg.Anzahl(selbsttest.Hinweis), erg.Anzahl(selbsttest.Problem), erg.Anzahl(selbsttest.NichtPruefbar))
	if erg.Anzahl(selbsttest.Problem) > 0 {
		return 3
	}
	return 0
}

// folgeJob zeigt den Fortschritt eines Jobs mit der Terminalanzeige (SPEC.md
// 9.6): Die Animation bewegt sich nur, solange der Ausführer Herzschläge
// schreibt; bleiben sie aus, erscheint der Hinweis ohne Rückmeldung.
func folgeJob(ctx context.Context, stdout io.Writer, id int64) (job.Job, bool) {
	var j job.Job
	if id <= 0 {
		return j, false
	}
	hole := func() bool {
		r, err := broker.Call(ctx, "job.status", map[string]int64{"id": id})
		if err != nil || !r.OK {
			return false
		}
		b, _ := json.Marshal(r.Daten)
		return json.Unmarshal(b, &j) == nil
	}
	if !hole() {
		fmt.Fprintln(stdout, "Auftrag nicht abrufbar.")
		return j, false
	}
	art := job.Arten[j.Art]
	steps := make([]progress.Step, len(art.Schritte))
	for i, s := range art.Schritte {
		steps[i] = progress.Step{Name: s, Max: 3 * time.Minute}
	}
	disp := progress.New(art.Name, steps, progress.Options{Out: stdout})
	disp.Start()
	schritt, beat := -1, int64(0)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		if j.Schritt != schritt && j.Schritt < len(steps) && j.Zustand != job.Queued {
			schritt = j.Schritt
			disp.Begin(schritt, steps[schritt].Name)
		}
		if j.Herzschlag != beat {
			beat = j.Herzschlag
			disp.Heartbeat()
		}
		if job.IsFinal(j.Zustand) {
			disp.Finish(j.Zustand == job.Succeeded, job.ZustandText[j.Zustand])
			return j, true
		}
		select {
		case <-ctx.Done():
			broker.Call(context.Background(), "job.abbrechen", map[string]int64{"id": id})
			disp.Finish(false, "Abbruch angefordert")
			return j, false
		case <-t.C:
		}
		if !hole() {
			disp.Finish(false, "Systembroker nicht erreichbar")
			return j, false
		}
	}
}

// --- Vorangestellte Protokollauswertung (fw-protokoll) ----------------------

func protokollCmd(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pid, _ := strconv.Atoi(os.Getenv("LISTEN_PID"))
	n, _ := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	os.Unsetenv("LISTEN_PID")
	os.Unsetenv("LISTEN_FDS")
	os.Unsetenv("LISTEN_FDNAMES")
	if pid != os.Getpid() || n != 1 {
		fmt.Fprintln(stderr, "kein Syslog-Socket von systemd übergeben (nur über familienwoelkchen-protokoll.socket startbar)")
		return 2
	}
	f := os.NewFile(3, "syslog")
	pc, err := net.FilePacketConn(f)
	f.Close()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	uc, ok := pc.(*net.UnixConn)
	if !ok {
		fmt.Fprintln(stderr, "übergebener Socket ist kein Unix-Datagramm-Socket")
		return 1
	}
	ln, err := protokoll.ListenDiagnose(protokoll.DiagnoseSocket)
	if err != nil {
		fmt.Fprintln(stderr, "Diagnosesocket:", err)
		return 1
	}
	d := &protokoll.Dienst{Broker: brokerOp}
	go d.BedieneDiagnose(ctx, ln)
	if err := d.EmpfangeSyslog(ctx, uc); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// --- Live-Diagnose (root, Terminal) -----------------------------------------

func diagnoseCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "Aufruf: sudo familienwoelkchen diagnose DIENST")
		fmt.Fprintln(stderr, "Dienste: caddy, unbound, chrony, ssh, familienwoelkchen, system")
		return 2
	}
	if _, ok := ereignis.DiagnoseDienste[args[0]]; !ok {
		fmt.Fprintln(stderr, "Unbekannter Dienst. Möglich: caddy, unbound, chrony, ssh, familienwoelkchen, system")
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Die Live-Diagnose ist nur für root (sudo).")
		return 2
	}
	if _, err := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS); err != nil {
		fmt.Fprintln(stderr, "Die Live-Diagnose erscheint nur auf dem Bildschirm; eine Umleitung in Dateien oder Programme ist nicht vorgesehen, weil die Rohausgabe Adressen von Besuchern enthalten kann.")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	var dl net.Dialer
	c, err := dl.DialContext(ctx, "unix", protokoll.DiagnoseSocket)
	if err != nil {
		fmt.Fprintln(stderr, "Die vorangestellte Auswertung ist nicht erreichbar („systemctl status familienwoelkchen-protokoll“).")
		return 1
	}
	defer c.Close()
	req, _ := json.Marshal(protokoll.Anfrage{Dienst: args[0]})
	c.Write(append(req, '\n'))
	rd := bufio.NewReader(c)
	first, err := rd.ReadString('\n')
	if err != nil || first != "OK\n" {
		fmt.Fprintln(stderr, "Abgelehnt:", first)
		return 1
	}
	fmt.Fprintf(stdout, "Live-Diagnose für %s. Beenden mit Strg+C; endet spätestens nach 60 Minuten.\n", ereignis.DiagnoseDienste[args[0]])
	fmt.Fprintln(stdout, "Die Ausgabe kann Adressen von Besuchern enthalten. Gespeichert wird nichts; der Adminbereich zeigt den laufenden Abgriff an.")
	go func() { <-ctx.Done(); c.Close() }()
	io.Copy(stdout, rd)
	fmt.Fprintln(stdout, "\nLive-Diagnose beendet.")
	return 0
}
