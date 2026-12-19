package verwaltung

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// Wahl trotz zu wenig Platz (SPEC.md 3.3.1): Warnung mit Folgen, Häkchen,
// frische Bestätigung; erst dann die Broker-Operation statt job.starten.
func TestWahlTrotzPlatz(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	knapp := map[string]any{"volume": 500_000_000, "frei": 4_900_000_000, "plan": 11_700_000_000, "hart": 5_330_000_000,
		"plan_ok": false, "hart_ok": true, "fehlt": 6_800_000_000}
	u.br.daten = map[string]any{"xmpp.status": map[string]any{"gewaehlt": false}, "komponente.platz": knapp,
		"komponente.waehlen_trotz_platz": map[string]any{"id": 7}, "job.starten": map[string]any{"id": 8}}
	b := c.do("GET", "/xmpp", nil).Body.String()
	for _, want := range []string{"Zu wenig Platz für den Plattenplan", "es fehlen 6,8 GB", "Wartungscheckpoints", `name="trotz"`, "0,5 GB eigener Speicherbereich"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	// Ohne Häkchen: kein Auftrag.
	wantRedirect(t, c.do("POST", "/xmpp", url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"waehlen"}}), "/xmpp")
	if _, ok := letzteOp(u, "job.starten"); ok {
		t.Fatal("normale Wahl trotz zu wenig Platz gestartet")
	}
	// Mit Häkchen, aber ohne frische Bestätigung: erst bestätigen.
	wantRedirect(t, c.do("POST", "/xmpp", url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"waehlen"}, "trotz": {"ja"}}), "/bestaetigen")
	if _, ok := letzteOp(u, "komponente.waehlen_trotz_platz"); ok {
		t.Fatal("ohne Bestätigung gestartet")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/xmpp")
	wantRedirect(t, c.do("POST", "/xmpp", url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"waehlen"}, "trotz": {"ja"}}), "/xmpp")
	if a, ok := letzteOp(u, "komponente.waehlen_trotz_platz"); !ok || a.(map[string]string)["id"] != "xmpp" {
		t.Fatalf("Operation %v", a)
	}
	if _, ok := letzteOp(u, "job.starten"); ok {
		t.Fatal("zusätzlich normale Wahl gestartet")
	}
	// Unter der harten Untergrenze: keine Wahl, kein Häkchen.
	knapp["hart_ok"] = false
	b = c.do("GET", "/torfreigaben", nil).Body.String()
	u.br.daten["tordateien.status"] = map[string]any{"gewaehlt": false}
	b = c.do("GET", "/torfreigaben", nil).Body.String()
	if !strings.Contains(b, "Auch trotz Warnung nicht möglich") || strings.Contains(b, `name="trotz"`) {
		t.Errorf("Untergrenze:\n%s", b)
	}
	// Platz reicht: keine Warnung, normale Wahl.
	knapp["plan_ok"], knapp["hart_ok"] = true, true
	b = c.do("GET", "/torfreigaben", nil).Body.String()
	if strings.Contains(b, "Zu wenig Platz") {
		t.Error("Warnung trotz ausreichendem Platz")
	}
	wantRedirect(t, c.do("POST", "/torfreigaben", url.Values{"csrf": {c.csrf("/torfreigaben")}, "aktion": {"waehlen"}}), "/torfreigaben")
	if a, ok := letzteOp(u, "job.starten"); !ok || a.(map[string]string)["art"] != "tordateien-anwahl" {
		t.Fatalf("normale Wahl %v", a)
	}
}

