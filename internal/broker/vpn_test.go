package broker

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// Ereignisse der S6-Dienste: Komponente aus dem Konto, Parameter nur aus der
// Allowlist, „behoben“ nur für die eigene Komponente.
func TestVPNDNSEreignisse(t *testing.T) {
	betriebUmgebung(t)
	ok := func(r Response) {
		t.Helper()
		if !r.OK {
			t.Fatal(r)
		}
	}
	nein := func(r Response) {
		t.Helper()
		if r.OK {
			t.Fatal("angenommen")
		}
	}
	ok(call(t, "fw-dns", "ereignis.melden", map[string]string{"code": "DNS_LISTE_FEHLER", "param": "L3"}))
	ok(call(t, "fw-dns", "ereignis.melden", map[string]string{"code": "DNS_RESOLVER_AUSFALL", "param": "rang2"}))
	ok(call(t, "fw-wg", "ereignis.melden", map[string]string{"code": "VPN_ABGLEICH_FEHLER"}))
	// Freitext als Parameter, fremder Code, fremdes Konto.
	nein(call(t, "fw-dns", "ereignis.melden", map[string]string{"code": "DNS_LISTE_FEHLER", "param": "https://x.example"}))
	nein(call(t, "fw-wg", "ereignis.melden", map[string]string{"code": "DNS_LISTE_FEHLER", "param": "L3"}))
	nein(call(t, "fw-dns", "ereignis.melden", map[string]string{"code": "ETHERPAD_FEHLER"}))
	nein(call(t, "fw-dns", "ereignis.melden", map[string]string{"code": "DISK_GUARD_D4", "param": "platz"}))

	st, _ := events()
	rows, _ := st.List(context.Background())
	var gesehen []string
	for _, r := range rows {
		gesehen = append(gesehen, r.Code+"/"+r.Komponente+"/"+r.Param)
	}
	alle := strings.Join(gesehen, " ")
	for _, want := range []string{"DNS_LISTE_FEHLER/dns/L3", "DNS_RESOLVER_AUSFALL/dns/rang2", "VPN_ABGLEICH_FEHLER/tunnel/"} {
		if !strings.Contains(alle, want) {
			t.Errorf("fehlt %s in %s", want, alle)
		}
	}
	// Behoben: nur eigene Komponente.
	nein(call(t, "fw-wg", "ereignis.behoben", map[string]string{"code": "DNS_LISTE_FEHLER", "komponente": "dns", "param": "L3"}))
	ok(call(t, "fw-dns", "ereignis.behoben", map[string]string{"code": "DNS_LISTE_FEHLER", "komponente": "dns", "param": "L3"}))
	ok(call(t, "fw-wg", "ereignis.behoben", map[string]string{"code": "VPN_ABGLEICH_FEHLER", "komponente": "tunnel", "param": ""}))
	nein(call(t, "fw-dns", "ereignis.behoben", map[string]string{"code": "DIENST_AUSGEFALLEN", "komponente": "system", "param": "dns"}))
	// Andere Brokeroperationen bleiben den Dienstkonten verschlossen.
	nein(call(t, "fw-dns", "dns.filter", map[string]bool{"aktiv": false}))
	nein(call(t, "fw-wg", "status.dienste", nil))
}

func TestPlattenstufeVeroeffentlicht(t *testing.T) {
	betriebUmgebung(t)
	if r := call(t, "fw-monitor", "platte.pruefen", nil); !r.OK {
		t.Fatal(r)
	}
	b, err := os.ReadFile(StufePfad)
	if err != nil || strings.TrimSpace(string(b)) != "D0" {
		t.Fatalf("%q %v", b, err)
	}
	if st, _ := os.Stat(StufePfad); st.Mode().Perm() != 0o640 {
		t.Fatal(st.Mode())
	}
}

func TestDNSFilterWahl(t *testing.T) {
	betriebUmgebung(t)
	var gesendet []string
	alt := DNSAufruf
	t.Cleanup(func() { DNSAufruf = alt })
	DNSAufruf = func(_ context.Context, op string, args, _ any) error {
		if op == "filter.waehlen" {
			gesendet = append(gesendet, op)
			if m := args.(map[string]bool); m["aktiv"] {
				return errors.New("nicht erreichbar")
			}
		}
		return nil
	}
	if r := call(t, "fw-admin", "dns.filter", map[string]bool{"aktiv": false}); !r.OK {
		t.Fatal(r)
	}
	if r := call(t, "fw-admin", "dns.filter", map[string]bool{"aktiv": true}); r.OK {
		t.Fatal("Fehler des Filters verschluckt")
	}
	if r := call(t, "fw-admin", "dns.filter", map[string]any{"aktiv": false, "x": 1}); r.OK {
		t.Fatal("unbekanntes Feld angenommen")
	}
	if len(gesendet) != 2 {
		t.Fatal(gesendet)
	}
	if r := call(t, "fw-admin", "dns.status", nil); !r.OK {
		t.Fatal(r)
	}
}
