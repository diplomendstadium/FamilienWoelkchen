package install

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/buildinfo"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

// Spiegel des Anbieters verschwinden in jeder Form, fremde Quellen bleiben
// für die Vorprüfung sichtbar, und ein zweiter Lauf ändert nichts (v2.9).
func TestDebianQuellen(t *testing.T) {
	apt, sicher := t.TempDir(), t.TempDir()
	d := filepath.Join(apt, "sources.list.d")
	os.Mkdir(d, 0o755)
	fremd := "deb [signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/debian trixie stable\n"
	for n, t := range map[string]string{
		"sources.list":                               "deb http://mirror.hoster.example/debian trixie main\ndeb http://mirror.hoster.example/debian trixie-backports main\n",
		"sources.list.d/debian.sources":              "Types: deb deb-src\nURIs: mirror+file:///etc/apt/mirrors/debian.list\nSuites: trixie trixie-updates trixie-backports\nComponents: main\n",
		"sources.list.d/hoster-security.list":        "deb http://mirror.hoster.example/security trixie-security main\n",
		"sources.list.d/docker.list":                 fremd,
		"sources.list.d/notiz.list":                  "# nichts\n",
		"sources.list.d/familienwoelkchen-x.sources": "Types: deb\nURIs: https://example.org/\nSuites: any\n",
	} {
		os.WriteFile(filepath.Join(apt, n), []byte(t), 0o644)
	}
	for runde, soll := range []bool{true, false} {
		neu, err := debianQuellenIn(apt, sicher, os.Getuid(), os.Getgid())
		if err != nil || neu != soll {
			t.Fatalf("Runde %d: %v %v", runde, neu, err)
		}
		var da []string
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			da = append(da, e.Name())
		}
		if !slices.Equal(da, []string{"docker.list", "familienwoelkchen-debian.sources", "familienwoelkchen-x.sources", "notiz.list"}) {
			t.Fatal(da)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(apt, "sources.list")); preflight.PruefeQuellen("sources.list", b).Quellen != 0 {
		t.Fatalf("%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "docker.list")); string(b) != fremd {
		t.Fatal("fremde Quelle verändert")
	}
	q := preflight.PruefeQuellen("x.sources", file("debian.sources"))
	if q.Quellen != 2 || len(q.Fremd) != 0 || strings.Contains(string(file("debian.sources")), "backports") {
		t.Fatalf("%+v", q)
	}
	// Taucht der Spiegel wieder auf (etwa durch ein Werkzeug des Anbieters),
	// verschwindet er beim nächsten Lauf.
	os.WriteFile(filepath.Join(d, "debian.sources"), []byte("Types: deb\nURIs: http://mirror.hoster.example/debian\nSuites: trixie\nComponents: main\n"), 0o644)
	if neu, err := debianQuellenIn(apt, sicher, os.Getuid(), os.Getgid()); err != nil || !neu {
		t.Fatal(neu, err)
	}
}

func TestFixNSSHosts(t *testing.T) {
	out := string(fixNSSHosts([]byte("passwd: files\nhosts:          files myhostname resolve [!UNAVAIL=return] dns\n")))
	if !strings.Contains(out, "hosts:          files myhostname dns\n") {
		t.Fatal(out)
	}
	if out := string(fixNSSHosts([]byte("hosts: files resolve\n"))); !strings.Contains(out, "files dns") {
		t.Fatal(out)
	}
}

func TestTemplates(t *testing.T) {
	alt := kontoUID
	t.Cleanup(func() { kontoUID = alt })
	kontoUID = func(name string) (string, error) {
		return map[string]string{"fw-dns": "991", "fw-tor": "992", "fw-toronion": "993", "caddy": "994"}[name], nil
	}
	for _, v6 := range []bool{false, true} {
		st := &State{Inputs: StoredInputs{SSHPort: 2222, UseIPv6: v6}}
		st.pruefeULA()
		data, err := (&installer{st: st}).netzDaten()
		if err != nil {
			t.Fatal(err)
		}
		nft, err := render("nftables.conf.tmpl", data)
		if err != nil {
			t.Fatal(err)
		}
		s := string(nft)
		// Peer-Sperren stehen vor jedem Accept für bestehenden Verkehr (SPEC.md 6).
		for _, kette := range []string{"chain vpn_ein {", "chain vpn_aus {"} {
			k := s[strings.Index(s, kette):]
			k = k[:strings.Index(k, "\n\t}")]
			sperre, est := strings.Index(k, "saddr != @vpn_peer6 drop"), strings.Index(k, "accept")
			if sperre < 0 || est < sperre {
				t.Fatalf("%s: Peer-Sperre nicht zuerst:\n%s", kette, k)
			}
		}
		fw := s[strings.Index(s, "chain forward {"):]
		fw = fw[:strings.Index(fw, "\n\t}")]
		if strings.Index(fw, "established") < strings.Index(fw, "jump vpn_aus") {
			t.Fatal("forward akzeptiert bestehenden Verkehr vor der Peer-Prüfung")
		}
		if strings.Contains(s, "ip6 saddr fd") != v6 {
			t.Fatalf("IPv6-NAT falsch für v6=%v", v6)
		}
		for _, want := range []string{"dnat ip to 10.218.0.1", "udp dport 51820 accept", `oifname "wg-fw" drop`, "@ih,0,128 0x13426974546f7272656e742070726f74"} {
			if !strings.Contains(s, want) {
				t.Errorf("Firewall ohne %q", want)
			}
		}
		if !strings.Contains(s, "tcp dport 2222 accept") || !strings.Contains(s, "policy drop") || strings.Contains(s, " log ") {
			t.Fatal(s)
		}
		// Tor-Modus (SPEC.md 14): Tor-Geräte werden vor jeder allgemeinen
		// Regel erkannt, ihre Ketten akzeptieren nur umgeleitete Verbindungen
		// zu Tor und dem Tor-Lauscher und leiten nie weiter.
		for _, kette := range []string{"chain vpn_ein {", "chain vpn_aus {"} {
			k := s[strings.Index(s, kette):]
			k = k[:strings.Index(k, "\n\t}")]
			if !strings.HasPrefix(strings.TrimSpace(k[len(kette):]), "ip saddr @vpn_tor4 jump tor_") {
				t.Fatalf("%s: Tor-Prüfung nicht zuerst:\n%s", kette, k)
			}
		}
		te := s[strings.Index(s, "chain tor_ein {"):]
		te = te[:strings.Index(te, "\n\t}")]
		for _, z := range strings.Split(te, "\n")[1:] {
			if strings.Contains(z, "accept") && !strings.Contains(z, "ct status dnat") {
				t.Fatalf("tor_ein akzeptiert ohne Umleitung: %s", z)
			}
		}
		ta := s[strings.Index(s, "chain tor_aus {"):]
		ta = ta[:strings.Index(ta, "\n\t}")]
		if strings.Contains(ta, "accept") || strings.Contains(s, "@vpn_tor4 accept") {
			t.Fatal("Tor-Geräte werden weitergeleitet")
		}
		vor := s[strings.Index(s, "chain vpn_vor {"):]
		if strings.Index(vor, "@vpn_tor4 meta l4proto { tcp, udp } th dport 53 dnat ip to 10.218.0.1:5300") < 0 ||
			strings.Index(vor, "dnat ip to 10.218.0.1:9040") < 0 ||
			strings.Index(vor, "dnat ip to 10.218.0.1:9040") > strings.Index(vor, "th dport 53 dnat ip to 10.218.0.1\n") {
			t.Fatalf("Umleitung der Tor-Geräte fehlt oder steht zu spät:\n%s", vor)
		}
		if i := strings.Index(vor, "tcp dport { 6881-6889, 6969 } return"); i < 0 || i > strings.Index(vor, "dnat ip to 10.218.0.1:9040") {
			t.Fatalf("Torrent-Ports der Tor-Geräte werden umgeleitet:\n%s", vor)
		}
		for _, want := range []string{"th dport 9053 meta skuid != 991 reject", `oifname "lo" tcp dport 9040 reject`, "meta skuid 992 udp sport 51820 oifname != { \"lo\", \"wg-fw\" } return\n\t\tmeta skuid 992 oifname != \"lo\" meta l4proto != tcp reject"} {
			if !strings.Contains(s, want) {
				t.Errorf("Firewall ohne %q", want)
			}
		}
		if strings.Contains(s, "meta nfproto ipv6 drop") == v6 {
			t.Fatalf("IPv6-Sperre falsch für v6=%v", v6)
		}
		sshd, err := render("sshd.conf.tmpl", map[string]any{"SSHPort": 22, "IPv6": v6})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"PasswordAuthentication no", "KbdInteractiveAuthentication no", "AuthenticationMethods publickey", "PrintLastLog no"} {
			if !strings.Contains(string(sshd), want) {
				t.Fatal(want)
			}
		}
	}
	inst := &installer{st: &State{Inputs: StoredInputs{Domain: "familie.test", IPv4: "198.51.100.10", Etherpad: true}}}
	cf, err := inst.caddyfile(false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(cf)
	for _, want := range []string{"https://familie.test, https://www.familie.test", "https://pad.familie.test", "disable_http_challenge", "disable_redirects", "admin unix//run/caddy/admin.sock", "default_bind 198.51.100.10", "-Server",
		"handle /.well-known/autoconfig/mail/config-v1.1.xml {", "import " + mail.AutoconfigHosts, "(autoconfig) {"} {
		if !strings.Contains(s, want) {
			t.Errorf("Caddyfile ohne %q", want)
		}
	}
	// Werkzeuge (SPEC.md 10.1): eigene CSP nur unter /werkzeuge/, der
	// Podcast-Proxy nur aus dem Tunnelnetz, PHP sonst nie ausgeführt.
	for _, want := range []string{"handle /werkzeuge/proxy.php {", "@fw_nicht_vpn not remote_ip 10.218.0.0/24",
		"php_fastcgi unix/" + PodcastSocket, "handle /werkzeuge/* {", "'unsafe-eval'", "@fw_php path *.php", "@fw_manifest path *.webmanifest", `Content-Type "application/manifest+json"`, "@fw_sw path /werkzeuge/sw.js", `header @fw_sw Cache-Control "no-cache"`,
		"remote_ip 10.218.0.0/24", "rewrite @fw_vpn_seite {path}index.vpn.html", "path */index.vpn.html", "respond @fw_vpn_fremd 404", `header @fw_seite Cache-Control "no-store"`} {
		if !strings.Contains(s, want) {
			t.Errorf("Caddyfile ohne %q", want)
		}
	}
	// Nextcloud (SPEC.md 10.2): Sicherheitskopfzeilen kommen vom Webserver, weil
	// modHeadersAvailable Nextcloud sagt, dass er sie setzt; Föderation ist
	// auch in Erkennung und Endpunkten von außen nicht erreichbar.
	for _, want := range []string{"env modHeadersAvailable true", `?X-Content-Type-Options "nosniff"`, `?Referrer-Policy "no-referrer"`,
		`?X-Frame-Options "SAMEORIGIN"`, `?X-Permitted-Cross-Domain-Policies "none"`, `?X-Robots-Tag "noindex, nofollow"`,
		"/.well-known/ocm /ocm /ocm/*", "/ocm-provider/*", "/index.php/ocm/*", "respond @fw_foederation 404"} {
		if !strings.Contains(s, want) {
			t.Errorf("Caddyfile ohne %q", want)
		}
	}
	// Erscheinungsbild (SPEC.md 10.1, T53): ein Stylesheet von der Platte für
	// Hauptdomain, Verwaltung und Etherpad-Startseite, nie zwischengespeichert.
	if strings.Count(s, "handle /stil.css {\n\t\timport stil\n\t}") != 3 || !strings.Contains(s, "(stil) {") ||
		!strings.Contains(s, `header /stil.css Cache-Control "no-cache"`) || !strings.Contains(s, `header /fw-start/stil.css Cache-Control "no-cache"`) {
		t.Errorf("Stylesheet nicht überall aus dem Erscheinungsbild:\n%s", s)
	}
	// Wartungsseite (SPEC.md 18.4): nur bei angehaltener Verwaltung, für
	// alle drei Verwaltungsdomains, aus dem tmpfs des Jobausführers.
	if strings.Count(s, "handle_errors 502 503 504 {") != 3 || strings.Count(s, "root /run/familienwoelkchen-wartung\n") != 3 ||
		strings.Count(s, "status 503") != 3 {
		t.Errorf("Wartungsseite nicht für alle Verwaltungsdomains:\n%s", s)
	}
	if strings.Count(s, "'unsafe-inline'") != 2 || strings.Count(s, "'unsafe-eval'") != 1 {
		t.Error("lockere CSP außerhalb der Werkzeuge")
	}
	if strings.Contains(s, "Strict-Transport-Security") {
		t.Error("HSTS vor der Erstprüfung")
	}
	if cf, _ = inst.caddyfile(true); !strings.Contains(string(cf), "Strict-Transport-Security") {
		t.Error("HSTS fehlt")
	}
	if !strings.Contains(s, "https://cloud.familie.test {") {
		t.Error("Nextcloud fehlt, obwohl gewählt")
	}
	// Ohne Nextcloud (v2.1): kein cloud.-Block, kein PHP-Socket von Nextcloud.
	ohne := &installer{st: &State{Inputs: StoredInputs{Domain: "familie.test", IPv4: "198.51.100.10", OhneNextcloud: true}}}
	cf, err = ohne.caddyfile(true)
	if err != nil {
		t.Fatal(err)
	}
	if o := string(cf); strings.Contains(o, "cloud.familie.test") || strings.Contains(o, nextcloud.PHPSocket) || strings.Contains(o, "pad.familie.test") ||
		!strings.Contains(o, "https://familie.test, https://www.familie.test") {
		t.Errorf("Caddyfile ohne Nextcloud:\n%s", o)
	}
	if l := startLinks("familie.test", false, false); l[0].Name == "Nextcloud" || strings.Contains(l[0].Ziel, "cloud.") {
		t.Errorf("Startseite verlinkt Nextcloud ohne Wahl: %v", l)
	}
}

// TestCaddyKeyFingerprint prüft, dass der eingebettete Schlüssel der Caddy-
// Quelle den Fingerprint aus dem Komponentenrahmen hat (OpenPGP v4:
// SHA-1 über 0x99, Länge und Public-Key-Paket).
func TestCaddyKeyFingerprint(t *testing.T) {
	if fp := pgpPrimaerschluessel(t, "caddy-archive-keyring.asc"); len(fp) != 1 || fp[0] != "65760C51EDEA2017CEA2CA15155B6D79CA56EA34" {
		t.Fatalf("Fingerprint %v passt nicht zum Komponentenrahmen", fp)
	}
}

// TestProsodyKeyFingerprint: genau der RSA-3072-Schlüssel der Prosody-Quelle,
// nie der alte DSA-1024-Schlüssel des Projekts.
func TestProsodyKeyFingerprint(t *testing.T) {
	if fp := pgpPrimaerschluessel(t, "prosody-archive-keyring.asc"); len(fp) != 1 || fp[0] != "AD3B912769C5F962DCBA7956F7A37EB33D0B25D7" {
		t.Fatalf("Schlüssel %v passen nicht zum Komponentenrahmen", fp)
	}
}

// pgpPrimaerschluessel liefert die Fingerprints aller Primärschlüssel
// (Pakettyp 6) einer ASCII-armierten Datei.
func pgpPrimaerschluessel(t *testing.T, name string) []string {
	t.Helper()
	var b64 strings.Builder
	sc := bufio.NewScanner(bytes.NewReader(file(name)))
	body := false
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "-----BEGIN"):
			body = false
			for sc.Scan() && sc.Text() != "" {
			}
			body = true
		case strings.HasPrefix(l, "-----END") || strings.HasPrefix(l, "="):
			body = false
		case body:
			b64.WriteString(l)
		}
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		t.Fatal(err)
	}
	var fps []string
	for len(raw) > 0 {
		var tag, off, n int
		switch {
		case raw[0]&0xC0 == 0xC0: // neues Format
			tag = int(raw[0] & 0x3F)
			n, off = int(raw[1]), 2
			switch {
			case n >= 192 && n < 224:
				n, off = (n-192)<<8+int(raw[2])+192, 3
			case n == 255:
				n, off = int(raw[2])<<24|int(raw[3])<<16|int(raw[4])<<8|int(raw[5]), 6
			case n >= 224:
				t.Fatal("Teilpaketlängen nicht erwartet")
			}
		case raw[0]&0x80 != 0: // altes Format
			tag = int(raw[0]>>2) & 0xF
			switch raw[0] & 3 {
			case 0:
				n, off = int(raw[1]), 2
			case 1:
				n, off = int(raw[1])<<8|int(raw[2]), 3
			case 2:
				n, off = int(raw[1])<<24|int(raw[2])<<16|int(raw[3])<<8|int(raw[4]), 5
			default:
				t.Fatal("unbestimmte Paketlänge")
			}
		default:
			t.Fatal("kein OpenPGP-Paket")
		}
		if off+n > len(raw) {
			t.Fatal("Paket abgeschnitten")
		}
		pkt := raw[off : off+n]
		if tag == 6 {
			if pkt[0] != 4 {
				t.Fatal("kein OpenPGP-v4-Public-Key-Paket")
			}
			h := sha1.New()
			h.Write([]byte{0x99, byte(len(pkt) >> 8), byte(len(pkt))})
			h.Write(pkt)
			fps = append(fps, strings.ToUpper(hex.EncodeToString(h.Sum(nil))))
		}
		raw = raw[off+n:]
	}
	return fps
}

