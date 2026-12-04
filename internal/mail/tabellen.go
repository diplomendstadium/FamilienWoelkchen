package mail

import (
	"context"
	"crypto"
	"strings"
	"sync/atomic"
	"time"
)

// Postfix-Tabellen des Maildienstes (SPEC.md 15.1, 15.2). Sie werden aus
// einer Momentaufnahme des Mailbestands beantwortet, nie direkt aus der
// Datenbank: Eine Änderung in der Oberfläche ersetzt die Momentaufnahme
// atomar, Postfix-Abfragen warten nie auf SQLite.
//
//	domains      virtual_mailbox_domains: mail.HAUPTDOMAIN und nachgewiesene Domains
//	aliase       virtual_alias_maps: Alias → Sammelpostfach, gesperrt → Verwerfen
//	postfaecher  virtual_mailbox_maps: Anmeldenamen aller Postfächer
//	extern       check_recipient_access nur auf Port 25: Annahme nach Status
//
// Gesperrte Aliase zeigen auf VerworfenAdresse; transport_maps stellt deren
// Domain an discard zu. Postfix entfernt so nur diesen Empfänger, nicht die
// ganze Nachricht.

// DomainSicht ist der für Postfix relevante Zustand einer Domain.
type DomainSicht struct {
	Annahme  bool
	Catchall bool
	// Aktiv: DNS-Prüfung bestanden (Port 25 steht in Sicht.Port25).
	DNSOK bool
}

// AliasSicht ist der für Postfix relevante Zustand eines Alias.
type AliasSicht struct {
	Gesperrt bool
	Postfach bool
	// Sperre: Testadresse, ab diesem Zeitpunkt (Unix) wie gesperrt.
	Sperre int64
}

// PostfachSicht ist der für Postfix und Milter relevante Zustand eines
// Postfachs.
type PostfachSicht struct {
	ID    int64
	Art   string
	Alias string // Adresse des Alias (nur Alias-Postfach)
	// Grenze ist die Versandgrenze je Kalendertag.
	Grenze int64
	// Standard ist die Adresse des Standardabsenders (nur Sammelpostfach).
	Standard string
	// Sperre: Testadresse, ab diesem Zeitpunkt (Unix) weder Anmeldung noch
	// Versand noch Zustellung.
	Sperre int64
}

// DKIMSicht ist der Signaturschlüssel einer Domain.
type DKIMSicht struct {
	Selektor string
	Signer   crypto.Signer
}

// Sicht ist eine unveränderliche Momentaufnahme.
type Sicht struct {
	Intern      string
	Sammel      string
	Domains     map[string]DomainSicht
	Aliase      map[string]AliasSicht // lokalteil@domain
	Postfaecher map[string]PostfachSicht
	DKIM        map[string]DKIMSicht
	// Pruefadresse ist die gültige Adresse für den eingehenden
	// Port-25-Nachweis (leer ohne), gültig bis PruefBis.
	Pruefadresse string
	PruefBis     int64
	Jetzt        func() time.Time
	// Port25 ist der Nachweis in beide Richtungen (P4); ohne ihn werden
	// eingehende Mails an Aliase vorübergehend abgelehnt.
	Port25 bool
	// Pruefung: wiederhergestellter Bestand noch nicht freigegeben; keine
	// Annahme von außen, kein Versand (SPEC.md 17.5).
	Pruefung bool
}

