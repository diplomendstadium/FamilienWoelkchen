package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/emersion/go-milter"
)

// Mailserver (S8): Maildienst (fw-maild) und Zertifikatsadapter (root).

// mailDienstCmd startet den Maildienst: Mailbestand, Postfix-Tabellen,
// TLS-Richtlinie und Socket der Mailoberfläche.
func mailDienstCmd(stderr io.Writer) int {
	if !dienstKonto(mail.Konto, stderr) {
		return 2
	}
	var k mail.Konfig
	if !liesKonfig(mail.KonfigPfad, &k, stderr) {
		return 1
	}
	if k.Domain == "" {
		fmt.Fprintln(stderr, "Konfiguration ohne Domain")
		return 1
	}
	pf, err := user.Lookup("postfix")
	if err != nil {
		fmt.Fprintln(stderr, "Konto postfix fehlt:", err)
		return 1
	}
	pfUID, _ := strconv.Atoi(pf.Uid)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := mail.OeffneStore(mail.DBPfad, k.Domain)
	if err != nil {
		fmt.Fprintln(stderr, "Mailbestand:", err)
		return 1
	}
	defer st.DB.Close()
	dnsAbfrage := mail.LokalerDNS("127.0.0.1:53")
	d := &mail.Dienst{K: k, S: st, DNS: dnsAbfrage,
		Broker: func(ctx context.Context, op string, args, aus any) error {
			r, err := broker.Call(ctx, op, args)
			if err != nil {
				return err
			}
			if !r.OK {
				return errors.New(r.Code + ": " + r.Meldung)
			}
			if aus == nil || r.Daten == nil {
				return nil
			}
			b, err := json.Marshal(r.Daten)
			if err != nil {
				return err
			}
			return json.Unmarshal(b, aus)
		},
		PlatteKritisch: func() bool { return platte.LiesStufeDatei(platte.StufeDatei) >= platte.D4 },
		PlatteEng:      func() bool { return platte.LiesStufeDatei(platte.StufeDatei) >= platte.D3 },
		Logf:           log.Printf}
	if err := d.Vorbereiten(ctx); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	// Postfix-Sockets: Zugriff prüft SO_PEERCRED (nur Postfix' proxymap und
	// root); der Modus erlaubt das Verbinden, weil proxymap nicht in einer
	// gemeinsamen Gruppe läuft.
	nurPostfix := func(c *net.UnixConn) bool {
		uid, err := mail.PeerUID(c)
		return err == nil && (uid == pfUID || uid == 0)
	}
	tr := &mail.TLSRichtlinie{DNS: dnsAbfrage, STS: mail.HTTPSTS()}
	for _, x := range []struct {
		pfad     string
		tabellen map[string]mail.Tabelle
	}{
		{mail.TLSSocket, map[string]mail.Tabelle{mail.TLSMapName: tr.Nachschlagen}},
		{mail.MapSocket, d.Tabellen()},
	} {
		os.Remove(x.pfad)
		l, err := net.ListenUnix("unix", &net.UnixAddr{Name: x.pfad, Net: "unix"})
		if err != nil {
			fmt.Fprintln(stderr, "Socket:", err)
			return 1
		}
		if err := os.Chmod(x.pfad, 0o666); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		srv := &mail.SocketmapServer{Tabellen: x.tabellen, Erlaubt: nurPostfix, Zeitlimit: 30 * time.Second, Logf: log.Printf}
		go func() {
			if err := srv.Bedienen(ctx, l); err != nil && ctx.Err() == nil {
				log.Printf("Socketmap %s: %v", x.pfad, err)
				stop()
			}
		}()
	}
	// Milter: Empfang (Port 25) und Versand (Submission).
	mu := d.Milter()
	mu.StandardPruefer(mail.LokalerResolver("127.0.0.1:53"))
	for _, x := range []struct {
		pfad     string
		neu      func() milter.Milter
		aktionen milter.OptAction
	}{
		{mail.MilterEinSock, mu.NeuerMilterEin, milter.OptAddHeader | milter.OptChangeHeader},
		{mail.MilterAusSock, mu.NeuerMilterAus, milter.OptAddHeader | milter.OptChangeHeader | milter.OptChangeFrom},
	} {
		bedienen, err := mail.MilterLauschen(ctx, x.pfad, nurPostfix, x.neu, x.aktionen)
		if err != nil {
			fmt.Fprintln(stderr, "Milter:", err)
			return 1
		}
		go func() {
			if err := bedienen(); err != nil && ctx.Err() == nil {
				log.Printf("Milter %s: %v", x.pfad, err)
				stop()
			}
		}()
	}
	// Empfangsvermerk im Sammelpostfach (SPEC.md 15.2): LMTP von Postfix,
	// weiter an Dovecot.
	vz := &mail.VermerkZustellung{Sicht: d.Sicht, Dovecot: mail.LMTPSocket, Jetzt: time.Now, Logf: log.Printf}
	vermerk, err := mail.VermerkLauschen(ctx, mail.VermerkSock, nurPostfix, vz)
	if err != nil {
		fmt.Fprintln(stderr, "Empfangsvermerk:", err)
		return 1
	}
	go func() {
		if err := vermerk(); err != nil && ctx.Err() == nil {
			log.Printf("Empfangsvermerk: %v", err)
			stop()
		}
	}()
	// Kontingentprüfung beim RCPT (Policy-Protokoll, SPEC.md 15.2).
	os.Remove(mail.KontingentSock)
	kl, err := net.ListenUnix("unix", &net.UnixAddr{Name: mail.KontingentSock, Net: "unix"})
	if err == nil {
		err = os.Chmod(mail.KontingentSock, 0o666)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Kontingentprüfung:", err)
		return 1
	}
	kp := d.Kontingent(mail.DovecotKontingent(mail.QuotaStatusSocket))
	kp.Erlaubt = nurPostfix
	go func() {
		if err := kp.Bedienen(ctx, kl); err != nil && ctx.Err() == nil {
			log.Printf("Kontingentprüfung: %v", err)
			stop()
		}
	}()
	// Anmeldeschutz für IMAP und Versand (SPEC.md 7.5): Dovecot fragt vor jeder
	// Passwortprüfung. Seine Schnittstelle kennt nur HTTP; das Geheimnis hält
	// andere lokale Konten fern.
	geheim, err := readLimited(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), mail.AnmeldeCredential), 256)
	if err != nil {
		fmt.Fprintln(stderr, "Schlüssel des Anmeldeschutzes fehlt (LoadCredential)")
		return 1
	}
	schutz, err := mail.NeuerAnmeldeschutz(k.TunnelNetze, strings.TrimSpace(string(geheim)), d.Sicht)
	if err != nil {
		fmt.Fprintln(stderr, "Anmeldeschutz:", err)
		return 1
	}
	al, err := net.Listen("tcp", mail.AnmeldeAdresse)
	if err != nil {
		fmt.Fprintln(stderr, "Anmeldeschutz:", err)
		return 1
	}
	go func() {
		if err := schutz.Bedienen(ctx, al); err != nil && ctx.Err() == nil {
			log.Printf("Anmeldeschutz: %v", err)
			stop()
		}
	}()
	ui, err := lokalrpc.Lauschen(mail.Socket, mail.SocketGrp, d.Ops())
	if err != nil {
		fmt.Fprintln(stderr, "Socket:", err)
		return 1
	}
	go ui.Bedienen(ctx)
	sdNotify("READY=1")
	d.Laufen(ctx)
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

