// Package tor beschreibt die Einbindung des Tor-Clients für den Tor-Modus
// der VPN-Geräte (SPEC.md 3.3.1, 14): feste Namen, Ports, die
// Konfigurationsdatei von Tor und die Wahl des Betreibers.
//
// Tor läuft als eigenes Konto mit eigener Unit, ohne SOCKS- und
// Steuerport. Erreichbar sind nur der TransPort auf der Tunneladresse des
// Servers (Ziel der Umleitung für TCP von Tor-Geräten) und der DNSPort auf
// Loopback (einziger Upstream des Tor-Pfads im DNS-Filter). Wer welche
// Ports erreicht, erzwingt die Firewall (nftables.conf).
package tor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
)

// Feste Namen, Pfade und Ports.
const (
	Konto     = "fw-tor"
	Unit      = "familienwoelkchen-tor.service"
	StateDir  = "/var/lib/familienwoelkchen-tor"
	TorrcPfad = "/etc/familienwoelkchen/torrc"
	// WahlDir enthält nur die Wahl; der Broker darf dort schreiben
	// (ReadWritePaths), um sie atomar zu ersetzen.
	WahlDir    = "/etc/familienwoelkchen/tor"
	WahlPfad   = WahlDir + "/wahl.json"
	TransPort  = 9040
	DNSPort    = 9053
	DNSAdresse = "127.0.0.1"
	// FilterPort ist der zweite Lauscher des DNS-Filters auf den
	// Tunneladressen. Die Firewall leitet DNS von Tor-Geräten dorthin um;
	// normale Geräte erreichen ihn nicht.
	FilterPort = 5300
	// Debian startet nach der Paketinstallation eine eigene Instanz mit
	// SOCKS-Port; sie wird vor der Installation maskiert.
	DebianUnits = "tor.service tor@default.service"
)

// DNSUpstream ist die Adresse von Tors DNSPort (nur UDP).
func DNSUpstream() string { return fmt.Sprintf("udp://%s:%d", DNSAdresse, DNSPort) }

// Wahl ist die Entscheidung des Betreibers für den Tor-Modus (SPEC.md 3.3.1).
// Installer und Broker schreiben sie als root; Adapter und DNS-Filter lesen
// sie bei jedem Abgleich bzw. jeder Prüfung.
type Wahl struct {
	Gewaehlt bool `json:"gewaehlt"`
}

// LiesWahl liest die Wahl. Fehlt oder ist die Datei unlesbar, gilt Tor als
// nicht gewählt: Tor-Geräte bleiben dann gesperrt (geschlossen).
func LiesWahl(pfad string) Wahl {
	var w Wahl
	b, err := os.ReadFile(pfad)
	if err != nil || len(b) > 4096 {
		return Wahl{}
	}
	if json.Unmarshal(b, &w) != nil {
		return Wahl{}
	}
	return w
}

// Gewaehlt liest die Wahl am festen Pfad.
func Gewaehlt() bool { return LiesWahl(WahlPfad).Gewaehlt }

// SchreibeWahl ersetzt die Wahl atomar (0644, nur root schreibt).
func SchreibeWahl(pfad string, gewaehlt bool) error {
	tmp := pfad + ".neu"
	if err := os.WriteFile(tmp, WahlText(gewaehlt), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, pfad); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// WahlText ist der Inhalt der Wahldatei.
func WahlText(gewaehlt bool) []byte {
	b, _ := json.MarshalIndent(Wahl{Gewaehlt: gewaehlt}, "", "  ")
	return append(b, '\n')
}

// Torrc erzeugt die Konfiguration von Tor. a4 ist die IPv4-Adresse des
// Servers im Tunnel.
//
//   - SocksPort 0, ControlPort 0: keine weiteren Zugänge.
//   - TransPort auf der Tunneladresse; IsolateClientAddr (Standard) gibt
//     jedem Gerät eigene Circuits (SPEC.md 14: je Gerät ein isolierter Pfad).
//   - DNSPort nur auf Loopback; die Firewall lässt dort nur den DNS-Filter zu.
//     IsolateClientAddr trennt die Circuits je Gerät: Der Filter fragt für
//     jedes Gerät von einer eigenen Loopback-Adresse aus (127.53.x.y).
//   - ClientOnly, keine Relay- oder Exitfunktion (SPEC.md 3.3).
//   - Log nur auf stdout (journald ohne Speicherung, SPEC.md 8.2),
//     SafeLogging verbirgt Adressen in Meldungen.
func Torrc(a4 netip.Addr) (string, error) {
	if !a4.Is4() || !a4.IsPrivate() {
		return "", errors.New("Tunneladresse ungültig")
	}
	var b strings.Builder
	b.WriteString("# FamilienWölkchen – Tor-Client für den Tor-Modus (SPEC.md 14). Erzeugt vom\n")
	b.WriteString("# Installer; Änderungen von Hand werden überschrieben.\n")
	b.WriteString("SocksPort 0\nControlPort 0\n")
	fmt.Fprintf(&b, "TransPort %s:%d IsolateClientAddr\n", a4, TransPort)
	fmt.Fprintf(&b, "DNSPort %s:%d IsolateClientAddr\n", DNSAdresse, DNSPort)
	fmt.Fprintf(&b, "DataDirectory %s\n", StateDir)
	b.WriteString("ClientOnly 1\nExitRelay 0\n")
	b.WriteString("ClientRejectInternalAddresses 1\n")
	b.WriteString("AvoidDiskWrites 1\n")
	b.WriteString("MaxMemInQueues 32 MB\n")
	b.WriteString("Log notice stdout\nSafeLogging 1\n")
	b.WriteString("RunAsDaemon 0\n")
	b.WriteString("GeoIPFile \"\"\nGeoIPv6File \"\"\n")
	return b.String(), nil
}
