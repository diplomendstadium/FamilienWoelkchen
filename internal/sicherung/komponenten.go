package sicherung

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Adapter sichert und stellt eine Komponente wieder her. Jede Komponente
// bringt ihren eigenen Adapter mit: einen KleinAdapter, wenn ihr Bestand immer
// in den Arbeitsspeicher passt, sonst einen StromAdapter.
type Adapter interface {
	Name() string
	Titel() string
	Schema() int
	// Sichern liefert den Stand für eine kleine Sicherung.
	Sichern(ctx context.Context) ([]Datei, error)
}

// KleinAdapter ist ein Adapter ohne große Dateien.
type KleinAdapter interface {
	Adapter
	// Pruefen prüft die Dateien vollständig, ohne etwas zu ändern.
	Pruefen(k Komponente, dateien map[string][]byte) error
	Wiederherstellen(ctx context.Context, dateien map[string][]byte) error
}

// Einspielen ersetzt den Bestand einer Komponente durch den gelesenen Inhalt.
func Einspielen(ctx context.Context, a Adapter, dateien map[string][]byte) error {
	switch x := a.(type) {
	case StromAdapter:
		return x.WiederherstellenBereit(ctx, dateien)
	case KleinAdapter:
		return x.Wiederherstellen(ctx, dateien)
	}
	return fmt.Errorf("Komponente %q lässt sich nicht wiederherstellen", a.Name())
}

// NieGesichert ist die Komponente, die auch das Vollbackup nie enthält
// (SPEC.md 17.1); die Einzelheiten stehen in Ausschluesse.
const NieGesichert = "Tor-Freigaben"

// Einstellungsschlüssel: letzte bestandene Prüfung eines Archivs auf diesem
// Server (restore --pruefen) als Geprueft.
const SchluesselGeprueft = "sicherung.zuletzt_geprueft"

// Geprueft hält fest, wann welches Archiv zuletzt vollständig lesbar war.
type Geprueft struct {
	Zeit     int64  `json:"zeit"`
	Erstellt string `json:"erstellt"`
	Art      string `json:"art"`
}

// Ausschluesse stehen in jedem Manifest (SPEC.md 17.1, 17.5).
var Ausschluesse = []string{
	"Zugangsdaten der Verwaltungszugänge admin, mail, vpn, tor und gps (werden nie gesichert; nach einer Wiederherstellung gelten die der neuen Installation)",
	"Sitzungen, Anmeldegrenzen und Wiederherstellungscodes",
	"Ereignisse, Metriken, Aufträge und Benachrichtigungsstand",
	"Release-Schlüssel und Freigabestand (werden nie aus einer Sicherung übernommen)",
	"Empfängerschlüssel der Sicherung",
	"VPN: private Schlüssel der Geräte (kennt der Server nie)",
	"DNS-Filter: heruntergeladene Filterlisten (werden nach einer Wiederherstellung neu geladen)",
	"Mail: Warteschlange, Sitzungen und Versandzähler des Tages; der Port-25-Nachweis gilt nur auf einem Server mit derselben IPv4 weiter",
	"Tor-Freigaben: Freigaben, verschlüsselte Dateien, Onion-Schlüssel und der Zugang unter tor. (werden bewusst nie gesichert; nach einer Wiederherstellung beginnen sie leer)",
	"GPS: Standorte der letzten 24 Stunden (die Handys melden sich nach einer Wiederherstellung von selbst wieder)",
}

// SchluesselNextcloud ist die Auswahl „Nextcloud in kleine Sicherungen
// aufnehmen“ (an/aus, Standard an; SPEC.md 17.1).
const SchluesselNextcloud = "sicherung.nextcloud"

// SchluesselMail ist die Auswahl „Mail in kleine Sicherungen aufnehmen“
// (an/aus, Standard an; SPEC.md 17.3, V-S8-2).
const SchluesselMail = "sicherung.mail"

// Ausschlüsse je nach Auswahl von Nextcloud und Mail (SPEC.md 17.1: sichtbar
// im Manifest).
const (
	AusschlussNextcloudAbgewaehlt = "Nextcloud (bewusst abgewählt): Konten, Freigaben, Notizen und Dateien sind nicht enthalten. Diese Sicherung ist keine Sicherung der Nextcloud."
	AusschlussNextcloudTeile      = "Nextcloud: Vorschaubilder, Uploadreste und Sitzungen (entstehen neu)"
	AusschlussMailAbgewaehlt      = "Mail (bewusst abgewählt): Domains, Postfächer mit allen Mails, Aliase, Zugänge und DKIM-Schlüssel sind nicht enthalten. Diese Sicherung ist keine Sicherung der Mail."
)

// AuswahlWert prüft einen Auswahlwert für Nextcloud oder Mail: "an", "aus"
// oder leer (unverändert lassen).
func AuswahlWert(v string) bool { return v == "" || v == "an" || v == "aus" }

