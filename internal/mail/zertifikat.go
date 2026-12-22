package mail

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Zertifikatsadapter (SPEC.md 15.5): Die Zertifikate für mail.HAUPTDOMAIN
// stellt Caddy aus (dieselbe automatische Ausstellung wie für das Web). Der
// Adapter übernimmt Kette und Schlüssel eng begrenzt nach ZertDir, das nur
// root lesen kann; Postfix und Dovecot lesen beide als root vor dem Ablegen
// ihrer Rechte. Übernommen wird nur ein Paar, dessen Schlüssel zur Kette
// passt, dessen Zertifikat für den Namen gilt und jetzt gültig ist. Unter
// mehreren Ausstellern gewinnt das am längsten gültige.

// Zertifikat beschreibt ein übernommenes Zertifikat.
type Zertifikat struct {
	Quelle     string
	Bis        time.Time
	Kette      []byte
	Schluessel []byte
}

// ErrNochKeinZertifikat: Caddy hat für den Namen noch gar kein Zertifikat
// abgelegt (etwa während der ersten Ausstellung). Ein vorhandenes, aber
// ungültiges Zertifikat ist ein anderer Fehler.
var ErrNochKeinZertifikat = errors.New("noch kein Zertifikat")

type nochKeinZertifikat struct{ host string }

func (e nochKeinZertifikat) Error() string {
	return fmt.Sprintf("Caddy hat noch kein Zertifikat für %s ausgestellt", e.host)
}

func (e nochKeinZertifikat) Is(ziel error) bool { return ziel == ErrNochKeinZertifikat }

// ZertifikatSuchen sucht in Caddys Ablage das beste gültige Paar für host.
func ZertifikatSuchen(caddyDir, host string, now time.Time) (Zertifikat, error) {
	treffer, _ := filepath.Glob(filepath.Join(caddyDir, "*", host, host+".crt"))
	var best Zertifikat
	var gruende []string
	for _, crt := range treffer {
		z, err := zertifikatPruefen(crt, crt[:len(crt)-len(".crt")]+".key", host, now)
		if err != nil {
			gruende = append(gruende, filepath.Base(filepath.Dir(filepath.Dir(crt)))+": "+err.Error())
			continue
		}
		if z.Bis.After(best.Bis) {
			best = z
		}
	}
	if best.Kette == nil {
		if len(gruende) == 0 {
			return best, nochKeinZertifikat{host}
		}
		return best, fmt.Errorf("kein gültiges Zertifikat für %s (%v)", host, gruende)
	}
	return best, nil
}

func zertifikatPruefen(crt, key, host string, now time.Time) (Zertifikat, error) {
	kette, err := os.ReadFile(crt)
	if err != nil {
		return Zertifikat{}, err
	}
	schluessel, err := os.ReadFile(key)
	if err != nil {
		return Zertifikat{}, err
	}
	paar, err := tls.X509KeyPair(kette, schluessel)
	if err != nil {
		return Zertifikat{}, errors.New("Schlüssel passt nicht zum Zertifikat")
	}
	leaf, err := x509.ParseCertificate(paar.Certificate[0])
	if err != nil {
		return Zertifikat{}, err
	}
	if err := leaf.VerifyHostname(host); err != nil {
		return Zertifikat{}, errors.New("Zertifikat gilt nicht für den Namen")
	}
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return Zertifikat{}, errors.New("Zertifikat ist abgelaufen oder noch nicht gültig")
	}
	return Zertifikat{Quelle: crt, Bis: leaf.NotAfter, Kette: kette, Schluessel: schluessel}, nil
}

// ZertifikatAblegen schreibt das Paar atomar nach dir (0700, Dateien 0600).
// Es meldet, ob sich etwas geändert hat.
func ZertifikatAblegen(z Zertifikat, dir string) (bool, error) {
	kette, schluessel := filepath.Join(dir, filepath.Base(ZertKette)), filepath.Join(dir, filepath.Base(ZertSchluessel))
	altK, _ := os.ReadFile(kette)
	altS, _ := os.ReadFile(schluessel)
	if bytes.Equal(altK, z.Kette) && bytes.Equal(altS, z.Schluessel) {
		return false, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return false, err
	}
	// Erst der Schlüssel, dann die Kette: Ein Leser zwischen beiden Schritten
	// scheitert höchstens an einem unpassenden Paar und versucht es erneut.
	for _, f := range []struct {
		pfad string
		b    []byte
	}{{schluessel, z.Schluessel}, {kette, z.Kette}} {
		tmp := f.pfad + ".neu"
		if err := os.WriteFile(tmp, f.b, 0o600); err != nil {
			return false, err
		}
		if err := os.Chmod(tmp, 0o600); err != nil {
			return false, err
		}
		if err := os.Rename(tmp, f.pfad); err != nil {
			return false, err
		}
	}
	return true, nil
}

// ZertifikatAbgelegt liefert das Ablaufdatum des abgelegten Zertifikats.
func ZertifikatAbgelegt(dir, host string, now time.Time) (time.Time, error) {
	z, err := zertifikatPruefen(filepath.Join(dir, filepath.Base(ZertKette)), filepath.Join(dir, filepath.Base(ZertSchluessel)), host, now)
	if err != nil {
		return time.Time{}, err
	}
	return z.Bis, nil
}
