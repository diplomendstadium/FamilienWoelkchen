package verwaltung

import (
	"context"
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
)

// Beim Setzen eines neuen Passworts belegt der Dienst höchstens einmal 64 MiB
// für Argon2. Zweimal beendete ihn der Kernel (gefunden im Labor zu v2.9).
func TestNeuesPasswortSpeicher(t *testing.T) {
	alt, err := konto.Hash("bisheriges-langes-passwort-2026", konto.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{gate: newGate("")}
	s.cfg.Argon2 = konto.DefaultParams
	defer debug.SetGCPercent(debug.SetGCPercent(-1)) // ungünstigster Fall
	debug.FreeOSMemory()
	var vor, nach runtime.MemStats
	runtime.ReadMemStats(&vor)
	if _, msg := s.neuesPasswort(context.Background(), &konto.Credential{PasswordHash: alt}, "neues-langes-passwort-2026-x", "neues-langes-passwort-2026-x"); msg != "" {
		t.Fatal(msg)
	}
	runtime.ReadMemStats(&nach)
	if mib := (int64(nach.HeapSys) - int64(vor.HeapSys)) >> 20; mib > 32 {
		t.Errorf("Heap wuchs um weitere %d MiB; der Speicher der Prüfung wurde nicht wiederverwendet", mib)
	}
}
