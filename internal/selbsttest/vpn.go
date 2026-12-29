package selbsttest

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// vpnPruefen prüft WireGuard-Adapter, Weiterleitung und Prüfzustand nach
// einer Wiederherstellung (SPEC.md 12, 17.5). Der Selbsttest ändert nichts.
func (r *runner) vpnPruefen(ctx context.Context) {
	p := Pruefung{Bereich: "VPN", Titel: "WireGuard-Tunnel"}
	var u vpn.Uebersicht
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err := lokalrpc.Aufruf(cctx, vpn.Socket, "status", nil, &u)
	cancel()
	if err == nil {
		r.ohnePSK = u.OhneQuantenschutz
	}
	fwd, _ := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	_, ifErr := sysx.Output(ctx, sysx.Cmd{Prog: "ip", Args: []string{"-o", "link", "show", "dev", vpn.Schnittstelle}, Timeout: 10 * time.Second})
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Der WireGuard-Adapter antwortet nicht."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case ifErr != nil:
		p.Status, p.Text = Problem, "Die Tunnelschnittstelle "+vpn.Schnittstelle+" fehlt."
		p.Schritt = "„sudo systemctl restart familienwoelkchen-vpn“; hilft das nicht, „sudo familienwoelkchen install“ erneut ausführen."
	case strings.TrimSpace(string(fwd)) != "1":
		p.Status, p.Text = Problem, "Die Weiterleitung (ip_forward) ist aus; Geräte erreichen das Internet nicht über den Tunnel."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Kerneleinstellung wieder."
	case !u.AbgleichOK:
		p.Status, p.Text = Problem, "Der letzte Abgleich der Geräte mit WireGuard und Firewall ist fehlgeschlagen."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen; der Abgleich wird alle 15 Sekunden wiederholt."
	case u.Pruefung != nil && !u.Pruefung.NetzPasst:
		p.Status, p.Text = Problem, "Nach einer Wiederherstellung ist das Gerätenetz der Sicherung noch nicht übernommen; die wiederhergestellten Geräte bleiben gesperrt."
		p.Schritt = "„sudo familienwoelkchen install“ ausführen, danach die Geräte in der VPN-Verwaltung prüfen und freigeben."
	case u.Pruefung != nil:
		p.Status, p.Text = Hinweis, "Nach einer Wiederherstellung sind die wiederhergestellten Geräte gesperrt, bis sie in der VPN-Verwaltung freigegeben werden."
		p.Schritt = "In der VPN-Verwaltung die Geräteliste prüfen und freigeben."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Tunnel und Weiterleitung aktiv; %d von %d möglichen Geräten aktiv.", u.Aktive, u.Max)
	}
	r.add(p)
	if err == nil && (len(u.Anbieter) > 0 || u.AnbieterFehler != "") {
		r.add(anbieterPruefung(u, time.Now()))
	}
}

// anbieterPruefung bewertet die hinterlegten Ausgangsverbindungen des Mixers
// (SPEC.md 12.5) aus dem Zustand des WireGuard-Adapters.
func anbieterPruefung(u vpn.Uebersicht, now time.Time) Pruefung {
	p := Pruefung{Bereich: "VPN", Titel: "VPN-Ausgangs-Mixer"}
	var gesperrt, still []string
	nutzbar := 0
	for _, a := range u.Anbieter {
		nr := strconv.Itoa(a.Nr)
		switch {
		case !a.Frei:
			gesperrt = append(gesperrt, nr)
		case a.Gestoert || a.Handshake == 0 || now.Sub(time.Unix(a.Handshake, 0)) > vpn.AnbieterWarnenAb:
			still = append(still, nr)
		default:
			nutzbar++
		}
	}
	switch {
	case u.AnbieterFehler != "":
		p.Status, p.Text = Problem, "Die gespeicherten Ausgangsverbindungen sind unlesbar; Geräte im Modus „über den Ausgangs-Mixer“ sind gesperrt."
		p.Schritt = "In der VPN-Verwaltung unter „VPN-Ausgangs-Mixer“ die Konfigurationen erneut einfügen."
	case nutzbar == 0 && len(still) == 0:
		p.Status, p.Text = Problem, "Der Weg über keine der Ausgangsverbindungen ist nachgewiesen; Geräte in diesem Modus sind gesperrt und gehen nie direkt ins Internet."
		p.Schritt = "In der VPN-Verwaltung unter „VPN-Ausgangs-Mixer“ den Zustand ansehen; „sudo familienwoelkchen diagnose familienwoelkchen“ zeigt Einzelheiten."
	case nutzbar == 0:
		p.Status, p.Text = Hinweis, "Die Ausgangsverbindungen sind eingerichtet, aber keine hatte zuletzt einen Handshake; Geräte in diesem Modus erreichen das Internet womöglich nicht."
		p.Schritt = "Beim Anbieter prüfen, ob die Schlüssel noch gelten und die Server erreichbar sind; sonst neue Konfigurationen einfügen."
	case len(gesperrt)+len(still) > 0:
		p.Status = Hinweis
		p.Text = fmt.Sprintf("%d von %d Ausgangsverbindungen nutzbar; gestört: Verbindung %s. Ihre Geräte nutzen die übrigen.",
			nutzbar, len(u.Anbieter), strings.Join(append(gesperrt, still...), ", "))
		p.Schritt = "In der VPN-Verwaltung unter „VPN-Ausgangs-Mixer“ die gestörten Verbindungen prüfen, ersetzen oder entfernen."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("%d Ausgangsverbindungen stehen; der Weg ist nachgewiesen.", nutzbar)
		if nutzbar == 1 {
			p.Text = "Die Ausgangsverbindung des Mixers steht; der Weg ist nachgewiesen."
		}
	}
	return p
}

