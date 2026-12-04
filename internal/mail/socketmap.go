package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Socketmap-Protokoll von Postfix (socketmap_table(5)): Anfrage und Antwort
// sind Netstrings. Anfrage „NAME SCHLÜSSEL“, Antwort „OK WERT“,
// „NOTFOUND “, „TEMP GRUND“, „TIMEOUT GRUND“ oder „PERM GRUND“. Eine
// Verbindung trägt beliebig viele Anfragen nacheinander.

// MaxNetstring begrenzt Anfrage und Antwort (Postfix: 100 000 Bytes).
const MaxNetstring = 100000

// Antwort einer Tabelle.
type Antwort struct {
	Status string // OK, NOTFOUND, TEMP, PERM
	Wert   string
}

// Gefunden, NichtGefunden und Voruebergehend bauen Antworten.
func Gefunden(w string) Antwort           { return Antwort{"OK", w} }
func NichtGefunden() Antwort              { return Antwort{"NOTFOUND", ""} }
func Voruebergehend(grund string) Antwort { return Antwort{"TEMP", grund} }

// Tabelle beantwortet einen Schlüssel.
type Tabelle func(ctx context.Context, schluessel string) Antwort

// LeseNetstring liest einen Netstring.
func LeseNetstring(r *bufio.Reader) (string, error) {
	kopf, err := r.ReadString(':')
	if err != nil {
		return "", err
	}
	kopf = strings.TrimSuffix(kopf, ":")
	if kopf == "" || len(kopf) > 6 || strings.TrimLeft(kopf, "0123456789") != "" {
		return "", errors.New("ungültige Netstring-Länge")
	}
	n, err := strconv.Atoi(kopf)
	if err != nil || n > MaxNetstring {
		return "", errors.New("Netstring zu lang")
	}
	b := make([]byte, n+1)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	if b[n] != ',' {
		return "", errors.New("Netstring ohne Abschluss")
	}
	return string(b[:n]), nil
}

// Netstring kodiert s.
func Netstring(s string) string { return strconv.Itoa(len(s)) + ":" + s + "," }

func (a Antwort) kodiert() string {
	s := a.Status + " " + a.Wert
	if len(s) > MaxNetstring {
		s = "TEMP Antwort zu lang"
	}
	return Netstring(s)
}

// SocketmapServer bedient Postfix-Socketmaps.
type SocketmapServer struct {
	Tabellen map[string]Tabelle
	// Erlaubt prüft den Aufrufer (UID über SO_PEERCRED).
	Erlaubt func(c *net.UnixConn) bool
	// Zeitlimit je Anfrage (Postfix wartet standardmäßig 100 s).
	Zeitlimit time.Duration
	Logf      func(format string, args ...any)

	wg sync.WaitGroup
}

// Bedienen nimmt Verbindungen an, bis ctx endet.
func (s *SocketmapServer) Bedienen(ctx context.Context, l *net.UnixListener) error {
	go func() { <-ctx.Done(); l.Close() }()
	sem := make(chan struct{}, 32)
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			s.wg.Wait()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if s.Erlaubt != nil && !s.Erlaubt(c) {
			c.Close()
			continue
		}
		select {
		case sem <- struct{}{}:
		default:
			c.Close() // überlastet: Postfix wiederholt später
			continue
		}
		s.wg.Add(1)
		go func() {
			defer func() { <-sem; s.wg.Done() }()
			s.verbindung(ctx, c)
		}()
	}
}

func (s *SocketmapServer) verbindung(ctx context.Context, c net.Conn) {
	defer c.Close()
	r := bufio.NewReaderSize(c, 4096)
	limit := s.Zeitlimit
	if limit <= 0 {
		limit = 30 * time.Second
	}
	for {
		// Postfix hält Verbindungen offen; untätige werden nach 5 Minuten getrennt.
		c.SetReadDeadline(time.Now().Add(5 * time.Minute))
		anf, err := LeseNetstring(r)
		if err != nil {
			return
		}
		a := s.antworte(ctx, anf, limit)
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.WriteString(c, a.kodiert()); err != nil {
			return
		}
	}
}

func (s *SocketmapServer) antworte(ctx context.Context, anf string, limit time.Duration) Antwort {
	name, schluessel, ok := strings.Cut(anf, " ")
	t := s.Tabellen[name]
	if !ok || t == nil || schluessel == "" {
		return Antwort{"PERM", "unbekannte Tabelle"}
	}
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	a := t(cctx, schluessel)
	if cctx.Err() != nil && a.Status != "OK" && a.Status != "NOTFOUND" {
		return Antwort{"TIMEOUT", "Zeitlimit"}
	}
	return a
}

// Abfragen fragt eine Socketmap ab (für Selbsttest und Diagnose).
func Abfragen(ctx context.Context, pfad, name, schluessel string) (Antwort, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", pfad)
	if err != nil {
		return Antwort{}, err
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		c.SetDeadline(dl)
	}
	if _, err := io.WriteString(c, Netstring(name+" "+schluessel)); err != nil {
		return Antwort{}, err
	}
	s, err := LeseNetstring(bufio.NewReader(c))
	if err != nil {
		return Antwort{}, err
	}
	st, w, _ := strings.Cut(s, " ")
	switch st {
	case "OK", "NOTFOUND", "TEMP", "TIMEOUT", "PERM":
		return Antwort{st, w}, nil
	}
	return Antwort{}, fmt.Errorf("unerwartete Antwort %q", st)
}

// PeerUID liefert die UID des Gegenübers (SO_PEERCRED).
func PeerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return -1, err
	}
	uid := -1
	var ierr error
	err = raw.Control(func(fd uintptr) {
		cred, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if e != nil {
			ierr = e
			return
		}
		uid = int(cred.Uid)
	})
	if err == nil {
		err = ierr
	}
	return uid, err
}
