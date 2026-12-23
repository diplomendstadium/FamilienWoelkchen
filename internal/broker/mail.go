package broker

// Mailserver (S8): Arbeiten an den Postfächern. Die Postfächer gehören
// fw-vmail (0700), die Submission-Prozesse postfix; der Broker hat keine
// Capabilities und darf beides nicht. Er startet dafür über systemd-run
// einen kurzen, gehärteten Prozess unter dem zuständigen Konto mit festen
// Argumenten (familienwoelkchen mail-postfach …). Der Maildienst (fw-maild)
// ruft nur diese festen Operationen auf.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// AlsKonto führt „familienwoelkchen mail-postfach ARGS“ unter konto aus und
// liefert die Standardausgabe (für Tests ersetzbar). schreiben sind die
// einzigen beschreibbaren Pfade.
var AlsKonto = func(ctx context.Context, konto string, schreiben []string, args ...string) ([]byte, error) {
	a := []string{"--quiet", "--wait", "--pipe", "--collect", "--uid=" + konto, "--gid=" + konto,
		"-p", "NoNewPrivileges=yes", "-p", "CapabilityBoundingSet=", "-p", "ProtectSystem=strict", "-p", "ProtectHome=yes",
		"-p", "PrivateTmp=yes", "-p", "PrivateDevices=yes", "-p", "PrivateNetwork=yes", "-p", "RestrictAddressFamilies=AF_UNIX",
		"-p", "MemoryMax=64M", "-p", "RuntimeMaxSec=120"}
	for _, p := range schreiben {
		a = append(a, "-p", "ReadWritePaths="+p)
	}
	a = append(a, "/usr/local/sbin/familienwoelkchen", "mail-postfach")
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemd-run", Args: append(a, args...), Timeout: 150 * time.Second, MaxOutput: 4 << 20})
	if err != nil {
		return nil, err
	}
	if r.ExitCode != 0 {
		return nil, errors.New("mail-postfach " + args[0] + ": " + sysx.Short(r.Stderr))
	}
	return r.Stdout, nil
}

// loginGueltig: nur Zeichen, die ein Anmeldename haben kann (Adresse), ohne
// „*“ und „?“: doveadm kick liest sie als Muster und beendete fremde Sitzungen.
func loginGueltig(s string) bool {
	if s == "" || len(s) > 320 || !strings.Contains(s, "@") || strings.HasPrefix(s, "-") {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune(".@_+-!#$%&'/=^`{|}~", c)) {
			return false
		}
	}
	return true
}

// warnPause: Am Kontingent vorbei gibt es je Postfach höchstens eine Mail am
// Tag (der Maildienst warnt täglich ab 8 Uhr, deshalb etwas weniger als 24 h).
const warnPause = 20 * time.Hour

var (
	warnMu     sync.Mutex
	warnLetzte = map[int64]time.Time{}
)

// warnungFrei meldet, ob jetzt abgelegt werden darf, und merkt den Zeitpunkt.
func warnungFrei(id int64, jetzt time.Time) bool {
	warnMu.Lock()
	defer warnMu.Unlock()
	for k, t := range warnLetzte {
		if jetzt.Sub(t) >= warnPause {
			delete(warnLetzte, k)
		}
	}
	if _, ok := warnLetzte[id]; ok {
		return false
	}
	warnLetzte[id] = jetzt
	return true
}

func init() {
	nurMaild := []string{"root", "fw-maild"}
	operations["mail.belegung"] = operation{allowed: nurMaild,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				IDs []int64 `json:"ids"`
			}
			if err := strictjson.Decode(raw, 64<<10, &a); err != nil {
				return nil, err
			}
			if len(a.IDs) == 0 || len(a.IDs) > 2000 {
				return map[string]mail.Belegung{}, nil
			}
			args := []string{"belegung"}
			for _, id := range a.IDs {
				if id <= 0 {
					return nil, errors.New("Postfach-ID ungültig")
				}
				args = append(args, strconv.FormatInt(id, 10))
			}
			out, err := AlsKonto(ctx, mail.PostfachKonto, nil, args...)
			if err != nil {
				return nil, err
			}
			var b map[string]mail.Belegung
			if err := strictjson.Decode(out, 4<<20, &b); err != nil {
				return nil, err
			}
			return b, nil
		}}
	// Größe der Postfix-Warteschlange (lesend als postfix, ohne Netz).
	operations["mail.warteschlange"] = operation{allowed: nurMaild,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			out, err := AlsKonto(ctx, "postfix", nil, "warteschlange")
			if err != nil {
				return nil, err
			}
			var b struct {
				Bytes int64 `json:"bytes"`
				Mails int64 `json:"mails"`
			}
			if err := strictjson.Decode(out, 256, &b); err != nil {
				return nil, err
			}
			return b, nil
		}}
	operations["mail.postfach.loeschen"] = operation{allowed: nurMaild,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID int64 `json:"id"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			if a.ID <= 0 {
				return nil, errors.New("Postfach-ID ungültig")
			}
			_, err := AlsKonto(ctx, mail.PostfachKonto, []string{mail.PostfachDir}, "loeschen", strconv.FormatInt(a.ID, 10))
			return nil, err
		}}
	// Warnmail an ein volles Postfach am Kontingent vorbei ablegen
	// (SPEC.md 15.2). Der Maildienst nennt nur Postfach und Kontingent; Text,
	// Absender und Belegung bestimmt der Helfer selbst (Audit v2.3, M-11).
	operations["mail.warnung.ablegen"] = operation{allowed: nurMaild,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID         int64  `json:"id"`
				Login      string `json:"login"`
				Kontingent int64  `json:"kontingent"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if a.ID <= 0 || a.Kontingent <= 0 || !loginGueltig(a.Login) {
				return nil, errors.New("Warnmail ungültig")
			}
			if !warnungFrei(a.ID, Now()) {
				return nil, errors.New("Dieses Postfach hat heute schon eine Warnmail bekommen")
			}
			_, err := AlsKonto(ctx, mail.PostfachKonto, []string{mail.PostfachDir}, "ablegen", strconv.FormatInt(a.ID, 10), a.Login, strconv.FormatInt(a.Kontingent, 10))
			return nil, err
		}}
	operations["mail.sitzungen.beenden"] = operation{allowed: nurMaild,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Login string `json:"login"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			if !loginGueltig(a.Login) {
				return nil, errors.New("Anmeldename ungültig")
			}
			// doveadm kick spricht Dovecots Socket als root an (ohne
			// Capabilities möglich); 68: niemand angemeldet.
			r, err := sysx.Run(ctx, sysx.Cmd{Prog: "doveadm", Args: []string{"kick", a.Login}, Timeout: 30 * time.Second})
			if err != nil || (r.ExitCode != 0 && r.ExitCode != 68) {
				return nil, errors.New("IMAP-Sitzungen nicht beendet")
			}
			if _, err := AlsKonto(ctx, "postfix", nil, "submission-beenden"); err != nil {
				return nil, err
			}
			return nil, nil
		}}
}
