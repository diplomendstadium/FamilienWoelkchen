package u1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
)

// Quelle liefert Freigabekandidaten. Was sie meldet, sind nur Hinweise;
// authentisch ist eine Freigabe erst nach vollständiger Prüfung.
type Quelle interface {
	Name() string
	// Tags liefert Versionshinweise (höchstens 50).
	Tags(ctx context.Context) ([]string, error)
	// Laden schreibt eine Datei einer Freigabe nach w, höchstens max Bytes.
	Laden(ctx context.Context, tag, datei string, max int64, w io.Writer) error
}

// Repository ist das festgelegte Repository (SPEC.md 18.2).
const Repository = "diplomendstadium/FamilienWoelkchen"

// Fehler der Quelle.
var (
	ErrZuGross    = errors.New("Antwort überschreitet die Größengrenze")
	ErrUnerreicht = errors.New("Bezugsquelle nicht erreichbar")
)

var tagRe = regexp.MustCompile(`^v(0|[1-9][0-9]{0,30})\.(0|[1-9][0-9]{0,30})$`)
var dateiRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func httpClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConns:          2,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != "https" {
				return errors.New("Weiterleitung nicht erlaubt")
			}
			return nil
		},
	}
}

func holen(ctx context.Context, hc *http.Client, u string, max int64, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "FamilienWoelkchen-Update")
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnerreicht, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", ErrUnerreicht, resp.StatusCode)
	}
	if resp.ContentLength > max {
		return ErrZuGross
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, max+1))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnerreicht, err)
	}
	if n > max {
		return ErrZuGross
	}
	return nil
}

// GitHub ist die Bezugsquelle der Releasebuilds.
type GitHub struct{ hc *http.Client }

func (GitHub) Name() string { return "GitHub (" + Repository + ")" }

// Tags liest die neuesten Releases über die GitHub-API (nur Hinweise).
func (g GitHub) Tags(ctx context.Context) ([]string, error) {
	var b strings.Builder
	if err := holen(ctx, g.client(), "https://api.github.com/repos/"+Repository+"/releases?per_page=30", 1<<20, &b); err != nil {
		return nil, err
	}
	var rel []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.Unmarshal([]byte(b.String()), &rel); err != nil {
		return nil, fmt.Errorf("%w: Antwort unlesbar", ErrUnerreicht)
	}
	var out []string
	for _, r := range rel {
		if !r.Draft && tagRe.MatchString(r.Tag) {
			out = append(out, r.Tag)
		}
	}
	return out, nil
}

// Laden lädt eine Datei der Freigabe tag.
func (g GitHub) Laden(ctx context.Context, tag, datei string, max int64, w io.Writer) error {
	if !tagRe.MatchString(tag) || !dateiRe.MatchString(datei) {
		return errors.New("ungültiger Name")
	}
	return holen(ctx, g.client(), "https://github.com/"+Repository+"/releases/download/"+tag+"/"+datei, max, w)
}

func (g GitHub) client() *http.Client {
	if g.hc != nil {
		return g.hc
	}
	return httpClient()
}

// Labor ist die Bezugsquelle im Testbuild: ein Laborserver mit
// freigaben.json ({"tags":[…]}) und den Dateien unter TAG/DATEI.
type Labor struct {
	Basis string
	hc    *http.Client
}

func (l Labor) Name() string { return "Laborserver " + l.Basis }

func (l Labor) client() *http.Client {
	if l.hc != nil {
		return l.hc
	}
	c := httpClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("keine Weiterleitung") }
	return c
}

func (l Labor) url(p ...string) string {
	u, _ := url.Parse(l.Basis)
	u.Path = path.Join(append([]string{u.Path}, p...)...)
	return u.String()
}

func (l Labor) Tags(ctx context.Context) ([]string, error) {
	var b strings.Builder
	if err := holen(ctx, l.client(), l.url("freigaben.json"), 64<<10, &b); err != nil {
		return nil, err
	}
	var d struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(b.String()), &d); err != nil {
		return nil, fmt.Errorf("%w: Antwort unlesbar", ErrUnerreicht)
	}
	var out []string
	for _, t := range d.Tags {
		if tagRe.MatchString(t) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (l Labor) Laden(ctx context.Context, tag, datei string, max int64, w io.Writer) error {
	if !tagRe.MatchString(tag) || !dateiRe.MatchString(datei) {
		return errors.New("ungültiger Name")
	}
	return holen(ctx, l.client(), l.url(tag, datei), max, w)
}

// StandardQuelle ist GitHub; nur ein Testbuild mit Laborprofil verwendet den Laborserver.
func StandardQuelle() Quelle {
	if c := labor.Active(); c != nil && c.FreigabeQuelle != "" {
		return Labor{Basis: c.FreigabeQuelle}
	}
	return GitHub{}
}

// GrossFrist ist die Frist für eine große Datei: 1,3 GB in zwei Stunden
// reichen bis etwa 1,5 Mbit/s.
const GrossFrist = 2 * time.Hour

// LadenGross lädt eine große Zusatzdatei einer Freigabe (die Karte von GPS)
// aus der Standardquelle. Der Aufrufer prüft Größe und SHA-256 gegen das
// signierte Programm.
func LadenGross(ctx context.Context, tag, datei string, max int64, w io.Writer) error {
	return ladenGross(ctx, StandardQuelle(), tag, datei, max, w)
}

func ladenGross(ctx context.Context, quelle Quelle, tag, datei string, max int64, w io.Writer) error {
	hc := httpClient()
	hc.Timeout = GrossFrist
	switch q := quelle.(type) {
	case GitHub:
		q.hc = hc
		return q.Laden(ctx, tag, datei, max, w)
	case Labor:
		q.hc = hc
		return q.Laden(ctx, tag, datei, max, w)
	}
	return ErrUnerreicht
}

// ladeDatei lädt in eine neue Datei (0600) und entfernt sie bei Fehler.
func ladeDatei(ctx context.Context, q Quelle, tag, datei, ziel string, max int64) error {
	f, err := os.OpenFile(ziel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = q.Laden(ctx, tag, datei, max, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(ziel)
	}
	return err
}
