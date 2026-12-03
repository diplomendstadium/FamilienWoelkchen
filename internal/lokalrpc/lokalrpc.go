// Package lokalrpc ist das gemeinsame Protokoll der lokalen Fachdienste
// (VPN-Adapter, DNS-Filter) nach dem Muster des Systembrokers (SPEC.md 5.2):
// Unix-Socket mit festen Rechten, Aufrufer per SO_PEERCRED, feste
// Operationsliste mit erlaubten Konten und strengem Argumentschema.
//
// Protokoll: eine JSON-Zeile je Verbindung (höchstens MaxAnfrage Bytes)
// {"v":1,"op":"…","args":{…}}, Antwort eine JSON-Zeile
// {"ok":true|false,"code":"…","meldung":"…","daten":…}.
package lokalrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Grenzen.
const (
	MaxAnfrage   = 8192
	MaxAntwort   = 4 << 20
	ioTimeout    = 5 * time.Second
	opTimeout    = 60 * time.Second
	maxParallele = 8
)

// Fehlercodes.
const (
	CodeOK          = "OK"
	CodeUngueltig   = "ANFRAGE_UNGUELTIG"
	CodeUnbekannt   = "OPERATION_UNBEKANNT"
	CodeVerboten    = "NICHT_ERLAUBT"
	CodeFehler      = "FEHLGESCHLAGEN"
	CodeAusgelastet = "AUSGELASTET"
)

// Fehler ist ein Fachfehler mit stabilem Code und deutscher Meldung, die an
// den Aufrufer weitergegeben werden darf.
type Fehler struct {
	Code    string
	Meldung string
}

func (f *Fehler) Error() string { return f.Meldung }

// NeuerFehler erzeugt einen weitergebbaren Fachfehler.
func NeuerFehler(code, meldung string) error { return &Fehler{Code: code, Meldung: meldung} }

// Anfrage ist eine Anfrage.
type Anfrage struct {
	V    int             `json:"v"`
	Op   string          `json:"op"`
	Args json.RawMessage `json:"args"`
}

// Antwort ist eine Antwort.
type Antwort struct {
	OK      bool            `json:"ok"`
	Code    string          `json:"code"`
	Meldung string          `json:"meldung"`
	Daten   json.RawMessage `json:"daten,omitempty"`
}

// Op ist eine Operation.
type Op struct {
	// Erlaubt sind die Konten, die die Operation aufrufen dürfen.
	Erlaubt []string
	// Run prüft die Argumente streng und führt aus.
	Run func(ctx context.Context, aufrufer string, args json.RawMessage) (any, error)
}

// Leer verlangt ein leeres Argumentobjekt.
func Leer(raw json.RawMessage) error {
	var e struct{}
	return strictjson.Decode(raw, 64, &e)
}

// Server bedient einen Socket.
type Server struct {
	ln    *net.UnixListener
	ops   map[string]Op
	sem   chan struct{}
	namen sync.Map
	wg    sync.WaitGroup
	// Konto liefert den Kontonamen zur UID (im Test ersetzbar).
	Konto func(uid uint32) (string, error)
}

// Lauschen legt den Socket mit Modus 0660 an. Die Gruppe ergibt sich aus der
// Gruppe des Dienstes oder wird auf gruppe gesetzt (leer: unverändert).
func Lauschen(pfad, gruppe string, ops map[string]Op) (*Server, error) {
	os.Remove(pfad)
	alt := syscall.Umask(0o117)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: pfad, Net: "unix"})
	syscall.Umask(alt)
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	if gruppe != "" {
		g, err := user.LookupGroup(gruppe)
		if err != nil {
			ln.Close()
			return nil, err
		}
		gid, _ := strconv.Atoi(g.Gid)
		var st syscall.Stat_t
		if err := syscall.Stat(pfad, &st); err != nil || int(st.Gid) != gid {
			if err := os.Chown(pfad, -1, gid); err != nil {
				ln.Close()
				return nil, err
			}
		}
	}
	if err := os.Chmod(pfad, 0o660); err != nil {
		ln.Close()
		return nil, err
	}
	return NeuerServer(ln, ops), nil
}

// NeuerServer bedient einen vorhandenen Listener (Tests).
func NeuerServer(ln *net.UnixListener, ops map[string]Op) *Server {
	return &Server{ln: ln, ops: ops, sem: make(chan struct{}, maxParallele), Konto: kontoName}
}

func kontoName(uid uint32) (string, error) {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return "", err
	}
	return u.Username, nil
}

// Bedienen nimmt Verbindungen an, bis ctx endet.
func (s *Server) Bedienen(ctx context.Context) error {
	go func() { <-ctx.Done(); s.ln.Close() }()
	for {
		c, err := s.ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				s.wg.Wait()
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		select {
		case s.sem <- struct{}{}:
			s.wg.Add(1)
			go func() {
				defer func() { <-s.sem; s.wg.Done() }()
				s.bediene(ctx, c)
			}()
		default:
			schreibe(c, Antwort{Code: CodeAusgelastet, Meldung: "Dienst ausgelastet"})
			c.Close()
		}
	}
}