// Etherpad: Speicher in Schritten von 0,5 GB vergrößern.
func TestEtherpadSpeicherVergroessern(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"etherpad.status": map[string]any{"installiert": true, "eingehaengt": true, "frei": 400 << 20, "gesamt": 476 << 20,
		"groesse": 500_000_000, "vergroesserbar": 2_500_000_000}, "etherpad.vergroessern": map[string]any{"id": 3}}
	b := c.do("GET", "/etherpad", nil).Body.String()
	for _, want := range []string{`action="/etherpad/vergroessern"`, `max="2.5"`, `step="0.5"`, "0,5 GB groß", "bis zu 2,5 GB"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	for _, gb := range []string{"0", "0,25", "3", "x"} {
		wantRedirect(t, c.do("POST", "/etherpad/vergroessern", url.Values{"csrf": {c.csrf("/etherpad")}, "gb": {gb}, "verstanden": {"ja"}}), "/etherpad#speicher")
	}
	wantRedirect(t, c.do("POST", "/etherpad/vergroessern", url.Values{"csrf": {c.csrf("/etherpad")}, "gb": {"1,5"}, "verstanden": {"ja"}}), "/bestaetigen")
	if _, ok := letzteOp(u, "etherpad.vergroessern"); ok {
		t.Fatal("ungültige Eingabe oder fehlende Bestätigung gestartet")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/etherpad")
	wantRedirect(t, c.do("POST", "/etherpad/vergroessern", url.Values{"csrf": {c.csrf("/etherpad")}, "gb": {"1,5"}, "verstanden": {"ja"}}), "/etherpad#speicher")
	if a, ok := letzteOp(u, "etherpad.vergroessern"); !ok || a.(map[string]uint64)["um"] != 1_500_000_000 {
		t.Fatalf("Operation %v", a)
	}
}

// Nextcloud wählen und abwählen (v2.1): Größe, DNS-Häkchen, frische
// Bestätigung; Abwahl nur mit Häkchen und eingetipptem „Nextcloud löschen“.
func TestNextcloudWahlUndAbwahl(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"nextcloud.status": map[string]any{"installiert": false, "gewaehlt": false,
		"wahl": map[string]any{"max_gb": 20, "empfohlen_gb": 14, "frei": 34_000_000_000, "rest_min": 13_000_000_000}},
		"nextcloud.waehlen": map[string]any{"id": 9}, "job.starten": map[string]any{"id": 10}}
	b := c.do("GET", "/nextcloud", nil).Body.String()
	for _, want := range []string{"nicht gewählt", `action="/nextcloud/waehlen"`, `max="20"`, `value="14"`, "cloud.familie.test", "576 MiB", "account-reset nextcloud-hausmeister"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	if strings.Contains(b, "Nextcloud abwählen") {
		t.Error("Abwahl ohne Wahl angeboten")
	}
	wantRedirect(t, c.do("POST", "/nextcloud/waehlen", url.Values{"csrf": {c.csrf("/nextcloud")}, "gb": {"14"}}), "/nextcloud")
	wantRedirect(t, c.do("POST", "/nextcloud/waehlen", url.Values{"csrf": {c.csrf("/nextcloud")}, "gb": {"4"}, "dns": {"ja"}}), "/nextcloud")
	wantRedirect(t, c.do("POST", "/nextcloud/waehlen", url.Values{"csrf": {c.csrf("/nextcloud")}, "gb": {"14"}, "dns": {"ja"}}), "/bestaetigen")
	if _, ok := letzteOp(u, "nextcloud.waehlen"); ok {
		t.Fatal("ohne gültige Eingabe oder Bestätigung gestartet")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/nextcloud")
	wantRedirect(t, c.do("POST", "/nextcloud/waehlen", url.Values{"csrf": {c.csrf("/nextcloud")}, "gb": {"14"}, "dns": {"ja"}}), "/nextcloud")
	if a, ok := letzteOp(u, "nextcloud.waehlen"); !ok || a.(map[string]int)["gb"] != 14 {
		t.Fatalf("Operation %v", a)
	}
	// Laufende Wahl: Hinweis und Neuladen, kein Formular.
	u.br.daten["nextcloud.status"] = map[string]any{"installiert": false, "gewaehlt": false, "anwahl": map[string]any{"id": 9, "zustand": "running"}}
	if b = c.do("GET", "/nextcloud", nil).Body.String(); !strings.Contains(b, "wird eingerichtet") || strings.Contains(b, `action="/nextcloud/waehlen"`) {
		t.Errorf("laufende Wahl:\n%s", b)
	}

	// Gewählt und eingerichtet: Abwahlkarte, Hinweis auf fehlenden Hausmeister.
	u.br.daten["nextcloud.status"] = map[string]any{"installiert": true, "gewaehlt": true, "version": "35.0.4", "eingehaengt": true,
		"volume_groesse": 14_000_000_000, "volume_vollstaendig": true, "frei": 10 << 30, "gesamt": 13 << 30,
		"anwahl": map[string]any{"id": 9, "zustand": "succeeded", "ergebnis": `{"hausmeister_fehlt":true}`}}
	b = c.do("GET", "/nextcloud", nil).Body.String()
	for _, want := range []string{"Nextcloud abwählen", `action="/nextcloud/abwaehlen"`, "Vollbackup", "Den ersten Zugang „hausmeister“"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	u.br.ops, u.br.args = nil, nil
	for _, v := range []url.Values{
		{"wort": {"Nextcloud löschen"}},
		{"verstanden": {"ja"}, "wort": {"nextcloud löschen"}},
		{"verstanden": {"ja"}},
	} {
		v.Set("csrf", c.csrf("/nextcloud"))
		wantRedirect(t, c.do("POST", "/nextcloud/abwaehlen", v), "/nextcloud")
	}
	if _, ok := letzteOp(u, "job.starten"); ok {
		t.Fatal("Abwahl ohne vollständige Bestätigung gestartet")
	}
	wantRedirect(t, c.do("POST", "/nextcloud/abwaehlen", url.Values{"csrf": {c.csrf("/nextcloud")}, "verstanden": {"ja"}, "wort": {"Nextcloud löschen"}}), "/nextcloud")
	if a, ok := letzteOp(u, "job.starten"); !ok || a.(map[string]string)["art"] != "nextcloud-abwahl" {
		t.Fatalf("Abwahl %v", a)
	}
	// Abgewählt: Seite bietet wieder die Wahl an.
	u.br.daten["nextcloud.status"] = map[string]any{"installiert": false, "gewaehlt": false, "wahl": map[string]any{"grund": "zu wenig freier Platz"},
		"abwahl": map[string]any{"id": 11, "zustand": "succeeded"}}
	if b = c.do("GET", "/nextcloud", nil).Body.String(); !strings.Contains(b, "Zu wenig freier Platz") || strings.Contains(b, `action="/nextcloud/waehlen"`) {
		t.Errorf("ohne Platz:\n%s", b)
	}
}
