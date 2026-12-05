package mail

// Kontingentprüfung beim RCPT (SPEC.md 15.2): Ist das Kontingent eines
// Postfachs erschöpft, lehnt Postfix neue Mails dafür schon während SMTP
// vorübergehend ab, statt sie anzunehmen und danach zurückzuweisen
// (Rückläufer, bei gefälschten Absendern Backscatter).
//
// Postfix fragt diesen Dienst über das Policy-Protokoll (check_policy_service)
// mit der Adresse aus RCPT TO, also vor der Aliasauflösung. Der Maildienst
// löst die Adresse über die Momentaufnahme auf das Zielpostfach auf und fragt
// Dovecots quota-status-Dienst mit dessen Anmeldenamen und der angekündigten
// Größe (SIZE=). Dovecot kennt die aktuelle Belegung; der Maildienst speichert
// nichts.
//
// Grenzen: Ohne SIZE-Angabe prüft Dovecot nur, ob das Postfach schon voll ist;
// die letzte Mail darf das Kontingent dann um quota_storage_grace
// überschreiten. Ist die Mail größer, lehnt LMTP sie erst bei der Zustellung
// ab. Einliefernde Server geben SIZE fast immer an.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// KontingentSock ist der Policy-Socket im Postfix-Chroot.
	KontingentSock = MilterDir + "/kontingent.sock"
	// KontingentPostfix ist der Name für check_policy_service, relativ
	// zum Queue-Verzeichnis (gilt mit und ohne Chroot).
	KontingentPostfix = "unix:fw-milter/kontingent.sock"
	// QuotaStatusName ist Dovecots quota-status-Socket relativ zu base_dir;
	// QuotaStatusSocket der volle Pfad für den Maildienst.
	QuotaStatusName   = "fw-quota-status"
	QuotaStatusSocket = "/run/dovecot/" + QuotaStatusName
)

// Antworten (ASCII, SMTP-Antworttext). Voll und zu groß stehen so auch in
// dovecot.conf; andere Antworten von Dovecot gelten als Fehler.
const (
	AntwortPostfachVoll  = "452 4.2.2 Das Postfach ist voll"
	AntwortZuGross       = "552 5.3.4 Die Nachricht ist groesser als das ganze Postfach"
	antwortNichtPruefbar = "451 4.3.0 Das Kontingent ist gerade nicht pruefbar; bitte spaeter erneut versuchen"
)

// Kontingentziel nennt den Anmeldenamen des Postfachs, in dem eine Mail an k
// landen würde, oder "" (fremde Domain, gesperrt, unbekannt, Prüfadresse).
func (v *Sicht) Kontingentziel(k string) string {
	if a := v.Alias(k); a.Status == "OK" {
		if a.Wert == VerworfenAdresse {
			return ""
		}
		k = a.Wert
	}
	if p := v.Postfach(k); p.Status == "OK" {
		return p.Wert
	}
	return ""
}

// KontingentPruefung beantwortet Postfix' Policy-Anfragen.
type KontingentPruefung struct {
	Sicht func() *Sicht
	// Frage fragt Dovecot nach dem Postfach login mit der Größe size.
	Frage   func(ctx context.Context, login string, size int64) (string, error)
	Erlaubt func(*net.UnixConn) bool
	Logf    func(string, ...any)
	// Zeitlimit je Anfrage (Standard 20 s, unter Postfix' 100 s).
	Zeitlimit time.Duration
}

// Entscheiden liefert die Aktion für eine Anfrage.
func (k *KontingentPruefung) Entscheiden(ctx context.Context, attr map[string]string) string {
	if attr["request"] != "smtpd_access_policy" || attr["protocol_state"] != "RCPT" {
		return "DUNNO"
	}
	v := k.Sicht()
	if v == nil {
		return antwortNichtPruefbar
	}
	login := v.Kontingentziel(attr["recipient"])
	if login == "" {
		return "DUNNO"
	}
	size, err := strconv.ParseInt(attr["size"], 10, 64)
	if err != nil || size < 0 {
		size = 0
	}
	a, err := k.Frage(ctx, login, size)
	switch {
	case err != nil:
		k.logf("Kontingentprüfung: Dovecot nicht erreichbar: %v", err)
		return antwortNichtPruefbar
	case a == "DUNNO", a == AntwortPostfachVoll, a == AntwortZuGross:
		return a
	}
	k.logf("Kontingentprüfung: unerwartete Antwort von Dovecot (%d Zeichen)", len(a))
	return antwortNichtPruefbar
}

