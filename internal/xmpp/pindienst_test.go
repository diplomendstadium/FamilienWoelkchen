package xmpp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinDienst(t *testing.T) {
	var aufrufe []string
	p := NeuerPinDienst("familie.test", func(_ context.Context, op string, args, aus any) error {
		aufrufe = append(aufrufe, op)
		switch op {
		case "xmpp.pin.status":
			*(aus.(*PINStatus)) = PINStatus{Offen: true, Foederation: true}
		case "xmpp.pin.konto":
			a := args.(map[string]string)
			antwort := PINAntwort{Code: CodePINFalsch, Fehler: "Die PIN ist falsch."}
			if a["pin"] == "sommerfest" {
				antwort = PINAntwort{Zugang: &Zugang{Adresse: a["name"] + "@xmpp.familie.test", Passwort: a["passwort"]}}
			}
			b, _ := json.Marshal(antwort)
			json.Unmarshal(b, aus)
		}
		return nil
	})
	anfrage := func(methode, pfad, host string, form url.Values, kopf map[string]string) *httptest.ResponseRecorder {
		var r *http.Request
		if form != nil {
			r = httptest.NewRequest(methode, pfad, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			r = httptest.NewRequest(methode, pfad, nil)
		}
		r.Host = host
		for k, v := range kopf {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	w := anfrage("GET", "/", "xmpp.familie.test", nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Conversations") || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("Startseite: %d", w.Code)
	}
	if w := anfrage("GET", "/", "cloud.familie.test", nil, nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("fremder Host: %d", w.Code)
	}
	kopf := map[string]string{"Origin": "https://xmpp.familie.test", ClientIPHeader: "2001:db8::1"}
	form := func(pin string) url.Values {
		return url.Values{"pin": {pin}, "name": {"berta"}, "passwort": {"ein langes passwort"}, "passwort2": {"ein langes passwort"}}
	}
	if w := anfrage("POST", "/konto", "xmpp.familie.test", form("sommerfest"), map[string]string{ClientIPHeader: "192.0.2.1"}); w.Code != http.StatusForbidden {
		t.Errorf("ohne Origin: %d", w.Code)
	}
	if w := anfrage("POST", "/konto", "xmpp.familie.test", url.Values{"pin": {"x"}, "name": {"berta"}, "passwort": {"ein langes passwort"}, "passwort2": {"anderes passwort"}}, kopf); w.Code != 400 {
		t.Errorf("Passwörter verschieden: %d", w.Code)
	}
	// Drei Fehlversuche je /64, danach gesperrt, ohne Broker.
	for i := 0; i < QuelleFehlStunde; i++ {
		if w := anfrage("POST", "/konto", "xmpp.familie.test", form("falsch"), kopf); w.Code != 400 {
			t.Fatalf("Fehlversuch %d: %d", i, w.Code)
		}
	}
	n := len(aufrufe)
	nachbar := map[string]string{"Origin": "https://xmpp.familie.test", ClientIPHeader: "2001:db8::2"}
	if w := anfrage("POST", "/konto", "xmpp.familie.test", form("sommerfest"), nachbar); w.Code != http.StatusTooManyRequests {
		t.Errorf("gleiches /64 nicht gesperrt: %d", w.Code)
	}
	if len(aufrufe) != n {
		t.Error("gesperrte Quelle hat den Broker erreicht")
	}
	andere := map[string]string{"Origin": "https://xmpp.familie.test", ClientIPHeader: "198.51.100.7"}
	w = anfrage("POST", "/konto", "xmpp.familie.test", form("sommerfest"), andere)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "berta@xmpp.familie.test") || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Konto: %d", w.Code)
	}
	if (Zugang{Adresse: "a@b", Passwort: "geheim"}).String() != "a@b" {
		t.Error("Passwort im Text")
	}
}

// TestPinVorschau schreibt die öffentliche Seite (ohne PIN, mit PIN, mit
// neuem Zugang) nach FW_XMPP_VORSCHAU (nur zum Ansehen im Browser).
func TestPinVorschau(t *testing.T) {
	dir := os.Getenv("FW_XMPP_VORSCHAU")
	if dir == "" {
		t.Skip("nur mit FW_XMPP_VORSCHAU=VERZEICHNIS")
	}
	for _, fall := range []struct {
		name  string
		offen bool
		pin   string
	}{{"seite-zu", false, ""}, {"seite-pin", true, ""}, {"seite-zugang", true, "sommerfest"}} {
		p := NeuerPinDienst("familie.test", func(_ context.Context, op string, args, aus any) error {
			switch op {
			case "xmpp.pin.status":
				*(aus.(*PINStatus)) = PINStatus{Offen: fall.offen, Foederation: true}
			case "xmpp.pin.konto":
				b, _ := json.Marshal(PINAntwort{Zugang: &Zugang{Adresse: "berta@xmpp.familie.test", Passwort: "ein langes passwort"}})
				json.Unmarshal(b, aus)
			}
			return nil
		})
		var r *http.Request
		if fall.pin != "" {
			f := url.Values{"pin": {fall.pin}, "name": {"berta"}, "passwort": {"ein langes passwort"}, "passwort2": {"ein langes passwort"}}
			r = httptest.NewRequest("POST", "/konto", strings.NewReader(f.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", "https://xmpp.familie.test")
			r.Header.Set(ClientIPHeader, "192.0.2.1")
		} else {
			r = httptest.NewRequest("GET", "/", nil)
		}
		r.Host = "xmpp.familie.test"
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		for _, bild := range []string{"standard", "hell", "dunkel"} {
			os.MkdirAll(filepath.Join(dir, bild), 0o755)
			os.WriteFile(filepath.Join(dir, bild, fall.name+".html"), w.Body.Bytes(), 0o644)
		}
	}
}
