package vpn

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestOnlineZeiten(t *testing.T) {
	d, fs, now := testDienst(t)
	ctx := context.Background()
	pub, pub2 := neuerPub(t), neuerPub(t)
	_, m := rufe(t, d, "anlegen", map[string]any{"name": "Handy", "public_key": pub, "ablauf": 0})
	id := m["geraet"].(map[string]any)["id"].(string)
	_, m = rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": pub2, "ablauf": 0})
	id2 := m["geraet"].(map[string]any)["id"].(string)
	hs := func(p string, alter time.Duration) {
		z := fs.peers[p]
		z.Handshake = now.Add(-alter).Unix()
		fs.peers[p] = z
	}
	// 60 Minuten: Handy die ersten 30 verbunden (Handshake ≤ 180 s), dann
	// schlafend; Laptop nie verbunden.
	for i := 0; i < 60; i++ {
		if i < 30 {
			hs(pub, 10*time.Second)
		} else {
			hs(pub, time.Duration(i-29)*4*time.Minute)
		}
		if err := d.Messen(ctx); err != nil {
			t.Fatal(err)
		}
		*now = now.Add(time.Minute)
	}
	o, err := d.S.OnlineZeiten(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if o[id].Gemessen != 60 || o[id].Verbunden != 30 || o[id].Seit != "2026-12-03" {
		t.Fatal(o[id])
	}
	if h, ok := o[id].StundenProTag(); !ok || h != 12 {
		t.Fatal(h, ok)
	}
	if o[id2].Gemessen != 60 || o[id2].Verbunden != 0 {
		t.Fatal(o[id2])
	}
	// Grenze genau 180 s zählt, 181 s nicht.
	if !Verbunden(now.Unix()-180, *now) || Verbunden(now.Unix()-181, *now) || Verbunden(0, *now) {
		t.Fatal("Fenster")
	}
	// Nach 15 Tagen ist der erste Tag aus dem Speicher, nach 14 aus der Summe.
	*now = now.Add(14 * 24 * time.Hour)
	hs(pub, time.Second)
	d.Messen(ctx)
	o, _ = d.S.OnlineZeiten(ctx)
	if o[id].Gemessen != 1 || o[id].Verbunden != 1 {
		t.Fatal("alter Tag mitgezählt:", o[id])
	}
	var n int
	d.S.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE 'online|%|2026-12-03'`).Scan(&n)
	if n != 2 {
		t.Fatal("Tag 15 schon gelöscht:", n)
	}
	*now = now.Add(24 * time.Hour)
	d.Messen(ctx)
	d.S.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE 'online|%|2026-12-03'`).Scan(&n)
	if n != 0 {
		t.Fatal("Tag 16 nicht gelöscht:", n)
	}
	// Löschen entfernt die Tagessummen des Geräts.
	if r, _ := rufe(t, d, "loeschen", map[string]any{"id": id}); !r.OK {
		t.Fatal(r.Meldung)
	}
	d.S.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE ?`, "online|"+id+"|%").Scan(&n)
	if n != 0 {
		t.Fatal("Tagessummen nach Löschen:", n)
	}
	d.S.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE ?`, "online|"+id2+"|%").Scan(&n)
	if n == 0 {
		t.Fatal("anderes Gerät mitgelöscht")
	}
}

func TestAusgangsZaehler(t *testing.T) {
	b := []byte(`[{"ifname":"lo","link_type":"loopback","stats64":{"tx":{"bytes":99}}},
		{"ifname":"eth0","link_type":"ether","stats64":{"tx":{"bytes":1000}}},
		{"ifname":"enp7s0","link_type":"ether","stats64":{"tx":{"bytes":500}}},
		{"ifname":"wg0","link_type":"none","stats64":{"tx":{"bytes":7777}}}]`)
	n, err := AusgangsZaehler(b)
	if err != nil || n != 1500 {
		t.Fatal(n, err)
	}
	if _, err := AusgangsZaehler([]byte(`[{"ifname":"wg0","link_type":"none"}]`)); err == nil {
		t.Fatal("ohne Ethernet kein Fehler")
	}
}

