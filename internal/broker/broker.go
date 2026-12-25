// Package broker ist der lokale Systembroker (SPEC.md 3.4 Regel 4, 5.2).
//
// Er ist nur über den Unix-Socket SocketPath erreichbar (root:fw-broker, 0660),
// prüft die Prozessidentität des Aufrufers per SO_PEERCRED, die Operation
// gegen eine feste Liste und deren Argumente gegen ein strenges Schema. Er
// akzeptiert keine frei wählbaren Befehle, Skripte, Umgebungsvariablen,
// Dateipfade, Unit-Namen, Schnittstellen oder URLs. Notfallbefehl für Zugänge
// und Live-Mitlesen von Rohausgaben sind nie Brokeroperationen.
//
// Protokoll: eine JSON-Zeile je Verbindung (höchstens 4 KiB)
// {"v":1,"op":"…","args":{…}}, Antwort eine JSON-Zeile
// {"ok":true|false,"code":"…","meldung":"…","daten":…}.
package broker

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

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// SocketPath ist der einzige Zugang zum Broker.
const SocketPath = "/run/familienwoelkchen/broker.sock"

// Grenzen des Protokolls.
const (
	MaxRequest    = 4096
	maxConcurrent = 8
	ioTimeout     = 5 * time.Second
	opTimeout     = 30 * time.Second
)

// Fehlercodes.
const (
	CodeOK          = "OK"
	CodeBadRequest  = "BROKER_ANFRAGE_UNGUELTIG"
	CodeUnknownOp   = "BROKER_OPERATION_UNBEKANNT"
	CodeForbidden   = "BROKER_NICHT_ERLAUBT"
	CodeFailed      = "BROKER_OPERATION_FEHLGESCHLAGEN"
	CodeBusy        = "BROKER_AUSGELASTET"
	CodeUnknownPeer = "BROKER_AUFRUFER_UNBEKANNT"
)

// Request ist eine Anfrage.
type Request struct {
	V    int             `json:"v"`
	Op   string          `json:"op"`
	Args json.RawMessage `json:"args"`
}

// Response ist eine Antwort.
type Response struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code"`
	Meldung string `json:"meldung"`
	Daten   any    `json:"daten,omitempty"`
}

type operation struct {
	// allowed sind die Konten, die die Operation aufrufen dürfen.
	allowed []string
	// args prüft und dekodiert die Argumente streng.
	run func(ctx context.Context, args json.RawMessage) (any, error)
}

// noArgs verlangt ein leeres Objekt.
func noArgs(raw json.RawMessage) error {
	var empty struct{}
	return strictjson.Decode(raw, 64, &empty)
}

// FixedUnits ist die feste Liste der Dienste, deren Zustand status.dienste meldet.
var FixedUnits = []string{"nftables.service", "unbound.service", "chrony.service", "caddy.service", "ssh.service",
	"familienwoelkchen-broker.service", "familienwoelkchen-verwaltung@admin.service",
	"familienwoelkchen-verwaltung@mail.service", "familienwoelkchen-verwaltung@vpn.service"}

// callerComponent ordnet Aufrufer ihrer Ereigniskomponente zu; die Komponente
// stammt nie aus der Anfrage.
var callerComponent = map[string]string{
	"root": "system", "fw-admin": "admin", "fw-mail": "mail", "fw-vpn": "vpn", "fw-tordateien": "tordateien", "fw-gps": "gps", "fw-monitor": "system",
	"fw-wg": "tunnel", "fw-dns": "dns", "fw-maild": "mail",
}

// eigeneKomponente sind Dienstkonten, die nur ihre eigenen Ereignisse als
// behoben melden dürfen.
var eigeneKomponente = map[string]bool{"fw-wg": true, "fw-dns": true, "fw-maild": true}

// EventPath ist der Ereignisspeicher (für Tests änderbar).
var EventPath = ereignis.Path

var (
	evMu    sync.Mutex
	evStore *ereignis.Store
)

