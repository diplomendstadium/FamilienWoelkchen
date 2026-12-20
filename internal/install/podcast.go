package install

// Podcast-Proxy der Werkzeuge (SPEC.md 10.1): proxy.php von AudioTeppich
// holt Feeds und Audiodateien stellvertretend, weil viele Podcast-Server
// Webseiten keinen direkten Abruf erlauben (CORS). Er läuft in einem eigenen,
// kleinen PHP-FPM-Pool unter fw-podcast, getrennt von Nextcloud, ohne
// Schreibrechte und ohne Zugriff auf andere Daten. Caddy leitet nur Anfragen
// aus dem Tunnelnetz weiter (Caddyfile.tmpl).

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/user"
	"regexp"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	// PodcastKonto führt den Proxy aus.
	PodcastKonto = "fw-podcast"
	// podcastWebGruppe erlaubt Caddy den Zugang zum Socket.
	podcastWebGruppe = "fw-podcast-web"
	// PodcastUnit ist der PHP-FPM-Dienst des Proxys.
	PodcastUnit = "familienwoelkchen-podcast.service"
	// PodcastSocket ist der FastCGI-Socket für Caddy.
	PodcastSocket  = "/run/familienwoelkchen-podcast/php.sock"
	podcastFPMConf = "/etc/familienwoelkchen/podcast/php-fpm.conf"
)

// PodcastSchluesselDatei hält den Instanzschlüssel des Proxys für Anfragen
// der lokal gespeicherten AudioTeppich-Datei (Befund F-11). Nur root liest
// sie; systemd reicht den Wert an PHP-FPM weiter (podcast.service).
var PodcastSchluesselDatei = "/etc/familienwoelkchen/podcast/schluessel.env"

// podcastSchluessel legt den Schlüssel einmal an; vorhandene bleiben, damit
// eingetragene Adressen gültig bleiben. Meldet, ob er neu ist.
func podcastSchluessel() (bool, error) {
	if b, err := os.ReadFile(PodcastSchluesselDatei); err == nil && schluesselZeile.Match(b) {
		return false, nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return false, err
	}
	if _, err := sysx.WriteFileAtomic(PodcastSchluesselDatei, []byte("FW_PROXY_SCHLUESSEL="+hex.EncodeToString(k)+"\n"), 0o600, 0, 0); err != nil {
		return false, err
	}
	return true, nil
}

var schluesselZeile = regexp.MustCompile(`^FW_PROXY_SCHLUESSEL=[0-9a-f]{64}\n$`)

func (in *installer) podcastProxy(ctx context.Context) error {
	if _, err := user.LookupGroup(podcastWebGruppe); err != nil {
		if err := in.run(ctx, "groupadd", "--system", podcastWebGruppe); err != nil {
			return err
		}
	}
	neuInGruppe := false
	for _, z := range []struct{ konto, gruppe string }{{PodcastKonto, podcastWebGruppe}, {"caddy", podcastWebGruppe}} {
		if !inGruppe(z.konto, z.gruppe) {
			if err := in.run(ctx, "usermod", "--append", "--groups", z.gruppe, z.konto); err != nil {
				return err
			}
			neuInGruppe = neuInGruppe || z.konto == "caddy"
		}
	}
	// Caddy übernimmt neue Gruppen erst beim Neustart.
	in.caddyNeustart = in.caddyNeustart || neuInGruppe
	ch1, err := put(podcastFPMConf, file("podcast-php-fpm.conf"), 0o644)
	if err != nil {
		return err
	}
	ch3, err := podcastSchluessel()
	if err != nil {
		return err
	}
	ch1 = ch1 || ch3
	ch2, err := put("/etc/systemd/system/"+PodcastUnit, file("podcast.service"), 0o644)
	if err != nil {
		return err
	}
	if ch2 {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "systemctl", "enable", PodcastUnit); err != nil {
		return err
	}
	verb := "start"
	if ch1 || ch2 || !runsCurrentUnit(ctx, PodcastUnit) {
		verb = "restart"
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", PodcastUnit}, Timeout: 30 * time.Second})
	return in.run(ctx, "systemctl", verb, PodcastUnit)
}

// inGruppe meldet, ob konto Mitglied der Gruppe ist.
func inGruppe(konto, gruppe string) bool {
	u, err := user.Lookup(konto)
	if err != nil {
		return false
	}
	g, err := user.LookupGroup(gruppe)
	if err != nil {
		return false
	}
	ids, err := u.GroupIds()
	if err != nil {
		return false
	}
	for _, id := range ids {
		if id == g.Gid {
			return true
		}
	}
	return false
}

// runsCurrentUnit meldet, ob eine Unit aktiv ist.
func runsCurrentUnit(ctx context.Context, unit string) bool {
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", unit}, Timeout: 10 * time.Second})
	return strings.TrimSpace(string(out)) == "active"
}
