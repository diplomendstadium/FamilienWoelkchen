// Package protokoll ist die vorangestellte Auswertung der Rohausgaben
// (SPEC.md 8.2). journald speichert nichts (Storage=none) und leitet jede
// Zeile an den Datagramm-Socket /run/systemd/journal/syslog weiter. Dieser
// Dienst empfängt sie, reduziert bekannte Muster auf freigegebene
// Ereigniscodes und verwirft alles andere sofort. Er schreibt nichts auf
// Platte und puffert nur begrenzt im RAM.
//
// Für die Fehlersuche kann Root mit „familienwoelkchen diagnose DIENST“ die
// Rohausgabe eines Dienstes live mitlesen. Der Abgriff ist nur über einen
// Socket erreichbar, den ausschließlich root öffnen kann; der Dienst prüft
// zusätzlich die UID des Aufrufers. Jede Nutzung erzeugt das Ereignis
// DIAGNOSE_LIVE (ohne Inhalt); ohne Ereignis kein Abgriff. Ein Abgriff
// endet mit dem Befehl, spätestens nach 60 Minuten.
package protokoll

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

// Pfade.
const (
	SyslogSocket   = "/run/systemd/journal/syslog"
	DiagnoseDir    = "/run/familienwoelkchen-protokoll"
	DiagnoseSocket = DiagnoseDir + "/diagnose.sock"
)

// Grenzen.
const (
	MaxDatagramm    = 16 << 10
	MaxZeilenSek    = 2000
	SitzungPuffer   = 512
	MeldeIntervall  = 30 * time.Second
	EreignisAbstand = time.Minute
)

// Zeile ist eine empfangene Rohzeile (nur im RAM).
type Zeile struct {
	Dienst  string
	Kennung string // Syslog-Kennung, z. B. postfix/lmtp
	Text    []byte // Zeitstempel, Kennung und Nachricht ohne Priorität
	Nachr   []byte // nur die Nachricht
}

// dienstVon ordnet eine Syslog-Kennung einem Diagnosedienst zu.
func dienstVon(ident string) string {
	switch ident {
	case "caddy":
		return "caddy"
	case "unbound":
		return "unbound"
	case "chronyd":
		return "chrony"
	case "sshd", "sshd-session", "sshd-auth":
		return "ssh"
	case "familienwoelkchen":
		return "familienwoelkchen"
	case "Nextcloud", "php-fpm-nextcloud":
		return "nextcloud"
	case "mariadbd", "mariadb", "mysqld":
		return "mariadb"
	case "etherpad":
		return "etherpad"
	case "tor", "toronion":
		return "tor"
	case "prosody":
		return "xmpp"
	case "dovecot":
		return "mail"
	}
	if strings.HasPrefix(ident, "postfix/") || ident == "postfix" {
		return "mail"
	}
	return "system"
}

// Parse zerlegt ein von journald weitergeleitetes Datagramm
// „<PRI>Mmm dd hh:mm:ss KENNUNG[PID]: NACHRICHT“.
func Parse(d []byte) (Zeile, bool) {
	d = bytes.TrimRight(d, "\n\x00")
	if len(d) < 3 || d[0] != '<' {
		return Zeile{}, false
	}
	i := bytes.IndexByte(d, '>')
	if i < 2 || i > 4 {
		return Zeile{}, false
	}
	text := d[i+1:]
	rest := text
	if len(rest) > 16 && rest[15] == ' ' {
		rest = rest[16:]
	}
	end := bytes.IndexAny(rest, "[: ")
	if end <= 0 {
		return Zeile{}, false
	}
	ident := string(rest[:end])
	msg := rest[end:]
	if j := bytes.Index(msg, []byte(": ")); j >= 0 && j < 16 {
		msg = msg[j+2:]
	}
	return Zeile{Dienst: dienstVon(ident), Kennung: ident, Text: text, Nachr: msg}, true
}

// Regel reduziert ein Muster auf einen freigegebenen Ereigniscode.
type Regel struct {
	Dienst string
	Alle   []string // alle Teilstrings müssen vorkommen
	Code   string
}

