package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// verwaltungCmd startet eine Verwaltungsoberfläche (nur über systemd).
func verwaltungCmd(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("verwaltung", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dienst := fs.String("dienst", "", "admin, mail oder vpn")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || !verwaltung.ValidDienst(*dienst) {
		fmt.Fprintln(stderr, "Aufruf: familienwoelkchen verwaltung --dienst admin|mail|vpn")
		return 2
	}
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Die Verwaltungsoberfläche läuft nie als root.")
		return 2
	}
	b, err := readLimited(zugang.ConfigPath, 64<<10)
	if err != nil {
		fmt.Fprintln(stderr, "Konfiguration nicht lesbar")
		return 1
	}
	var cfg zugang.Config
	if err := json.Unmarshal(b, &cfg); err != nil || cfg.Domain == "" {
		fmt.Fprintln(stderr, "Konfiguration unlesbar")
		return 1
	}
	var tunnel []netip.Prefix
	for _, s := range cfg.TunnelNetze {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			fmt.Fprintln(stderr, "Tunnelnetz unlesbar")
			return 1
		}
		tunnel = append(tunnel, p.Masked())
	}
	credDir := os.Getenv("CREDENTIALS_DIRECTORY")
	kb, err := readLimited(filepath.Join(credDir, "totp-schluessel"), 256)
	if credDir == "" || err != nil {
		fmt.Fprintln(stderr, "TOTP-Schutzschlüssel fehlt (LoadCredential)")
		return 1
	}
	key, err := konto.ParseSealKey(kb)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	st, err := konto.Open(zugang.DBPath(*dienst))
	if err != nil {
		fmt.Fprintln(stderr, "Datenbank nicht nutzbar")
		return 1
	}
	defer st.Close()
	srv, err := verwaltung.New(verwaltung.Config{Dienst: *dienst, Domain: cfg.Domain, TunnelNetze: tunnel,
		Store: st, SealKey: key, Argon2Lock: verwaltung.Argon2Lock})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ln, err := verwaltung.SystemdListener()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Serve(ctx, ln); err != nil {
		fmt.Fprintln(stderr, "Verwaltung beendet:", err)
		return 1
	}
	return 0
}

// verwaltungKontoCmd ist der Kindprozess für Installer und Notfallbefehl.
func verwaltungKontoCmd(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("verwaltung-konto", flag.ContinueOnError)
	fs.SetOutput(stdout)
	dienst := fs.String("dienst", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 1
	}
	return zugang.ChildMain(*dienst, os.Stdin, stdout)
}

// resetZugaenge sind die Zugänge des Notfallbefehls; „tor“ ist der Zugang der
// Tor-Freigaben unter tor.HAUPTDOMAIN (intern Dienst tordateien).
var resetZugaenge = []string{"admin", "mail", "vpn", "tor", "gps", "nextcloud-hausmeister"}

// accountReset ist der einzige Notfallweg für verlorene Verwaltungszugänge
// (SPEC.md 7.3): nur Root, nur interaktiv, mit Bestätigung durch Eingabe des
// Zugangsnamens. Es gibt keinen Web-, API- oder Brokerweg.
func accountReset(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || !contains(resetZugaenge, args[0]) {
		fmt.Fprintln(stderr, "Aufruf: sudo familienwoelkchen account-reset "+strings.Join(resetZugaenge, "|"))
		return 2
	}
	// „tor“ ist der Zugang der Tor-Freigaben unter tor.HAUPTDOMAIN.
	z := args[0]
	name := z
	if z == "tor" {
		z = verwaltung.DienstTorDateien
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Der Notfallbefehl läuft nur als root (sudo).")
		return 2
	}
	if !zugang.IsTTY(os.Stdin) || !zugang.IsTTY(os.Stdout) {
		fmt.Fprintln(stderr, "Der Notfallbefehl läuft nur interaktiv in einem Terminal (SSH oder Konsole).")
		return 2
	}
	st, err := install.LoadState()
	if err != nil || st == nil {
		fmt.Fprintln(stderr, "FamilienWölkchen ist auf diesem Server nicht installiert.")
		return 1
	}
	if z == "nextcloud-hausmeister" {
		return accountResetNextcloud(st, stdout, stderr)
	}
	if z == verwaltung.DienstTorDateien && !tordateien.Gewaehlt() {
		fmt.Fprintln(stderr, "Die Tor-Freigaben sind auf diesem Server nicht gewählt (Adminbereich, „Tor-Freigaben“).")
		return 1
	}
	if z == verwaltung.DienstGPS && !gps.Gewaehlt() {
		fmt.Fprintln(stderr, "GPS ist auf diesem Server nicht gewählt (Adminbereich, „GPS“).")
		return 1
	}
	fmt.Fprintf(stdout, `Notfallzurücksetzung des Zugangs „%s“ (%s).

Danach gilt:
  - Passwort, zweiter Faktor, alle Wiederherstellungscodes und alle Sitzungen
    dieses Zugangs sind ungültig;
  - es gibt ein neues Initialpasswort, das nur jetzt angezeigt wird;
  - bei der nächsten Anmeldung sind Passwortwechsel und TOTP-Einrichtung Pflicht;
  - die Zurücksetzung erscheint als Ereignis im Adminbereich.

Zur Bestätigung den Namen des Zugangs eintippen (%s): `, name, verwaltung.DienstTitel[z], name)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != name {
		fmt.Fprintln(stdout, "Abgebrochen. Es wurde nichts verändert.")
		return 1
	}
	pw, pruef, err := zugang.Erzeuge()
	if err != nil {
		fmt.Fprintln(stderr, "Kein Zufall verfügbar:", err)
		return 1
	}
	ctx := context.Background()
	if err := zugang.PrepareDataDir(z); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := zugang.Zuruecksetzen(ctx, install.BinLink, z, pruef); err != nil {
		fmt.Fprintln(stderr, "Zurücksetzen fehlgeschlagen:", err)
		return 1
	}
	evErr := recordRootEvent(ctx, "ACCOUNT_EMERGENCY_RESET", z)
	zugang.Kasten(stdout, "Neues Initialpasswort – nur jetzt sichtbar", []zugang.Eintrag{{
		Zugang: verwaltung.DienstTitel[z], Adresse: "https://" + verwaltung.Unterdomain(z) + "." + st.Inputs.Domain + "/", Benutzer: verwaltung.Benutzer, Passwort: pw}})
	fmt.Fprintln(stdout, "Bitte jetzt sicher notieren, etwa im Passwortmanager. Danach Enter drücken; der Bildschirm wird geleert.")
	bufio.NewReader(os.Stdin).ReadString('\n')
	zugang.LeereBildschirm(stdout)
	fmt.Fprintf(stdout, "Zugang „%s“ zurückgesetzt. Bei der nächsten Anmeldung folgen Passwortwechsel und TOTP-Einrichtung.\n", name)
	if evErr != nil {
		fmt.Fprintln(stdout, "Hinweis: Das Ereignis konnte nicht gespeichert werden:", evErr)
	}
	return 0
}

// recordRootEvent schreibt ein Root-Ereignis direkt in den Betriebsspeicher;
// das funktioniert auch, wenn der Broker nicht läuft.
func recordRootEvent(ctx context.Context, code, comp string) error {
	if err := os.MkdirAll(ereignis.Dir, 0o700); err != nil {
		return err
	}
	s, err := ereignis.Open(ereignis.Path)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Record(ctx, code, comp)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
