package mail

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testZert(t *testing.T, dir, aussteller, host, name string, von, bis time.Time, fremderSchluessel bool) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: von, NotAfter: bis}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	if fremderSchluessel {
		k, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	kb, _ := x509.MarshalECPrivateKey(k)
	d := filepath.Join(dir, aussteller, host)
	os.MkdirAll(d, 0o700)
	os.WriteFile(filepath.Join(d, host+".crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(filepath.Join(d, host+".key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
}

func TestZertifikatAdapter(t *testing.T) {
	now := time.Now()
	caddy, ziel := t.TempDir(), filepath.Join(t.TempDir(), "mail-tls")
	host := "mail.familie.test"
	if _, err := ZertifikatSuchen(caddy, host, now); !errors.Is(err, ErrNochKeinZertifikat) {
		t.Fatalf("ohne Zertifikat: %v", err)
	}
	// Ungültige Kandidaten: fremder Name, abgelaufen, unpassender Schlüssel.
	testZert(t, caddy, "a", host, "andere.familie.test", now.Add(-time.Hour), now.Add(48*time.Hour), false)
	testZert(t, caddy, "b", host, host, now.Add(-90*24*time.Hour), now.Add(-time.Hour), false)
	testZert(t, caddy, "c", host, host, now.Add(-time.Hour), now.Add(90*24*time.Hour), true)
	if _, err := ZertifikatSuchen(caddy, host, now); err == nil || errors.Is(err, ErrNochKeinZertifikat) {
		t.Fatalf("ungültige Kandidaten: %v", err)
	}
	// Zwei gültige: das länger gültige gewinnt.
	testZert(t, caddy, "d", host, host, now.Add(-time.Hour), now.Add(30*24*time.Hour), false)
	testZert(t, caddy, "e", host, host, now.Add(-time.Hour), now.Add(60*24*time.Hour), false)
	z, err := ZertifikatSuchen(caddy, host, now)
	if err != nil || filepath.Base(filepath.Dir(filepath.Dir(z.Quelle))) != "e" {
		t.Fatalf("%v %s", err, z.Quelle)
	}
	if neu, err := ZertifikatAblegen(z, ziel); err != nil || !neu {
		t.Fatalf("erstes Ablegen: %v %v", neu, err)
	}
	if neu, _ := ZertifikatAblegen(z, ziel); neu {
		t.Fatal("unverändertes Paar erneut abgelegt")
	}
	for _, f := range []string{ziel, filepath.Join(ziel, "key.pem"), filepath.Join(ziel, "fullchain.pem")} {
		fi, err := os.Stat(f)
		if err != nil || fi.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: Rechte %v %v", f, fi.Mode(), err)
		}
	}
	if bis, err := ZertifikatAbgelegt(ziel, host, now); err != nil || !bis.Equal(z.Bis) {
		t.Fatalf("%v %v", bis, err)
	}
}