// Betrieb sichert die Betriebseinstellungen der Adminoberfläche.
type Betrieb struct {
	DB  *sql.DB
	Now func() time.Time
	// NachImpressum schreibt nach einer Wiederherstellung die Seite
	// /impressum/ neu (SPEC.md 10.1); nil lässt sie unverändert.
	NachImpressum func(text string) error
	// NachAbkuerzungen stößt nach einer Wiederherstellung die Prüfung der
	// Domain-Abkürzungen an (SPEC.md 6.2); nil lässt sie unverändert.
	NachAbkuerzungen func() error
	// NachErscheinungsbild setzt nach einer Wiederherstellung das gespeicherte
	// Erscheinungsbild um (SPEC.md 10.1); nil lässt es unverändert.
	NachErscheinungsbild func() error
	// ProxySchluessel ist die Datei mit dem Schlüssel des Podcast-Proxys. Er
	// steht in lokal gespeicherten AudioTeppich-Dateien der Nutzer (SPEC.md
	// 10.1); leer: nicht sichern.
	ProxySchluessel string
	// NachProxySchluessel übernimmt einen wiederhergestellten Schlüssel.
	NachProxySchluessel func() error
}

func (Betrieb) Name() string { return "betrieb" }
func (Betrieb) Titel() string {
	return "Betriebseinstellungen (Erscheinungsbild, Updates, Wartung, Benachrichtigungen, Sicherung, Impressum, Domain-Abkürzungen)"
}
func (Betrieb) Schema() int { return 1 }

// einstellungRe sind die sicherbaren Einstellungen: keine Geheimnisse,
// keine Zugangsdaten, keine Zustände.
var einstellungRe = regexp.MustCompile(`^(benachrichtigung\.art\.[a-z]{1,16}|u1\.verzoegerung_tage|wartung\.uhrzeit|luecke\.aktiv|sicherung\.erinnerung_tage|sicherung\.nextcloud|sicherung\.mail|erscheinungsbild)$`)
var wertRe = regexp.MustCompile(`^[a-z0-9:]{1,8}$`)

// proxySchluesselRe ist der Inhalt der Schlüsseldatei des Podcast-Proxys.
var proxySchluesselRe = regexp.MustCompile(`^FW_PROXY_SCHLUESSEL=[0-9a-f]{64}\n$`)

// sProxySchluessel ist sein Name im Archiv.
const sProxySchluessel = "podcast-proxy.env"

