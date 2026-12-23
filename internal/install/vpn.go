package install

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"regexp"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// VPN und DNS-Filter (S6, SPEC.md 5.2, 12, 13).

// vpnPakete ergänzen die Basispakete: wg für die Schnittstelle, conntrack
// zum Trennen bestehender Verbindungen bei Widerruf und Ablauf, tor für den
// Tor-Modus. Tor wird immer installiert, damit die Wahl im Adminbereich ohne
// Paketinstallation umschaltbar ist; abgewählt bleibt der Dienst gestoppt.
var vpnPakete = []string{"wireguard-tools", "conntrack", "tor"}

// kontoUID liefert die UID eines Kontos (für Tests ersetzbar).
var kontoUID = func(name string) (string, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return "", err
	}
	return u.Uid, nil
}

// vpnKonten legt die Konten fw-wg und fw-dns sowie die Socketgruppe
// fw-dns-api an. Beide Dienste melden Ereignisse über den Broker.
func (in *installer) vpnKonten(ctx context.Context) error {
	if _, err := user.LookupGroup(dnsfilter.SocketGrp); err != nil {
		if err := in.run(ctx, "groupadd", "--system", dnsfilter.SocketGrp); err != nil {
			return err
		}
	}
	for _, k := range []struct{ name, zweck string }{
		{vpn.Konto, "WireGuard-Adapter (ab S6)"}, {dnsfilter.Konto, "DNS-Filter (ab S6)"}, {tor.Konto, "Tor-Client (ab S7)"},
	} {
		if _, err := user.Lookup(k.name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+k.zweck, k.name); err != nil {
				return err
			}
		}
		if k.name != tor.Konto {
			if err := in.run(ctx, "usermod", "--append", "--groups", "fw-broker", k.name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", k.name); err != nil {
			return err
		}
	}
	return nil
}

// netzDaten sind die Werte für Firewall und SSH-Härtung.
func (in *installer) netzDaten() (map[string]any, error) { return in.netzDatenFuer(false) }

// netzDatenFuer mit vorab: für die Prüfung vor einem Update, bevor die
// Schritte neue Konten anlegen. Fehlt das Konto der Onion-Instanz (Update von
// einer Version ohne Tor-Freigaben), steht ein Platzhalter in der Regel; sie
// gehört zu den sicheren Zeilen (sichereNetzZeilen) und wird nie geladen.
func (in *installer) netzDatenFuer(vorab bool) (map[string]any, error) {
	k := vpn.Konfig{Domain: in.st.Inputs.Domain, ULA: in.st.VPNULA, IPv6: in.st.Inputs.UseIPv6}
	n6, err := k.Netz6()
	if err != nil {
		return nil, err
	}
	dnsUID, err := kontoUID(dnsfilter.Konto)
	if err != nil {
		return nil, err
	}
	torUID, err := kontoUID(tor.Konto)
	if err != nil {
		return nil, err
	}
	onionUID, err := kontoUID(tordateien.OnionKonto)
	if err != nil && vorab {
		onionUID, err = "neu", nil
	}
	if err != nil {
		return nil, err
	}
	caddyUID, err := kontoUID("caddy")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"SSHPort": in.st.Inputs.SSHPort, "IPv6": in.st.Inputs.UseIPv6,
		"WG": vpn.Schnittstelle, "WGPort": vpn.Port,
		"Netz4": vpn.Netz4.String(), "Server4": vpn.Server4().String(),
		"Netz6": n6.String(), "Server6": vpn.Server6(n6).String(),
		"TorFilterPort": tor.FilterPort, "TorTransPort": tor.TransPort, "TorDNSPort": tor.DNSPort,
		"DNSUID": dnsUID, "TorUID": torUID, "OnionUID": onionUID, "CaddyUID": caddyUID,
		"KomponentenNft": KomponentenNft, "XMPPHTTPPort": xmpp.HTTPPort,
	}, nil
}

var ifName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

// raSchnittstellen liefert die Schnittstellen mit IPv6-Standardroute: Dort
// müssen Router Advertisements trotz Weiterleitung angenommen werden.
func raSchnittstellen(ctx context.Context) []string {
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-6", "-j", "route", "show", "default"}, Timeout: 10 * time.Second})
	if err != nil {
		return nil
	}
	var routen []struct {
		Dev string `json:"dev"`
	}
	if json.Unmarshal(b, &routen) != nil {
		return nil
	}
	var out []string
	for _, r := range routen {
		if ifName.MatchString(r.Dev) && r.Dev != vpn.Schnittstelle && !contains(out, r.Dev) {
			out = append(out, r.Dev)
		}
	}
	return out
}

