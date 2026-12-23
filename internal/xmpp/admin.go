package xmpp

// Prosodys Admin-Socket (mod_admin_shell): Der Broker legt Konten an, setzt
// Passwörter und löscht Konten mit genau einem festen Shell-Befehl je
// Verbindung. Passwörter stehen so nie in einer Befehlszeile; jeder
// Textwert wird als Lua-String mit Dezimal-Escapes übergeben, ein Befehl
// kann also nie aus seinem Argument ausbrechen.

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// AdminSocketPfad ist im Test ersetzbar.
var AdminSocketPfad = AdminSocket

// ErrKontoVorhanden meldet ein schon vorhandenes Konto.
var ErrKontoVorhanden = errors.New("Konto existiert schon")

// ErrKeinKonto meldet ein fehlendes Konto.
var ErrKeinKonto = errors.New("Konto existiert nicht")

// LuaString ist s als Lua-Stringliteral: Buchstaben, Ziffern und wenige
// Zeichen bleiben, alles andere wird zu \ddd.
func LuaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '@' || c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "\\%03d", c)
	}
	b.WriteByte('"')
	return b.String()
}

// shell führt eine Zeile in Prosodys Admin-Shell aus und liefert den
// Ergebnistext („OK: …“). Ein Ergebnis mit type="error" wird zum Fehler.
func shell(ctx context.Context, zeile string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", AdminSocketPfad)
	if err != nil {
		return "", fmt.Errorf("Prosody nicht erreichbar: %w", err)
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		c.SetDeadline(dl)
	}
	var esc strings.Builder
	xml.EscapeText(&esc, []byte(zeile))
	if _, err := io.WriteString(c, "<?xml version='1.0'?><stream:stream xmlns='xmpp:prosody.im/admin' xmlns:stream='http://etherx.jabber.org/streams' version='1.0'>"+
		"<repl-input repl='0' width='132'>"+esc.String()+"</repl-input>"); err != nil {
		return "", err
	}
	dec := xml.NewDecoder(io.LimitReader(c, 1<<20))
	var text strings.Builder
	tiefe, fehler, imErgebnis := 0, false, false
	for {
		t, err := dec.Token()
		if err != nil {
			return "", fmt.Errorf("Antwort von Prosody unvollständig: %w", err)
		}
		switch v := t.(type) {
		case xml.StartElement:
			tiefe++
			if tiefe == 2 && v.Name.Local == "repl-result" {
				imErgebnis = true
				for _, a := range v.Attr {
					if a.Name.Local == "type" && a.Value == "error" {
						fehler = true
					}
				}
			}
		case xml.CharData:
			if imErgebnis && text.Len() < 4096 {
				text.Write(v)
			}
		case xml.EndElement:
			tiefe--
			if imErgebnis && tiefe == 1 {
				io.WriteString(c, "</stream:stream>")
				s := strings.TrimSpace(text.String())
				if fehler {
					return "", shellFehler(s)
				}
				return s, nil
			}
		}
	}
}

func shellFehler(s string) error {
	switch {
	case strings.Contains(s, "User exists"):
		return ErrKontoVorhanden
	case strings.Contains(s, "No such user"):
		return ErrKeinKonto
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return errors.New("Prosody: " + s)
}

// KontoAnlegen legt name@host mit Passwort an.
func KontoAnlegen(ctx context.Context, name, host, passwort string) error {
	if err := NameFormPruefen(name); err != nil {
		return err
	}
	_, err := shell(ctx, "user:create("+LuaString(name+"@"+host)+", "+LuaString(passwort)+")")
	return err
}

// PasswortSetzen setzt ein neues Passwort.
func PasswortSetzen(ctx context.Context, name, host, passwort string) error {
	if err := NameFormPruefen(name); err != nil {
		return err
	}
	_, err := shell(ctx, "user:password("+LuaString(name+"@"+host)+", "+LuaString(passwort)+")")
	return err
}

// KontoLoeschen löscht das Konto samt Kontaktliste und Offline-Nachrichten
// (Prosody löscht alle Daten des Kontos); laufende Sitzungen enden.
func KontoLoeschen(ctx context.Context, name, host string) error {
	if err := NameFormPruefen(name); err != nil {
		return err
	}
	_, err := shell(ctx, "user:delete("+LuaString(name+"@"+host)+")")
	return err
}

// KontoOnline fragt Prosodys mod_account_activity, ob das Konto gerade
// verbunden ist („JJJJ-MM-TT hh:mm:ss (online)“).
func KontoOnline(ctx context.Context, name, host string) (bool, error) {
	if err := NameFormPruefen(name); err != nil {
		return false, err
	}
	s, err := shell(ctx, "user:activity("+LuaString(name+"@"+host)+")")
	if err != nil {
		return false, err
	}
	return onlineAntwort(s)
}

func onlineAntwort(s string) (bool, error) {
	switch {
	case strings.HasSuffix(s, "(online)"):
		return true, nil
	case strings.HasSuffix(s, "(offline)"), s == "No activity", strings.HasSuffix(s, "No activity"):
		return false, nil
	}
	return false, errors.New("Prosody: unerwartete Antwort auf user:activity")
}

// GeraeteAufraeumen entfernt OMEMO-Geräte ohne Aktivität seit GeraeteTage
// Tagen aus den Gerätelisten aller Konten (eigenes Modul fw_geraete) und
// liefert ihre Zahl.
func GeraeteAufraeumen(ctx context.Context, host string) (int, error) {
	s, err := shell(ctx, "fw:geraete_aufraeumen("+LuaString(host)+")")
	if err != nil {
		return 0, err
	}
	return geraeteAntwort(s)
}

func geraeteAntwort(s string) (int, error) {
	var n, fehler int
	if _, err := fmt.Sscanf(strings.TrimPrefix(s, "OK: "), "entfernt %d fehler %d", &n, &fehler); err != nil {
		return 0, errors.New("Prosody: unerwartete Antwort beim Aufräumen der OMEMO-Geräte")
	}
	if fehler > 0 {
		return n, fmt.Errorf("OMEMO-Geräte: Aufräumen bei %d Konten gescheitert", fehler)
	}
	return n, nil
}

// Erreichbar prüft den Admin-Socket mit einem harmlosen Befehl.
func Erreichbar(ctx context.Context) error {
	_, err := shell(ctx, "server:version()")
	return err
}
