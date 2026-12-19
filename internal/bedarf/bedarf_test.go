package bedarf

import (
	"strings"
	"testing"
)

func TestPlanSummen(t *testing.T) {
	if FestSumme() != Rest()+3*GiB {
		t.Fatalf("Programme fehlen in der Summe: %d %d", FestSumme(), Rest())
	}
	if MailReserve() != Rest()-Sammelpostfach {
		t.Fatal("Mailreserve")
	}
	alle := map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true, "tor": true}
	if VolumesKlein(alle, nil) != 3*VolumeKlein {
		t.Fatalf("Volumes %d", VolumesKlein(alle, nil))
	}
	if VolumesKlein(alle, map[string]bool{"xmpp": true}) != 2*VolumeKlein {
		t.Fatal("vorhandene Volumes zählen nicht")
	}
	if Erstinstallation(alle, NextcloudMin) != FestSumme()+3*VolumeKlein+NextcloudMin+Spielraum {
		t.Fatal("Erstinstallation")
	}
	if NebenNextcloud(alle, nil, false)-NebenNextcloud(alle, nil, true) != 3*GiB {
		t.Fatal("Programmposten")
	}
	var zeilen uint64
	for _, z := range PlanZeilen(alle, NextcloudMin) {
		zeilen += z.Bytes
	}
	if zeilen != Erstinstallation(alle, NextcloudMin) {
		t.Fatalf("Planzeilen %d, Plan %d", zeilen, Erstinstallation(alle, NextcloudMin))
	}
	if HarteUntergrenze >= BleibtFrei() {
		t.Fatal("Untergrenze muss unter dem Plan liegen")
	}
}

func TestRAM(t *testing.T) {
	alle := map[string]bool{}
	for _, k := range Komponenten {
		alle[k.ID] = true
	}
	if _, _, ok := RAMPasst(alle, 3900*MiB); !ok {
		t.Fatal("4-GB-Server muss alle Komponenten tragen")
	}
	if _, _, ok := RAMPasst(alle, 1900*MiB); ok {
		t.Fatal("2-GB-Server trägt laut Regel nicht alle Komponenten")
	}
	g := GroessteWahl(1900 * MiB)
	if _, _, ok := RAMPasst(g, 1900*MiB); !ok {
		t.Fatalf("größte Wahl passt nicht: %v", g)
	}
	for _, k := range Komponenten {
		if g[k.ID] {
			continue
		}
		w := map[string]bool{}
		for id, v := range g {
			w[id] = v
		}
		w[k.ID] = true
		if _, _, ok := RAMPasst(w, 1900*MiB); ok {
			t.Errorf("%s passte noch dazu", k.ID)
		}
	}
	if Namen(map[string]bool{}) != "keine" || !strings.Contains(Namen(alle), "XMPP") {
		t.Fatal("Namen")
	}
	if !KleinesProfil(1900*MiB) || KleinesProfil(3900*MiB) {
		t.Fatal("Profil")
	}
}

func TestPlatzlage(t *testing.T) {
	l := LageFuerVolume(NeuesVolume(VolumeKlein), VolumeKlein)
	if !l.PlanOK() || !l.HartOK() || l.Fehlt() != 0 {
		t.Fatalf("%+v", l)
	}
	l = LageFuerVolume(VolumeKlein+HarteUntergrenze, VolumeKlein)
	if l.PlanOK() || !l.HartOK() || l.Fehlt() != l.Plan-l.Frei {
		t.Fatalf("%+v", l)
	}
	l = LageFuerVolume(VolumeKlein+HarteUntergrenze-1, VolumeKlein)
	if l.HartOK() {
		t.Fatalf("%+v", l)
	}
	if len(Folgen()) < 4 || !strings.Contains(strings.Join(Folgen(), " "), "4,0 GiB") {
		t.Fatal("Folgen")
	}
}