// SichtLaden baut die Momentaufnahme aus dem Bestand.
func (s *Store) SichtLaden(ctx context.Context) (*Sicht, error) {
	v := &Sicht{Intern: s.Intern(), Sammel: s.SammelLogin(), Domains: map[string]DomainSicht{},
		Aliase: map[string]AliasSicht{}, Postfaecher: map[string]PostfachSicht{}, DKIM: map[string]DKIMSicht{},
		Port25: s.Einstellung(ctx, EinstellungPort25, "") == "ja", Jetzt: s.Now, Pruefung: s.Pruefung(ctx) != nil}
	v.Pruefadresse, v.PruefBis = s.pruefadresse(ctx)
	ds, err := s.Domains(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.Verifiziert {
			v.Domains[d.Name] = DomainSicht{Annahme: d.Annahme, Catchall: d.Catchall, DNSOK: d.DNSOK}
			if k, err := dkimSchluessel(d.DKIMSchluessel); err == nil {
				v.DKIM[d.Name] = DKIMSicht{Selektor: d.Selektor, Signer: k}
			}
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.localpart || '@' || d.name, a.blocked, a.mailbox_id IS NOT NULL, coalesce(t.sperre, 0)
		FROM alias a JOIN domain d ON d.id = a.domain_id LEFT JOIN testblock t ON t.id = a.block_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var a AliasSicht
		if err := rows.Scan(&k, &a.Gesperrt, &a.Postfach, &a.Sperre); err != nil {
			return nil, err
		}
		v.Aliase[k] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ps, err := s.Postfaecher(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		x := PostfachSicht{ID: p.ID, Art: p.Art, Grenze: p.Versandgrenze, Sperre: p.Sperre}
		if p.Art != "sammel" {
			x.Alias = p.Login
		} else if p.StandardAbsender != 0 {
			if a, err := s.AliasNach(ctx, p.StandardAbsender); err == nil && !a.Gesperrt && a.PostfachID == 0 {
				x.Standard = a.Adresse()
			}
		}
		v.Postfaecher[p.Login] = x
	}
	return v, nil
}

// EinstellungPort25 hält den Port-25-Nachweis („ja“, sonst offen).
const EinstellungPort25 = "port25_nachweis"

// adresse trennt einen Postfix-Schlüssel lokalteil@domain. Schlüssel ohne
// Lokalteil (@domain) oder ohne @ fragt Postfix nur ergänzend ab.
func adresse(k string) (lokal, domain string, ok bool) {
	k = strings.ToLower(k)
	i := strings.LastIndexByte(k, '@')
	if i <= 0 || i == len(k)-1 {
		return "", "", false
	}
	return k[:i], k[i+1:], true
}

// Domain beantwortet virtual_mailbox_domains.
func (v *Sicht) Domain(k string) Antwort {
	k = strings.ToLower(k)
	if _, ok := v.Domains[k]; ok || k == v.Intern {
		return Gefunden(k)
	}
	return NichtGefunden()
}

// Alias beantwortet virtual_alias_maps.
func (v *Sicht) Alias(k string) Antwort {
	lokal, domain, ok := adresse(k)
	if !ok {
		return NichtGefunden()
	}
	if v.PruefGueltig(lokal + "@" + domain) {
		// Inhalt wird verworfen; gespeichert wird nur das Ergebnis.
		return Gefunden(VerworfenAdresse)
	}
	d, ok := v.Domains[domain]
	if !ok {
		// mail.HAUPTDOMAIN ist keine Aliasdomain; das Sammelpostfach steht
		// in postfaecher.
		return NichtGefunden()
	}
	if Reserviert[lokal] {
		return Gefunden(v.Sammel)
	}
	if a, ok := v.Aliase[lokal+"@"+domain]; ok {
		switch {
		case a.Gesperrt, v.abgelaufen(a.Sperre):
			return Gefunden(VerworfenAdresse)
		case a.Postfach:
			return NichtGefunden()
		}
		return Gefunden(v.Sammel)
	}
	if d.Catchall {
		// Nur Lokalteile, die als Alias gespeichert werden könnten; andere
		// (Unicode, Anführungszeichen) bleiben unbekannt und werden abgelehnt.
		if _, err := NormLokalteil(lokal); err == nil {
			return Gefunden(v.Sammel)
		}
	}
	return NichtGefunden()
}

// Postfach beantwortet virtual_mailbox_maps.
func (v *Sicht) Postfach(k string) Antwort {
	k = strings.ToLower(k)
	if p, ok := v.Postfaecher[k]; ok && !v.abgelaufen(p.Sperre) {
		return Gefunden(k)
	}
	return NichtGefunden()
}

// abgelaufen meldet, ob eine Testadressen-Sperre begonnen hat (SPEC.md
// 15.7: ab 00:00 Uhr nach dem Ablaufdatum, nicht erst beim nächsten Laden).
func (v *Sicht) abgelaufen(sperre int64) bool {
	return sperre != 0 && v.jetzt().Unix() >= sperre
}

func (v *Sicht) jetzt() time.Time {
	if v.Jetzt != nil {
		return v.Jetzt()
	}
	return time.Now()
}

// SMTP-Antworten der Annahmeprüfung (ASCII, SMTP-Antworttext).
const (
	antwortNichtAktiv = "450 4.7.1 Diese Domain nimmt noch keine Mails an"
	antwortAbgelehnt  = "550 5.1.1 Diese Adresse nimmt keine Mails an"
	antwortIntern     = "550 5.1.1 Interne Adresse"
)

// PruefGueltig meldet, ob a die noch gültige Prüfadresse ist.
func (v *Sicht) PruefGueltig(a string) bool {
	if v.Pruefadresse == "" || a != v.Pruefadresse {
		return false
	}
	return v.jetzt().Unix() < v.PruefBis
}

// Extern beantwortet check_recipient_access auf Port 25. „DUNNO“ beendet
// die Suche nach Teilschlüsseln; die übrigen Prüfungen (reject_unlisted_
// recipient) entscheiden dann.
func (v *Sicht) Extern(k string) Antwort {
	lokal, domain, ok := adresse(k)
	if !ok {
		return NichtGefunden()
	}
	if domain == v.Intern {
		// Von außen nur die gültige Prüfadresse (SPEC.md 15.1).
		if v.PruefGueltig(lokal + "@" + domain) {
			return Gefunden("DUNNO")
		}
		return Gefunden(antwortIntern)
	}
	d, ok := v.Domains[domain]
	if !ok {
		return Gefunden("DUNNO")
	}
	if !d.DNSOK || !v.Port25 || v.Pruefung {
		return Gefunden(antwortNichtAktiv)
	}
	if !d.Annahme && !Reserviert[lokal] {
		return Gefunden(antwortAbgelehnt)
	}
	return Gefunden("DUNNO")
}

// Tabellen liefert die Socketmap-Tabellen über eine austauschbare Sicht.
func Tabellen(aktuell *atomic.Pointer[Sicht]) map[string]Tabelle {
	mit := func(f func(*Sicht, string) Antwort) Tabelle {
		return func(_ context.Context, k string) Antwort {
			v := aktuell.Load()
			if v == nil {
				return Voruebergehend("Mailbestand noch nicht geladen")
			}
			return f(v, k)
		}
	}
	return map[string]Tabelle{
		MapDomains:     mit((*Sicht).Domain),
		MapAliase:      mit((*Sicht).Alias),
		MapPostfaecher: mit((*Sicht).Postfach),
		MapExtern:      mit((*Sicht).Extern),
	}
}
