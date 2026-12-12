package tor

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTorrc(t *testing.T) {
	rc, err := Torrc(netip.MustParseAddr("10.218.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SocksPort 0\n", "ControlPort 0\n", "TransPort 10.218.0.1:9040 IsolateClientAddr\n",
		"DNSPort 127.0.0.1:9053 IsolateClientAddr\n", "ClientOnly 1\n", "ExitRelay 0\n", "Log notice stdout\n", "SafeLogging 1\n"} {
		if !strings.Contains(rc, want) {
			t.Errorf("torrc ohne %q", want)
		}
	}
	// Kein Port darf auf allen Adressen lauschen.
	if strings.Contains(rc, "0.0.0.0") || strings.Contains(rc, "[::]") {
		t.Fatal(rc)
	}
	for _, a := range []string{"198.51.100.1", "fd00::1", "0.0.0.0"} {
		if _, err := Torrc(netip.MustParseAddr(a)); err == nil {
			t.Errorf("%s angenommen", a)
		}
	}
}

func TestWahl(t *testing.T) {
	p := filepath.Join(t.TempDir(), "tor.json")
	if LiesWahl(p).Gewaehlt {
		t.Fatal("ohne Datei gewählt")
	}
	os.WriteFile(p, WahlText(true), 0o644)
	if !LiesWahl(p).Gewaehlt {
		t.Fatal("Wahl nicht gelesen")
	}
	os.WriteFile(p, []byte("{kaputt"), 0o644)
	if LiesWahl(p).Gewaehlt {
		t.Fatal("unlesbare Datei gilt als gewählt")
	}
}
