// Package selbsttest ist der Selbsttest des Adminpanels (SPEC.md 16.2). Er
// läuft als begrenzter asynchroner Job, verwendet die Vorprüfung gegen die
// laufende Installation (dieselben Prüfungen wie „install --check“) und
// ergänzt Zustandsprüfungen des Betriebs. Jede Prüfung endet mit „in
// Ordnung“, „Hinweis“, „Problem“ oder „nicht prüfbar“, einer kurzen
// Erklärung und einem konkreten nächsten Schritt. Nicht von innen messbare
// Eigenschaften werden als nicht prüfbar gekennzeichnet; ein Loopbacktest
// ersetzt keinen externen Erreichbarkeitsnachweis.
//
// Der Selbsttest ändert nichts: keine Benutzerdaten, keine Mails an fremde
// Empfänger, keine Scans fremder Domains.
package selbsttest

import (
	"bufio"
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/pruefbericht"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// Ergebnisformat (siehe Paket pruefbericht).
const (
	OK            = pruefbericht.OK
	Hinweis       = pruefbericht.Hinweis
	Problem       = pruefbericht.Problem
	NichtPruefbar = pruefbericht.NichtPruefbar
)

// StatusText übersetzt einen Status.
var StatusText = pruefbericht.StatusText

type (
	// Pruefung ist ein Einzelergebnis.
	Pruefung = pruefbericht.Pruefung
	// Ergebnis ist das Gesamtergebnis.
	Ergebnis = pruefbericht.Ergebnis
)

// Fortschritt meldet den Beginn eines Schritts (0 bis 3) und Lebenszeichen.
type Fortschritt interface {
	Schritt(i int)
	Herzschlag()
	Abbruch() bool
}

// Units sind die Dienste, die laufen und beim Start aktiviert sein müssen.
var Units = []struct{ Unit, Name string }{
	{"nftables.service", "Firewall"}, {"ssh.service", "SSH"}, {"caddy.service", "HTTPS-Frontend (Caddy)"},
	{"unbound.service", "Lokaler Resolver (unbound)"}, {"chrony.service", "Zeit über NTS (chrony)"},
	{"familienwoelkchen-broker.service", "Systembroker"},
	{"familienwoelkchen-verwaltung@admin.socket", "Adminbereich"}, {"familienwoelkchen-verwaltung@mail.socket", "Mailverwaltung"},
	{"familienwoelkchen-verwaltung@vpn.socket", "VPN-Verwaltung"},
	{"familienwoelkchen-monitor.service", "Überwachung"}, {"familienwoelkchen-protokoll.socket", "Vorangestellte Protokollauswertung"},
	{"srv-nextcloud.mount", "Nextcloud-Datenvolume"}, {"mariadb.service", "Nextcloud-Datenbank (MariaDB)"},
	{"valkey-server.service", "Nextcloud-Cache (Valkey)"}, {"familienwoelkchen-nextcloud-php.service", "Nextcloud (PHP-FPM)"},
	{"familienwoelkchen-nextcloud-cron.timer", "Nextcloud-Hintergrundjobs"},
	{"familienwoelkchen-vpn.service", "VPN-Tunnel (WireGuard-Adapter)"}, {"familienwoelkchen-dns.service", "DNS-Filter"},
	{"postfix.service", "Mailserver (Postfix)"}, {"dovecot.service", "Postfächer (Dovecot)"},
	{"familienwoelkchen-maild.service", "Maildienst"}, {install.PodcastUnit, "Podcast-Abruf der Werkzeuge"}, {"familienwoelkchen-mail-zertifikat.timer", "Mailzertifikat-Abgleich"},
}

type runner struct {
	e   Ergebnis
	st  *install.State
	fp  Fortschritt
	now time.Time
	// Messwerte für quanten: Schlüsseltausch je Port, sshd und VPN-Geräte
	// ohne Zusatzschlüssel (-1: unbekannt).
	kurven  map[string]tls.CurveID
	sshKex  string
	ohnePSK int
}

func (r *runner) add(p Pruefung) { r.e.Pruefungen = append(r.e.Pruefungen, p) }

// Ausfuehren führt alle Prüfungen aus.
// db ist die Betriebsdatenbank für Update- und Backupstatus; nil macht diese
// Prüfungen „nicht prüfbar“.
func Ausfuehren(ctx context.Context, fp Fortschritt, db *sql.DB) (Ergebnis, error) {
	r := &runner{ohnePSK: -1, fp: fp, now: time.Now(), e: Ergebnis{ZertifikatTage: -1}}
	st, err := install.LoadState()
	if err != nil || st == nil {
		return r.e, fmt.Errorf("Installationszustand nicht lesbar")
	}
	r.st = st
	fp.Schritt(0)
	r.dienste(ctx)
	r.platte()
	r.rohlogs(ctx)
	if fp.Abbruch() {
		return r.e, context.Canceled
	}
	fp.Schritt(1)
	if c := labor.Active(); c != nil && c.Fehlerinjektion == "selbsttest-langsam" {
		// Nur Testbuild: lange Prüfung, um Abbruch und Absturz zu prüfen.
		for i := 0; i < 20 && ctx.Err() == nil; i++ {
			time.Sleep(time.Second)
			fp.Herzschlag()
		}
	}
	r.vorpruefung(ctx)
	if fp.Abbruch() {
		return r.e, context.Canceled
	}
	fp.Schritt(2)
	r.nextcloudPruefen(ctx)
	r.etherpadPruefen(ctx)
	r.lernenPruefen(ctx)
	r.torDateienPruefen(ctx)
	r.xmppPruefen(ctx)
	r.gpsPruefen(ctx)
	r.vpnPruefen(ctx)
	r.dnsPruefen(ctx)
	r.torPruefen(ctx)
	r.zertifikate(ctx)
	r.firewall(ctx)
	r.ssh(ctx)
	r.hoster(ctx)
	r.apparmor(ctx)
	fp.Schritt(3)
	r.betrieb(ctx, db)
	r.mailPruefen(ctx)
	r.quanten(ctx, db)
	return r.e, nil
}

// ncUnits gehören zu Nextcloud; ohne Nextcloud (v2.1) laufen sie nicht.
var ncUnits = map[string]bool{"srv-nextcloud.mount": true, "mariadb.service": true, "valkey-server.service": true,
	"familienwoelkchen-nextcloud-php.service": true, "familienwoelkchen-nextcloud-cron.timer": true}

func (r *runner) dienste(ctx context.Context) {
	var aus, nichtAktiviert []string
	n := 0
	if _, offen := sicherung.LeseUmzug(); offen {
		r.add(Pruefung{Bereich: "Dienste", Titel: "Für einen Umzug angehalten", Status: Hinweis,
			Text:    "Die Dienste mit Nutzerdaten sind absichtlich angehalten; Prüfungen von Mail, Nextcloud, Etherpad, Lernspielen, XMPP und GPS melden deshalb Probleme.",
			Schritt: "Den Server wie geplant neu installieren oder im Adminbereich unter „Sicherung“ den Umzug abbrechen."})
	}
	for _, u := range Units {
		if sicherung.UmzugHaelt(u.Unit) {
			continue
		}
		if ncUnits[u.Unit] && !r.st.Inputs.Nextcloud() {
			continue
		}
		n++
		r.fp.Herzschlag()
		act := show(ctx, u.Unit, "ActiveState")
		en := show(ctx, u.Unit, "UnitFileState")
		if act != "active" {
			aus = append(aus, u.Name+" ("+act+")")
		}
		if en != "enabled" && en != "static" && en != "indirect" {
			nichtAktiviert = append(nichtAktiviert, u.Name)
		}
	}
	p := Pruefung{Bereich: "Dienste", Titel: "Dienste laufen und starten automatisch"}
	switch {
	case len(aus) > 0:
		p.Status, p.Text = Problem, "Nicht aktiv: "+strings.Join(aus, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; bleibt ein Dienst aus, mit „sudo familienwoelkchen diagnose“ die Ursache ansehen."
	case len(nichtAktiviert) > 0:
		p.Status, p.Text = Problem, "Laufen, starten aber nach einem Neustart nicht von selbst: "+strings.Join(nichtAktiviert, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es aktiviert den Autostart."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Alle %d Dienste laufen und sind für den Autostart aktiviert.", n)
	}
	r.add(p)
}

func show(ctx context.Context, unit, prop string) string {
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"show", "--property=" + prop, "--value", unit}, Timeout: 10 * time.Second})
	s := strings.TrimSpace(string(b))
	if err != nil || s == "" {
		return "unbekannt"
	}
	return s
}

