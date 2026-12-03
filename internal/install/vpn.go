package install

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os/user"
	"regexp"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// VPN und DNS-Filter (S6, SPEC.md 5.2, 12, 13).

// vpnPakete ergänzen die Basispakete: wg für die Schnittstelle, conntrack
// zum Trennen bestehender Verbindungen bei Widerruf und Ablauf.
var vpnPakete = []string{"wireguard-tools", "conntrack"}

// vpnKonten legt die Konten fw-wg und fw-dns sowie die Socketgruppe
// fw-dns-api an. Beide Dienste melden Ereignisse über den Broker.
func (in *installer) vpnKonten(ctx context.Context) error {
	if _, err := user.LookupGroup(dnsfilter.SocketGrp); err != nil {
		if err := in.run(ctx, "groupadd", "--system", dnsfilter.SocketGrp); err != nil {
			return err
		}
	}
	for _, k := range []struct{ name, zweck string }{
		{vpn.Konto, "WireGuard-Adapter (ab S6)"}, {dnsfilter.Konto, "DNS-Filter (ab S6)"},
	} {
		if _, err := user.Lookup(k.name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+k.zweck, k.name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--append", "--groups", "fw-broker", k.name); err != nil {
			return err
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", k.name); err != nil {
			return err
		}
	}
	return nil
}

// netzDaten sind die Werte für Firewall und SSH-Härtung.
func (in *installer) netzDaten() (map[string]any, error) {
	k := vpn.Konfig{Domain: in.st.Inputs.Domain, ULA: in.st.VPNULA, IPv6: in.st.Inputs.UseIPv6}
	n6, err := k.Netz6()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"SSHPort": in.st.Inputs.SSHPort, "IPv6": in.st.Inputs.UseIPv6,
		"WG": vpn.Schnittstelle, "WGPort": vpn.Port,
		"Netz4": vpn.Netz4.String(), "Server4": vpn.Server4().String(),
		"Netz6": n6.String(), "Server6": vpn.Server6(n6).String(),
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
		if err := waitFor(ctx, 30*time.Second, func() bool {
			letzter = lokalrpc.Aufruf(ctx, u.socket, "status", nil, nil)
			return letzter == nil
		}, in.disp.Heartbeat); err != nil {
			return failStep(ExitStep, fmt.Sprintf("%s antwortet nicht: %v", u.titel, letzter),
				"Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und den Aufruf wiederholen.")
		}
	}
	return nil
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
