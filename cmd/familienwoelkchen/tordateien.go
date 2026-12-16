package main

// Dienste der Tor-Freigaben (SPEC.md 10.6): die Ablage (Konto fw-torablage)
// und der Abgleich der Onion-Instanz (Konto fw-toronion).

import (
	"context"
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

	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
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
// API über einen eigenen Socket (Gruppe fw-torablage-api).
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
func toronionAbgleichCmd(stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Der Abgleich der Onion-Instanz läuft nie als root.")
		return 2
	}
	if err := tordateien.OnionAbgleich(tordateien.OnionDienstDir, tordateien.OnionSchluesselDir); err != nil {
		fmt.Fprintln(stderr, "Abgleich der Onion-Dienste:", err)
		return 1
	}
	return 0
}