func (k *KontingentPruefung) logf(f string, a ...any) {
	if k.Logf != nil {
		k.Logf(f, a...)
	}
}

// Bedienen nimmt Verbindungen an, bis ctx endet.
func (k *KontingentPruefung) Bedienen(ctx context.Context, l *net.UnixListener) error {
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if k.Erlaubt != nil && !k.Erlaubt(c) {
			c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			k.verbindung(ctx, c)
		}()
	}
}

// Grenzen einer Anfrage: Postfix schickt rund 30 kurze Attribute.
const (
	policyMaxZeile    = 2048
	policyMaxAnfrage  = 16 << 10
	policyMaxAttribut = 64
	policyLeerlauf    = 5 * time.Minute
)

// verbindung bedient eine Postfix-Verbindung mit beliebig vielen Anfragen.
func (k *KontingentPruefung) verbindung(ctx context.Context, c net.Conn) {
	defer c.Close()
	r := bufio.NewReaderSize(c, policyMaxZeile)
	limit := k.Zeitlimit
	if limit == 0 {
		limit = 20 * time.Second
	}
	for ctx.Err() == nil {
		c.SetReadDeadline(time.Now().Add(policyLeerlauf))
		attr, err := LesePolicy(r)
		if err != nil {
			return
		}
		qctx, cancel := context.WithTimeout(ctx, limit)
		a := k.Entscheiden(qctx, attr)
		cancel()
		c.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err := fmt.Fprintf(c, "action=%s\n\n", a); err != nil {
			return
		}
	}
}

// LesePolicy liest eine Anfrage im Postfix-Policy-Format (name=wert je
// Zeile, Ende mit einer Leerzeile).
func LesePolicy(r *bufio.Reader) (map[string]string, error) {
	attr := map[string]string{}
	gesamt := 0
	for {
		z, err := r.ReadSlice('\n')
		if err != nil {
			if errors.Is(err, bufio.ErrBufferFull) {
				return nil, errors.New("Zeile zu lang")
			}
			return nil, err
		}
		gesamt += len(z)
		if gesamt > policyMaxAnfrage {
			return nil, errors.New("Anfrage zu groß")
		}
		s := strings.TrimSuffix(strings.TrimSuffix(string(z), "\n"), "\r")
		if s == "" {
			if len(attr) == 0 {
				return nil, errors.New("leere Anfrage")
			}
			return attr, nil
		}
		n, w, ok := strings.Cut(s, "=")
		if !ok || n == "" {
			return nil, errors.New("Zeile ohne Attribut")
		}
		if _, doppelt := attr[n]; doppelt || len(attr) >= policyMaxAttribut {
			return nil, errors.New("Attribut doppelt oder zu viele")
		}
		attr[n] = w
	}
}

// DovecotKontingent fragt Dovecots quota-status-Dienst am Socket pfad.
func DovecotKontingent(pfad string) func(context.Context, string, int64) (string, error) {
	return func(ctx context.Context, login string, size int64) (string, error) {
		if login == "" || strings.ContainsAny(login, "\r\n\x00") {
			return "", errors.New("Anmeldename ungültig")
		}
		var d net.Dialer
		c, err := d.DialContext(ctx, "unix", pfad)
		if err != nil {
			return "", err
		}
		defer c.Close()
		if t, ok := ctx.Deadline(); ok {
			c.SetDeadline(t)
		}
		if _, err := fmt.Fprintf(c, "request=smtpd_access_policy\nprotocol_state=RCPT\nrecipient=%s\nsize=%d\n\n", login, size); err != nil {
			return "", err
		}
		attr, err := LesePolicy(bufio.NewReaderSize(c, policyMaxZeile))
		if err != nil {
			return "", err
		}
		a, ok := attr["action"]
		if !ok || len(attr) != 1 {
			return "", errors.New("Antwort ohne action")
		}
		return strings.TrimSpace(a), nil
	}
}