func (r *runner) platte() {
	m, err := platte.Messen(platte.Pfad)
	p := Pruefung{Bereich: "Budgets", Titel: "Festplattenplatz und Inoden"}
	if err != nil {
		p.Status, p.Text, p.Schritt = NichtPruefbar, "Das Dateisystem von /var/lib ließ sich nicht messen.", "Den Selbsttest später wiederholen."
		r.add(p)
		return
	}
	s, grund := platte.Roh(m)
	frei := float64(m.FreiBytes) / (1 << 30)
	p.Text = fmt.Sprintf("%.1f GiB von %.1f GiB für Dienste frei, %d freie Inoden; Schutzstufe %s (%s).",
		frei, float64(m.GesamtBytes)/(1<<30), m.FreiInoden, s, s.Name())
	switch {
	case s == platte.D0 && m.FreiBytes >= bedarf.HarteUntergrenze:
		p.Status = OK
	case s == platte.D0:
		p.Status = Hinweis
		p.Schritt = "Der Platz reicht für den Betrieb, wird aber knapp. Nicht mehr benötigte Dateien löschen oder die Platte vergrößern."
	default:
		p.Status = Problem
		p.Text += " Auslöser: " + map[string]string{"platz": "freier Platz", "inoden": "freie Inoden", "enospc": "Schreibfehler"}[grund] + "."
		p.Schritt = "Platz schaffen (eigene Dateien, Mails oder Pads löschen) oder die Platte beim Anbieter vergrößern."
	}
	r.add(p)
	// RAM-Grenzen der eigenen Dienste.
	r.speichergrenzen()
}