func (b Betrieb) Sichern(ctx context.Context) ([]Datei, error) {
	rows, err := b.DB.QueryContext(ctx, `SELECT key, value FROM setting ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if einstellungRe.MatchString(k) && wertRe.MatchString(v) {
			out[k] = v
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	j, _ := json.MarshalIndent(out, "", " ")
	ds := []Datei{{Name: "einstellungen.json", Daten: j}}
	if t := betriebdb.Einstellung(ctx, b.DB, impressum.Schluessel, ""); t != "" {
		ds = append(ds, Datei{Name: "impressum.txt", Daten: []byte(t)})
	}
	if l := abkuerzung.Laden(betriebdb.Einstellung(ctx, b.DB, abkuerzung.Schluessel, "")); len(l) > 0 {
		ds = append(ds, Datei{Name: "abkuerzungen.json", Daten: []byte(abkuerzung.Text(l))})
	}
	if b.ProxySchluessel != "" {
		k, err := os.ReadFile(b.ProxySchluessel)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if proxySchluesselRe.Match(k) {
			ds = append(ds, Datei{Name: sProxySchluessel, Daten: k})
		}
	}
	return ds, nil
}

// lese prüft einstellungen.json und die optionalen Dateien impressum.txt,
// abkuerzungen.json und sProxySchluessel; Impressumtext und Abkürzungen stehen unter ihren
// Schlüsseln im Ergebnis.
func (b Betrieb) lese(dateien map[string][]byte) (map[string]string, error) {
	j, ok := dateien["einstellungen.json"]
	t, mitImpressum := dateien["impressum.txt"]
	ab, mitAbkuerzungen := dateien["abkuerzungen.json"]
	want := 1
	if mitImpressum {
		want++
	}
	if mitAbkuerzungen {
		want++
	}
	if k, da := dateien[sProxySchluessel]; da {
		want++
		if !proxySchluesselRe.Match(k) {
			return nil, fmt.Errorf("%w (Schlüssel des Podcast-Proxys)", ErrInhalt)
		}
	}
	if !ok || len(dateien) != want {
		return nil, ErrInhalt
	}
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		return nil, ErrFormat
	}
	for k, v := range m {
		if !einstellungRe.MatchString(k) || !wertRe.MatchString(v) {
			return nil, fmt.Errorf("%w (Einstellung %q)", ErrInhalt, k)
		}
	}
	if mitImpressum {
		text, err := impressum.Pruefen(string(t))
		if err != nil || text == "" {
			return nil, fmt.Errorf("%w (Impressum)", ErrInhalt)
		}
		if m == nil {
			m = map[string]string{}
		}
		m[impressum.Schluessel] = text
	}
	if mitAbkuerzungen {
		var l []abkuerzung.Eintrag
		if err := json.Unmarshal(ab, &l); err != nil || abkuerzung.Pruefen(l) != nil {
			return nil, fmt.Errorf("%w (Domain-Abkürzungen)", ErrInhalt)
		}
		if m == nil {
			m = map[string]string{}
		}
		m[abkuerzung.Schluessel] = abkuerzung.Text(l)
	}
	return m, nil
}

func (b Betrieb) Pruefen(k Komponente, dateien map[string][]byte) error {
	if k.Schema != b.Schema() {
		return ErrVersion
	}
	_, err := b.lese(dateien)
	return err
}

func (b Betrieb) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	m, err := b.lese(dateien)
	if err != nil {
		return err
	}
	now := time.Now()
	if b.Now != nil {
		now = b.Now()
	}
	for k, v := range m {
		if err := betriebdb.SetzeEinstellung(ctx, b.DB, k, v, now); err != nil {
			return err
		}
	}
	if t, ok := m[impressum.Schluessel]; ok && b.NachImpressum != nil {
		if err := b.NachImpressum(t); err != nil {
			return err
		}
	}
	if _, ok := m[abkuerzung.Schluessel]; ok && b.NachAbkuerzungen != nil {
		if err := b.NachAbkuerzungen(); err != nil {
			return err
		}
	}
	if _, ok := m[erscheinungsbild.Schluessel]; ok && b.NachErscheinungsbild != nil {
		if err := b.NachErscheinungsbild(); err != nil {
			return err
		}
	}
	if k, ok := dateien[sProxySchluessel]; ok && b.ProxySchluessel != "" {
		return b.proxySchluesselSetzen(k)
	}
	return nil
}

func (b Betrieb) proxySchluesselSetzen(k []byte) error {
	if _, err := sysx.WriteFileAtomic(b.ProxySchluessel, k, 0o600, os.Geteuid(), os.Getegid()); err != nil {
		return err
	}
	if b.NachProxySchluessel != nil {
		return b.NachProxySchluessel()
	}
	return nil
}

// RueckwegAnlegen merkt sich die Einstellungen, die eine Sicherung ändern kann.
func (b Betrieb) RueckwegAnlegen(ctx context.Context, dir string) error {
	rows, err := b.DB.QueryContext(ctx, `SELECT key, value FROM setting`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		if b.sicherbar(k) {
			m[k] = v
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	j, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err = sysx.WriteFileAtomic(filepath.Join(dir, "einstellungen.json"), j, 0o600, os.Geteuid(), os.Getegid()); err != nil {
		return err
	}
	if b.ProxySchluessel == "" {
		return nil
	}
	return DateienSichern(dir, b.ProxySchluessel)
}

func (Betrieb) sicherbar(k string) bool {
	return einstellungRe.MatchString(k) || k == impressum.Schluessel || k == abkuerzung.Schluessel
}

// Zuruecknehmen setzt sie zurück; inzwischen neue werden entfernt.
func (b Betrieb) Zuruecknehmen(ctx context.Context, dir string) error {
	j, err := os.ReadFile(filepath.Join(dir, "einstellungen.json"))
	if err != nil {
		return err
	}
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		return err
	}
	rows, err := b.DB.QueryContext(ctx, `SELECT key FROM setting`)
	if err != nil {
		return err
	}
	var weg []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		if _, da := m[k]; !da && b.sicherbar(k) {
			weg = append(weg, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range weg {
		if _, err := b.DB.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, k); err != nil {
			return err
		}
	}
	now := time.Now()
	if b.Now != nil {
		now = b.Now()
	}
	for k, v := range m {
		if err := betriebdb.SetzeEinstellung(ctx, b.DB, k, v, now); err != nil {
			return err
		}
	}
	if b.NachImpressum != nil {
		if err := b.NachImpressum(m[impressum.Schluessel]); err != nil {
			return err
		}
	}
	if b.NachAbkuerzungen != nil {
		if err := b.NachAbkuerzungen(); err != nil {
			return err
		}
	}
	if b.NachErscheinungsbild != nil {
		if err := b.NachErscheinungsbild(); err != nil {
			return err
		}
	}
	// Ohne dateien.json stammt der Rückweg von einer Version vor v2.9.
	if _, err := os.Stat(filepath.Join(dir, "dateien.json")); err != nil {
		return nil
	}
	if err := DateienZurueck(dir); err != nil {
		return err
	}
	if b.NachProxySchluessel != nil {
		return b.NachProxySchluessel()
	}
	return nil
}

func (Betrieb) Freigeben(context.Context) error { return nil }
func (Betrieb) RueckwegEntfernen() error        { return nil }

// ErrKeinEmpfaenger meldet, dass noch kein Empfängerschlüssel hinterlegt ist.
var ErrKeinEmpfaenger = errors.New("SICHERUNG_KEIN_EMPFAENGER: kein Empfängerschlüssel hinterlegt")
