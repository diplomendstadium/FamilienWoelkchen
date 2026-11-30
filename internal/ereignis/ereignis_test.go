package ereignis

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestKatalogVollstaendig(t *testing.T) {
	for code, d := range Katalog {
		if !ValidCode(code) || d.Titel == "" || d.Erklaerung == "" || d.Abhilfe == "" || len(d.Komponenten) == 0 {
			t.Errorf("Katalogeintrag %s unvollständig", code)
		}
		switch d.Schwere {
		case Hinweis, Warnung, Problem:
		default:
			t.Errorf("%s: Schwere %q", code, d.Schwere)
		}
		for _, c := range d.Komponenten {
			if _, ok := Komponenten[c]; !ok {
				t.Errorf("%s: Komponente %q", code, c)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	if c, k := Normalize("LOGIN_LIMIT_SERVICE", "admin"); c != "LOGIN_LIMIT_SERVICE" || k != "admin" {
		t.Fatal(c, k)
	}
	if c, _ := Normalize("Fehler bei 203.0.113.7", "admin"); c != Unbekannt {
		t.Fatal("Fremdtext übernommen")
	}
	if c, k := Normalize("LOGIN_LIMIT_SERVICE", "../etc"); c != Unbekannt || k != "system" {
		t.Fatal(c, k)
	}
	if AllowedFor("ACCOUNT_EMERGENCY_RESET", "admin") {
		t.Fatal("Root-Code für Dienst erlaubt")
	}
	if !AllowedFor("LOGIN_LIMIT_SERVICE", "mail") || AllowedFor("LOGIN_LIMIT_SERVICE", "nextcloud") {
		t.Fatal("Allowlist")
	}
}

func TestStoreDedupeAndRetention(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		if err := s.Record(ctx, "LOGIN_LIMIT_SERVICE", "admin"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Minute)
	}
	s.Record(ctx, "irgendein Text", "mail")
	rows, _ := s.List(ctx)
	if len(rows) != 2 {
		t.Fatalf("%d Zeilen", len(rows))
	}
	var lim Row
	for _, r := range rows {
		if r.Code == "LOGIN_LIMIT_SERVICE" {
			lim = r
		} else if r.Code != Unbekannt || r.Komponente != "mail" {
			t.Fatalf("unerwartet %+v", r)
		}
	}
	if lim.Anzahl != 3 || lim.Letztes-lim.Erstes != 120 {
		t.Fatalf("Zusammenfassung %+v", lim)
	}
	s.Resolve(ctx, "LOGIN_LIMIT_SERVICE", "admin")
	s.Record(ctx, "LOGIN_LIMIT_SERVICE", "admin")
	rows, _ = s.List(ctx)
	if len(rows) != 3 {
		t.Fatal("behobenes Ereignis wird fortgeschrieben")
	}
	now = now.Add(91 * 24 * time.Hour)
	s.Record(ctx, "LOGIN_LIMITER_FULL", "vpn")
	rows, _ = s.List(ctx)
	if len(rows) != 1 {
		t.Fatalf("nach 91 Tagen %d Zeilen", len(rows))
	}
}

func TestStoreBudget(t *testing.T) {
	ctx := context.Background()
	s, _ := Open(filepath.Join(t.TempDir(), "betrieb.db"))
	defer s.Close()
	now := time.Now()
	s.now = func() time.Time { return now }
	for i := 0; i < MaxRows+50; i++ {
		s.Record(ctx, "LOGIN_LIMIT_SERVICE", "admin")
		s.Resolve(ctx, "LOGIN_LIMIT_SERVICE", "admin")
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM event`).Scan(&n)
	if n > MaxRows {
		t.Fatalf("%d Zeilen über Budget", n)
	}
}
