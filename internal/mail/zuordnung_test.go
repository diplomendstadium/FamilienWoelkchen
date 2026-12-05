package mail

import (
	"context"
	"testing"
	"time"
)

// TestZuordnungNeunzigTage prüft den Ablauf der Absenderzuordnung mit
// verschobener Uhr (SPEC.md 15.3, T18): 90 mal 24 Stunden ab Zustellung,
// eine erneute Zustellung verlängert nicht, danach keine Korrektur und
// stündliche Bereinigung.
func TestZuordnungNeunzigTage(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	start := time.Date(2026, 3, 28, 22, 30, 0, 0, time.UTC) // vor der Sommerzeitumstellung
	jetzt := start
	s.Now = func() time.Time { return jetzt }
	if err := s.ZuordnungMerken(ctx, "<frage@extern.test>", []string{"einkauf@example.org"}); err != nil {
		t.Fatal(err)
	}
	finde := func() bool {
		t.Helper()
		a, ok := s.ZuordnungFinden(ctx, "<frage@extern.test>")
		if ok && a != "einkauf@example.org" {
			t.Fatalf("falscher Alias %q", a)
		}
		return ok
	}
	if !finde() {
		t.Fatal("frische Zuordnung fehlt")
	}
	// Dieselbe Nachricht 30 Tage später erneut zugestellt: keine Verlängerung.
	jetzt = start.Add(30 * 24 * time.Hour)
	s.ZuordnungMerken(ctx, "<frage@extern.test>", []string{"einkauf@example.org"})
	jetzt = start.Add(ZuordnungDauer - time.Second)
	if !finde() {
		t.Error("eine Sekunde vor Ablauf nicht mehr gefunden")
	}
	if err := s.Bereinigen(ctx); err != nil {
		t.Fatal(err)
	}
	if !finde() {
		t.Error("Bereinigung hat eine gültige Zuordnung entfernt")
	}
	jetzt = start.Add(ZuordnungDauer)
	if finde() {
		t.Error("nach 90 Tagen noch gültig (erneute Zustellung verlängert?)")
	}
	if err := s.Bereinigen(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM zuordnung`).Scan(&n)
	if n != 0 {
		t.Errorf("%d abgelaufene Zuordnungen nach der Bereinigung", n)
	}
}
