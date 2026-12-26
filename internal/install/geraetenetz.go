package install

// Gerätenetz einer Sicherung (SPEC.md 17.5): Die Geräte tragen ihre
// Tunneladressen in ihren Konfigurationen. Bringt eine Wiederherstellung ein
// anderes ULA-Präfix mit, übernimmt der Server es überall, wo es steht:
// Firewall, VPN, DNS-Filter, HTTPS-Frontend, Verwaltung und Maildienst.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// laborLaden lädt im Testbuild das Laborprofil wie der Installer; sonst
// zeigte das Caddyfile auf die echte Zertifizierungsstelle.
func laborLaden() error {
	if labor.Active() != nil || !labor.Available {
		return nil
	}
	if _, err := os.Stat(LaborFile); err != nil {
		return nil
	}
	return labor.Load(LaborFile)
}

// gleichBisAufNetz meldet, ob neu aus alt entsteht, wenn nur das IPv6-Netz der
// Geräte wechselt. SSH und alle offenen Ports bleiben dann, wie sie sind; eine
// Bestätigung aus einer neuen SSH-Verbindung ist nicht nötig.
func gleichBisAufNetz(alt, neu string, vorher, nachher map[string]any) bool {
	for _, k := range []string{"Server6", "Netz6"} {
		alt = strings.ReplaceAll(alt, fmt.Sprint(vorher[k]), fmt.Sprint(nachher[k]))
	}
	return nurSichereAenderung(alt, neu, nil)
}

// GeraetenetzUebernehmen stellt die Installation auf das ULA-Präfix um
// (wiederholbar). Der Aufrufer hält die Sperre gegen Installer.
func GeraetenetzUebernehmen(ctx context.Context, ula string) error {
	st, err := LoadState()
	if err != nil || st == nil {
		return errors.New("Installationszustand nicht lesbar")
	}
	if err := laborLaden(); err != nil {
		return err
	}
	in := &installer{st: st, out: io.Discard, disp: progress.New("Gerätenetz", nil, progress.Options{Out: io.Discard, ForceNonInteractive: true})}
	// Das bisherige Netz steht in der Konfiguration des laufenden VPN.
	var bisher vpn.Konfig
	b, err := os.ReadFile(vpn.KonfigPfad)
	if err == nil {
		err = json.Unmarshal(b, &bisher)
	}
	if err != nil {
		return fmt.Errorf("VPN-Konfiguration nicht lesbar: %w", err)
	}
	st.VPNULA = bisher.ULA
	vorher, err := in.netzDaten()
	if err != nil {
		return err
	}
	st.VPNULA = ula
	nachher, err := in.netzDaten()
	if err != nil {
		return err
	}
	alt, err := os.ReadFile(nftConf)
	if err != nil {
		return err
	}
	nft, err := render("nftables.conf.tmpl", nachher)
	if err != nil {
		return err
	}
	if !gleichBisAufNetz(string(alt), string(nft), vorher, nachher) {
		return errors.New("Die Firewall weicht vom Stand der Installation ab. Bitte „sudo familienwoelkchen install“ ausführen; danach gilt das Gerätenetz.")
	}
	if err := st.Save(); err != nil {
		return err
	}
	if err := in.netzOhneBestaetigung(ctx, nft); err != nil {
		return err
	}
	if err := in.stepVPN(ctx); err != nil {
		return err
	}
	cf, err := in.caddyfile(st.HSTS)
	if err != nil {
		return err
	}
	if _, err := put("/etc/caddy/Caddyfile", cf, 0o644); err != nil {
		return err
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		return err
	}
	if err := in.netzInVerwaltung(ctx); err != nil {
		return err
	}
	// Was eben geschrieben wurde, gilt nicht als fremde Änderung (SPEC.md 16.5).
	return (&integritaet.Pruefer{}).NeueBasis(time.Now())
}

// verwaltungsKonfig ist die Konfiguration der Verwaltungsbereiche. Die Netze
// der Geräte zählen beim Anmeldeschutz als eigenes Netz (SPEC.md 7); das Labor
// kann zusätzliche simulieren.
func verwaltungsKonfig(st *State) []byte {
	cfg := zugang.Config{Domain: st.Inputs.Domain, TunnelNetze: TunnelNetze(st)}
	if c := labor.Active(); c != nil {
		cfg.TunnelNetze = append(cfg.TunnelNetze, c.TunnelNetze...)
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return append(b, '\n')
}

// mailKonfig ist die Konfiguration des Maildienstes.
func mailKonfig(st *State) []byte {
	b, _ := json.MarshalIndent(mail.Konfig{Domain: st.Inputs.Domain, IPv4: st.Inputs.IPv4, IPv6: ipv6Wenn(st.Inputs),
		TunnelNetze: TunnelNetze(st)}, "", "  ")
	return append(b, '\n')
}

// netzInVerwaltung schreibt die Netze der Geräte für den Anmeldeschutz und
// startet die betroffenen Dienste neu, soweit sie laufen.
func (in *installer) netzInVerwaltung(ctx context.Context) error {
	ch, err := put(zugang.ConfigPath, verwaltungsKonfig(in.st), 0o644)
	if err != nil {
		return err
	}
	if ch {
		args := []string{"try-restart"}
		for _, d := range append(append([]string{}, verwaltung.Dienste...), "tordateien", "gps") {
			args = append(args, "familienwoelkchen-verwaltung@"+d+".service")
		}
		if err := in.run(ctx, "systemctl", args...); err != nil {
			return err
		}
	}
	if ch, err = put(mail.KonfigPfad, mailKonfig(in.st), 0o644); err != nil || !ch {
		return err
	}
	return in.run(ctx, "systemctl", "try-restart", "familienwoelkchen-maild.service")
}