// TunnelNetze liefert die Netze der Geräte (Anmeldeschutz, SPEC.md 7).
func TunnelNetze(st *State) []string {
	k := vpn.Konfig{ULA: st.VPNULA}
	n6, err := k.Netz6()
	if err != nil {
		return []string{vpn.Netz4.String()}
	}
	return []string{vpn.Netz4.String(), n6.String()}
}

// stepVPN richtet WireGuard-Adapter und DNS-Filter ein. Die Firewallregeln
// mit den Peer-Sets stehen schon (Schritt „Firewall und SSH“).
func (in *installer) stepVPN(ctx context.Context) error {
	in.disp.Activity("Weiterleitung und WireGuard-Modul")
	sysctl, err := render("sysctl-vpn.conf.tmpl", map[string]any{"RAInterfaces": raSchnittstellen(ctx)})
	if err != nil {
		return err
	}
	if ch, err := put("/etc/sysctl.d/91-familienwoelkchen-vpn.conf", sysctl, 0o644); err != nil {
		return err
	} else if ch {
		if err := in.run(ctx, "sysctl", "-q", "-p", "/etc/sysctl.d/91-familienwoelkchen-vpn.conf"); err != nil {
			return err
		}
	}
	if _, err := put("/etc/modules-load.d/familienwoelkchen-wireguard.conf", file("modules-wireguard.conf"), 0o644); err != nil {
		return err
	}
	if err := in.run(ctx, "modprobe", "wireguard"); err != nil {
		return failStep(ExitStep, "Das WireGuard-Kernelmodul lässt sich nicht laden: "+err.Error(),
			"Prüfen, ob der Server einen Debian-Standardkernel verwendet (manche Container-VPS erlauben keine eigenen Kernelmodule).")
	}

	in.disp.Activity("Konfiguration schreiben")
	vk := vpn.Konfig{Domain: in.st.Inputs.Domain, ULA: in.st.VPNULA, IPv6: in.st.Inputs.UseIPv6}
	if c := labor.Active(); c != nil {
		vk.LaborNetze = c.OeffentlicheNetze
	}
	if err := vk.Pruefen(); err != nil {
		return err
	}
	vb, _ := json.MarshalIndent(vk, "", "  ")
	chV, err := put(vpn.KonfigPfad, append(vb, '\n'), 0o644)
	if err != nil {
		return err
	}
	eigene := []string{in.st.Inputs.IPv4}
	if in.st.Inputs.UseIPv6 {
		eigene = append(eigene, in.st.Inputs.IPv6)
	}
	dk := dnsfilter.Konfig{ULA: in.st.VPNULA, IPv6: in.st.Inputs.UseIPv6, FilterInitial: in.st.Inputs.DNSFilter, Gesperrt: eigene}
	db, _ := json.MarshalIndent(dk, "", "  ")
	chD, err := put(dnsfilter.KonfigPfad, append(db, '\n'), 0o644)
	if err != nil {
		return err
	}

	if c := labor.Active(); c != nil {
		if _, err := put(dnsfilter.LaborCA, []byte(c.ZertifikatCA), 0o644); err != nil {
			return err
		}
	}

	in.disp.Activity("Dienste einrichten")
	ch1, err := put("/etc/systemd/system/"+vpn.Unit, file("vpn.service"), 0o644)
	if err != nil {
		return err
	}
	ch2, err := put("/etc/systemd/system/"+dnsfilter.Unit, file("dns.service"), 0o644)
	if err != nil {
		return err
	}
	ch3, err := put("/etc/systemd/system/familienwoelkchen-verwaltung@vpn.service.d/familienwoelkchen-vpn.conf", file("verwaltung-vpn.conf"), 0o644)
	if err != nil {
		return err
	}
	if ch1 || ch2 || ch3 {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if ch3 {
		// Die Oberfläche erhält die neuen Gruppen erst mit einem Neustart.
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"try-restart", "familienwoelkchen-verwaltung@vpn.service"}, Timeout: 30 * time.Second})
	}
	for _, u := range []struct {
		unit, socket string
		neu          bool
		titel        string
	}{
		{vpn.Unit, vpn.Socket, ch1 || chV, "WireGuard-Adapter"},
		{dnsfilter.Unit, dnsfilter.Socket, ch2 || chD, "DNS-Filter"},
	} {
		if err := in.run(ctx, "systemctl", "enable", u.unit); err != nil {
			return err
		}
		if u.neu || !runsCurrent(ctx, u.unit) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", u.unit}, Timeout: 30 * time.Second})
			if err := in.run(ctx, "systemctl", "restart", u.unit); err != nil {
				return failStep(ExitStep, u.titel+" startet nicht: "+err.Error(),
					"Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und den Aufruf wiederholen.")
			}
		}
		in.disp.Activity(u.titel + " prüfen")
		var letzter error
		if err := waitFor(ctx, vpnStartFrist, func() bool {
			letzter = lokalrpc.Aufruf(ctx, u.socket, "status", nil, nil)
			return letzter == nil
		}, in.disp.Heartbeat); err != nil {
			return failStep(ExitStep, fmt.Sprintf("%s antwortet nicht: %v", u.titel, letzter),
				"Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und den Aufruf wiederholen.")
		}
	}
	return in.torEinrichten(ctx)
}