func TestVergroesserung(t *testing.T) {
	if Vergroesserbar(BleibtFrei(), 50*GB) != 0 || Vergroesserbar(BleibtFrei()+VolumeSchritt-1, 50*GB) != 0 {
		t.Fatal("ohne Platz")
	}
	if v := Vergroesserbar(BleibtFrei()+7*GB/4, 50*GB); v != 3*VolumeSchritt {
		t.Fatalf("1,75 GB frei über dem Plan: %d", v)
	}
	if v := Vergroesserbar(BleibtFrei()+100*GB, 20*GB); v != 20*GB {
		t.Fatalf("Obergrenze: %d", v)
	}
	if SchrittePruefen(VolumeSchritt, 2*GB) != "" || SchrittePruefen(3*VolumeSchritt, 2*GB) != "" {
		t.Fatal("gültige Schritte abgelehnt")
	}
	for _, um := range []uint64{0, GB / 4, 5 * GB / 2} {
		if SchrittePruefen(um, 2*GB) == "" {
			t.Errorf("%d angenommen", um)
		}
	}
	if !strings.Contains(SchrittePruefen(GB, 0), "Festplatte") {
		t.Fatal("ohne Platz")
	}
	for in, want := range map[string]uint64{"0,5": GB / 2, "1.5": 3 * GB / 2, "2": 2 * GB, " 3 GB": 3 * GB, ",5": GB / 2} {
		if b, ok := GBLesen(in); !ok || b != want {
			t.Errorf("%q: %d %v", in, b, ok)
		}
	}
	for _, in := range []string{"", "x", "1,25", "-1", "1e3", "99999"} {
		if _, ok := GBLesen(in); ok && in != "" {
			t.Errorf("%q angenommen", in)
		}
	}
	if GBZahl(5*GB/2) != "2,5" || GBZahl(3*GB) != "3" || GBAttribut(5*GB/2) != "2.5" {
		t.Fatal("Formate")
	}
	if GBText(VolumeKlein) != "0,5 GB" || GiBText(Sicherheitsreserve) != "4,0 GiB" {
		t.Fatal(GBText(VolumeKlein), GiBText(Sicherheitsreserve))
	}
}

func TestRegister(t *testing.T) {
	ids := map[string]bool{}
	for _, k := range Komponenten {
		if ids[k.ID] || k.Name == "" || k.Zweck == "" || k.RAMKlein <= 0 || k.RAMStandard < k.RAMKlein {
			t.Errorf("Eintrag %+v", k)
		}
		ids[k.ID] = true
		if (k.Volume == 0) == (k.Sonst == "") {
			t.Errorf("%s: genau eines von Volume und Sonst", k.ID)
		}
		if k2, ok := Nach(k.ID); !ok || k2.ID != k.ID {
			t.Errorf("Nach(%s)", k.ID)
		}
	}
	if _, ok := Nach("gibtsnicht"); ok {
		t.Fatal("unbekannte ID gefunden")
	}
}

// Nextcloud ist seit v2.1 wählbar: Plan und RAM nur, wenn gewählt.
func TestNextcloudWaehlbar(t *testing.T) {
	if NextcloudPlan(true) != NextcloudMin || NextcloudPlan(false) != 0 {
		t.Fatal("NextcloudPlan")
	}
	if NextcloudNachtraeglich() != NextcloudMin+NextcloudCode {
		t.Fatal("NextcloudNachtraeglich")
	}
	k, ok := Nach("nextcloud")
	if !ok || k.Host != "cloud" || k.Volume != 0 || Komponenten[0].ID != "nextcloud" {
		t.Fatalf("Register: %+v", k)
	}
	// Grundbedarf und Nextcloud zusammen sind der Grundbedarf bis v2.0.
	if RAMBedarf(map[string]bool{"nextcloud": true}, true) != 840 || RAMBedarf(map[string]bool{"nextcloud": true}, false) != 920 {
		t.Fatal("Summe weicht vom Grundbedarf bis v2.0 ab")
	}
	if VolumesKlein(map[string]bool{"nextcloud": true}, nil) != 0 {
		t.Fatal("Nextcloud zählt als kleines Volume")
	}
	if !strings.Contains(k.PlatzText(), "mindestens 5 GB") {
		t.Fatal(k.PlatzText())
	}
}
