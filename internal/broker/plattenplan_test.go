package broker

import (
	"context"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// Wahl trotz zu wenig Platz (SPEC.md 3.3.1): Der Broker prüft die Lage selbst,
// merkt sich die Bestätigung für genau einen Auftrag und lehnt unter der
// harten Untergrenze und bei ausreichendem Platz ab.
func TestKomponenteTrotzPlatz(t *testing.T) {
	betriebUmgebung(t)
	altF, altV := TorDateienPlatteFrei, volumeVorhanden
	t.Cleanup(func() { TorDateienPlatteFrei, volumeVorhanden = altF, altV })
	frei := bedarf.NeuesVolume(bedarf.VolumeKlein)
	TorDateienPlatteFrei = func() (uint64, error) { return frei, nil }
	volumeVorhanden = func(string) bool { return false }

	for _, c := range []struct {
		caller, op string
		args       any
		code       string
	}{
		{"fw-mail", "komponente.platz", map[string]string{"id": "xmpp"}, CodeForbidden},
		{"fw-admin", "komponente.platz", map[string]string{"id": "nextcloud/../x"}, CodeBadRequest},
		{"fw-vpn", "komponente.waehlen_trotz_platz", map[string]string{"id": "xmpp"}, CodeForbidden},
		{"fw-admin", "komponente.waehlen_trotz_platz", map[string]string{"id": "lernspiele"}, CodeBadRequest},
		// Platz reicht: normal wählen.
		{"fw-admin", "komponente.waehlen_trotz_platz", map[string]string{"id": "xmpp"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, c.op, c.args); r.OK || r.Code != c.code {
			t.Errorf("%s %s %v: %+v", c.caller, c.op, c.args, r)
		}
	}
	r := call(t, "fw-admin", "komponente.platz", map[string]string{"id": "xmpp"})
	if m, _ := r.Daten.(map[string]any); !r.OK || m["plan_ok"] != true {
		t.Fatalf("Platzlage: %+v", r)
	}
	// Unter der harten Untergrenze: abgelehnt.
	frei = bedarf.VolumeKlein + bedarf.HarteUntergrenze - 1
	if r := call(t, "fw-admin", "komponente.waehlen_trotz_platz", map[string]string{"id": "xmpp"}); r.OK {
		t.Fatal("unter der Untergrenze angenommen")
	}
	// Zwischen Untergrenze und Plan: angenommen, Bestätigung gemerkt.
	frei = bedarf.VolumeKlein + bedarf.HarteUntergrenze
	r = call(t, "fw-admin", "komponente.platz", map[string]string{"id": "torfreigaben"})
	if m, _ := r.Daten.(map[string]any); !r.OK || m["plan_ok"] != false || m["hart_ok"] != true {
		t.Fatalf("Platzlage knapp: %+v", r)
	}
	if r := call(t, "fw-admin", "komponente.waehlen_trotz_platz", map[string]string{"id": "torfreigaben"}); !r.OK {
		t.Fatal(r)
	}
	if v := setting(context.Background(), SchluesselPlanUnterschreiten); v != "tordateien-anwahl" {
		t.Fatalf("gemerkt %q", v)
	}
	js, _ := jobs()
	if j, err := js.Letzter(context.Background(), "tordateien-anwahl"); err != nil || j.Herkunft != "admin" {
		t.Fatalf("Auftrag: %+v %v", j, err)
	}
	// Besteht das Volume schon, kostet die Wahl keinen Platz.
	volumeVorhanden = func(string) bool { return true }
	r = call(t, "fw-admin", "komponente.platz", map[string]string{"id": "etherpad"})
	if m, _ := r.Daten.(map[string]any); !r.OK || m["vorhanden"] != true {
		t.Fatalf("vorhanden: %+v", r)
	}
}

// Vergrößern in Schritten von 0,5 GB (v2.1), am Beispiel Etherpad.
func TestEtherpadVergroessern(t *testing.T) {
	betriebUmgebung(t)
	altF, altB := TorDateienPlatteFrei, EtherpadBelegung
	t.Cleanup(func() { TorDateienPlatteFrei, EtherpadBelegung = altF, altB })
	TorDateienPlatteFrei = func() (uint64, error) { return bedarf.BleibtFrei() + 2*bedarf.GB, nil }
	EtherpadBelegung = func() (volume.Belegung, error) {
		return volume.Belegung{Groesse: bedarf.VolumeKlein, Belegt: bedarf.VolumeKlein}, nil
	}
	if etherpadVergroesserbar() != 2*bedarf.GB {
		t.Fatalf("vergrößerbar %d", etherpadVergroesserbar())
	}
	// Ohne installiertes Etherpad lehnt der Broker ab (Testumgebung).
	if r := call(t, "fw-admin", "etherpad.vergroessern", map[string]uint64{"um": bedarf.VolumeSchritt}); r.OK {
		t.Fatal("ohne Etherpad angenommen")
	}
	if r := call(t, "fw-mail", "etherpad.vergroessern", map[string]uint64{"um": bedarf.VolumeSchritt}); r.OK || r.Code != CodeForbidden {
		t.Fatalf("fw-mail: %+v", r)
	}
	if r := call(t, "fw-admin", "etherpad.vergroessern", map[string]any{"um": "1"}); r.OK || r.Code != CodeBadRequest {
		t.Fatalf("Text statt Zahl: %+v", r)
	}
	out := map[string]any{}
	epSpeicherStatus(context.Background(), out)
	if out["groesse"] != uint64(bedarf.VolumeKlein) || out["vergroesserbar"] != 2*bedarf.GB {
		t.Fatalf("Status %v", out)
	}
}

// Nextcloud nachträglich wählen (v2.1): nur ohne Wahl, Größe gegen den
// Platz geprüft und für genau einen Auftrag gemerkt; Abwahl nur als
// Admin-Auftrag.
func TestNextcloudWaehlen(t *testing.T) {
	betriebUmgebung(t)
	altG, altP := ncGewaehlt, ncWahlPlatz
	t.Cleanup(func() { ncGewaehlt, ncWahlPlatz = altG, altP })
	gewaehlt := true
	ncGewaehlt = func() bool { return gewaehlt }
	frei := bedarf.BleibtFrei() + bedarf.NextcloudCode + 12*bedarf.GB
	ncWahlPlatz = func() (nextcloud.Platzwahl, error) {
		return nextcloud.Waehlbar(frei, bedarf.BleibtFrei()+bedarf.NextcloudCode, nextcloud.MindestGroesse)
	}
	if r := call(t, "fw-admin", "nextcloud.waehlen", map[string]int{"gb": 6}); r.OK {
		t.Fatal("trotz Wahl angenommen")
	}
	gewaehlt = false
	r := call(t, "fw-admin", "nextcloud.status", nil)
	m, _ := r.Daten.(map[string]any)
	w, _ := m["wahl"].(map[string]any)
	if !r.OK || m["gewaehlt"] != false || w["max_gb"] != 11 {
		t.Fatalf("Status ohne Nextcloud: %+v", r)
	}
	for _, c := range []struct {
		caller string
		args   any
		code   string
	}{
		{"fw-mail", map[string]int{"gb": 6}, CodeForbidden},
		{"fw-admin", map[string]int{"gb": 4}, CodeBadRequest},
		{"fw-admin", map[string]int{"gb": 13}, CodeBadRequest},
		{"fw-admin", map[string]any{"gb": "6"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, "nextcloud.waehlen", c.args); r.OK || r.Code != c.code {
			t.Errorf("%s %v: %+v", c.caller, c.args, r)
		}
	}
	if r := call(t, "fw-admin", "nextcloud.waehlen", map[string]int{"gb": 6}); !r.OK {
		t.Fatal(r)
	}
	if v := setting(context.Background(), SchluesselNextcloudGB); v != "6" {
		t.Fatalf("gemerkt %q", v)
	}
	js, _ := jobs()
	if j, err := js.Letzter(context.Background(), "nextcloud-anwahl"); err != nil || j.Herkunft != "admin" {
		t.Fatalf("Auftrag %+v %v", j, err)
	}
	if !adminJobs["nextcloud-abwahl"] {
		t.Fatal("Abwahl nicht als Admin-Auftrag erlaubt")
	}
	// Ohne Nextcloud gelten ihre Dienste nie als ausgefallen.
	if !ncAbsichtlichGestoppt(nextcloud.DBUnit) {
		t.Error("MariaDB ohne Nextcloud als Ausfall gewertet")
	}
	gewaehlt = true
	if ncAbsichtlichGestoppt(nextcloud.DBUnit) {
		t.Error("MariaDB mit Nextcloud als absichtlich gestoppt gewertet")
	}
}