func TestNextcloudPfadeKonsistent(t *testing.T) {
	if preflight.NextcloudVolume != nextcloud.VolumeImage {
		t.Fatal("Vorprüfung und Nextcloud nennen verschiedene Volumedateien")
	}
}

func TestNextcloudPlatzText(t *testing.T) {
	// 40-GB-Referenz vor der Installation: etwa 36,9 GiB frei.
	p, err := nextcloud.Waehlbar(369*nextcloud.GiB/10, bedarf.NebenNextcloud(nil, nil, false), nextcloud.MindestGroesse)
	if err != nil {
		t.Fatal(err)
	}
	txt := NextcloudPlatzText(p)
	t.Log(txt)
	for _, w := range []string{"39,6 GB", "Empfehlung", "volume-vergroessern", "5 bis "} {
		if !strings.Contains(txt, w) {
			t.Fatalf("%q fehlt", w)
		}
	}
}

// Kein Dienst darf die Zustands- oder Laufzeitverzeichnisse eines anderen
// belegen; systemd übergäbe sie sonst stillschweigend dem zuletzt gestarteten
// Konto (S6-Laborbefund 2: WireGuard-Adapter und VPN-Oberfläche).
func TestDienstverzeichnisseEindeutig(t *testing.T) {
	belegt := map[string]string{}
	for _, d := range verwaltung.Dienste {
		belegt["familienwoelkchen-"+d] = "verwaltung@" + d
	}
	eintraege, err := vorlagen.ReadDir("vorlagen")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eintraege {
		n := e.Name()
		if !strings.HasSuffix(n, ".service") && !strings.HasSuffix(n, ".service.tmpl") || strings.HasPrefix(n, "verwaltung@") {
			continue
		}
		for _, z := range strings.Split(string(file(n)), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(z), "=")
			if !ok || (k != "StateDirectory" && k != "RuntimeDirectory" && k != "LogsDirectory" && k != "CacheDirectory") {
				continue
			}
			for _, dir := range strings.Fields(v) {
				schluessel := k[:len(k)-len("Directory")] + ":" + dir
				if k == "StateDirectory" {
					// Zustandsverzeichnisse der Oberflächen liegen unter /var/lib.
					if alt, ok := belegt[dir]; ok {
						t.Errorf("%s: StateDirectory %s gehört %s", n, dir, alt)
					}
				}
				if alt, ok := belegt[schluessel]; ok {
					t.Errorf("%s: %s doppelt (auch %s)", n, schluessel, alt)
				}
				belegt[schluessel] = n
			}
		}
	}
}

