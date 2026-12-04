package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

// Mailserver (S8): Maildienst (fw-maild) und Zertifikatsadapter (root).

// mailDienstCmd startet den Maildienst. P1: TLS-Richtlinie für Postfix.
func mailDienstCmd(stderr io.Writer) int {
	if !dienstKonto(mail.Konto, stderr) {
		return 2
	}
	pf, err := user.Lookup("postfix")
	if err != nil {
		fmt.Fprintln(stderr, "Konto postfix fehlt:", err)
		return 1
	}
	pfUID, _ := strconv.Atoi(pf.Uid)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Remove(mail.TLSSocket)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: mail.TLSSocket, Net: "unix"})
	if err != nil {
		fmt.Fprintln(stderr, "Socket:", err)
		return 1
	}
	// Zugriff prüft SO_PEERCRED: nur Postfix (proxymap) und root.
	if err := os.Chmod(mail.TLSSocket, 0o666); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	tr := &mail.TLSRichtlinie{DNS: mail.LokalerDNS("127.0.0.1:53"), STS: mail.HTTPSTS()}
	srv := &mail.SocketmapServer{
		Tabellen: map[string]mail.Tabelle{mail.TLSMapName: tr.Nachschlagen},
		Erlaubt: func(c *net.UnixConn) bool {
			uid, err := mail.PeerUID(c)
			return err == nil && (uid == pfUID || uid == 0)
		},
		Zeitlimit: 30 * time.Second,
		Logf:      log.Printf,
	}
	sdNotify("READY=1")
	if err := srv.Bedienen(ctx, l); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// mailZertifikatCmd übernimmt das Zertifikat für mail.HAUPTDOMAIN von Caddy
// und lädt Postfix und Dovecot bei Änderung neu (Timer, SPEC.md 15.5).
func mailZertifikatCmd(stdout, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "nur als root")
		return 2
	}
	st, err := install.LoadState()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		fmt.Fprintln(stderr, "Installationszustand fehlt")
		return 1
	}
	neu, err := install.MailZertifikat(context.Background(), st.Inputs.Domain)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if neu {
		fmt.Fprintln(stdout, "Neues Zertifikat für", mail.Hostname(st.Inputs.Domain), "übernommen.")
	}
	return 0
}