// vpnStartFrist: so lange darf der Start von WireGuard-Adapter und DNS-Filter
// dauern, bis ihr Socket antwortet. Der DNS-Filter liest vorher seine
// Sperrlisten; auf langsamen Servern (im Labor: emulierte ARM-VM, v2.2)
// dauert das über eine Minute.
const vpnStartFrist = 2 * time.Minute

// torEinrichten schreibt Konfiguration, Wahl und Unit von Tor und startet
// oder stoppt den Dienst nach der Wahl (SPEC.md 3.3.1, 14). Der Tor-Pfad
// selbst steht schon in der Firewall; die Wahl liest der Adapter bei jedem
// Abgleich.
func (in *installer) torEinrichten(ctx context.Context) error {
	in.disp.Activity("Tor-Modus einrichten")
	rc, err := tor.Torrc(vpn.Server4())
	if err != nil {
		return err
	}
	chC, err := put(tor.TorrcPfad, []byte(rc), 0o644)
	if err != nil {
		return err
	}
	chU, err := put("/etc/systemd/system/"+tor.Unit, file("tor.service"), 0o644)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tor.WahlDir, 0o755); err != nil {
		return err
	}
	if _, err := put(tor.WahlPfad, tor.WahlText(in.st.Inputs.Tor), 0o644); err != nil {
		return err
	}
	if chU {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if !in.st.Inputs.Tor {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", tor.Unit}, Timeout: time.Minute})
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", tor.Unit}, Timeout: 30 * time.Second})
	} else {
		if err := in.run(ctx, "systemctl", "enable", tor.Unit); err != nil {
			return err
		}
		if chC || chU || !unitActive(ctx, tor.Unit) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", tor.Unit}, Timeout: 30 * time.Second})
			if err := in.run(ctx, "systemctl", "restart", tor.Unit); err != nil {
				return failStep(ExitStep, "Tor startet nicht: "+err.Error(),
					"Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und den Aufruf wiederholen.")
			}
		}
	}
	// Der Adapter übernimmt die Wahl sofort (sonst spätestens nach 15 Sekunden).
	lokalrpc.Aufruf(ctx, vpn.Socket, "abgleichen", nil, nil)
	return nil
}

// unitActive meldet einen laufenden Dienst.
func unitActive(ctx context.Context, unit string) bool {
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", unit}, Timeout: 10 * time.Second})
	return strings.TrimSpace(string(out)) == "active"
}

// TorWahlAktuell liefert die geltende Wahl des Tor-Modus: Nach der
// Erstinstallation entscheidet der Adminbereich (tor.json), nicht die
// damalige Eingabe.
func TorWahlAktuell(gespeichert bool) bool {
	if _, err := os.Stat(tor.WahlPfad); err == nil {
		return tor.Gewaehlt()
	}
	return gespeichert
}

// vpnUnits sind die Dienste dieser Stufe für Abschluss und Überwachung.
var vpnUnits = []string{vpn.Unit, dnsfilter.Unit}

// pruefeULA stellt sicher, dass die Installation ein festes ULA-Präfix hat;
// es bleibt über Wiederholungen und Reparaturen gleich.
func (s *State) pruefeULA() {
	if p, err := netip.ParsePrefix(s.VPNULA); err == nil && strings.HasPrefix(s.VPNULA, "fd") && p.Bits() == 48 {
		return
	}
	s.VPNULA = vpn.NeuesULA()
}