// Jeder schreibbare Pfad des Brokers wird vor seinem Start angelegt (S7-Labor:
// das Tor-Wahlverzeichnis entstand erst danach und blieb schreibgeschützt).
func TestBrokerSchreibpfadeVorStart(t *testing.T) {
	var unit []string
	for _, z := range strings.Split(string(file("broker.service")), "\n") {
		if v, ok := strings.CutPrefix(z, "ReadWritePaths="); ok {
			for _, f := range strings.Fields(v) {
				unit = append(unit, strings.TrimPrefix(f, "-"))
			}
		}
	}
	if len(unit) == 0 {
		t.Fatal("broker.service ohne ReadWritePaths")
	}
	sort.Strings(unit)
	angelegt := append([]string(nil), brokerSchreibpfade...)
	sort.Strings(angelegt)
	if strings.Join(unit, " ") != strings.Join(angelegt, " ") {
		t.Fatalf("ReadWritePaths %v, vor dem Start angelegt %v", unit, angelegt)
	}
}

func TestMailVorlagenKontingent(t *testing.T) {
	d := mailDatenMit(&State{Inputs: StoredInputs{Domain: "familie.test", IPv4: "198.51.100.10"}}, 990, 990)
	main, err := render("postfix-main.cf.tmpl", d)
	if err != nil {
		t.Fatal(err)
	}
	master, err := render("postfix-master.cf.tmpl", d)
	if err != nil {
		t.Fatal(err)
	}
	dc, err := render("dovecot.conf.tmpl", d)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ name, text, want string }{
		{"main.cf", string(main), "reject_unlisted_recipient, $fw_kontingent\n"},
		{"main.cf", string(main), "fw_kontingent = check_policy_service unix:fw-milter/kontingent.sock\n"},
		{"master.cf", string(master), "-o smtpd_recipient_restrictions=reject_non_fqdn_recipient,$fw_kontingent\n"},
		// Empfangsvermerk (SPEC.md 15.2): nur das Sammelpostfach über den
		// Maildienst, Port 25 ohne DSN-Parameter, Submission unverändert.
		{"main.cf", string(main), "transport_maps = inline:{ fw-verworfen.invalid=discard:, sammelpostfach@mail.familie.test=lmtp:unix:fw-milter/vermerk.sock }\n"},
		{"main.cf", string(main), "virtual_transport = lmtp:unix:private/dovecot-lmtp\n"},
		{"master.cf", string(master), "smtpd\n  -o smtpd_discard_ehlo_keywords=silent-discard,dsn\nsubmissions inet"},
		{"dovecot.conf", string(dc), "unix_listener fw-quota-status {\n    user = fw-maild"},
		{"dovecot.conf", string(dc), "quota_status_overquota = \"452 4.2.2 Das Postfach ist voll\""},
		{"dovecot.conf", string(dc), "quota_status_nouser = DUNNO"},
		{"dovecot.conf", string(dc), "quota_status_toolarge = \"552 5.3.4 "},
	} {
		if !strings.Contains(x.text, x.want) {
			t.Errorf("%s ohne %q", x.name, x.want)
		}
	}
}

