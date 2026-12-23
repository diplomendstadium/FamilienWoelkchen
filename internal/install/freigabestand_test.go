package install

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

func TestHoechsteFreigabe(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "betrieb.db")
	if v, _, err := hoechsteFreigabe(ctx, p); err != nil || !v.IsZero() {
		t.Fatal(v, err)
	}
	db, err := betriebdb.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, _, err := hoechsteFreigabe(ctx, p); err != nil || !v.IsZero() {
		t.Fatal("ohne Eintrag", v, err)
	}
	if _, err := u1.Abgleichen(ctx, db, version.MustParse("v2.3"), "aa", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE release_state SET highest_authenticated_version = 'v2.5', highest_manifest_sha256 = 'bb'`); err != nil {
		t.Fatal(err)
	}
	if v, sha, err := hoechsteFreigabe(ctx, p); err != nil || v.String() != "v2.5" || sha != "bb" {
		t.Fatal(v, sha, err)
	}
}