func (s *Server) aufrufer(c *net.UnixConn) (string, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return "", err
	}
	var cred *syscall.Ucred
	var cerr error
	raw.Control(func(fd uintptr) {
		cred, cerr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if cerr != nil {
		return "", cerr
	}
	if v, ok := s.namen.Load(cred.Uid); ok {
		return v.(string), nil
	}
	n, err := s.Konto(cred.Uid)
	if err != nil {
		return "", err
	}
	s.namen.Store(cred.Uid, n)
	return n, nil
}

func (s *Server) bediene(ctx context.Context, c *net.UnixConn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(ioTimeout))
	name, err := s.aufrufer(c)
	if err != nil {
		schreibe(c, Antwort{Code: CodeVerboten, Meldung: "Aufrufer nicht feststellbar"})
		return
	}
	zeile, err := bufio.NewReaderSize(c, MaxAnfrage+1).ReadSlice('\n')
	if err != nil || len(zeile) > MaxAnfrage {
		schreibe(c, Antwort{Code: CodeUngueltig, Meldung: "Anfrage fehlt oder ist zu groß"})
		return
	}
	a := Verteile(ctx, s.ops, name, zeile[:len(zeile)-1])
	c.SetDeadline(time.Now().Add(ioTimeout))
	schreibe(c, a)
}

// Verteile prüft und führt eine Anfrage aus.
func Verteile(ctx context.Context, ops map[string]Op, aufrufer string, raw []byte) Antwort {
	var req Anfrage
	if err := strictjson.Decode(raw, MaxAnfrage, &req); err != nil || req.V != 1 {
		return Antwort{Code: CodeUngueltig, Meldung: "Anfrage entspricht nicht dem Schema"}
	}
	op, ok := ops[req.Op]
	if !ok {
		return Antwort{Code: CodeUnbekannt, Meldung: "unbekannte Operation"}
	}
	erlaubt := false
	for _, k := range op.Erlaubt {
		erlaubt = erlaubt || k == aufrufer
	}
	if !erlaubt {
		return Antwort{Code: CodeVerboten, Meldung: "diese Operation ist für den Aufrufer nicht erlaubt"}
	}
	octx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	daten, err := op.Run(octx, aufrufer, req.Args)
	if err != nil {
		var f *Fehler
		if errors.As(err, &f) {
			return Antwort{Code: f.Code, Meldung: f.Meldung}
		}
		var se *json.SyntaxError
		if strings.HasPrefix(err.Error(), "strictjson") || errors.As(err, &se) {
			return Antwort{Code: CodeUngueltig, Meldung: "Argumente entsprechen nicht dem Schema"}
		}
		return Antwort{Code: CodeFehler, Meldung: "Operation fehlgeschlagen"}
	}
	var b json.RawMessage
	if daten != nil {
		if b, err = json.Marshal(daten); err != nil {
			return Antwort{Code: CodeFehler, Meldung: "Antwort nicht darstellbar"}
		}
	}
	return Antwort{OK: true, Code: CodeOK, Meldung: "erledigt", Daten: b}
}

func schreibe(c net.Conn, a Antwort) {
	b, _ := json.Marshal(a)
	c.Write(append(b, '\n'))
}

// Aufruf sendet eine Anfrage an den Socket und dekodiert die Daten nach aus
// (nil: Daten verwerfen). Ein Fachfehler kommt als *Fehler zurück.
func Aufruf(ctx context.Context, socket, op string, args, aus any) error {
	if args == nil {
		args = struct{}{}
	}
	a, err := json.Marshal(args)
	if err != nil {
		return err
	}
	req, _ := json.Marshal(Anfrage{V: 1, Op: op, Args: a})
	if len(req) >= MaxAnfrage {
		return errors.New("Anfrage zu groß")
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("Dienst nicht erreichbar: %w", err)
	}
	defer c.Close()
	dl := time.Now().Add(opTimeout + ioTimeout)
	if t, ok := ctx.Deadline(); ok && t.Before(dl) {
		dl = t
	}
	c.SetDeadline(dl)
	if _, err := c.Write(append(req, '\n')); err != nil {
		return err
	}
	r := bufio.NewReaderSize(c, 64<<10)
	var buf []byte
	for {
		teil, err := r.ReadSlice('\n')
		buf = append(buf, teil...)
		if len(buf) > MaxAntwort {
			return errors.New("Antwort zu groß")
		}
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
	}
	var ant Antwort
	if err := json.Unmarshal(buf, &ant); err != nil {
		return err
	}
	if !ant.OK {
		return &Fehler{Code: ant.Code, Meldung: ant.Meldung}
	}
	if aus != nil && len(ant.Daten) > 0 {
		return json.Unmarshal(ant.Daten, aus)
	}
	return nil
}
