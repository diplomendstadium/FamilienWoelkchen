package betriebdb

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// Broker, Jobausführer und Überwachung öffnen den Betriebsspeicher nach der
// Installation gleichzeitig zum ersten Mal. Jede Öffnung muss gelingen und der
// Schemastand am Ende vollständig sein (Laborbefund v1.5: vorher blieb die
// Datenbank in einigen Fällen dauerhaft bei „Migration 6: table already exists“).
func TestParalleleErsteOeffnung(t *testing.T) {
	for runde := 0; runde < 60; runde++ {
		p := filepath.Join(t.TempDir(), "betrieb.db")
		var wg sync.WaitGroup
		fehler := make(chan error, 4)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				db, err := Open(p)
				if err != nil {
					fehler <- err
					return
				}
				db.Close()
			}()
		}
		wg.Wait()
		close(fehler)
		for err := range fehler {
			t.Fatalf("Runde %d: %v", runde, err)
		}
		db, err := Open(p)
		if err != nil {
			t.Fatalf("Runde %d danach: %v", runde, err)
		}
		var v int
		db.QueryRowContext(context.Background(), `SELECT version FROM schema_version`).Scan(&v)
		db.Close()
		if v != len(Migrations) {
			t.Fatalf("Runde %d: Schemastand %d, erwartet %d", runde, v, len(Migrations))
		}
	}
}