func (r *runner) speichergrenzen() {
	var ohne []string
	for _, u := range []string{"familienwoelkchen-broker.service", "familienwoelkchen-verwaltung@admin.service",
		"familienwoelkchen-monitor.service", "familienwoelkchen-protokoll.service", "caddy.service"} {
		v := show(context.Background(), u, "MemoryMax")
		if v == "infinity" || v == "unbekannt" {
			ohne = append(ohne, u)
		}
	}
	p := Pruefung{Bereich: "Budgets", Titel: "Speichergrenzen der Dienste"}
	if len(ohne) > 0 {
		p.Status, p.Text = Problem, "Ohne feste Speichergrenze: "+strings.Join(ohne, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Grenzen."
	} else {
		p.Status, p.Text = OK, "Alle eigenen Dienste und Caddy haben eine feste Speichergrenze (MemoryMax)."
	}
	r.add(p)
}

func (r *runner) rohlogs(ctx context.Context) {
	var befunde []string
	if b, err := os.ReadFile("/etc/systemd/journald.conf.d/familienwoelkchen.conf"); err != nil || !strings.Contains(string(b), "Storage=none") {
		befunde = append(befunde, "journald speichert Rohausgaben")
	}
	if fi, err := os.Stat("/var/log/cloud-init.log"); err == nil && fi.Size() > 0 {
		befunde = append(befunde, "/var/log/cloud-init.log ist nicht leer")
	}
	for _, u := range []string{"rsyslog.service", "syslog-ng.service"} {
		if a := show(ctx, u, "ActiveState"); a == "active" {
			befunde = append(befunde, u+" läuft")
		}
	}
	if b, err := os.ReadFile("/proc/swaps"); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		sc.Scan()
		for sc.Scan() {
			if f := strings.Fields(sc.Text()); len(f) > 0 && !strings.HasPrefix(f[0], "/dev/zram") {
				befunde = append(befunde, "Auslagerung auf Datenträger aktiv ("+f[0]+")")
			}
		}
	}
	if b, err := os.ReadFile("/proc/sys/kernel/core_pattern"); err == nil && !strings.HasPrefix(strings.TrimSpace(string(b)), "|/bin/false") {
		if lim := show(ctx, "familienwoelkchen-broker.service", "LimitCORE"); lim != "0" {
			befunde = append(befunde, "Core-Dumps möglich")
		}
	}
	p := Pruefung{Bereich: "Datenschutz", Titel: "Keine Rohprotokolle, keine Auslagerung auf Datenträger"}
	if len(befunde) > 0 {
		p.Status, p.Text = Problem, strings.Join(befunde, "; ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es stellt die Protokolleinstellungen wieder her."
	} else {
		p.Status, p.Text = OK, "journald speichert nichts, keine Syslog-Dateien, keine Auslagerung auf Datenträger, keine Core-Dumps."
	}
	r.add(p)
}

// vorpruefung führt die Vorprüfung gegen die laufende Installation aus.
func (r *runner) vorpruefung(ctx context.Context) {
	si := r.st.Inputs
	in := preflight.Inputs{Domain: si.Domain, IPv4: si.IPv4, IPv6: map[bool]string{true: "ja", false: "nein"}[si.UseIPv6],
		Etherpad: si.Etherpad, Nextcloud: si.Nextcloud(), SSHPort: si.SSHPort, Installed: true, SSHKonten: preflight.Anmeldekonten(),
		EigeneMail: r.st.Steps["mail"] == "erledigt"}
	if r.st.Version != "" {
		in.ReleaseDir = install.ReleasesDir + "/" + r.st.Version
		if v, err := version.Parse(r.st.Version); err == nil {
			in.Known = &releaseverify.State{InstalledVersion: v, InstalledManifestSHA256: r.st.ManifestSHA256,
				HighestVersion: v, HighestManifestSHA256: r.st.ManifestSHA256}
		}
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				r.fp.Herzschlag()
			}
		}
	}()
	rep, _ := preflight.Run(ctx, in, nil)
	close(stop)
	for _, res := range rep.Results {
		p := Pruefung{Bereich: res.Bereich, Titel: res.Voraussetzung, Text: res.Beobachtet}
		switch res.Status {
		case preflight.OK:
			p.Status = OK
		case preflight.Hinweis, preflight.Warnung:
			p.Status = Hinweis
		case preflight.Fehler:
			p.Status = Problem
		default:
			p.Status = NichtPruefbar
		}
		if res.Soll != "" && p.Status != OK {
			p.Text += " Erwartet: " + res.Soll + "."
		}
		if len(res.Abhilfe) > 0 && p.Status != OK {
			p.Schritt = strings.Join(res.Abhilfe, " ")
		}
		if p.Text == "" {
			p.Text = "–"
		}
		r.add(p)
	}
}

