package main

// Umzugsmodus (SPEC.md 17.6): Vor einem Vollbackup für den Umzug hält der
// Server alle Dienste mit Nutzerdaten an und lässt sie danach angehalten, bis
// der Betreiber sie im Adminbereich freigibt oder den Server neu installiert.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// umzugOffen meldet, ob der Server für einen Umzug angehalten ist.
func umzugOffen() bool {
	_, offen := sicherung.LeseUmzug()
	return offen
}

// Im Test ersetzbar.
var (
	umzugSystemctl = func(ctx context.Context, args ...string) error {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 3 * time.Minute})
		if err == nil && r.ExitCode != 0 {
			err = fmt.Errorf("systemctl %s: Exitcode %d", args[0], r.ExitCode)
		}
		return err
	}
	umzugWarteschlange = func() (unterwegs, wartend int, err error) { return mail.WarteschlangeStand(mail.SpoolDir) }
	umzugZustellen     = func(ctx context.Context) {
		sysx.Run(ctx, sysx.Cmd{Prog: "postqueue", Args: []string{"-f"}, Timeout: 30 * time.Second})
	}
	umzugPause = time.Second
	// umzugGewaehlt nennt die Units dieser Installation.
	umzugGewaehlt = func() []string {
		da := map[string]bool{
			"postfix.service": mail.Installiert(), "dovecot.service": mail.Installiert(),
			etherpad.Unit:     etherpad.Installiert(),
			lernen.SocketUnit: lernen.Gewaehlt(), lernen.Unit: lernen.Gewaehlt(),
			"familienwoelkchen-xmpppin.socket": xmpp.Gewaehlt(), xmpp.PinUnit: xmpp.Gewaehlt(), xmpp.Unit: xmpp.Gewaehlt(),
			gps.OrtungSocketUnit: gps.Installiert(), gps.OrtungUnit: gps.Installiert(),
		}
		var l []string
		for _, u := range sicherung.UmzugUnits {
			if da[u] {
				l = append(l, u)
			}
		}
		return l
	}
)

// umzugFrist ist die Zeit je Anlauf, in der die Warteschlange leer werden soll.
const umzugFrist = 90 * time.Second

// mailLeeren stellt zu, was noch in Arbeit ist, und stoppt dann Postfix. Es
// liefert die Zahl der Mails, die auf fremde Server warten: Sie lassen sich
// hier nicht erzwingen und gehören zu keiner Sicherung.
func mailLeeren(ctx context.Context) (wartend int, err error) {
	for range 3 {
		umzugZustellen(ctx)
		ende := time.Now().Add(umzugFrist)
		for {
			n, _, err := umzugWarteschlange()
			if err != nil {
				return 0, err
			}
			if n == 0 || time.Now().After(ende) {
				break
			}
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(umzugPause):
			}
		}
		if err := umzugSystemctl(ctx, "stop", "postfix.service"); err != nil {
			return 0, err
		}
		n, w, err := umzugWarteschlange()
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return w, nil
		}
		// Zwischen Messung und Stopp kam noch eine Mail an: erst zustellen.
		if err := umzugSystemctl(ctx, "start", "postfix.service"); err != nil {
			return 0, err
		}
	}
	return 0, errors.New("die Mailwarteschlange wurde nicht leer")
}

// umzugBeginnen hält alle Dienste mit Nutzerdaten an. Nextcloud setzt danach
// ihr Sicherungsadapter in den Wartungsmodus.
func umzugBeginnen(ctx context.Context) error {
	units := umzugGewaehlt()
	s := sicherung.UmzugStand{Seit: time.Now().Unix()}
	if slices.Contains(units, "postfix.service") {
		var err error
		if s.Warteschlange, err = mailLeeren(ctx); err != nil {
			return err
		}
	}
	// Ab jetzt startet keine der Units mehr, auch nicht nach einem Neustart.
	if err := sicherung.SchreibeUmzug(s); err != nil {
		return err
	}
	for _, u := range units {
		if err := umzugSystemctl(ctx, "stop", u); err != nil {
			return err
		}
	}
	// Etherpad schließt seine Daten sauber, endet nach dem Stoppen aber mit Code
	// 1 (offene Zeitgeber im Upstream). Das ist kein Ausfall.
	umzugSystemctl(ctx, append([]string{"reset-failed"}, units...)...)
	return nil
}

// umzugFreigeben hebt die Startsperre auf und startet die Dienste
// (wiederholbar).
func umzugFreigeben(ctx context.Context) error {
	if err := sicherung.UmzugEntfernen(); err != nil {
		return err
	}
	var fehler []error
	if nextcloud.Installiert() {
		_, err := nextcloud.Adapter{}.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
		fehler = append(fehler, err)
	}
	units := umzugGewaehlt()
	for i := len(units) - 1; i >= 0; i-- {
		fehler = append(fehler, umzugSystemctl(ctx, "start", units[i]))
	}
	return errors.Join(fehler...)
}

func umzugEndeAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	if err := umzugFreigeben(ctx); err != nil {
		return job.Failed, "UMZUG_FREIGABE", ""
	}
	return job.Succeeded, "", ""
}