// Regeln sind die freigegebenen Muster. Alles andere wird verworfen.
var Regeln = []Regel{
	{"caddy", []string{`"level":"error"`, `"logger":"tls.obtain"`}, "TLS_ZERTIFIKAT_FEHLER"},
	{"caddy", []string{`"level":"error"`, `"logger":"tls.renew"`}, "TLS_ZERTIFIKAT_FEHLER"},
	{"chrony", []string{"Can't synchronise: no selectable sources"}, "ZEIT_NICHT_SYNCHRON"},
	{"nextcloud", []string{`"level":4`}, "NEXTCLOUD_FEHLER"},
	{"nextcloud", []string{"No space left on device"}, "NEXTCLOUD_FEHLER"},
	{"etherpad", []string{"[ERROR]"}, "ETHERPAD_FEHLER"},
	{"etherpad", []string{"ENOSPC"}, "ETHERPAD_FEHLER"},
}

// Bewerte liefert den Ereigniscode einer Zeile ("" ohne Treffer).
func Bewerte(z Zeile) string {
	for _, r := range Regeln {
		if r.Dienst != z.Dienst {
			continue
		}
		ok := true
		for _, s := range r.Alle {
			ok = ok && bytes.Contains(z.Nachr, []byte(s))
		}
		if ok {
			return r.Code
		}
	}
	return ""
}

// Bereinigen macht eine Zeile terminalsicher: Steuerzeichen (auch
// ESC-Sequenzen, mit denen eine fremde Rohausgabe das Root-Terminal steuern
// könnte) und ungültiges UTF-8 werden sichtbar ersetzt.
func Bereinigen(b []byte) string {
	var sb strings.Builder
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		switch {
		case r == utf8.RuneError && n <= 1:
			fmt.Fprintf(&sb, `\x%02x`, b[0])
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == ' ' || r == ' ' || r == '‮' || r == '⁦' || r == '⁧' || r == '⁨' || r == '‭':
			fmt.Fprintf(&sb, `\u%04x`, r)
		default:
			sb.WriteRune(r)
		}
		b = b[n:]
	}
	return sb.String()
}

// SitzungMax begrenzt eine Live-Diagnose (SPEC.md 8.2; nur Tests ändern sie).
var SitzungMax = 60 * time.Minute

// Broker meldet an den Systembroker (im Test ersetzbar).
type Broker func(ctx context.Context, op string, args any) error

// Dienst ist die laufende Auswertung.
type Dienst struct {
	Broker Broker
	Now    func() time.Time
	// UID prüft die Identität eines Diagnoseclients (im Test ersetzbar).
	UID func(c *net.UnixConn) (uint32, error)
	// Zaehler verdichtet Postfix-Zustellzeilen (nil: ohne Mailserver).
	Zaehler *Zustellzaehler

	mu        sync.Mutex
	sitzung   *sitzung
	letztes   map[string]time.Time
	fenster   time.Time
	imFenster int
	verworfen int
}

type sitzung struct {
	dienst string
	ch     chan []byte
	lost   int
}

func (d *Dienst) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Empfangen verarbeitet ein Datagramm.
func (d *Dienst) Empfangen(dg []byte) {
	now := d.now()
	d.mu.Lock()
	if now.Sub(d.fenster) >= time.Second {
		if d.verworfen > 0 {
			go d.melde("PROTOKOLL_UEBERLAST")
		}
		d.fenster, d.imFenster, d.verworfen = now, 0, 0
	}
	d.imFenster++
	if d.imFenster > MaxZeilenSek {
		d.verworfen++
		d.mu.Unlock()
		return
	}
	s := d.sitzung
	d.mu.Unlock()
	z, ok := Parse(dg)
	if !ok {
		return
	}
	if code := Bewerte(z); code != "" {
		d.melde(code)
	}
	if d.Zaehler != nil && z.Dienst == "mail" {
		d.Zaehler.Zeile(z.Kennung, z.Nachr, now)
	}
	if s != nil && s.dienst == z.Dienst {
		line := append([]byte(Bereinigen(z.Text)), '\n')
		select {
		case s.ch <- line:
		default:
			d.mu.Lock()
			s.lost++
			d.mu.Unlock()
		}
	}
}

// melde übergibt einen Code höchstens einmal je Minute an den Broker.
func (d *Dienst) melde(code string) {
	d.mu.Lock()
	if d.letztes == nil {
		d.letztes = map[string]time.Time{}
	}
	if t, ok := d.letztes[code]; ok && d.now().Sub(t) < EreignisAbstand {
		d.mu.Unlock()
		return
	}
	d.letztes[code] = d.now()
	d.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		d.Broker(ctx, "ereignis.melden", map[string]string{"code": code})
	}()
}

