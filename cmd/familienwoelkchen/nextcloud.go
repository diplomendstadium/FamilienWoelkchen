package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// rootInteraktiv prüft die Bedingungen der Root-Befehle (SPEC.md 7.3).
func rootInteraktiv(stderr io.Writer) bool {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Dieser Befehl läuft nur als root (sudo).")
		return false
	}
	if !zugang.IsTTY(os.Stdin) || !zugang.IsTTY(os.Stdout) {
		fmt.Fprintln(stderr, "Dieser Befehl läuft nur interaktiv in einem Terminal (SSH oder Konsole).")
		return false
	}
	return true
}

func bestaetigt(stdout io.Writer, wort string) bool {
	fmt.Fprintf(stdout, "Zur Bestätigung „%s“ eintippen: ", wort)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != wort {
		fmt.Fprintln(stdout, "Abgebrochen. Es wurde nichts verändert.")
		return false
	}
	return true
}

// accountResetNextcloud ist der Nextcloud-Teil des Notfallbefehls: neues
// Passwort, TOTP und Wiederherstellungscodes entfernt, alle Sitzungen und
// App-Passwörter gelöscht; die Erzwingung bleibt an. Einen erzwungenen
// Passwortwechsel gibt es in Nextcloud nicht (SPEC.md 7.3, 10.2).
func accountResetNextcloud(st *install.State, stdout, stderr io.Writer) int {
	if !nextcloud.Installiert() {
		fmt.Fprintln(stderr, "Nextcloud ist auf diesem Server nicht eingerichtet. Es wurde nichts verändert.")
		return 1
	}
	fmt.Fprintf(stdout, `Notfallzurücksetzung des Nextcloud-Kontos „hausmeister“.

Danach gilt:
  - das bisherige Passwort, der zweite Faktor, alle Wiederherstellungscodes,
    Sitzungen und App-Passwörter (Sync- und Mobilgeräte) sind ungültig;
  - es gibt ein neues Passwort, das nur jetzt angezeigt wird;
  - bei der nächsten Anmeldung ist die TOTP-Einrichtung Pflicht; das Passwort
    kannst du danach in den persönlichen Einstellungen ändern (empfohlen);
  - Dateien und Freigaben bleiben unverändert;
  - die Zurücksetzung erscheint als Ereignis im Adminbereich.

`)
	if !bestaetigt(stdout, "nextcloud-hausmeister") {
		return 1
	}
	pw, err := konto.GeneratePassword()
	if err != nil {
		fmt.Fprintln(stderr, "Kein Zufall verfügbar:", err)
		return 1
	}
	ctx := context.Background()
	occ := nextcloud.Occ{}
	if err := occ.HausmeisterZuruecksetzen(ctx, pw); err != nil {
		fmt.Fprintln(stderr, "Zurücksetzen fehlgeschlagen:", err)
		return 1
	}
	if err := tokensWirksamWiderrufen(ctx); err != nil {
		fmt.Fprintln(stderr, "Hinweis:", err)
	}
	evErr := recordRootEvent(ctx, "ACCOUNT_EMERGENCY_RESET", "nextcloud")
	zugang.Kasten(stdout, "Neues Nextcloud-Passwort – nur jetzt sichtbar", []zugang.Eintrag{{
		Zugang: "Nextcloud", Adresse: "https://cloud." + st.Inputs.Domain + "/", Benutzer: nextcloud.Hausmeister, Passwort: pw}})
	fmt.Fprintln(stdout, "Bitte jetzt sicher notieren, etwa im Passwortmanager. Danach Enter drücken; der Bildschirm wird geleert.")
	bufio.NewReader(os.Stdin).ReadString('\n')
	zugang.LeereBildschirm(stdout)
	fmt.Fprintln(stdout, "Nextcloud-Konto „hausmeister“ zurückgesetzt. Bei der nächsten Anmeldung folgt die TOTP-Einrichtung.")
	if evErr != nil {
		fmt.Fprintln(stdout, "Hinweis: Das Ereignis konnte nicht gespeichert werden:", evErr)
	}
	return 0
}

// tokensWirksamWiderrufen lädt PHP-FPM neu: Nextcloud hält Tokens bis zu
// 10 Sekunden im lokalen Cache (SPEC.md 10.4). Ohne laufendes PHP-FPM
// genügt Warten.
func tokensWirksamWiderrufen(ctx context.Context) error {
	if err := nextcloud.PHPNeuLaden(ctx); err != nil {
		time.Sleep(21 * time.Second)
		return errors.New("PHP-FPM ließ sich nicht neu laden; 21 Sekunden gewartet")
	}
	return nil
}

// nextcloudCmd sind die Root-Befehle für Nextcloud.
func nextcloudCmd(args []string, stdout, stderr io.Writer) int {
	aufruf := "Aufruf: sudo familienwoelkchen nextcloud faktor-zuruecksetzen KONTO | volume-vergroessern"
	if len(args) == 0 {
		fmt.Fprintln(stderr, aufruf)
		return 2
	}
	if !rootInteraktiv(stderr) {
		return 2
	}
	if !nextcloud.Installiert() {
		fmt.Fprintln(stderr, "Nextcloud ist auf diesem Server nicht eingerichtet.")
		return 1
	}
	switch {
	case args[0] == "faktor-zuruecksetzen" && len(args) == 2:
		return faktorZuruecksetzen(args[1], stdout, stderr)
	case args[0] == "volume-vergroessern" && len(args) == 1:
		return volumeVergroessern(stdout, stderr)
	}
	fmt.Fprintln(stderr, aufruf)
	return 2
}

