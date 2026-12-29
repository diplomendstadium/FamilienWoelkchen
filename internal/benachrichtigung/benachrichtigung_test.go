package benachrichtigung

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
)

type zaehlweg struct {
	n    []Nachricht
	fehl error
}

func (z *zaehlweg) Zustellen(_ context.Context, n Nachricht) error {
	if z.fehl != nil {
		return z.fehl
	}
	z.n = append(z.n, n)
	return nil
}
func (z *zaehlweg) Beschreibung() string { return "Test" }

func TestHoechstensEinmalJeTagUndZusammengefasst(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	ev := ereignis.New(db, func() time.Time { return now })
	ev.RecordParam(ctx, "DISK_GUARD_D1", "system", "platz")
	ev.RecordParam(ctx, "DIENST_AUSGEFALLEN", "system", "caddy")
	ev.RecordParam(ctx, "LOGIN_LIMIT_SERVICE", "admin", "") // ohne Benachrichtigung
	w := &zaehlweg{}
	e, err := Pruefen(ctx, db, ev, w, "familie.test", now)
	if err != nil || !e.Zugestellt || e.Faellig != 2 || len(w.n) != 1 {
		t.Fatalf("%+v %v %d", e, err, len(w.n))
	}
	if !strings.Contains(w.n[0].Betreff, "2 Ereignisse") || !strings.Contains(w.n[0].Text, "DISK_GUARD_D1") || !strings.Contains(w.n[0].Text, "https://admin.familie.test/") {
		t.Fatalf("%s\n%s", w.n[0].Betreff, w.n[0].Text)
	}
	// Wiederholung am selben Berliner Tag: keine zweite Mail.
	now = now.Add(3 * time.Hour)
	ev.RecordParam(ctx, "DISK_GUARD_D1", "system", "platz")
	Pruefen(ctx, db, ev, w, "familie.test", now)
	if len(w.n) != 1 {
		t.Fatal("zweite Mail am selben Tag")
	}
	// Nächster Kalendertag in Berlin (23:30 UTC = 00:30 MEZ): erneut, aber nur das wieder aufgetretene Ereignis.
	now = time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)
	ev.RecordParam(ctx, "DISK_GUARD_D1", "system", "platz")
	Pruefen(ctx, db, ev, w, "familie.test", now)
	if len(w.n) != 2 || len(w.n[1].Ereignisse) != 1 {
		t.Fatalf("%d Mails", len(w.n))
	}
}

func TestAbschaltenUndKeinMailweg(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	defer db.Close()
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	ev := ereignis.New(db, func() time.Time { return now })
	if err := Einstellen(ctx, db, "sicherheit", false, now); err == nil {
		t.Fatal("Sicherheitsereignisse abschaltbar")
	}
	if err := Einstellen(ctx, db, "platte", false, now); err != nil {
		t.Fatal(err)
	}
	ev.RecordParam(ctx, "DISK_GUARD_D2", "system", "platz")
	ev.RecordParam(ctx, "DIAGNOSE_LIVE", "system", "caddy")
	f, _ := Faellig(ctx, db, ev, now)
	if len(f) != 1 || f[0].Code != "DIAGNOSE_LIVE" {
		t.Fatalf("%+v", f)
	}
	// Ohne Mailweg bleibt die Benachrichtigung offen und wird später zugestellt.
	e, err := Pruefen(ctx, db, ev, KeinMailweg{}, "familie.test", now)
	if err != nil || e.Zugestellt || e.Fehler != "kein_mailweg" {
		t.Fatal(e, err)
	}
	if n, _ := Offen(ctx, db); n != 1 {
		t.Fatal("offen", n)
	}
	w := &zaehlweg{}
	Pruefen(ctx, db, ev, w, "familie.test", now.Add(time.Hour))
	if len(w.n) != 1 {
		t.Fatal("nicht nachgeholt")
	}
	if n, _ := Offen(ctx, db); n != 0 {
		t.Fatal("bleibt offen", n)
	}
	// Zustellfehler wird nicht als zugestellt verbucht.
	ev.RecordParam(ctx, "ZERTIFIKAT_LAEUFT_AB", "system", "")
	e, _ = Pruefen(ctx, db, ev, &zaehlweg{fehl: errors.New("x")}, "familie.test", now.Add(2*time.Hour))
	if e.Zugestellt || e.Fehler != "zustellung_fehlgeschlagen" {
		t.Fatal(e)
	}
}

func TestNachrichtOhneFremddaten(t *testing.T) {
	// Parameter außerhalb der Allowlist erscheinen nie in der Mail.
	n := Verfassen("familie.test", []ereignis.Row{{Code: "DIENST_AUSGEFALLEN", Komponente: "system", Param: "203.0.113.7", Erstes: 1, Letztes: 2, Anzahl: 1}}, nil)
	if strings.Contains(n.Text, "203.0.113.7") {
		t.Fatal("Fremdwert in der Mail")
	}
}

// Die Warnmail zum Lückenabgleich nennt je Fund Komponente, Bestandteil,
// Kennung und ob ein Update auf dem Server genügt (SPEC.md 16.4, 18.5).
func TestLueckenMailMitAbhilfe(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	es := []luecke.Ergebnis{{Abfrage: luecke.Abfrage{Oekosystem: "npm", Name: "basic-ftp", Version: "5.3.1"}, Zustand: luecke.Betroffen,
		IDs: []string{"GHSA-5pm8-86m8-9m6r"}, Schwere: "hoch"}}
	if _, err := luecke.SpeichernMit(ctx, db, es, luecke.Pruefstand{Klasse: "version"}, now); err != nil {
		t.Fatal(err)
	}
	ev := ereignis.New(db, func() time.Time { return now })
	ev.RecordParam(ctx, "LUECKE_GEFUNDEN", "system", "version")
	z := &zaehlweg{}
	if _, err := Pruefen(ctx, db, ev, z, "familie.test", now); err != nil || len(z.n) != 1 {
		t.Fatal(err, z.n)
	}
	txt := z.n[0].Text
	for _, want := range []string{"Bekannte Sicherheitslücke in einem Bestandteil (neue Version von FamilienWölkchen nötig)", "Gefunden:",
		"- Etherpad (Pads): npm-Paket basic-ftp 5.3.1 – GHSA-5pm8-86m8-9m6r (Schwere hoch)", "Neue Version von FamilienWölkchen nötig:"} {
		if !strings.Contains(txt, want) {
			t.Errorf("Mail ohne %q:\n%s", want, txt)
		}
	}
}

// Was bis zum Versand endete, verlangt in der Mail nichts mehr (v2.10).
func TestNachrichtBehoben(t *testing.T) {
	r := ereignis.Row{Code: "DIENST_AUSGEFALLEN", Komponente: "system", Param: "verwaltung-mail", Erstes: 1, Letztes: 2, Anzahl: 266}
	if n := Verfassen("familie.test", []ereignis.Row{r}, nil); !strings.Contains(n.Text, "Was tun?") || strings.Contains(n.Text, "behoben") {
		t.Error(n.Text)
	}
	r.Behoben = 3
	if n := Verfassen("familie.test", []ereignis.Row{r}, nil); strings.Contains(n.Text, "Was tun?") || !strings.Contains(n.Text, "inzwischen behoben") {
		t.Error(n.Text)
	}
}
