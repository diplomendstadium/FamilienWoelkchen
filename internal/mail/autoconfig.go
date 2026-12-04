package mail

// Autoconfig für Thunderbird (SPEC.md 15.2): eine statische Datei im
// Mozilla-Format, gleich für alle Adressen. Caddy liefert sie unter
// https://HAUPTDOMAIN/.well-known/autoconfig/mail/config-v1.1.xml und für
// weitere Domains unter https://autoconfig.DOMAIN/mail/config-v1.1.xml aus.
// Die Namen autoconfig.DOMAIN trägt der Broker erst ein, wenn die DNS-Prüfung
// des Maildienstes gezeigt hat, dass sie auf diesen Server zeigen; erst dann
// bestellt Caddy ein Zertifikat (TLS-ALPN-01). Der Abfrageparameter
// emailaddress wird nicht ausgewertet, und Caddy schreibt keine Access-Logs.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"slices"
	"sort"
	"strings"
)

const (
	// AutoconfigDir enthält nur die Autoconfig-Datei (Installer, 0644).
	AutoconfigDir = "/etc/caddy/familienwoelkchen-autoconfig"
	// AutoconfigDatei ist ihr Name.
	AutoconfigDatei = "config-v1.1.xml"
	// AutoconfigHostsDir enthält die vom Broker geschriebene Hostliste.
	AutoconfigHostsDir = "/etc/caddy/familienwoelkchen-autoconfig-hosts"
	// AutoconfigHosts ist die Datei, die das Caddyfile importiert.
	AutoconfigHosts = AutoconfigHostsDir + "/hosts.caddy"
	// AutoconfigMax begrenzt die Hostliste (mehr Domains hat kein Haushalt).
	AutoconfigMax = 100
)

// AutoconfigName ist der optionale DNS-Name einer weiteren Domain.
func AutoconfigName(domain string) string { return "autoconfig." + domain }

// AutoconfigXML ist die Autoconfig-Datei für die Hauptdomain haupt.
func AutoconfigXML(haupt string) []byte {
	h := html.EscapeString(Hostname(haupt))
	d := html.EscapeString(haupt)
	server := func(art, typ, port string) string {
		return fmt.Sprintf(`    <%s type="%s">
      <hostname>%s</hostname>
      <port>%s</port>
      <socketType>SSL</socketType>
      <authentication>password-cleartext</authentication>
      <username>%%EMAILADDRESS%%</username>
    </%s>
`, art, typ, h, port, art)
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!-- FamilienWölkchen: gleich für alle Adressen (SPEC.md 15.2). -->
<clientConfig version="1.1">
  <emailProvider id="` + d + `">
    <domain>` + d + `</domain>
    <displayName>FamilienWölkchen ` + d + `</displayName>
    <displayShortName>FamilienWölkchen</displayShortName>
` + server("incomingServer", "imap", "993") + server("outgoingServer", "smtp", "465") + `  </emailProvider>
</clientConfig>
`)
}

// AutoconfigLeer ist die Hostliste ohne weitere Domains.
const AutoconfigLeer = "# FamilienWölkchen: keine weiteren Autoconfig-Namen. Vom Broker geschrieben.\n"

// AutoconfigHostsText ist die Caddy-Datei für die geprüften Domains. Die
// Namen müssen vorher mit AutoconfigDomains geprüft sein.
func AutoconfigHostsText(domains []string) string {
	if len(domains) == 0 {
		return AutoconfigLeer
	}
	var adr []string
	for _, d := range domains {
		adr = append(adr, "https://"+AutoconfigName(d))
	}
	return "# FamilienWölkchen: Autoconfig weiterer Domains (SPEC.md 15.2). Vom Broker geschrieben.\n" +
		strings.Join(adr, ", ") + " {\n\timport autoconfig\n}\n"
}

// AutoconfigDomains prüft die Liste des Maildienstes streng: nur
// gespeicherte ASCII-Domains aus [a-z0-9.-], keine Hauptdomain, kein Name,
// der mit einem festen Host des Servers zusammenfällt, keine Doppelten.
// Das Ergebnis ist sortiert.
func AutoconfigDomains(domains []string, haupt string, feste []string) ([]string, error) {
	if len(domains) > AutoconfigMax {
		return nil, errors.New("zu viele Domains")
	}
	fest := map[string]bool{}
	for _, f := range feste {
		fest[f] = true
	}
	gesehen := map[string]bool{}
	var out []string
	for _, d := range domains {
		if n, err := NormDomain(d); err != nil || n != d || d == haupt || gesehen[d] {
			return nil, fmt.Errorf("Domain %q ungültig", d)
		}
		for _, c := range d {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
				return nil, fmt.Errorf("Domain %q ungültig", d)
			}
		}
		if n := AutoconfigName(d); len(n) > 253 || fest[n] {
			return nil, fmt.Errorf("Domain %q ungültig", d)
		}
		gesehen[d] = true
		out = append(out, d)
	}
	sort.Strings(out)
	return out, nil
}

// autoconfig meldet, ob die letzte vollständige DNS-Prüfung autoconfig.DOMAIN
// als auf diesen Server zeigend bestätigt hat.
func (x Domain) autoconfig() bool {
	var e DNSErgebnis
	return x.DNSZustand != "" && json.Unmarshal([]byte(x.DNSZustand), &e) == nil && e.Autoconfig
}

// AutoconfigListe sind die weiteren Domains mit bestätigtem Namen
// autoconfig.DOMAIN, deren Einrichtung abgeschlossen ist (Nachweis und
// Pflichteinträge bestanden), sortiert.
func (d *Dienst) AutoconfigListe(ctx context.Context) ([]string, error) {
	ds, err := d.S.Domains(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, x := range ds {
		if !x.Primaer && x.Verifiziert && x.DNSOK && x.autoconfig() {
			out = append(out, x.Name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// AutoconfigAbgleichen trägt die Liste beim Broker ein, wenn sie sich
// geändert hat (und einmal nach dem Start). Scheitert das, versucht es der
// nächste Lauf erneut; Mail selbst hängt davon nicht ab.
func (d *Dienst) AutoconfigAbgleichen(ctx context.Context) {
	if d.Broker == nil {
		return
	}
	d.acMu.Lock()
	defer d.acMu.Unlock()
	l, err := d.AutoconfigListe(ctx)
	if err != nil {
		d.Logf("Autoconfig: %v", err)
		return
	}
	if d.acBekannt && slices.Equal(l, d.ac) {
		return
	}
	if err := d.Broker(ctx, "mail.autoconfig", map[string][]string{"domains": l}, nil); err != nil {
		d.Logf("Autoconfig nicht eingetragen: %v", err)
		d.acBekannt = false
		return
	}
	d.ac, d.acBekannt = l, true
}
