package gps

// Zugang der Verwaltung zum Ortungsdienst über den API-Socket.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// Client spricht die API des Ortungsdienstes an.
type Client struct{ hc *http.Client }

// NeuerClient erzeugt einen Client für socket.
func NeuerClient(socket string) *Client {
	return &Client{hc: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, DisableCompression: true,
	}}}
}

// ErrNichtErreichbar: Der Ortungsdienst antwortet nicht.
var ErrNichtErreichbar = &Fehler{Meldung: "Der Ortungsdienst ist gerade nicht erreichbar. Bitte in einer Minute erneut versuchen."}

func (c *Client) rufe(ctx context.Context, methode, pfad string, ein, aus any) error {
	var body io.Reader
	if ein != nil {
		b, _ := json.Marshal(ein)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, "http://ortung/v1/"+pfad, body)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		return ErrNichtErreichbar
	}
	defer resp.Body.Close()
	var a struct {
		OK      bool            `json:"ok"`
		Meldung string          `json:"meldung"`
		Daten   json.RawMessage `json:"daten"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&a); err != nil {
		return fmt.Errorf("Antwort des Ortungsdienstes unlesbar (Status %d)", resp.StatusCode)
	}
	if !a.OK {
		if resp.StatusCode == http.StatusUnprocessableEntity && a.Meldung != "" {
			return &Fehler{Meldung: a.Meldung}
		}
		return fmt.Errorf("Ortungsdienst: Status %d", resp.StatusCode)
	}
	if aus != nil && len(a.Daten) > 0 {
		return json.Unmarshal(a.Daten, aus)
	}
	return nil
}

// Stand liefert Geräte und Freigabelinks.
func (c *Client) Stand(ctx context.Context) (s Stand, err error) {
	return s, c.rufe(ctx, "GET", "stand", nil, &s)
}

// Verlauf liefert die Standorte der letzten 24 Stunden.
func (c *Client) Verlauf(ctx context.Context, id string) (l []Punkt, err error) {
	if !GueltigeID(id) {
		return nil, ErrUnbekannt
	}
	return l, c.rufe(ctx, "GET", "geraete/"+id+"/verlauf", nil, &l)
}

// Anlegen richtet ein Gerät ein.
func (c *Client) Anlegen(ctx context.Context, name string) (n Neu, err error) {
	return n, c.rufe(ctx, "POST", "anlegen", auftrag{Name: name}, &n)
}

// NeuesPasswort ersetzt das Passwort eines Geräts.
func (c *Client) NeuesPasswort(ctx context.Context, id string) (n Neu, err error) {
	return n, c.rufe(ctx, "POST", "passwort", auftrag{Geraet: id}, &n)
}

// Aendern führt umbenennen, sperren, entsperren oder loeschen aus.
func (c *Client) Aendern(ctx context.Context, aktion, id, name string) error {
	switch aktion {
	case "umbenennen", "sperren", "entsperren", "loeschen":
		return c.rufe(ctx, "POST", aktion, auftrag{Geraet: id, Name: name}, nil)
	}
	return &Fehler{Meldung: "Unbekannte Aktion."}
}

// Freigeben legt einen Freigabelink an.
func (c *Client) Freigeben(ctx context.Context, id string, stunden int) (f Freigabe, err error) {
	return f, c.rufe(ctx, "POST", "freigeben", auftrag{Geraet: id, Stunden: stunden}, &f)
}

// Beenden beendet einen Freigabelink.
func (c *Client) Beenden(ctx context.Context, token string) error {
	return c.rufe(ctx, "POST", "beenden", auftrag{Name: token}, nil)
}

// Kachel reicht eine Kachel samt Kopfzeilen durch.
func (c *Client) Kachel(ctx context.Context, z, x, y string, w http.ResponseWriter) {
	p, ok := kachelPfad(z, x, y)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://ortung/v1/kachel/"+p, nil)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", "Content-Encoding", "Cache-Control"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, io.LimitReader(resp.Body, maxKachel))
}
