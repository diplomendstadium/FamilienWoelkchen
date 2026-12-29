package selbsttest

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/krypto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// gruppe merkt den ausgehandelten Schlüsseltausch eines Ports; ein klassisches
// Ergebnis überschreibt nie ein anderes unbemerkt: Es gewinnt.
func (r *runner) gruppe(port string, id tls.CurveID) {
	if r.kurven == nil {
		r.kurven = map[string]tls.CurveID{}
	}
	if alt, da := r.kurven[port]; da && !krypto.Hybrid(alt) {
		return
	}
	r.kurven[port] = id
}

// quanten prüft, ob die Dienste wirklich Post-Quanten-Verfahren aushandeln
// (SPEC.md 6.3). Die Werte stammen aus den Verbindungen der übrigen Prüfungen.
func (r *runner) quanten(ctx context.Context, db *sql.DB) {
	if xmpp.Aktiv() {
		r.fp.Herzschlag()
		addr, err := netip.ParseAddr(r.st.Inputs.IPv4)
		pool, perr := preflight.CertPool()
		if err == nil && perr == nil {
			d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{
				ServerName: xmpp.Namen(r.st.Inputs.Domain)[0], RootCAs: pool, MinVersion: tls.VersionTLS12, NextProtos: []string{"xmpp-client"}}}
			if c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, 5223).String()); err == nil {
				r.gruppe("5223", c.(*tls.Conn).ConnectionState().CurveID)
				c.Close()
			}
		}
	}
	empf := ""
	if db != nil {
		empf = betriebdb.Einstellung(ctx, db, "sicherung.empfaenger", "")
	}
	r.add(bewerteQuanten(r.kurven, r.sshKex, r.ohnePSK, empf))
}

// bewerteQuanten: Ein Dienst ohne Post-Quanten-Verfahren ist ein Problem des
// Servers; alte Geräte und Schlüssel sind ein Hinweis, denn sie funktionieren
// weiter und nur der Betreiber kann sie ersetzen.
func bewerteQuanten(kurven map[string]tls.CurveID, sshKex string, ohnePSK int, empfaenger string) Pruefung {
	p := Pruefung{Bereich: "Verschlüsselung", Titel: "Schutz vor Quantencomputern", Status: OK}
	var gut, klassisch []string
	for port, id := range kurven {
		if krypto.Hybrid(id) {
			gut = append(gut, port)
		} else {
			klassisch = append(klassisch, port)
		}
	}
	nachZahl := func(a, b string) int {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x - y
	}
	slices.SortFunc(gut, nachZahl)
	slices.SortFunc(klassisch, nachZahl)
	if sshKex != "" {
		if krypto.SSHHybrid(sshKex) {
			gut = append(gut, "SSH")
		} else {
			klassisch = append(klassisch, "SSH")
		}
	}
	if len(gut)+len(klassisch) == 0 {
		p.Status, p.Text = NichtPruefbar, "Kein Dienst war für die Messung erreichbar."
		p.Schritt = "Die Hinweise zu HTTPS und Mail oben beheben und den Selbsttest wiederholen."
		return p
	}
	var text, schritte []string
	if len(gut) > 0 {
		text = append(text, "Schlüsseltausch mit ML-KEM ausgehandelt auf: "+strings.Join(gut, ", ")+".")
	}
	if len(klassisch) > 0 {
		p.Status = Problem
		text = append(text, "Nur klassisch verschlüsselt: "+strings.Join(klassisch, ", ")+".")
		schritte = append(schritte, "„sudo familienwoelkchen install“ erneut ausführen; es schreibt die Vorgaben der Dienste neu.")
	}
	if empfaenger != "" && !sicherung.Quantensicher(empfaenger) {
		p.Status = schlechter(p.Status, Hinweis)
		text = append(text, "Der Sicherungsschlüssel stammt aus der Zeit vor v2.10 und ist klassisch.")
		schritte = append(schritte, "Einen neuen Sicherungsschlüssel erzeugen: „sudo familienwoelkchen sicherungsschluessel neu“. Den alten für vorhandene Archive aufheben.")
	}
	if ohnePSK > 0 {
		p.Status = schlechter(p.Status, Hinweis)
		text = append(text, fmt.Sprintf("VPN-Geräte ohne Zusatzschlüssel: %d. Sie funktionieren unverändert weiter.", ohnePSK))
		schritte = append(schritte, "Bei Gelegenheit diese Geräte in der VPN-Verwaltung neu einrichten und den alten Eintrag löschen.")
	}
	p.Text, p.Schritt = strings.Join(text, " "), strings.Join(schritte, " ")
	return p
}