func (r *runner) zertifikate(ctx context.Context) {
	p := Pruefung{Bereich: "HTTPS", Titel: "Restlaufzeit der Zertifikate"}
	addr, err := netip.ParseAddr(r.st.Inputs.IPv4)
	if err != nil {
		p.Status, p.Text, p.Schritt = NichtPruefbar, "Die öffentliche IPv4 der Installation ist unbekannt.", "„sudo familienwoelkchen install“ erneut ausführen."
		r.add(p)
		return
	}
	pool, err := preflight.CertPool()
	if err != nil {
		p.Status, p.Text = NichtPruefbar, "Die Zertifikatswurzeln des Systems sind nicht lesbar."
		r.add(p)
		return
	}
	min := -1
	var fehler []string
	for _, n := range preflight.Hostnames(r.st.Inputs.Domain, r.st.Inputs.Nextcloud(), r.st.Inputs.Etherpad, lernen.Aktiv(), slices.Concat(torDateienNamen(r.st.Inputs.Domain), xmppNamen(r.st.Inputs.Domain), gpsNamen(r.st.Inputs.Domain))...) {
		r.fp.Herzschlag()
		d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{ServerName: n, RootCAs: pool, MinVersion: tls.VersionTLS12}}
		c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, 443).String())
		if err != nil {
			fehler = append(fehler, n)
			continue
		}
		cs := c.(*tls.Conn).ConnectionState()
		c.Close()
		r.gruppe("443", cs.CurveID)
		if len(cs.PeerCertificates) == 0 {
			fehler = append(fehler, n)
			continue
		}
		tage := int(cs.PeerCertificates[0].NotAfter.Sub(r.now).Hours() / 24)
		if min < 0 || tage < min {
			min = tage
		}
	}
	r.e.ZertifikatTage = min
	switch {
	case len(fehler) > 0:
		p.Status, p.Text = Problem, "Kein gültiges Zertifikat für: "+strings.Join(fehler, ", ")+"."
		p.Schritt = "DNS-Einträge und Port 443 prüfen (siehe oben), dann „sudo systemctl restart caddy“."
	case min < 14:
		p.Status, p.Text = Problem, "Ein Zertifikat ist nur noch "+strconv.Itoa(min)+" Tage gültig."
		p.Schritt = "Caddy erneuert normalerweise 30 Tage vor Ablauf. DNS und Port 443 prüfen, dann „sudo systemctl restart caddy“."
	case min < 30:
		p.Status, p.Text = Hinweis, "Das kürzeste Zertifikat ist noch "+strconv.Itoa(min)+" Tage gültig; die Erneuerung sollte bald erfolgen."
		p.Schritt = "In einigen Tagen erneut prüfen."
	default:
		p.Status, p.Text = OK, "Alle Namen liefern ein gültiges Zertifikat; das kürzeste ist noch "+strconv.Itoa(min)+" Tage gültig."
	}
	r.add(p)
}