// faktorZuruecksetzen setzt den zweiten Faktor eines Familienkontos zurück
// (SPEC.md 10.4, Entscheidung des Herausgebers: nur als Root-Befehl).
func faktorZuruecksetzen(uid string, stdout, stderr io.Writer) int {
	if !nextcloud.KontoRe.MatchString(uid) {
		fmt.Fprintln(stderr, "Ungültiger Kontoname.")
		return 2
	}
	ctx := context.Background()
	occ := nextcloud.Occ{}
	ok, err := occ.KontoVorhanden(ctx, uid)
	if err != nil {
		fmt.Fprintln(stderr, "Nextcloud nicht erreichbar:", err)
		return 1
	}
	if !ok {
		fmt.Fprintf(stderr, "Das Nextcloud-Konto „%s“ gibt es nicht. Es wurde nichts verändert.\n", uid)
		return 1
	}
	fmt.Fprintf(stdout, `Zweiten Faktor des Nextcloud-Kontos „%s“ zurücksetzen.

Danach gilt:
  - TOTP und alle Wiederherstellungscodes des Kontos sind entfernt;
  - alle Sitzungen und App-Passwörter (Sync- und Mobilgeräte) sind ungültig;
  - das Passwort bleibt; bei der nächsten Anmeldung ist die TOTP-Einrichtung Pflicht;
  - die Zurücksetzung erscheint als Ereignis im Adminbereich.

Tipp: Prüfe vorher auf einem zweiten Weg (Telefon, persönlich), dass die Bitte
wirklich von dieser Person kommt.

`, uid)
	if !bestaetigt(stdout, uid) {
		return 1
	}
	if err := occ.FaktorZuruecksetzen(ctx, uid); err != nil {
		fmt.Fprintln(stderr, "Zurücksetzen fehlgeschlagen:", err)
		return 1
	}
	if err := tokensWirksamWiderrufen(ctx); err != nil {
		fmt.Fprintln(stdout, "Hinweis:", err)
	}
	if err := recordRootEvent(ctx, "NEXTCLOUD_FAKTOR_ZURUECKGESETZT", "nextcloud"); err != nil {
		fmt.Fprintln(stdout, "Hinweis: Das Ereignis konnte nicht gespeichert werden:", err)
	}
	fmt.Fprintf(stdout, "Zweiter Faktor von „%s“ entfernt; Sitzungen und App-Passwörter sind ungültig.\n", uid)
	return 0
}

// volumeVergroessern erweitert das Nextcloud-Volume um eine gewählte Zahl von
// GB; danach müssen weiterhin alle übrigen Bereiche des Plattenplans Platz
// haben (SPEC.md 10.3).
func volumeVergroessern(stdout, stderr io.Writer) int {
	var s syscall.Statfs_t
	if err := syscall.Statfs(nextcloud.StateDir, &s); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	b, err := nextcloud.LeseBelegung(nextcloud.VolumeImage)
	if err != nil {
		fmt.Fprintln(stderr, "Nextcloud-Volume nicht lesbar:", err)
		return 1
	}
	p, err := nextcloud.Waehlbar(s.Bavail*uint64(s.Bsize), preflight.FreiNachNextcloud(), nextcloud.GB)
	if err != nil {
		fmt.Fprintf(stdout, "Keine Vergrößerung möglich: Auf der Festplatte müssen %s für die übrigen Bereiche frei bleiben (%v).\n",
			nextcloud.GBText(preflight.FreiNachNextcloud()), err)
		return 1
	}
	fmt.Fprintf(stdout, `Nextcloud-Volume jetzt:                          %s
Freier Platz auf der Festplatte:                 %s
Mindestens frei für alle übrigen Bereiche:       %s
Sinnvoll frei für größere Updates und Postfächer: %s
Möglich: 1 bis %d GB zusätzlich, Empfehlung %d GB. Verkleinern ist später nicht möglich.

`, nextcloud.GBText(b.Groesse), nextcloud.GBText(p.Frei), nextcloud.GBText(p.RestMin), nextcloud.GBText(p.RestEmpfohlen), p.MaxGB(), p.EmpfohlenGB())
	fmt.Fprintf(stdout, "Um wie viele GB vergrößern? [%d]: ", p.EmpfohlenGB())
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	gb := p.EmpfohlenGB()
	if t := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(line)), "gb")); t != "" {
		if gb, err = strconv.Atoi(t); err != nil {
			fmt.Fprintln(stdout, "Keine ganze Zahl. Es wurde nichts verändert.")
			return 1
		}
	}
	um, err := p.Waehle(gb, nextcloud.GB)
	if err != nil {
		fmt.Fprintln(stdout, "Nicht möglich:", err, "– es wurde nichts verändert.")
		return 1
	}
	fmt.Fprintf(stdout, "Das Nextcloud-Volume wächst von %s um %s auf %s.\n\n", nextcloud.GBText(b.Groesse), nextcloud.GBText(um), nextcloud.GBText(b.Groesse+um))
	if !bestaetigt(stdout, "vergroessern") {
		return 1
	}
	if err := nextcloud.Vergroessern(context.Background(), um); err != nil {
		fmt.Fprintln(stderr, "Vergrößerung fehlgeschlagen:", err)
		return 1
	}
	frei, gesamt, _ := nextcloud.VolumeFrei()
	fmt.Fprintf(stdout, "Fertig. Nextcloud-Volume: %s, davon %s frei.\n", nextcloud.GBText(gesamt), nextcloud.GBText(frei))
	return 0
}