// dnsPruefen prüft den DNS-Filter: Wahl der Listen, Resolver und dass Port 53
// nur auf Loopback und den Tunneladressen bedient wird (kein offener
// Resolver, SPEC.md 13.1).
func (r *runner) dnsPruefen(ctx context.Context) {
	p := Pruefung{Bereich: "DNS-Filter", Titel: "Filter und verschlüsselte Weiterleitung"}
	var st dnsfilter.Status
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err := lokalrpc.Aufruf(cctx, dnsfilter.Socket, "status", nil, &st)
	cancel()
	if err != nil {
		p.Status, p.Text = Problem, "Der DNS-Filter antwortet nicht; Geräte im Tunnel können keine Namen auflösen."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
		r.add(p)
	} else {
		var aus []string
		for _, z := range st.Resolver {
			if !z.Erreichbar {
				aus = append(aus, fmt.Sprintf("Rang %d", z.Rang))
			}
		}
		var listen []string
		for _, l := range st.Listen {
			if l.Aktiv && l.Fehler != "" {
				listen = append(listen, l.ID)
			}
		}
		filter := fmt.Sprintf("Sperrlisten aktiv mit %d Einträgen", st.Regeln)
		if !st.FilterAktiv {
			filter = "Sperrlisten abgewählt (nur verschlüsselte Weiterleitung)"
		}
		switch {
		case len(st.Resolver) > 0 && len(aus) == len(st.Resolver):
			p.Status, p.Text = Problem, "Keiner der verschlüsselten Resolver ist erreichbar; Namensauflösung im Tunnel schlägt fehl."
			p.Schritt = "Ausgehende HTTPS-Verbindungen des Servers prüfen; in der VPN-Verwaltung unter „DNS-Filter“ die Standardresolver wiederherstellen."
		case len(aus) > 0 || len(listen) > 0:
			p.Status = Hinweis
			p.Text = filter + "."
			if len(aus) > 0 {
				p.Text += " Nicht erreichbar: Resolver " + strings.Join(aus, ", ") + "."
			}
			if len(listen) > 0 {
				p.Text += " Abruffehler bei Liste " + strings.Join(listen, ", ") + "; der letzte gute Stand bleibt aktiv."
			}
			p.Schritt = "In der VPN-Verwaltung unter „DNS-Filter“ Einzelheiten ansehen."
		default:
			p.Status, p.Text = OK, filter+"; alle Resolver erreichbar."
		}
		r.add(p)
	}

	q := Pruefung{Bereich: "DNS-Filter", Titel: "Kein offener Resolver"}
	erlaubt := []netip.Addr{vpn.Server4()}
	if n6, err := (vpn.Konfig{ULA: r.st.VPNULA}).Netz6(); err == nil {
		erlaubt = append(erlaubt, vpn.Server6(n6))
	}
	var fremd []string
	for _, proto := range []string{"-Hlnu", "-Hlnt"} {
		b, err := sysx.Output(ctx, sysx.Cmd{Prog: "ss", Args: []string{proto, "sport", "=", ":53"}, Timeout: 10 * time.Second})
		if err != nil {
			q.Status, q.Text = NichtPruefbar, "Die offenen Ports ließen sich nicht lesen."
			r.add(q)
			return
		}
		fremd = append(fremd, fremdeDNSAdressen(string(b), erlaubt)...)
	}
	if len(fremd) > 0 {
		q.Status, q.Text = Problem, "Port 53 ist auch auf anderen Adressen offen: "+strings.Join(fremd, ", ")+". Die Firewall sperrt ihn von außen, die Vorgabe ist aber Loopback und Tunnel."
		q.Schritt = "Prüfen, ob ein anderes Programm einen DNS-Server startet; danach „sudo familienwoelkchen install“ erneut ausführen."
	} else {
		q.Status, q.Text = OK, "DNS wird nur auf Loopback und den Tunneladressen beantwortet."
	}
	r.add(q)
}