// mailPostfachCmd sind die Hilfsarbeiten an den Postfächern, die der Broker
// über systemd-run unter dem zuständigen Konto startet:
//
//	belegung ID…         (fw-vmail) Größe und Mailzahl als JSON
//	loeschen ID          (fw-vmail) Postfachverzeichnis löschen
//	ablegen ID LOGIN KONTINGENT
//	                     (fw-vmail) Warnmail am Kontingent vorbei ablegen
//	submission-beenden   (postfix)  laufende Submission-Prozesse beenden
func mailPostfachCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Aufruf: mail-postfach belegung|loeschen|submission-beenden|warteschlange")
		return 2
	}
	soll := mail.PostfachKonto
	if args[0] == "submission-beenden" || args[0] == "warteschlange" {
		soll = "postfix"
	}
	if u, err := user.Current(); err != nil || u.Username != soll {
		fmt.Fprintln(stderr, "Nur als "+soll+" (über den Broker).")
		return 2
	}
	switch {
	case args[0] == "belegung":
		out := map[string]mail.Belegung{}
		for _, a := range args[1:] {
			id, ok := mail.GueltigeID(a)
			if !ok {
				fmt.Fprintln(stderr, "Postfach-ID ungültig")
				return 2
			}
			b, err := mail.MessePostfach(filepath.Join(mail.PostfachDir, strconv.FormatInt(id, 10)))
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			out[strconv.FormatInt(id, 10)] = b
		}
		json.NewEncoder(stdout).Encode(out)
	case args[0] == "loeschen" && len(args) == 2:
		id, ok := mail.GueltigeID(args[1])
		if !ok {
			fmt.Fprintln(stderr, "Postfach-ID ungültig")
			return 2
		}
		if err := os.RemoveAll(filepath.Join(mail.PostfachDir, strconv.FormatInt(id, 10))); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case args[0] == "ablegen" && len(args) == 4:
		id, ok := mail.GueltigeID(args[1])
		kontingent, err := strconv.ParseInt(args[3], 10, 64)
		if !ok || err != nil {
			fmt.Fprintln(stderr, "Warnmail ungültig")
			return 2
		}
		var k mail.Konfig
		b, err := os.ReadFile(mail.KonfigPfad)
		if err == nil {
			err = json.Unmarshal(b, &k)
		}
		if err == nil {
			err = mail.WarnmailAblegen(mail.PostfachDir, k.Domain, id, args[2], kontingent, time.Now())
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case args[0] == "warteschlange" && len(args) == 1:
		n, m, err := mail.MesseWarteschlange("/var/spool/postfix")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		json.NewEncoder(stdout).Encode(map[string]int64{"bytes": n, "mails": m})
	case args[0] == "submission-beenden" && len(args) == 1:
		fmt.Fprintln(stdout, mail.SubmissionBeenden("/proc"))
	default:
		fmt.Fprintln(stderr, "Aufruf: mail-postfach belegung|loeschen|submission-beenden")
		return 2
	}
	return 0
}
