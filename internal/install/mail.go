package install

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Mailserver (S8, SPEC.md 15): Postfix und Dovecot aus Debian, eigener
// Maildienst (fw-maild) und Zertifikatsadapter. Port 25 bleibt bis zum
// Nachweis in beide Richtungen für fremde Adressen gesperrt (P4); die
// Ports stehen in der Firewall offen, weil der eingehende Nachweis sie braucht.

// mailDebconf verhindert, dass Debians Postfix-Paket eine eigene
// Grundkonfiguration anlegt; main.cf schreibt der Installer.
const mailDebconf = "postfix postfix/main_mailer_type select No configuration\n"

// postfachDateiDir enthält die Postfachdatei; Gruppe dovecot liest sie,
// fw-maild schreibt sie (ab P2).
var postfachDateiDir = strings.TrimSuffix(mail.PostfachDatei, "/postfaecher")

func (in *installer) mailKonten(ctx context.Context) error {
	for _, k := range []struct{ name, zweck string }{
		{mail.Konto, "Maildienst (ab S8)"}, {mail.PostfachKonto, "Postfaecher (ab S8)"},
	} {
		if _, err := user.Lookup(k.name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+k.zweck, k.name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", k.name); err != nil {
			return err
		}
	}
	return in.run(ctx, "usermod", "--append", "--groups", "fw-broker", mail.Konto)
}

func kontoIDs(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, nil
}

func gruppenID(name string) (int, error) {
	g, err := user.LookupGroup(name)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(g.Gid)
}

// MailZertifikat übernimmt das Zertifikat für mail.DOMAIN von Caddy und lädt
// laufende Maildienste bei Änderung neu.
func MailZertifikat(ctx context.Context, domain string) (bool, error) {
	host := mail.Hostname(domain)
	z, err := mail.ZertifikatSuchen(mail.CaddyZertDir, host, time.Now())
	if err != nil {
		return false, err
	}
	neu, err := mail.ZertifikatAblegen(z, mail.ZertDir)
	if err != nil || !neu {
		return neu, err
	}
	for _, u := range []string{"postfix.service", "dovecot.service"} {
		if r, _ := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", "--quiet", u}, Timeout: 10 * time.Second}); r.ExitCode == 0 {
			if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", u}, Timeout: time.Minute}); err != nil {
				return true, fmt.Errorf("%s nicht neu geladen: %w", u, err)
			}
		}
	}
	return true, nil
}

// mailDaten sind die Werte der Mailvorlagen.
func (in *installer) mailDaten() (map[string]any, error) {
	uid, gid, err := kontoIDs(mail.PostfachKonto)
	if err != nil {
		return nil, err
	}
	host := mail.Hostname(in.st.Inputs.Domain)
	return map[string]any{
		"Host": host, "Domain": in.st.Inputs.Domain, "IPv6": in.st.Inputs.UseIPv6,
		"HostRegex":    regexp.QuoteMeta(host),
		"MaxNachricht": mail.MaxNachricht, "MaxEmpfaenger": mail.MaxEmpfaenger,
		"Schluessel": mail.ZertSchluessel, "Kette": mail.ZertKette,
		"TLSSocket": mail.TLSSocket, "TLSMap": mail.TLSMapName,
		"VmailKonto": mail.PostfachKonto, "VmailUID": uid, "VmailGID": gid,
		"PostfachDir": mail.PostfachDir, "PostfachDatei": mail.PostfachDatei,
	}, nil
}