// EmpfangeSyslog liest Datagramme von conn, bis ctx endet.
func (d *Dienst) EmpfangeSyslog(ctx context.Context, conn *net.UnixConn) error {
	go func() { <-ctx.Done(); conn.Close() }()
	buf := make([]byte, MaxDatagramm)
	for {
		n, _, err := conn.ReadFromUnix(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		d.Empfangen(buf[:n])
	}
}

// Anfrage eines Diagnoseclients.
type Anfrage struct {
	Dienst string `json:"dienst"`
}

// PeerUID liest die UID des Gegenübers per SO_PEERCRED.
func PeerUID(c *net.UnixConn) (uint32, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var cerr error
	raw.Control(func(fd uintptr) {
		cred, cerr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if cerr != nil {
		return 0, cerr
	}
	return cred.Uid, nil
}

// BedieneDiagnose nimmt Diagnoseclients an, bis ctx endet.
func (d *Dienst) BedieneDiagnose(ctx context.Context, ln *net.UnixListener) error {
	go func() { <-ctx.Done(); ln.Close() }()
	for {
		c, err := ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go d.diagnose(ctx, c)
	}
}

func (d *Dienst) diagnose(ctx context.Context, c *net.UnixConn) {
	defer c.Close()
	fail := func(msg string) { c.Write([]byte("FEHLER " + msg + "\n")) }
	uidf := d.UID
	if uidf == nil {
		uidf = PeerUID
	}
	if uid, err := uidf(c); err != nil || uid != 0 {
		fail("Nur root darf die Rohausgabe mitlesen.")
		return
	}
	c.SetReadDeadline(d.now().Add(5 * time.Second))
	line, err := bufio.NewReaderSize(c, 256).ReadSlice('\n')
	if err != nil {
		fail("Anfrage fehlt.")
		return
	}
	var a Anfrage
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		fail("Anfrage unlesbar.")
		return
	}
	if _, ok := ereignis.DiagnoseDienste[a.Dienst]; !ok {
		fail("Unbekannter Dienst.")
		return
	}
	s := &sitzung{dienst: a.Dienst, ch: make(chan []byte, SitzungPuffer)}
	d.mu.Lock()
	if d.sitzung != nil {
		d.mu.Unlock()
		fail("Es läuft bereits eine Live-Diagnose. Es ist immer nur eine gleichzeitig möglich.")
		return
	}
	d.sitzung = s
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.sitzung = nil
		d.mu.Unlock()
		bctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		d.Broker(bctx, "diagnose.melden", map[string]string{"dienst": a.Dienst, "zustand": "ende"})
	}()
	// Ohne vermerktes Ereignis kein Abgriff (SPEC.md 8.2).
	bctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = d.Broker(bctx, "diagnose.melden", map[string]string{"dienst": a.Dienst, "zustand": "beginn"})
	cancel()
	if err != nil {
		fail("Der Systembroker ist nicht erreichbar; ohne vermerktes Ereignis startet keine Live-Diagnose.")
		return
	}
	c.SetReadDeadline(time.Time{})
	if _, err := c.Write([]byte("OK\n")); err != nil {
		return
	}
	ende := time.NewTimer(SitzungMax)
	defer ende.Stop()
	melde := time.NewTicker(MeldeIntervall)
	defer melde.Stop()
	weg := make(chan struct{})
	go func() {
		// Der Client sendet nichts mehr; Lesefehler heißt: Verbindung beendet.
		b := make([]byte, 1)
		c.Read(b)
		close(weg)
	}()
	for {
		select {
		case <-ctx.Done():
			c.Write([]byte("\n[Live-Diagnose beendet: Dienst wird gestoppt]\n"))
			return
		case <-weg:
			return
		case <-ende.C:
			c.Write([]byte("\n[Live-Diagnose nach 60 Minuten beendet]\n"))
			return
		case <-melde.C:
			bctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			d.Broker(bctx, "diagnose.melden", map[string]string{"dienst": a.Dienst, "zustand": "laeuft"})
			cancel()
		case line := <-s.ch:
			d.mu.Lock()
			lost := s.lost
			s.lost = 0
			d.mu.Unlock()
			if lost > 0 {
				line = append([]byte(fmt.Sprintf("[%d Zeilen verworfen, weil die Ausgabe zu langsam gelesen wurde]\n", lost)), line...)
			}
			c.SetWriteDeadline(d.now().Add(10 * time.Second))
			if _, err := c.Write(line); err != nil {
				return
			}
		}
	}
}

// ListenDiagnose öffnet den Diagnosesocket (nur root und das Dienstkonto).
func ListenDiagnose(path string) (*net.UnixListener, error) {
	os.Remove(path)
	old := syscall.Umask(0o177)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	return ln, os.Chmod(path, 0o600)
}