func (r *runner) firewall(ctx context.Context) {
	p := Pruefung{Bereich: "Firewall", Titel: "Firewall für IPv4 und IPv6"}
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "nft", Args: []string{"list", "table", "inet", "familienwoelkchen"}, Timeout: 10 * time.Second})
	if err != nil {
		p.Status, p.Text = Problem, "Die Firewalltabelle von FamilienWölkchen ist nicht geladen."
		p.Schritt = "„sudo systemctl restart nftables“; hilft das nicht, „sudo familienwoelkchen install“ erneut ausführen."
		r.add(p)
		return
	}
	s := string(b)
	var fehlt []string
	for _, want := range []string{"hook input priority filter; policy drop;", "hook forward priority filter; policy drop;", "tcp dport 443 accept",
		fmt.Sprintf("tcp dport %d accept", r.st.Inputs.SSHPort), fmt.Sprintf("udp dport %d accept", vpn.Port), "tcp dport 25 accept", "tcp dport 465 accept", "tcp dport 993 accept",
		`iifname "` + vpn.Schnittstelle + `" jump vpn_ein`, `iifname "` + vpn.Schnittstelle + `" jump vpn_aus`,
		"set " + vpn.NftSet4, "set " + vpn.NftSet6, "set " + vpn.NftTor4, "set " + vpn.NftTor6,
		"ip saddr @" + vpn.NftTor4 + " jump tor_ein", "ip saddr @" + vpn.NftTor4 + " jump tor_aus", "chain tor_aus"} {
		if !strings.Contains(s, want) {
			fehlt = append(fehlt, want)
		}
	}
	if !r.st.Inputs.UseIPv6 && !strings.Contains(s, "meta nfproto ipv6 drop") {
		fehlt = append(fehlt, "IPv6 gesperrt")
	}
	for _, verboten := range []string{" log ", "nflog"} {
		if strings.Contains(s, verboten) {
			fehlt = append(fehlt, "keine Protokollregeln")
		}
	}
	if len(fehlt) > 0 {
		p.Status, p.Text = Problem, "Die geladenen Regeln weichen von der Vorgabe ab ("+strings.Join(fehlt, "; ")+")."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es lädt die Vorgabe wieder."
	} else {
		ip6 := "IPv6 wird wie IPv4 gefiltert"
		if !r.st.Inputs.UseIPv6 {
			ip6 = "IPv6 ist vollständig gesperrt"
		}
		p.Status, p.Text = OK, "Eingehend nur SSH, HTTPS, WireGuard und die Mailports 25, 465 und 993; weitergeleitet wird nur Verkehr aktiver VPN-Geräte ins Internet; "+ip6+". Die Erreichbarkeit von außen kann der Server nicht selbst messen."
	}
	r.add(p)
}

func (r *runner) ssh(ctx context.Context) {
	p := Pruefung{Bereich: "SSH", Titel: "Anmeldung nur mit Schlüssel"}
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "sshd", Args: []string{"-T"}, Timeout: 10 * time.Second})
	if err != nil {
		p.Status, p.Text, p.Schritt = NichtPruefbar, "Die wirksame SSH-Konfiguration ließ sich nicht lesen.", "„sudo sshd -t“ ausführen und gemeldete Fehler beheben."
		r.add(p)
		return
	}
	cfg := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, " "); ok {
			cfg[k] = v
		}
	}
	r.sshKex = cfg["kexalgorithms"]
	var falsch []string
	for k, want := range map[string]string{"passwordauthentication": "no", "kbdinteractiveauthentication": "no", "pubkeyauthentication": "yes", "permitemptypasswords": "no"} {
		if cfg[k] != want {
			falsch = append(falsch, k+"="+cfg[k])
		}
	}
	if len(falsch) > 0 {
		p.Status, p.Text = Problem, "Abweichende SSH-Einstellungen: "+strings.Join(falsch, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es stellt die Schlüsselpflicht wieder her."
	} else {
		p.Status, p.Text = OK, "Passwort- und Tastaturanmeldung sind aus, nur Schlüssel werden angenommen."
	}
	r.add(p)
}

