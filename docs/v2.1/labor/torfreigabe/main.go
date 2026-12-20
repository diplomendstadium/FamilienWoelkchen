// Laborwerkzeug der v2.1-Abnahme (kein Produktcode, PROZESS.md 22.3): legt eine
// Tor-Freigabe so an, wie es der Browser der Verwaltung tut (tar mit PAX-Kopf,
// age mit scrypt-Passphrase, Teile zu 8 MiB über den API-Socket der Ablage),
// und entschlüsselt eine geladene Datei zur Probe. Gegenüber v2.0 schreibt es
// das Chiffrat auch nur in eine Datei (für den Upload über HTTP) und prüft
// die Größengrenze beim Anlegen (Befund F-03).
//
//	torfreigabe anlegen DATEI PASSWORT GRENZE TAGE   (als fw-tordateien)
//	torfreigabe liste | beenden ID                    (als fw-tordateien)
//	torfreigabe groesse KLARTEXT_BYTES                (als fw-tordateien)
//	torfreigabe chiffrat DATEI PASSWORT AUSGABE.age   (überall)
//	torfreigabe entschluesseln DATEI.age PASSWORT     (überall)
package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

func main() {
	if err := lauf(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func lauf(a []string) error {
	ctx := context.Background()
	c := tordateien.NeuerClient(tordateien.APISocket)
	switch {
	case len(a) == 5 && a[0] == "anlegen":
		grenze, _ := strconv.Atoi(a[3])
		tage, _ := strconv.Atoi(a[4])
		chiffrat, err := verschluesseln(a[1], a[2])
		if err != nil {
			return err
		}
		id, err := c.Anlegen(ctx, tordateien.Neu{Tage: tage, Grenze: grenze, Groesse: int64(len(chiffrat)), Notiz: "Labor"})
		if err != nil {
			return err
		}
		const teil = 8 << 20
		for ab := 0; ab < len(chiffrat); ab += teil {
			ende := min(ab+teil, len(chiffrat))
			if _, err := c.Teil(ctx, id, int64(ab), bytes.NewReader(chiffrat[ab:ende])); err != nil {
				return err
			}
		}
		f, err := c.Fertig(ctx, id)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(f)
	case len(a) == 1 && a[0] == "liste":
		u, err := c.Liste(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(u)
	case len(a) == 2 && a[0] == "beenden":
		return c.Beenden(ctx, a[1])
	case len(a) == 2 && a[0] == "groesse":
		// Legt eine Freigabe für eine Datei dieser Größe an (Chiffrat mit
		// Rahmen wie im Browser) und beendet sie gleich wieder; meldet, ob die
		// Ablage sie angenommen hat.
		k, err := strconv.ParseInt(a[1], 10, 64)
		if err != nil {
			return err
		}
		id, err := c.Anlegen(ctx, tordateien.Neu{Tage: 1, Grenze: 1, Groesse: k + k/4096 + 4096, Notiz: "Labor-Grenze"})
		if err != nil {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"angenommen": false, "meldung": err.Error()})
		}
		if err := c.Beenden(ctx, id); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"angenommen": true})
	case len(a) == 4 && a[0] == "chiffrat":
		chiffrat, err := verschluesseln(a[1], a[2])
		if err != nil {
			return err
		}
		return os.WriteFile(a[3], chiffrat, 0o644)
	case len(a) == 3 && a[0] == "entschluesseln":
		f, err := os.Open(a[1])
		if err != nil {
			return err
		}
		defer f.Close()
		id, err := age.NewScryptIdentity(a[2])
		if err != nil {
			return err
		}
		r, err := age.Decrypt(f, id)
		if err != nil {
			return err
		}
		tr := tar.NewReader(r)
		h, err := tr.Next()
		if err != nil {
			return err
		}
		n, err := io.Copy(io.Discard, tr)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s %d\n", h.Name, h.PAXRecords["FAMILIENWOELKCHEN.typ"], n)
		return nil
	}
	return fmt.Errorf("Aufruf: anlegen DATEI PASSWORT GRENZE TAGE | liste | beenden ID | groesse BYTES | chiffrat DATEI PASSWORT AUSGABE | entschluesseln DATEI PASSWORT")
}

func verschluesseln(datei, pw string) ([]byte, error) {
	inhalt, err := os.ReadFile(datei)
	if err != nil {
		return nil, err
	}
	rcp, err := age.NewScryptRecipient(pw)
	if err != nil {
		return nil, err
	}
	rcp.SetWorkFactor(15)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, rcp)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(w)
	h := &tar.Header{Name: filepath.Base(datei), Mode: 0o644, Size: int64(len(inhalt)), ModTime: time.Unix(1700000000, 0),
		Format: tar.FormatPAX, PAXRecords: map[string]string{"FAMILIENWOELKCHEN.typ": "application/octet-stream"}}
	if err := tw.WriteHeader(h); err != nil {
		return nil, err
	}
	if _, err := tw.Write(inhalt); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
