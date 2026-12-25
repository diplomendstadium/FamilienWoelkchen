package sysx

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pfadRechte sind die geprüften Stellen, die Besitzer oder Rechte über einen
// Pfad ändern (Zahl je Datei). os.Chown und os.Chmod folgen Symlinks: In einem
// Ordner, den ein Dienstkonto ändern kann, führte das zu root (Audit v2.3,
// K-1). Für solche Ordner gibt es OrdnerSicher, DateiRechte und DateiNeuIn.
// Eine neue Stelle gehört nur hierher, wenn allein root (oder der Dienst selbst
// ohne Rechte darüber hinaus) den ganzen Pfad ändern kann.
var pfadRechte = map[string]int{
	"cmd/familienwoelkchen/gps.go":        1,
	"cmd/familienwoelkchen/mail.go":       2,
	"cmd/familienwoelkchen/tordateien.go": 1,
	"cmd/familienwoelkchen/vollbackup.go": 2,
	"internal/broker/broker.go":           2,
	"internal/broker/vpn.go":              1,
	"internal/etherpad/buendel.go":        1,
	"internal/install/etherpad.go":        4,
	"internal/install/install.go":         2,
	"internal/install/lernen.go":          1,
	"internal/install/nextcloud.go":       2,
	"internal/install/speicher.go":        1,
	"internal/install/state.go":           1,
	"internal/install/tordateien.go":      1,
	"internal/install/verwaltung.go":      2,
	"internal/install/xmpp.go":            2,
	"internal/job/wartungsseite.go":       1,
	"internal/lernen/komponente.go":       1,
	"internal/lokalrpc/lokalrpc.go":       2,
	"internal/mail/milter_ein.go":         1,
	"internal/mail/vermerk.go":            1,
	"internal/mail/zertifikat.go":         2,
	"internal/nextcloud/bezug.go":         1,
	"internal/preflight/env.go":           3,
	"internal/protokoll/protokoll.go":     1,
	"internal/sshsig/sshsig.go":           1,
	"internal/tordateien/onion.go":        1,
	"internal/tordateien/tordateien.go":   1,
	"internal/tor/tor.go":                 1,
	"internal/volume/volume.go":           1,
	"internal/xmpp/xmpp.go":               1,
}

func TestKeineNeuenPfadRechte(t *testing.T) {
	muster := regexp.MustCompile(`\bos\.(Chown|Chmod|Lchown)\(`)
	ist := map[string]int{}
	wurzel := "../.."
	for _, d := range []string{"internal", "cmd/familienwoelkchen"} {
		err := filepath.WalkDir(filepath.Join(wurzel, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if n := len(muster.FindAll(b, -1)); n > 0 {
				rel, _ := filepath.Rel(wurzel, p)
				ist[filepath.ToSlash(rel)] = n
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for p, n := range ist {
		if n > pfadRechte[p] {
			t.Errorf("%s: %d Rechteänderungen über Pfade, geprüft sind %d", p, n, pfadRechte[p])
		}
	}
	for p, n := range pfadRechte {
		if ist[p] < n {
			t.Errorf("%s: Eintrag auf %d senken", p, ist[p])
		}
	}
}