func events() (*ereignis.Store, error) {
	evMu.Lock()
	defer evMu.Unlock()
	if evStore != nil {
		return evStore, nil
	}
	s, err := ereignis.Open(EventPath)
	if err != nil {
		return nil, err
	}
	evStore = s
	return s, nil
}

// errForbidden lehnt Argumente ab, die der Aufrufer nicht verwenden darf.
var errForbidden = errors.New("nicht erlaubt")

// operations ist die vollständige Operationsliste dieser Stufe.
var operations = map[string]operation{
	"ereignis.melden": {
		allowed: []string{"root", "fw-admin", "fw-mail", "fw-vpn", "fw-tordateien", "fw-gps", "fw-monitor", "fw-wg", "fw-dns", "fw-maild"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Code  string `json:"code"`
				Param string `json:"param,omitempty"`
			}
			if err := strictjson.Decode(raw, 192, &a); err != nil {
				return nil, err
			}
			if !ereignis.ValidCode(a.Code) {
				return nil, errors.New("strictjson: Code hat keine gültige Form")
			}
			comp := callerComponent[callerFrom(ctx)]
			if _, known := ereignis.Katalog[a.Code]; known && !ereignis.AllowedFor(a.Code, comp) {
				return nil, errForbidden
			}
			// Der Parameter muss in der Allowlist des Codes stehen (kein Freitext).
			if _, _, p := ereignis.NormalizeParam(a.Code, comp, a.Param); p != a.Param {
				return nil, errors.New("strictjson: Parameter nicht freigegeben")
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			_, err = st.RecordParam(ctx, a.Code, comp, a.Param)
			return nil, err
		},
	},
	"ereignisse.liste": {
		allowed: []string{"root", "fw-admin", "fw-monitor"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			return st.List(ctx)
		},
	},
	"status.dienste": {
		allowed: []string{"root", "fw-admin", "fw-monitor"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			out := map[string]string{}
			for _, u := range FixedUnits {
				b, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"show", "--property=ActiveState", "--value", u}, Timeout: 10 * time.Second})
				state := strings.TrimSpace(string(b))
				if err != nil || state == "" {
					state = "unbekannt"
				}
				out[u] = state
			}
			return out, nil
		},
	},
	"status.installation": {
		allowed: []string{"root", "fw-admin", "fw-monitor"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			b, err := os.ReadFile("/var/lib/familienwoelkchen/installation.json")
			if err != nil {
				return nil, errors.New("Installationszustand nicht lesbar")
			}
			var s struct {
				Phase   string `json:"phase"`
				Version string `json:"version"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, errors.New("Installationszustand unlesbar")
			}
			return map[string]string{"phase": s.Phase, "version": s.Version}, nil
		},
	},
}

// Server ist der laufende Broker.
type Server struct {
	ln    *net.UnixListener
	sem   chan struct{}
	names sync.Map // uid → Kontoname
	wg    sync.WaitGroup
}

// Listen öffnet den Socket mit festen Rechten (root:fw-broker 0660).
func Listen(path string) (*Server, error) {
	os.Remove(path)
	old := syscall.Umask(0o117)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	// Der Dienst läuft mit Group=fw-broker; der Socket erhält diese Gruppe
	// damit schon beim Anlegen. Ein chown ist nur nötig, wenn das nicht so ist
	// (der Systemaufruffilter des Dienstes sperrt chown).
	if g, err := user.LookupGroup("fw-broker"); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		var st syscall.Stat_t
		if err := syscall.Stat(path, &st); err != nil || int(st.Gid) != gid {
			if err := os.Chown(path, 0, gid); err != nil {
				ln.Close()
				return nil, err
			}
		}
	}
	if err := os.Chmod(path, 0o660); err != nil {
		ln.Close()
		return nil, err
	}
	return &Server{ln: ln, sem: make(chan struct{}, maxConcurrent)}, nil
}

// Serve bedient Verbindungen, bis ctx endet.
func (s *Server) Serve(ctx context.Context) error {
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
				s.handle(ctx, c)
			}()
		default:
			writeResp(c, Response{Code: CodeBusy, Meldung: "Broker ausgelastet"})
			c.Close()
		}
	}
}

func (s *Server) peerName(c *net.UnixConn) (string, error) {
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
	if v, ok := s.names.Load(cred.Uid); ok {
		return v.(string), nil
	}
	u, err := user.LookupId(strconv.FormatUint(uint64(cred.Uid), 10))
	if err != nil {
		return "", err
	}
	s.names.Store(cred.Uid, u.Username)
	return u.Username, nil
}

func (s *Server) handle(ctx context.Context, c *net.UnixConn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(ioTimeout))
	name, err := s.peerName(c)
	if err != nil {
		writeResp(c, Response{Code: CodeUnknownPeer, Meldung: "Aufrufer nicht feststellbar"})
		return
	}
	line, err := bufio.NewReaderSize(c, MaxRequest+1).ReadSlice('\n')
	if err != nil || len(line) > MaxRequest {
		writeResp(c, Response{Code: CodeBadRequest, Meldung: "Anfrage fehlt oder ist zu groß"})
		return
	}
	resp := Dispatch(ctx, name, line[:len(line)-1])
	c.SetDeadline(time.Now().Add(ioTimeout))
	writeResp(c, resp)
}

// Dispatch prüft und führt eine Anfrage für den Aufrufer caller aus.
func Dispatch(ctx context.Context, caller string, raw []byte) Response {
	var req Request
	if err := strictjson.Decode(raw, MaxRequest, &req); err != nil || req.V != 1 {
		return Response{Code: CodeBadRequest, Meldung: "Anfrage entspricht nicht dem Schema"}
	}
	op, ok := operations[req.Op]
	if !ok {
		return Response{Code: CodeUnknownOp, Meldung: "unbekannte Operation"}
	}
	allowed := false
	for _, a := range op.allowed {
		allowed = allowed || a == caller
	}
	if !allowed {
		return Response{Code: CodeForbidden, Meldung: "diese Operation ist für den Aufrufer nicht erlaubt"}
	}
	octx, cancel := context.WithTimeout(context.WithValue(ctx, callerKey{}, caller), opTimeout)
	defer cancel()
	data, err := op.run(octx, req.Args)
	if errors.Is(err, errForbidden) {
		return Response{Code: CodeForbidden, Meldung: "diese Argumente sind für den Aufrufer nicht erlaubt"}
	}
	if err != nil {
		var se *json.SyntaxError
		if strings.HasPrefix(err.Error(), "strictjson") || errors.As(err, &se) {
			return Response{Code: CodeBadRequest, Meldung: "Argumente entsprechen nicht dem Schema"}
		}
		return Response{Code: CodeFailed, Meldung: "Operation fehlgeschlagen"}
	}
	return Response{OK: true, Code: CodeOK, Meldung: "erledigt", Daten: data}
}

type callerKey struct{}

func callerFrom(ctx context.Context) string {
	s, _ := ctx.Value(callerKey{}).(string)
	return s
}

func writeResp(c net.Conn, r Response) {
	b, _ := json.Marshal(r)
	c.Write(append(b, '\n'))
}

// Call sendet eine Anfrage an den Broker (Client für CLI und Dienste).
func Call(ctx context.Context, op string, args any) (Response, error) {
	if args == nil {
		args = struct{}{}
	}
	a, err := json.Marshal(args)
	if err != nil {
		return Response{}, err
	}
	req, _ := json.Marshal(Request{V: 1, Op: op, Args: a})
	return CallRaw(ctx, append(req, '\n'))
}

// CallRaw sendet rohe Bytes (für Negativtests).
func CallRaw(ctx context.Context, raw []byte) (Response, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", SocketPath)
	if err != nil {
		return Response{}, fmt.Errorf("Broker nicht erreichbar: %w", err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(opTimeout + ioTimeout))
	if _, err := c.Write(raw); err != nil {
		return Response{}, err
	}
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		return Response{}, err
	}
	var r Response
	if err := json.Unmarshal(line, &r); err != nil {
		return Response{}, err
	}
	return r, nil
}
