package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

// TestNeustartErkennung: erster Start nach der Installation, Neustart von
// FamilienWölkchen nach Updates und fremder Neustart (SPEC.md 16.5).
func TestNeustartErkennung(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	alt := bootID
	defer func() { bootID = alt }()
	boot := "boot-1"
	bootID = func() string { return boot }
	jetzt := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	offen := func() int {
		r, err := l.ev.Offen(ctx, "SYSTEM_NEUSTART_UNERWARTET")
		if err != nil {
			t.Fatal(err)
		}
		return len(r)
	}
	jobs := func() int {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM job WHERE kind = 'integritaet'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Erster Lauf nach der Installation: keine Meldung, aber eine Prüfung.
	integritaetPlanen(ctx, l, jetzt, "2026-12-06", 10*60)
	if offen() != 0 || jobs() != 1 {
		t.Fatalf("erster Start: offen %d, Jobs %d", offen(), jobs())
	}
	// Gleicher Start: nichts Neues (der Tageslauf ist schon angelegt).
	integritaetPlanen(ctx, l, jetzt.Add(time.Minute), "2026-12-06", 10*60+1)
	if jobs() != 1 {
		t.Fatalf("gleicher Start legt erneut an: %d", jobs())
	}
	// Geplanter Neustart nach Updates: vorgemerkt, danach keine Meldung.
	neustartVormerken(ctx, l)
	boot = "boot-2"
	db.ExecContext(ctx, `UPDATE job SET state = 'succeeded'`)
	integritaetPlanen(ctx, l, jetzt.Add(time.Hour), "2026-12-06", 11*60)
	if offen() != 0 || jobs() != 2 {
		t.Fatalf("geplanter Neustart: offen %d, Jobs %d", offen(), jobs())
	}
	// Fremder Neustart: Meldung und Prüfung.
	boot = "boot-3"
	db.ExecContext(ctx, `UPDATE job SET state = 'succeeded'`)
	integritaetPlanen(ctx, l, jetzt.Add(2*time.Hour), "2026-12-06", 12*60)
	if offen() != 1 || jobs() != 3 {
		t.Fatalf("fremder Neustart: offen %d, Jobs %d", offen(), jobs())
	}
}
