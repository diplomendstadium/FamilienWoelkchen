package main

// Dienst der Lernspiele (SPEC.md 10.5): läuft unter fw-lernen ohne
// Netzwerkzugang. systemd übergibt den Websocket (nur Caddy verbindet) und
// den HMAC-Schlüssel der Einladungscodes (LoadCredential); den Socket für
// Adminbereich und Jobausführer legt der Dienst selbst an.

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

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
