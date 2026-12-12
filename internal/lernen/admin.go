package lernen

// Operationen für den Adminbereich und den Systembetrieb über den lokalen
// RPC-Socket (lokalrpc, SPEC.md 5.2, 10.5). Nur der Adminbereich (fw-admin)
// verwaltet Konten und Codes; Überwachung und Jobausführer (root) lesen
// Zustand und Prüfung.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Aufrufer der Operationen.
var (
	rpcAdmin   = []string{"fw-admin"}
	rpcBetrieb = []string{"root", "fw-admin", "fw-monitor"}
)

// Status ist der Zustand des Dienstes für Adminbereich und Selbsttest.
type Status struct {
	Konten    int `json:"konten"`
	Sitzungen int `json:"sitzungen"`
	Schema    int `json:"schema"`
}

// StatistikAntwort ist die Statistik in RPC-Form.
type StatistikAntwort struct {
	Konten      StatWert    `json:"konten"`
	Deaktiviert StatWert    `json:"deaktiviert"`
	Zeitraeume  []string    `json:"zeitraeume"`
	Zeilen      []StatZeile `json:"zeilen"`
}

// KontoAntwort ist eine Zeile der Kontenliste in RPC-Form.
type KontoAntwort struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Monat       string `json:"monat"`
	Deaktiviert bool   `json:"deaktiviert"`
}

// StapelAntwort ist ein Stapel in RPC-Form.
type StapelAntwort struct {
	ID          int64     `json:"id"`
	Bezeichnung string    `json:"bezeichnung"`
	Erstellt    time.Time `json:"erstellt"`
	GueltigBis  time.Time `json:"gueltigBis"`
	Anzahl      int       `json:"anzahl"`
	Widerrufen  bool      `json:"widerrufen"`
	Abgelaufen  bool      `json:"abgelaufen"`
}

// NeuerStapel ist die Antwort auf stapel.anlegen: die Codes im Klartext,
// nur dieses eine Mal.
type NeuerStapel struct {
	Stapel StapelAntwort `json:"stapel"`
	Codes  []string      `json:"codes"`
}

type argID struct {
	ID int64 `json:"id"`
}

type argPasswort struct {
	ID       int64  `json:"id"`
	Passwort string `json:"passwort"`
}

type argStapel struct {
	Bezeichnung string `json:"bezeichnung"`
	Anzahl      int    `json:"anzahl"`
}

func eingabe(err error) error { return lokalrpc.NeuerFehler("LERNEN_EINGABE", err.Error()) }

func stapelAntwort(st Stapel, now time.Time) StapelAntwort {
	return StapelAntwort{ID: st.ID, Bezeichnung: st.Bezeichnung, Erstellt: st.Erstellt, GueltigBis: st.GueltigBis,
		Anzahl: st.Anzahl, Widerrufen: st.Widerrufen, Abgelaufen: st.Abgelaufen(now)}
}

// Ops liefert die Operationsliste des RPC-Sockets.
func (s *Server) Ops() map[string]lokalrpc.Op {
	return map[string]lokalrpc.Op{
		"status": {Erlaubt: rpcBetrieb, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			l, err := s.st.Konten(ctx)
			if err != nil {
				return nil, err
			}
			return Status{Konten: len(l), Sitzungen: s.sz.Anzahl(), Schema: SchemaVersion}, nil
		}},
		"pruefen": {Erlaubt: rpcBetrieb, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			if err := s.st.Pruefen(ctx); err != nil {
				return nil, lokalrpc.NeuerFehler("LERNEN_DB", err.Error())
			}
			return map[string]bool{"ok": true}, nil
		}},
		"statistik": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			st, err := s.st.StatistikLesen(ctx)
			if err != nil {
				return nil, err
			}
			a := StatistikAntwort{Konten: st.Konten, Deaktiviert: st.Deaktiviert, Zeilen: st.Zeilen}
			for _, z := range Zeitraeume {
				a.Zeitraeume = append(a.Zeitraeume, z.Name)
			}
			return a, nil
		}},
		"konten": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			l, err := s.st.Konten(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]KontoAntwort, 0, len(l))
			for _, k := range l {
				out = append(out, KontoAntwort{k.ID, k.Name, k.Monat, k.Deaktiviert})
			}
			return out, nil
		}},
		"konto.loeschen": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a argID
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if err := s.st.Loeschen(ctx, a.ID); err != nil {
				if errors.Is(err, ErrUnbekannt) {
					return nil, lokalrpc.NeuerFehler("LERNEN_KONTO_UNBEKANNT", "Dieses Konto gibt es nicht (mehr).")
				}
				return nil, err
			}
			s.sz.KontoBeenden(a.ID)
			s.bestenlisteVergessen()
			return nil, nil
		}},
		"konto.passwort": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a argPasswort
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if err := PasswortPruefen(a.Passwort); err != nil {
				return nil, eingabe(err)
			}
			pw, err := s.hash(ctx, a.Passwort)
			if errors.Is(err, errBusy) {
				return nil, lokalrpc.NeuerFehler("LERNEN_AUSGELASTET", "Die Passwortberechnung ist gerade ausgelastet. Bitte in ein paar Sekunden erneut versuchen.")
			}
			if err != nil {
				return nil, err
			}
			if err := s.st.PasswortSetzen(ctx, a.ID, pw); err != nil {
				if errors.Is(err, ErrUnbekannt) {
					return nil, lokalrpc.NeuerFehler("LERNEN_KONTO_UNBEKANNT", "Dieses Konto gibt es nicht (mehr).")
				}
				return nil, err
			}
			s.sz.KontoBeenden(a.ID)
			return nil, nil
		}},
		"stapel": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			l, err := s.st.StapelListe(ctx)
			if err != nil {
				return nil, err
			}
			now := s.cfg.Now()
			out := make([]StapelAntwort, 0, len(l))
			for _, st := range l {
				out = append(out, stapelAntwort(st, now))
			}
			return out, nil
		}},
		"stapel.anlegen": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a argStapel
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			st, codes, err := s.st.StapelAnlegen(ctx, a.Bezeichnung, a.Anzahl)
			if err != nil {
				if errors.Is(err, ErrCodesVoll) {
					return nil, lokalrpc.NeuerFehler("LERNEN_CODES_VOLL", err.Error())
				}
				if isEingabe(err) {
					return nil, eingabe(err)
				}
				return nil, err
			}
			anzeige := make([]string, len(codes))
			for i, c := range codes {
				anzeige[i] = CodeAnzeige(c)
			}
			return NeuerStapel{stapelAntwort(st, s.cfg.Now()), anzeige}, nil
		}},
		"stapel.widerrufen": {Erlaubt: rpcAdmin, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a argID
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if err := s.st.StapelWiderrufen(ctx, a.ID); err != nil {
				return nil, lokalrpc.NeuerFehler("LERNEN_STAPEL", "Diesen Stapel gibt es nicht (mehr), oder er ist schon widerrufen.")
			}
			return nil, nil
		}},
	}
}

// isEingabe erkennt die Prüffehler der Stapeleingabe (Bezeichnung, Anzahl).
func isEingabe(err error) bool {
	var e eingabeFehler
	return errors.As(err, &e)
}

type eingabeFehler struct{ error }

// Pflege läuft stündlich im Dienst: Fristen, abgelaufene Codes, alte Tage.
func (s *Server) Pflege(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if b, err := s.st.Pflegen(ctx); err != nil {
			s.cfg.Logf("Lernspiele: Pflege fehlgeschlagen: %v", err)
		} else if b.Selbstgeloescht+b.Inaktiv > 0 {
			s.bestenlisteVergessen()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
