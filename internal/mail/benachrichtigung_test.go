package mail

import (
	"bufio"
	"context"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"path/filepath"
	"strings"
	"testing"
)

// lmtpGegenstelle nimmt eine Zustellung an und liefert die Daten; voll
// antwortet nach DATA mit 552 wie Dovecot bei vollem Kontingent.
func lmtpGegenstelle(t *testing.T, voll bool) (string, chan string) {
	pfad := filepath.Join(t.TempDir(), "lmtp")
	l, err := net.Listen("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	ch := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		w := func(s string) { c.Write([]byte(s + "\r\n")) }
		w("220 dovecot ready")
		var daten strings.Builder
		for {
			z, err := r.ReadString('\n')
			if err != nil {
				return
			}
			z = strings.TrimRight(z, "\r\n")
			switch {
			case strings.HasPrefix(z, "LHLO"):
				w("250-dovecot")
				w("250 8BITMIME")
			case strings.HasPrefix(z, "MAIL FROM:<benachrichtigung@mail.example.org>"), strings.HasPrefix(z, "RCPT TO:<sammelpostfach@mail.example.org>"):
				w("250 2.1.0 OK")
			case z == "DATA":
				w("354 OK")
				for {
					d, _ := r.ReadString('\n')
					if d == ".\r\n" {
						break
					}
					daten.WriteString(d)
				}
				if voll {
					w("552 5.2.2 Das Postfach ist voll.")
				} else {
					w("250 2.0.0 Saved")
				}
				ch <- daten.String()
			case z == "QUIT":
				w("221 bye")
				return
			default:
				w("500 unbekannt " + z)
			}
		}
	}()
	return pfad, ch
}

func TestBenachrichtigen(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	var ch chan string
	d.LMTP, ch = lmtpGegenstelle(t, false)
	text := "Hallo,\n\n.Zeile mit Punkt am Anfang\nUmlaute: äöü\n"
	if err := d.Benachrichtigen(ctx, "FamilienWölkchen: 2 Ereignisse", text); err != nil {
		t.Fatal(err)
	}
	roh := <-ch
	m, err := mail.ReadMessage(strings.NewReader(roh))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Auto-Submitted") != "auto-generated" || !strings.Contains(m.Header.Get("From"), "benachrichtigung@mail.example.org") ||
		m.Header.Get("To") != "sammelpostfach@mail.example.org" {
		t.Errorf("Kopf: %v", m.Header)
	}
	if b, _ := new(mail.AddressParser).Parse(m.Header.Get("From")); b == nil || b.Name != "FamilienWölkchen" {
		t.Errorf("From: %v", b)
	}
	inhalt := new(strings.Builder)
	b := make([]byte, 4096)
	n, _ := quotedprintable.NewReader(m.Body).Read(b)
	inhalt.Write(b[:n])
	// Punktstopfen muss rückgängig gemacht sein (der Testserver entfernt es
	// nicht, daher erscheint die Zeile hier mit doppeltem Punkt).
	if !strings.Contains(inhalt.String(), "..Zeile mit Punkt") || !strings.Contains(inhalt.String(), "äöü") {
		t.Errorf("Inhalt: %q", inhalt.String())
	}

	// Volles Sammelpostfach: Fehler, kein stilles Verwerfen.
	d.LMTP, _ = lmtpGegenstelle(t, true)
	if err := d.Benachrichtigen(ctx, "x", "y"); err == nil || !strings.Contains(err.Error(), "552") {
		t.Errorf("volles Postfach: %v", err)
	}
	// Nur root darf die Operation aufrufen; ungültige Betreffs abgelehnt.
	if o := d.Ops()["benachrichtigung.zustellen"]; len(o.Erlaubt) != 1 || o.Erlaubt[0] != "root" {
		t.Errorf("Erlaubt: %v", o.Erlaubt)
	}
	if err := d.Benachrichtigen(ctx, "a\r\nBcc: x@extern.test", "y"); err == nil {
		t.Error("Kopfzeileneinschleusung angenommen")
	}
}