// fremdeDNSAdressen liefert aus der Ausgabe von „ss -H -l“ die lokalen
// Adressen, die weder Loopback noch eine erlaubte Tunneladresse sind.
func fremdeDNSAdressen(ausgabe string, erlaubt []netip.Addr) []string {
	var out []string
	for _, zeile := range strings.Split(ausgabe, "\n") {
		f := strings.Fields(zeile)
		if len(f) < 5 {
			continue
		}
		lokal := f[3]
		i := strings.LastIndex(lokal, ":")
		if i < 0 {
			continue
		}
		host := strings.Trim(lokal[:i], "[]")
		if j := strings.IndexByte(host, '%'); j >= 0 {
			host = host[:j]
		}
		a, err := netip.ParseAddr(host)
		if err == nil {
			a = a.Unmap()
		}
		ok := err == nil && a.IsLoopback()
		for _, e := range erlaubt {
			ok = ok || (err == nil && a == e)
		}
		if !ok && !contains(out, lokal) {
			out = append(out, lokal)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// torPruefen prüft den Tor-Modus (SPEC.md 3.3.1, 14): Bei gewähltem Modus
// müssen Tor-Client und Tor-Pfad des DNS-Filters arbeiten; abgewählt ist der
// gestoppte Client kein Fehler, Tor-Geräte bleiben dann gesperrt.
func (r *runner) torPruefen(ctx context.Context) {
	p := Pruefung{Bereich: "VPN", Titel: "Tor-Modus"}
	if !tor.Gewaehlt() {
		p.Status, p.Text = Hinweis, "Der Tor-Modus ist abgewählt; Geräte im Tor-Modus haben keinen Internetzugang."
		p.Schritt = "Bei Bedarf im Adminbereich unter „Tor-Modus“ wieder wählen."
		r.add(p)
		return
	}
	act := show(ctx, tor.Unit, "ActiveState")
	var st dnsfilter.Status
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err := lokalrpc.Aufruf(cctx, dnsfilter.Socket, "status", nil, &st)
	cancel()
	switch {
	case act != "active":
		p.Status, p.Text = Problem, "Der Tor-Client läuft nicht ("+act+"); Geräte im Tor-Modus haben keinen Internetzugang, normale Geräte sind nicht betroffen."
		p.Schritt = "„sudo familienwoelkchen diagnose tor“ ansehen; danach „sudo systemctl restart familienwoelkchen-tor“."
	case err != nil:
		p.Status, p.Text = NichtPruefbar, "Der DNS-Filter antwortet nicht; der Tor-Pfad ließ sich nicht prüfen."
	case !st.Tor.Geprueft:
		p.Status, p.Text = Hinweis, "Der Tor-Client läuft; der Tor-Pfad wurde seit dem Start noch nicht geprüft."
		p.Schritt = "Den Selbsttest in einigen Minuten wiederholen."
	case !st.Tor.Erreichbar:
		p.Status, p.Text = Problem, "Der Tor-Client läuft, beantwortet aber keine Anfragen; Geräte im Tor-Modus erreichen das Internet nicht."
		p.Schritt = "Ausgehende Verbindungen des Servers prüfen; „sudo familienwoelkchen diagnose tor“ ansehen."
	default:
		p.Status, p.Text = OK, "Tor-Client und Tor-Pfad arbeiten; Geräte im Tor-Modus erreichen das Internet nur über Tor."
	}
	r.add(p)
}
