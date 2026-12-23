package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

const schluesselAufruf = `Aufruf:
  sudo familienwoelkchen sicherungsschluessel zeigen
  sudo familienwoelkchen sicherungsschluessel neu
  sudo familienwoelkchen sicherungsschluessel eintragen age1…`

// sicherungsschluesselCmd ist der einzige Weg, den Empfänger der Sicherungen
// festzulegen (SPEC.md 3.3.2, 17.2; Audit v2.3, H-1). Die Adminoberfläche und
// ihr Konto fw-admin können ihn nur anzeigen: Wer sie übernimmt, soll
// Sicherungen nicht für sich selbst verschlüsseln lassen können.
func sicherungsschluesselCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || !(len(args) == 1 && (args[0] == "zeigen" || args[0] == "neu") || len(args) == 2 && args[0] == "eintragen") {
		fmt.Fprintln(stderr, schluesselAufruf)
		return 2
	}
	eigener := ""
	if args[0] == "eintragen" {
		r, err := sicherung.ParseEmpfaenger(args[1])
		if err != nil {
			fmt.Fprintln(stderr, "Das ist kein klassischer age-Empfänger (age1…, höchstens 100 Zeichen). Post-Quanten-Schlüssel (age1pq1…) werden nicht unterstützt; mit age ab Version 1.4 einen Schlüssel mit „age-keygen -pq=false“ erzeugen. Den privaten Schlüssel (AGE-SECRET-KEY-…) nie auf dem Server eingeben.")
			return 2
		}
		eigener = r.String()
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "Der Befehl läuft nur als root (sudo).")
		return 2
	}
	if args[0] != "zeigen" && (!zugang.IsTTY(os.Stdin) || !zugang.IsTTY(os.Stdout)) {
		fmt.Fprintln(stderr, "Der Schlüssel lässt sich nur interaktiv in einem Terminal ändern (SSH oder Konsole).")
		return 2
	}
	if st, err := install.LoadState(); err != nil || st == nil {
		fmt.Fprintln(stderr, "FamilienWölkchen ist auf diesem Server nicht installiert.")
		return 1
	}
	st, err := ereignis.Open(ereignis.Path)
	if err != nil {
		fmt.Fprintln(stderr, "Betriebsspeicher nicht lesbar:", err)
		return 1
	}
	defer st.Close()
	return sicherungsschluessel(context.Background(), st, args[0], eigener, bufio.NewReader(os.Stdin), stdout, stderr)
}

func sicherungsschluessel(ctx context.Context, st *ereignis.Store, befehl, eigener string, ein *bufio.Reader, stdout, stderr io.Writer) int {
	alt := betriebdb.Einstellung(ctx, st.DB(), keyEmpfaenger, "")
	if befehl == "zeigen" {
		if alt == "" {
			fmt.Fprintln(stdout, "Es ist noch kein Sicherungsschlüssel hinterlegt. Erzeugen mit: sudo familienwoelkchen sicherungsschluessel neu")
			return 0
		}
		fmt.Fprintln(stdout, "Sicherungen werden für diesen öffentlichen Schlüssel verschlüsselt:")
		fmt.Fprintln(stdout, alt)
		fmt.Fprintln(stdout, "Vergleiche ihn mit deinem Schlüssel: „age-keygen -y SCHLÜSSELDATEI“ zeigt auf deinem Rechner den zugehörigen öffentlichen.")
		return 0
	}
	fmt.Fprintln(stdout, "Sicherungsschlüssel festlegen.")
	fmt.Fprintln(stdout)
	if alt != "" {
		fmt.Fprintln(stdout, "Bisher hinterlegt:", alt)
	}
	if eigener != "" {
		fmt.Fprintln(stdout, "Neu:              ", eigener)
	}
	fmt.Fprintln(stdout, `
Danach gilt:
  - neue Sicherungen sind nur mit dem neuen privaten Schlüssel lesbar;
  - vorhandene Sicherungen brauchen weiter den bisherigen privaten Schlüssel;
  - der Wechsel erscheint als Ereignis im Adminbereich.`)
	if befehl == "neu" {
		fmt.Fprintln(stdout, "  - der private Schlüssel wird nur jetzt angezeigt; der Server bewahrt ihn nicht auf.")
	}
	fmt.Fprint(stdout, "\nZur Bestätigung „sicherung“ eintippen: ")
	if z, _ := ein.ReadString('\n'); strings.TrimSpace(z) != "sicherung" {
		fmt.Fprintln(stdout, "Abgebrochen. Es wurde nichts verändert.")
		return 1
	}
	neu := eigener
	if befehl == "neu" {
		privat, empf, err := sicherung.NeuerSchluessel()
		if err != nil {
			fmt.Fprintln(stderr, "Kein Zufall verfügbar:", err)
			return 1
		}
		neu = empf
		fmt.Fprintf(stdout, "\nDein privater Sicherungsschlüssel – nur jetzt sichtbar:\n\n%s\n\nÖffentlicher Schlüssel (darf jeder kennen):\n%s\n\n", privat, empf)
		fmt.Fprint(stdout, "Speichere den privaten Schlüssel getrennt vom Server, etwa im Passwortmanager und auf\nPapier. Ohne ihn lassen sich deine Sicherungen nicht wiederherstellen.\nDanach „notiert“ eintippen; erst dann gilt er, und der Bildschirm wird geleert: ")
		z, _ := ein.ReadString('\n')
		zugang.LeereBildschirm(stdout)
		if strings.TrimSpace(z) != "notiert" {
			fmt.Fprintln(stdout, "Abgebrochen. Es wurde nichts verändert; der angezeigte Schlüssel gilt nicht.")
			return 1
		}
	}
	if err := betriebdb.SetzeEinstellung(ctx, st.DB(), keyEmpfaenger, neu, time.Now()); err != nil {
		fmt.Fprintln(stderr, "Der Schlüssel konnte nicht gespeichert werden:", err)
		return 1
	}
	fmt.Fprintln(stdout, "Hinterlegt:", neu)
	if err := st.Record(ctx, "SICHERUNG_SCHLUESSEL_GEAENDERT", "system"); err != nil {
		fmt.Fprintln(stdout, "Hinweis: Das Ereignis konnte nicht gespeichert werden:", err)
	}
	return 0
}