func TestAusgang(t *testing.T) {
	d, _, now := testDienst(t)
	ctx := context.Background()
	*now = time.Date(2026, 11, 30, 23, 0, 0, 0, berlin) // 30.11. 23:00 Berlin
	var gemeldet, behoben []string
	d.Melde = func(c, _ string) { gemeldet = append(gemeldet, c) }
	d.Behoben = func(c, _ string) { behoben = append(behoben, c) }
	boot, stand := "b1", uint64(5_000)
	d.Ausgang = func(context.Context) (string, uint64, error) { return boot, stand, nil }
	d.ausgangMessen(ctx) // Ausgangsstand, zählt nichts
	a := d.S.AusgangStand(ctx)
	if a.Bytes != 0 || a.Seit == 0 || a.MonatVollstaendig || a.Schwelle != SchwelleStandard || a.Vormonat != -1 {
		t.Fatal(a)
	}
	if len(behoben) != 2 {
		t.Fatal("Start schließt offene Warnungen nicht:", behoben)
	}
	// Monatswechsel: Bytes der letzten Stunde fallen in den November,
	// danach Dezember.
	*now = now.Add(59 * time.Minute)
	stand += 1_000
	d.ausgangMessen(ctx)
	*now = now.Add(2 * time.Minute)
	stand += 2_000
	d.ausgangMessen(ctx)
	a = d.S.AusgangStand(ctx)
	if a.Monat != "2026-12" || a.Bytes != 2_000 || a.Vormonat != 1_000 || a.MonatVollstaendig != true || len(behoben) != 4 {
		t.Fatal(a, behoben)
	}
	// Neustart: neue Boot-ID, Zähler beginnt bei null.
	*now = now.Add(time.Minute)
	boot, stand = "b2", 300
	d.ausgangMessen(ctx)
	if a = d.S.AusgangStand(ctx); a.Bytes != 2_300 {
		t.Fatal("nach Neustart:", a.Bytes)
	}
	// Unplausibler Sprung (mehr als 10 Gbit/s) zählt nicht.
	*now = now.Add(time.Minute)
	stand += 1 << 50
	d.ausgangMessen(ctx)
	if a = d.S.AusgangStand(ctx); a.Bytes != 2_300 {
		t.Fatal("Sprung gezählt:", a.Bytes)
	}
	// Vor dem 5. keine Hochrechnung.
	if a.Hochrechnung != 0 {
		t.Fatal(a.Hochrechnung)
	}
	// Schwelle 1 TB; am 5. um 0 Uhr sind 0,2 TB erreicht → Hochrechnung
	// ≈ 1,24 TB > 1 TB: eine Warnung, genau einmal.
	if err := d.S.SetzeSchwelle(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if err := d.S.SetzeSchwelle(ctx, 0); err != ErrSchwelle {
		t.Fatal("Schwelle 0 angenommen")
	}
	*now = time.Date(2026, 12, 5, 0, 0, 0, 0, berlin)
	stand += 200_000_000_000
	d.ausgangMessen(ctx)
	a = d.S.AusgangStand(ctx)
	if a.Hochrechnung <= TB || strings.Join(gemeldet, ",") != EreignisHochrechnung || !a.HochrechnungGemeldet {
		t.Fatal(a, gemeldet)
	}
	*now = now.Add(time.Minute)
	d.ausgangMessen(ctx)
	if len(gemeldet) != 1 {
		t.Fatal("doppelt gemeldet:", gemeldet)
	}
	// Schwelle erreicht: zweite und letzte Warnung des Monats.
	*now = now.Add(24 * time.Hour)
	stand += 800_000_000_000
	d.ausgangMessen(ctx)
	*now = now.Add(time.Minute)
	stand += 1_000
	d.ausgangMessen(ctx)
	if strings.Join(gemeldet, ",") != EreignisHochrechnung+","+EreignisSchwelle {
		t.Fatal(gemeldet)
	}
	// Neuer Monat: Warnungen gelten als behoben, Zählung beginnt neu.
	n := len(behoben)
	*now = time.Date(2027, 1, 1, 0, 1, 0, 0, berlin)
	stand += 1_000
	d.ausgangMessen(ctx)
	a = d.S.AusgangStand(ctx)
	if len(behoben) != n+2 || a.Monat != "2027-01" || a.HochrechnungGemeldet || a.SchwelleGemeldet || a.Vormonat < TB {
		t.Fatal(a, behoben)
	}
	// Nur laufender und voriger Monat bleiben.
	var k int
	d.S.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE 'ausgang.monat.%'`).Scan(&k)
	if k != 2 {
		t.Fatal("Monate:", k)
	}
}

func TestAusgangOps(t *testing.T) {
	d, _, _ := testDienst(t)
	if r, _ := rufe(t, d, "ausgang.schwelle", map[string]any{"zehntel_tb": 25}); !r.OK {
		t.Fatal(r.Meldung)
	}
	if r, _ := rufe(t, d, "ausgang.schwelle", map[string]any{"zehntel_tb": 10001}); r.OK || r.Code != "VPN_EINGABE" {
		t.Fatal(r)
	}
	_, m := rufe(t, d, "ausgang", nil)
	if m["schwelle"].(float64) != 25 {
		t.Fatal(m)
	}
}
