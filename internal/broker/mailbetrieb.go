package broker

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Mailserver im Betrieb (S8, SPEC.md 16.1, 18.4, 19.2): Überwachung der
// Dienste, auch nach Debian-Updates von Postfix und Dovecot, und Maßnahmen
// der Plattenstufen. Ab D3 lehnen die Milter neue Mails vorübergehend ab
// (Maildienst liest die Stufendatei); im Notbetrieb D4 stoppt der Broker
// Dovecot geordnet: keine Zustellung und keine IMAP-Schreibzugriffe mehr,
// angenommene Mails warten in der Warteschlange.

var mailUnits = map[string]string{
	"postfix.service": "postfix", "dovecot.service": "dovecot", "familienwoelkchen-maild.service": "maild",
}

// MailSteuerung startet und stoppt Dovecot (im Test ersetzbar).
var MailSteuerung = func(ctx context.Context, verb string) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{verb, "dovecot.service"}, Timeout: 2 * time.Minute})
	if err == nil && r.ExitCode != 0 {
		err = fmt.Errorf("systemctl %s dovecot: Exitcode %d", verb, r.ExitCode)
	}
	return err
}

// mailEingerichtet meldet, ob der Installer den Mailserver eingerichtet hat.
var mailEingerichtet = func() bool {
	_, err := os.Stat(mail.KonfigPfad)
	return err == nil
}

func mailAnwenden(ctx context.Context, alt, neu platte.Stufe) {
	if !mailEingerichtet() {
		return
	}
	verb := "start"
	if neu >= platte.D4 {
		verb = "stop"
	} else if alt < platte.D4 {
		return // Dovecot läuft schon; nichts zu tun.
	}
	if err := MailSteuerung(ctx, verb); err != nil {
		if st, e := events(); e == nil {
			st.RecordParam(ctx, "DIENST_AUSGEFALLEN", "system", "dovecot")
		}
	}
}

// mailAbsichtlichGestoppt: ohne Mailserver und für Dovecot im Notbetrieb
// gelten die Units nicht als ausgefallen.
func mailAbsichtlichGestoppt(u string) bool {
	if _, ok := mailUnits[u]; !ok {
		return false
	}
	if !mailEingerichtet() {
		return true
	}
	plMu.Lock()
	d4 := plAut != nil && plAut.Stufe >= platte.D4
	plMu.Unlock()
	return d4 && u == "dovecot.service"
}

func init() {
	for u, p := range mailUnits {
		FixedUnits = append(FixedUnits, u)
		unitParam[u] = p
	}
}
