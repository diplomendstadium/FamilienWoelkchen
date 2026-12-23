package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// Dienste des VPN (S6): WireGuard-Adapter (fw-wg) und DNS-Filter (fw-dns),
// beide nur über systemd gestartet.

// sdNotify meldet systemd die Betriebsbereitschaft (Type=notify).
func sdNotify(zustand string) {
	pfad := os.Getenv("NOTIFY_SOCKET")
	if pfad == "" {
		return
	}
	if pfad[0] == '@' {
		pfad = "\x00" + pfad[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: pfad, Net: "unixgram"})
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte(zustand))
}

// ereignisMelder gibt Ereignisse mit Parameter an den Broker; ein Ausfall
// des Brokers hält den Dienst nicht auf.
func ereignisMelder(komponente string) (melde, behoben func(code, param string)) {
	senden := func(op, code, param string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		args := map[string]string{"code": code, "param": param}
		if op == "ereignis.behoben" {
			args["komponente"] = komponente
		}
		if err := brokerOp(ctx, op, args); err != nil {
			log.Printf("Ereignis %s nicht gemeldet: %v", code, err)
		}
	}
	return func(c, p string) { go senden("ereignis.melden", c, p) }, func(c, p string) { go senden("ereignis.behoben", c, p) }
}

func dienstKonto(soll string, stderr io.Writer) bool {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Dieser Dienst läuft nie als root, sondern als "+soll+" über systemd.")
		return false
	}
	return true
}

func liesKonfig(pfad string, v any, stderr io.Writer) bool {
	b, err := readLimited(pfad, 64<<10)
	if err == nil {
		err = strictjson.Decode(b, 64<<10, v)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Konfiguration unlesbar:", err)
		return false
	}
	return true
}

// vpnDienstCmd startet den WireGuard-Adapter.
func vpnDienstCmd(stderr io.Writer) int {
	if !dienstKonto(vpn.Konto, stderr) {
		return 2
	}
	var k vpn.Konfig
	if !liesKonfig(vpn.KonfigPfad, &k, stderr) {
		return 1
	}
	if err := k.Pruefen(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if labor.Available {
		vpn.LaborNetze = k.LaborNetze
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := vpn.OeffneStore(vpn.DBPfad)
	if err != nil {
		fmt.Fprintln(stderr, "VPN-Datenbank:", err)
		return 1
	}
	defer st.DB.Close()
	melde, behoben := ereignisMelder("tunnel")
	d := &vpn.Dienst{K: k, S: st, Sys: vpn.Linux{}, Melde: melde, Behoben: behoben,
		PlatteKritisch: func() bool { return platte.LiesStufeDatei(platte.StufeDatei) >= platte.D4 },
		DNSZaehlerEntfernen: func(ctx context.Context, as []netip.Addr) error {
			s := make([]string, len(as))
			for i, a := range as {
				s[i] = a.String()
			}
			return lokalrpc.Aufruf(ctx, dnsfilter.Socket, "zaehler.entfernen", map[string][]string{"adressen": s}, nil)
		},
		TorGewaehlt: tor.Gewaehlt,
		TorPruefen: func(ctx context.Context) error {
			return lokalrpc.Aufruf(ctx, dnsfilter.Socket, "tor.pruefen", nil, nil)
		},
		// Anbieter-Pfad (SPEC.md 12.5): Geräte und DNS-Wege der Verbindungen
		// an den DNS-Filter, Nachweis über den DNS-Server einer Verbindung.
		DNSAnbieter: func(ctx context.Context, a vpn.AnbieterDNS) error {
			return lokalrpc.Aufruf(ctx, dnsfilter.Socket, "anbieter.setzen", a, nil)
		},
		AnbieterPruefen: func(ctx context.Context, nr int) error {
			return lokalrpc.Aufruf(ctx, dnsfilter.Socket, "anbieter.pruefen", map[string]int{"nr": nr}, nil)
		},
		// Speedtests durch die Tunnel ab fünf gesunden Verbindungen.
		Speedtest: vpn.Speedtest,
		// Ausgehender Verkehr des Servers für die Warnschwelle (SPEC.md 12.3).
		Ausgang: vpn.AusgangLinux}
	if labor.Available {
		// Nur Testbuild: Die Laborabnahme wartet nicht 20 bis 90 Minuten auf
		// eine Speedtest-Runde (SPEC.md 22.4); gesetzt per
		// `systemctl set-environment`, ein Releasebuild liest es nie.
		if p, err := time.ParseDuration(os.Getenv("FW_LABOR_SPEEDTEST_PAUSE")); err == nil && p > 0 {
			d.SpeedtestPause = p
		}
	}
	// Erst Schnittstelle und Abgleich (abgelaufene Geräte sind dann schon
	// gesperrt), dann Bereitschaft melden.
	if err := d.Vorbereiten(ctx); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	srv, err := lokalrpc.Lauschen(vpn.Socket, vpn.SocketGrp, d.Ops())
	if err != nil {
		fmt.Fprintln(stderr, "Socket:", err)
		return 1
	}
	go srv.Bedienen(ctx)
	sdNotify("READY=1")
	d.Laufen(ctx)
	return 0
}

// dnsFilterCmd startet den DNS-Filter.
func dnsFilterCmd(stderr io.Writer) int {
	if !dienstKonto(dnsfilter.Konto, stderr) {
		return 2
	}
	var k dnsfilter.Konfig
	if !liesKonfig(dnsfilter.KonfigPfad, &k, stderr) {
		return 1
	}
	var gesperrt []netip.Addr
	for _, s := range k.Gesperrt {
		a, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Fprintln(stderr, "eigene Adresse unlesbar")
			return 1
		}
		gesperrt = append(gesperrt, a)
	}
	var zusatzCA []byte
	if labor.Available {
		// Nur Testbuild: Im Labor signiert die ACME-Testinstanz auch den
		// Listenserver. Ein Releasebuild liest die Datei nie.
		zusatzCA, _ = readLimited(dnsfilter.LaborCA, 64<<10)
	}
	ab, err := dnsfilter.NeuerAbrufer(zusatzCA, gesperrt)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sp, err := dnsfilter.OeffneSpeicher(dnsfilter.DBPfad, k.FilterInitial)
	if err != nil {
		fmt.Fprintln(stderr, "DNS-Datenbank:", err)
		return 1
	}
	defer sp.DB.Close()
	melde, behoben := ereignisMelder("dns")
	d := &dnsfilter.Dienst{K: k, Sp: sp, Abrufer: ab, Melde: melde, Behoben: behoben,
		Plattenstufe: func() int { return int(platte.LiesStufeDatei(platte.StufeDatei)) },
		TorGewaehlt:  tor.Gewaehlt}
	if err := d.Vorbereiten(ctx); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := d.Starten(ctx); err != nil {
		fmt.Fprintln(stderr, "DNS-Lauscher:", err)
		return 1
	}
	defer d.Beenden()
	srv, err := lokalrpc.Lauschen(dnsfilter.Socket, dnsfilter.SocketGrp, d.Ops())
	if err != nil {
		fmt.Fprintln(stderr, "Socket:", err)
		return 1
	}
	go srv.Bedienen(ctx)
	d.Laufen(ctx)
	return 0
}