// stepMail richtet Postfix, Dovecot, Maildienst und Zertifikatsadapter ein.
// Er läuft nach „HTTPS-Zertifikate“, weil er Caddys Zertifikat für
// mail.HAUPTDOMAIN übernimmt.
func (in *installer) stepMail(ctx context.Context) error {
	in.disp.Activity("Konten und Verzeichnisse")
	if err := in.mailKonten(ctx); err != nil {
		return err
	}
	vuid, vgid, err := kontoIDs(mail.PostfachKonto)
	if err != nil {
		return err
	}
	muid, _, err := kontoIDs(mail.Konto)
	if err != nil {
		return err
	}
	dovecotGID, err := gruppenID("dovecot")
	if err != nil {
		return failStep(ExitStep, "Dovecot ist nicht installiert", "Den Aufruf wiederholen; der Paketschritt installiert Dovecot.")
	}
	if err := ensureDir(mail.PostfachDir, 0o700, vuid, vgid); err != nil {
		return err
	}
	// Postfachdatei: fw-maild schreibt, Dovecot liest; setgid hält die Gruppe.
	if err := ensureDir(postfachDateiDir, os.ModeSetgid|0o750, muid, dovecotGID); err != nil {
		return err
	}
	if _, err := os.Stat(mail.PostfachDatei); os.IsNotExist(err) {
		if _, err := sysx.WriteFileAtomic(mail.PostfachDatei, nil, 0o640, muid, dovecotGID); err != nil {
			return err
		}
	} else if err := os.Chown(mail.PostfachDatei, muid, dovecotGID); err != nil {
		return err
	} else if err := os.Chmod(mail.PostfachDatei, 0o640); err != nil {
		return err
	}

	in.disp.Activity("Zertifikat für " + mail.Hostname(in.st.Inputs.Domain))
	if _, err := MailZertifikat(ctx, in.st.Inputs.Domain); err != nil {
		return failStep(ExitStep, "Kein Zertifikat für den Mailserver: "+err.Error(),
			"Prüfen, ob "+mail.Hostname(in.st.Inputs.Domain)+" auf diesen Server zeigt und Port 443 erreichbar ist.",
			"Den Aufruf wiederholen; Caddy versucht die Ausstellung erneut.")
	}

	in.disp.Activity("Postfix und Dovecot konfigurieren")
	d, err := in.mailDaten()
	if err != nil {
		return err
	}
	var geaendert bool
	for _, f := range []struct {
		pfad, vorlage string
		tmpl          bool
	}{
		{"/etc/postfix/main.cf", "postfix-main.cf.tmpl", true},
		{"/etc/postfix/master.cf", "postfix-master.cf", false},
		{"/etc/postfix/fw-submission-header-checks", "postfix-submission-header-checks.tmpl", true},
		{"/etc/dovecot/dovecot.conf", "dovecot.conf.tmpl", true},
		{"/etc/systemd/system/familienwoelkchen-maild.service", "maild.service", false},
		{"/etc/systemd/system/familienwoelkchen-mail-zertifikat.service", "mail-zertifikat.service", false},
		{"/etc/systemd/system/familienwoelkchen-mail-zertifikat.timer", "mail-zertifikat.timer", false},
	} {
		b := file(f.vorlage)
		if f.tmpl {
			if b, err = render(f.vorlage, d); err != nil {
				return err
			}
		}
		ch, err := put(f.pfad, b, 0o644)
		if err != nil {
			return err
		}
		geaendert = geaendert || ch
	}
	if err := in.run(ctx, "postfix", "check"); err != nil {
		return failStep(ExitStep, "Postfix-Konfiguration ungültig: "+err.Error(), "Den Fehler melden; die Vorlage ist fehlerhaft.")
	}
	if err := in.run(ctx, "doveconf", "-n"); err != nil {
		return failStep(ExitStep, "Dovecot-Konfiguration ungültig: "+err.Error(), "Den Fehler melden; die Vorlage ist fehlerhaft.")
	}
	if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}

	in.disp.Activity("Maildienste starten")
	units := []string{"familienwoelkchen-maild.service", "dovecot.service", "postfix.service", "familienwoelkchen-mail-zertifikat.timer"}
	if err := in.run(ctx, "systemctl", append([]string{"enable"}, units...)...); err != nil {
		return err
	}
	for _, u := range units {
		verb := "start"
		if geaendert && u != "familienwoelkchen-mail-zertifikat.timer" {
			verb = "restart"
		}
		if err := in.run(ctx, "systemctl", verb, u); err != nil {
			return failStep(ExitStep, u+" startet nicht: "+err.Error(), "„sudo familienwoelkchen diagnose mail“ ansehen und den Aufruf wiederholen.")
		}
	}
	return nil
}

// ensureDir legt ein Verzeichnis an und setzt Rechte und Besitzer.
func ensureDir(pfad string, mode os.FileMode, uid, gid int) error {
	if err := os.MkdirAll(pfad, mode.Perm()); err != nil {
		return err
	}
	if err := os.Chown(pfad, uid, gid); err != nil {
		return err
	}
	return os.Chmod(pfad, mode)
}