// hoster prüft den Schutz vor Eingriffen über die Virtualisierung (SPEC.md 9.4).
func (r *runner) hoster(ctx context.Context) {
	p := Pruefung{Bereich: "System", Titel: "Kein Zugriff des Hosters über Gastagent oder cloud-init"}
	agent, cloud := install.HosterSchutzZustand(ctx)
	var offen []string
	if !agent {
		offen = append(offen, "der QEMU-Gastagent ist installiert oder läuft")
	}
	if !cloud {
		offen = append(offen, "cloud-init ist nicht abgeschaltet")
	}
	if len(offen) > 0 {
		p.Status, p.Text = Problem, "Der Hoster könnte über die Virtualisierung eingreifen: "+strings.Join(offen, " und ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es entfernt den Gastagenten und schaltet cloud-init ab."
	} else {
		p.Status, p.Text = OK, "Der QEMU-Gastagent fehlt und cloud-init ist abgeschaltet."
	}
	r.add(p)
}

// apparmor prüft, dass die Dienstprofile erzwingend geladen sind und die
// laufenden Dienste unter ihrem Profil laufen (SPEC.md 5.2).
func (r *runner) apparmor(ctx context.Context) {
	p := Pruefung{Bereich: "System", Titel: "AppArmor-Profile der Dienste"}
	if b, err := os.ReadFile(install.AppArmorAktiv); err != nil || strings.TrimSpace(string(b)) != "Y" {
		p.Status, p.Text = Hinweis, "AppArmor ist im Kernel abgeschaltet; die Dienste laufen nur mit ihren systemd-Sandboxen."
		p.Schritt = "Den Kernelparameter „apparmor=0“ (oder „security=…“ ohne apparmor) aus /etc/default/grub entfernen, „update-grub“ ausführen und neu starten."
		r.add(p)
		return
	}
	modi := install.AppArmorModi()
	units := install.AppArmorUnits()
	namen := make([]string, 0, len(units))
	for u := range units {
		namen = append(namen, u)
	}
	sort.Strings(namen)
	var falsch []string
	for _, u := range namen {
		r.fp.Herzschlag()
		prof := units[u]
		if m := modi[prof]; m != "enforce" {
			if m == "" {
				m = "nicht geladen"
			}
			falsch = append(falsch, prof+" ("+m+")")
			continue
		}
		pid := show(ctx, u, "MainPID")
		if pid == "0" || pid == "unbekannt" {
			continue // Dienst läuft gerade nicht (etwa eine Verwaltung ohne Aufruf)
		}
		b, err := os.ReadFile("/proc/" + pid + "/attr/apparmor/current")
		if err != nil {
			b, err = os.ReadFile("/proc/" + pid + "/attr/current")
		}
		if cur := strings.TrimSpace(string(b)); err == nil && cur != prof+" (enforce)" {
			falsch = append(falsch, u+" läuft als „"+cur+"“")
		}
	}
	if len(falsch) > 0 {
		p.Status, p.Text = Problem, "Nicht wie vorgesehen eingeschränkt: "+strings.Join(falsch, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es lädt die Profile neu. Danach die genannten Dienste mit „sudo systemctl restart …“ neu starten."
	} else {
		p.Status, p.Text = OK, fmt.Sprintf("Alle %d Dienstprofile sind erzwingend geladen; laufende Dienste sind eingeschränkt.", len(units))
	}
	r.add(p)
}

// offen nennt ehrlich, was dieser Entwicklungsstand noch nicht prüfen kann.

// torDateienNamen ist tor.HAUPTDOMAIN, solange die Tor-Freigaben aktiv sind.
func torDateienNamen(domain string) []string {
	if tordateien.Aktiv() {
		return []string{tordateien.Host(domain)}
	}
	return nil
}
