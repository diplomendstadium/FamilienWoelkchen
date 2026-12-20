package tordateien

// Zugang der Verwaltung zur Ablage über den API-Socket.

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

// Zugang beschreibt, was die Verwaltung von der Ablage braucht; *Ablage
// erfüllt es direkt (Tests), Client über den Socket.
type Zugang interface {
	Liste(ctx context.Context) (Uebersicht, error)
	Anlegen(ctx context.Context, n Neu) (string, error)
	Teil(ctx context.Context, id string, ab int64, r io.Reader) (int64, error)
	Fertig(ctx context.Context, id string) (Freigabe, error)
	Beenden(ctx context.Context, id string) error
}

// Client spricht die API der Ablage über einen Unix-Socket an.
type Client struct {
	hc *http.Client
	// hcTeil hat die lange Frist für Upload-Teile (TeilFrist).
	hcTeil *http.Client
}

// NeuerClient erzeugt einen Client für socket.
func NeuerClient(socket string) *Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		MaxIdleConns: 2, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 2 * time.Minute,
	}
	return &Client{hc: &http.Client{Transport: tr, Timeout: 3 * time.Minute}, hcTeil: &http.Client{Transport: tr, Timeout: TeilFrist + time.Minute}}
}

// ErrNichtErreichbar: Die Ablage antwortet nicht.
var ErrNichtErreichbar = &Fehler{Meldung: "Die Ablage der Tor-Freigaben ist gerade nicht erreichbar. Bitte in einer Minute erneut versuchen."}

func (c *Client) rufe(ctx context.Context, methode, pfad string, body io.Reader, typ string, aus any) error {
	return c.rufeMit(c.hc, ctx, methode, pfad, body, typ, aus)
}

func (c *Client) rufeMit(hc *http.Client, ctx context.Context, methode, pfad string, body io.Reader, typ string, aus any) error {
	req, err := http.NewRequestWithContext(ctx, methode, "http://ablage"+pfad, body)
	if err != nil {
		return err
	}
	if typ != "" {
		req.Header.Set("Content-Type", typ)
	}
	resp, err := hc.Do(req)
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
		return fmt.Errorf("Antwort der Ablage unlesbar (Status %d)", resp.StatusCode)
	}
	if !a.OK {
		if resp.StatusCode == http.StatusUnprocessableEntity && a.Meldung != "" {
			return &Fehler{Meldung: a.Meldung}
		}
		return fmt.Errorf("Ablage: Status %d", resp.StatusCode)
	}
	if aus != nil && len(a.Daten) > 0 {
		return json.Unmarshal(a.Daten, aus)
	}
	return nil
}

func (c *Client) Liste(ctx context.Context) (Uebersicht, error) {
	var u Uebersicht
	err := c.rufe(ctx, "GET", "/v1/freigaben", nil, "", &u)
	return u, err
}

func (c *Client) Anlegen(ctx context.Context, n Neu) (string, error) {
	b, _ := json.Marshal(n)
	var d struct{ ID string }
	err := c.rufe(ctx, "POST", "/v1/freigaben", bytes.NewReader(b), "application/json", &d)
	return d.ID, err
}

func (c *Client) Teil(ctx context.Context, id string, ab int64, r io.Reader) (int64, error) {
	if !GueltigeID(id) {
		return 0, ErrUnbekannt
	}
	var d struct{ Hochgeladen int64 }
	hc := c.hcTeil
	if hc == nil {
		hc = c.hc
	}
	err := c.rufeMit(hc, ctx, "PUT", fmt.Sprintf("/v1/freigaben/%s/teil?ab=%d", id, ab), r, "application/octet-stream", &d)
	return d.Hochgeladen, err
}

func (c *Client) Fertig(ctx context.Context, id string) (Freigabe, error) {
	var f Freigabe
	if !GueltigeID(id) {
		return f, ErrUnbekannt
	}
	err := c.rufe(ctx, "POST", "/v1/freigaben/"+id+"/fertig", nil, "", &f)
	return f, err
}

func (c *Client) Beenden(ctx context.Context, id string) error {
	if !GueltigeID(id) {
		return ErrUnbekannt
	}
	return c.rufe(ctx, "POST", "/v1/freigaben/"+id+"/beenden", nil, "", nil)
}

// WebDatei liefert eine eingebettete Datei der Seite (age.js für die
// Verwaltung).
func WebDatei(name string) ([]byte, error) { return webFS.ReadFile("web/" + name) }