// Startseite (SPEC.md 10.1): Links, „Sonstiges“, Fußleiste mit Impressum,
// Versionsnummer und Quelltext in neuem Tab; kein Link in der Kopfleiste;
// Anzeige „Eigenes VPN“ in zwei Fassungen.
func TestStartseite(t *testing.T) {
	d, err := seitenDateien("/x", startSeite{Titel: "Willkommen", Text: startHinweis, Links: startLinks("familie.test", true, false), MitFuss: true})
	if err != nil {
		t.Fatal(err)
	}
	aussen, vpn := string(d["/x/index.html"]), string(d["/x/"+VPNSeite])
	if len(d) != 2 || aussen == "" || vpn == "" {
		t.Fatalf("Fassungen: %v", d)
	}
	for _, s := range []string{aussen, vpn} {
		for _, want := range []string{`<a class="knopf" href="https://github.com/diplomendstadium/FamilienWoelkchen" target="_blank" rel="noopener noreferrer">Quelltext/<wbr>GitHub</a>`,
			`<a class="knopf" href="/impressum/">Impressum</a>`, `<span class="knopf version"`, ">" + buildinfo.Version() + "</span>",
			`href="/sonstiges/"`, "<strong>Sonstiges</strong>", "<strong>VPN-Verwaltung</strong>"} {
			if !strings.Contains(s, want) {
				t.Errorf("Startseite ohne %q", want)
			}
		}
		kopf := s[strings.Index(s, `<header`):strings.Index(s, `</header>`)]
		if strings.Contains(kopf, "github.com") || strings.Contains(kopf, "<nav") {
			t.Errorf("Kopfleiste mit Link: %s", kopf)
		}
		if f := strings.Index(s, `<footer class="fuss">`); f < strings.Index(s, "</ul>") ||
			!(strings.Index(s, "Impressum</a>") < strings.Index(s, "knopf version") && strings.Index(s, "knopf version") < strings.Index(s, "Quelltext/")) {
			t.Error("Fußleiste fehlt, steht nicht unter den Links oder hat die falsche Reihenfolge")
		}
		if strings.Contains(s, "Etherpad") || strings.Index(s, "VPN-Verwaltung") > strings.Index(s, "Sonstiges</strong>") {
			t.Error("Reihenfolge oder abgewähltes Etherpad falsch")
		}
	}
	if !strings.Contains(vpn, `class="vpn-status gut"`) || !strings.Contains(vpn, "Eigenes VPN aktiv") || strings.Contains(vpn, "schlecht") {
		t.Error("VPN-Fassung nicht grün")
	}
	if !strings.Contains(aussen, `class="vpn-status schlecht"`) || !strings.Contains(aussen, "Ohne eigenes VPN") ||
		!strings.Contains(aussen, "Im Tor-Modus siehst du hier ebenfalls Rot") || strings.Contains(aussen, "vpn-status gut") {
		t.Error("Fassung von außen nicht rot oder ohne Tor-Hinweis")
	}
	// Lernspiele erscheinen auf „Sonstiges“ nur aktiv (gewählt und DNS geprüft).
	dir := t.TempDir()
	LernenWahlPfad, LernenPruefungPfad = filepath.Join(dir, "wahl.json"), filepath.Join(dir, "pruefung.json")
	defer func() { LernenWahlPfad, LernenPruefungPfad = lernen.WahlPfad, lernen.PruefungPfad }()
	sonst := func() string {
		b, err := renderStart(startSeite{Titel: "Sonstiges", Unterseite: true, Links: sonstigesLinks("familie.example"), MitFuss: true})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if strings.Contains(sonst(), "Lernspiele") {
		t.Error("Lernspiele ohne geprüftes DNS verlinkt")
	}
	lernen.SchreibePruefung(LernenPruefungPfad, lernen.Pruefung{Aktiv: true})
	s := sonst()
	for _, want := range []string{"AudioTeppich", "CookieCollector", "EinhornBall", "Kfz-Kosten", "Zählerstände",
		`href="/werkzeuge/AudioTeppich.html"`, `href="https://lernen.familie.example/"`, VPNHinweis, "Zurück zur Startseite", `<footer class="fuss">`} {
		if !strings.Contains(s, want) {
			t.Errorf("Sonstiges ohne %q", want)
		}
	}
	if strings.Contains(s, "/werkzeuge/einmaleins") || strings.Contains(s, "/werkzeuge/erdkundig") {
		t.Error("Lernspiele noch unter den Werkzeugen")
	}
	if strings.Count(s, VPNHinweis) != 1 {
		t.Error("VPN-Hinweis nur bei AudioTeppich")
	}
	lernen.SchreibeWahl(LernenWahlPfad, false)
	if strings.Contains(sonst(), "Lernspiele") {
		t.Error("abgewählte Lernspiele verlinkt")
	}
}

// Impressum (SPEC.md 10.1): Text nur als Text, ohne Fußleiste, beide Fassungen.
func TestImpressumSeite(t *testing.T) {
	d, err := seitenDateien("/i", impressumSeite("<script>alert(1)</script> & Co.\nZeile zwei\n\nZweiter Absatz\nMail: info@beispiel.de"))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range d {
		s := string(b)
		for _, want := range []string{"<h1>Impressum</h1>", "&lt;script&gt;alert(1)&lt;/script&gt; &amp; Co.<br>Zeile zwei</p>", "<p>Zweiter Absatz<br>Mail: ", "Zurück zur Startseite", "vpn-status"} {
			if !strings.Contains(s, want) {
				t.Errorf("Impressum ohne %q:\n%s", want, s)
			}
		}
		if strings.Contains(s, "<script>") || strings.Contains(s, `class="knopf" href="/impressum/"`) {
			t.Error("Impressum setzt HTML oder verweist auf sich selbst")
		}
		// Mailadressen erscheinen maskiert (SPEC.md 10.1).
		if strings.Contains(s, "info@beispiel.de") || !strings.Contains(s, "info [at] beispiel [punkt] de") || !strings.Contains(s, `<span class="fw-adr-d">beispiel.de</span>`) {
			t.Errorf("Mailadresse im Impressum nicht maskiert:\n%s", s)
		}
	}
	b, _ := renderStart(impressumSeite(""))
	if !strings.Contains(string(b), "Unbeteiligte Dritte bitten wir, einfach weiterzugehen.") {
		t.Error("Standardtext fehlt bei leerem Feld")
	}
}

// Befund F-11: Der Proxy-Schlüssel entsteht einmal und bleibt.
func TestPodcastSchluessel(t *testing.T) {
	alt := PodcastSchluesselDatei
	defer func() { PodcastSchluesselDatei = alt }()
	PodcastSchluesselDatei = filepath.Join(t.TempDir(), "schluessel.env")
	if os.Getuid() != 0 {
		// WriteFileAtomic chownt auf root; ohne root nur das Erkennen prüfen.
		os.WriteFile(PodcastSchluesselDatei, []byte("FW_PROXY_SCHLUESSEL="+strings.Repeat("ab", 32)+"\n"), 0o600)
		if neu, err := podcastSchluessel(); err != nil || neu {
			t.Fatal(neu, err)
		}
		os.WriteFile(PodcastSchluesselDatei, []byte("FW_PROXY_SCHLUESSEL=kurz\n"), 0o600)
		if _, err := podcastSchluessel(); err == nil {
			t.Fatal("ungültiger Schlüssel ohne root ersetzt")
		}
		return
	}
	neu, err := podcastSchluessel()
	if err != nil || !neu {
		t.Fatal(neu, err)
	}
	b, _ := os.ReadFile(PodcastSchluesselDatei)
	if neu, err := podcastSchluessel(); err != nil || neu || !schluesselZeile.Match(b) {
		t.Fatal(neu, err, string(b))
	}
}

// Befund F-12: PHP-FPM und Hintergrundjobs von Nextcloud ohne Netzzugang.
func TestNextcloudOhneNetz(t *testing.T) {
	for _, n := range []string{"nextcloud-php.service", "nextcloud-cron.service"} {
		u := string(file(n))
		if !strings.Contains(u, "\nRestrictAddressFamilies=AF_UNIX\n") || !strings.Contains(u, "\nIPAddressDeny=any\n") || strings.Contains(u, "AF_INET") {
			t.Errorf("%s mit Netzzugang", n)
		}
	}
}

// TestAutostartOhneNextcloud: Ohne Nextcloud schaltet der Abschluss keine
// ihrer Units ein (MariaDB und Valkey sind dann maskiert; Laborabnahme v2.1).
func TestAutostartOhneNextcloud(t *testing.T) {
	ohne, mit := autostartUnits(false), autostartUnits(true)
	for _, u := range nextcloud.Units {
		if slices.Contains(ohne, u) {
			t.Errorf("ohne Nextcloud: %s wird eingeschaltet", u)
		}
		if !slices.Contains(mit, u) {
			t.Errorf("mit Nextcloud: %s fehlt", u)
		}
	}
	if len(mit) != len(ohne)+len(nextcloud.Units) || !slices.Contains(ohne, "caddy.service") {
		t.Errorf("übrige Units weichen ab: %v", ohne)
	}
}
