package broker

// Onion-Dienste der Tor-Freigaben (SPEC.md 10.6): Die Ablage (fw-torablage)
// darf nur Dienste anlegen, entfernen und auflisten. Der Broker erzeugt je
// Dienst einen Seed, legt ihn in OnionSchluesselDir (root, Gruppe
// fw-toronion, setgid) und schreibt die torrc der Tor-Instanz neu; deren
// Abgleich (als fw-toronion) erzeugt daraus die Schlüsselverzeichnisse. Der
// Broker braucht dafür keine Capabilities. Die Ablage erfährt nur die
// Adresse; Schlüssel, Pfade und Unit stammen nie aus der Anfrage.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

// Im Test ersetzbar.
var (
	OnionSchluesselDir = tordateien.OnionSchluesselDir
	OnionTorrc         = tordateien.OnionTorrc
	// OnionSystemctl steuert die Unit der Onion-Instanz.
	OnionSystemctl = func(ctx context.Context, args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: time.Minute})
		return err
	}
)

// onionMu ordnet Änderungen an Diensten und torrc.
var onionMu sync.Mutex

var onionAufrufer = []string{"root", tordateien.AblageKonto}

func init() {
	operations["onion.liste"] = operation{allowed: onionAufrufer,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			onionMu.Lock()
			defer onionMu.Unlock()
			ids, err := onionIDs()
			if err != nil {
				return nil, err
			}
			return map[string][]string{"ids": ids}, nil
		}}
	operations["onion.anlegen"] = operation{allowed: onionAufrufer,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := onionID(raw)
			if err != nil {
				return nil, err
			}
			onionMu.Lock()
			defer onionMu.Unlock()
			adr, err := onionAnlegen(ctx, id)
			if err != nil {
				return nil, err
			}
			return map[string]string{"adresse": adr}, nil
		}}
	operations["onion.entfernen"] = operation{allowed: onionAufrufer,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := onionID(raw)
			if err != nil {
				return nil, err
			}
			onionMu.Lock()
			defer onionMu.Unlock()
			return nil, onionEntfernen(ctx, id)
		}}
}

func onionID(raw json.RawMessage) (string, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := strictjson.Decode(raw, 128, &a); err != nil {
		return "", err
	}
	if !tordateien.GueltigeID(a.ID) {
		return "", errors.New("strictjson: Kennung ungültig")
	}
	return a.ID, nil
}

// onionIDs liest die abgelegten Seeds.
func onionIDs() ([]string, error) {
	ents, err := os.ReadDir(OnionSchluesselDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, e := range ents {
		if e.Type().IsRegular() && tordateien.GueltigeID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func onionAdresseAus(seed []byte) (string, error) {
	k, err := tordateien.NeuerOnionSchluessel(bytes.NewReader(seed))
	clear(k.Geheim)
	return k.Adresse, err
}

// onionAnlegen legt den Seed ab, schreibt die torrc und lädt Tor. Ein
// vorhandener Dienst bleibt (Wiederholung nach Fehler).
func onionAnlegen(ctx context.Context, id string) (string, error) {
	p := filepath.Join(OnionSchluesselDir, id)
	if seed, err := os.ReadFile(p); err == nil && len(seed) == 32 {
		defer clear(seed)
		return onionAdresseAus(seed)
	}
	ids, err := onionIDs()
	if err != nil {
		return "", err
	}
	if len(ids) >= tordateien.MaxAktiv {
		return "", errors.New("zu viele Onion-Dienste")
	}
	seed := make([]byte, 32)
	defer clear(seed)
	if _, err := rand.Read(seed); err != nil {
		return "", err
	}
	adr, err := onionAdresseAus(seed)
	if err != nil {
		return "", err
	}
	// Das Verzeichnis ist setgid mit Gruppe fw-toronion: Die Datei gehört
	// root und ist für Tor lesbar.
	if _, err := sysx.WriteFileAtomic(p, seed, 0o640, -1, -1); err != nil {
		return "", err
	}
	if err := onionTorAnwenden(ctx, append(ids, id)); err != nil {
		onionSeedLoeschen(p)
		onionTorAnwenden(context.WithoutCancel(ctx), ids)
		return "", err
	}
	return adr, nil
}

// onionEntfernen nimmt den Dienst aus der torrc, löscht den Seed und lädt
// Tor; dessen Abgleich löscht das Schlüsselverzeichnis. Ein fehlender
// Dienst ist kein Fehler.
func onionEntfernen(ctx context.Context, id string) error {
	ids, err := onionIDs()
	if err != nil {
		return err
	}
	if !slices.Contains(ids, id) {
		return nil
	}
	rest := slices.DeleteFunc(slices.Clone(ids), func(x string) bool { return x == id })
	if err := onionSeedLoeschen(filepath.Join(OnionSchluesselDir, id)); err != nil {
		return err
	}
	return onionTorAnwenden(ctx, rest)
}

// onionSeedLoeschen überschreibt den Seed und löscht ihn.
func onionSeedLoeschen(p string) error {
	if f, err := os.OpenFile(p, os.O_WRONLY, 0); err == nil {
		f.Write(make([]byte, 32))
		f.Sync()
		f.Close()
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// onionTorAnwenden schreibt die torrc für ids und bringt die Instanz in den
// passenden Zustand: ohne Dienste gestoppt (der Abgleich nach dem Stopp
// löscht die Schlüsselverzeichnisse), sonst laufend und neu geladen.
func onionTorAnwenden(ctx context.Context, ids []string) error {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	txt, err := tordateien.Torrc(ids)
	if err != nil {
		return err
	}
	if _, err := sysx.WriteFileAtomic(OnionTorrc, []byte(txt), 0o640, -1, -1); err != nil {
		return err
	}
	if len(ids) == 0 {
		return OnionSystemctl(ctx, "disable", "--now", tordateien.OnionUnit)
	}
	if err := OnionSystemctl(ctx, "enable", "--now", tordateien.OnionUnit); err != nil {
		return err
	}
	return OnionSystemctl(ctx, "reload", tordateien.OnionUnit)
}
