package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// PlattenReserve bleibt beim Prüfen der Kontingente frei: Reserve des
// Festplattenschutzes und Budgets für Freigaben, Datenbanken und
// Warteschlange (SPEC.md 20.1, internal/bedarf).
var PlattenReserve = int64(bedarf.MailReserve())

// Takte des Maildienstes.
const (
	// SichtTakt lädt die Momentaufnahme auch ohne Änderung neu.
	SichtTakt = time.Minute
	// DNSTakt prüft die DNS-Einträge aller Domains (SPEC.md 15.1).
	DNSTakt       = 6 * time.Hour
	MinKontingent = 10_000_000 // 10 MB
	MaxKontingent = 1_000_000_000_000
	MaxVersand    = 1000
)

// Konfig schreibt der Installer (KonfigPfad).
type Konfig struct {
	Domain string `json:"domain"`
	IPv4   string `json:"ipv4"`
	IPv6   string `json:"ipv6,omitempty"`
	// TunnelNetze sind die Netze der eigenen VPN-Geräte (Anmeldeschutz).
	TunnelNetze []string `json:"tunnel_netze,omitempty"`
}

// Broker ruft eine Operation des Brokers auf (aus: Zielwert oder nil).
type Broker func(ctx context.Context, op string, args, aus any) error

// Dienst ist der laufende Maildienst.
type Dienst struct {
	K      Konfig
	S      *Store
	DNS    DNSAbfrage
	Broker Broker
	// Dovecot-Dateien (für Tests änderbar).
	ZugangPfad, PostfachPfad string
	// Frei liefert den freien Platz für Postfächer (statfs).
	Frei func() (int64, error)
	// PlatteKritisch meldet D4: keine neuen Aliase, Postfächer oder Domains.
	PlatteKritisch func() bool
	// PlatteEng meldet D3 oder schlechter: keine neuen Mails.
	PlatteEng func() bool
	// Gruss ist der Verbindungstest des Port-25-Nachweises.
	Gruss SMTPGruss
	// LMTP ist Dovecots Socket für Benachrichtigungen (Tests ersetzen ihn).
	LMTP string
	Logf func(format string, args ...any)

	schreiben sync.Mutex
	sicht     atomic.Pointer[Sicht]
	voll      atomic.Bool // Warteschlangenbudget erschöpft
	schlange  atomic.Pointer[Warteschlange]
	meld      melder
	// loeschen ordnet Löschläufe der Testadressen-Blöcke nacheinander;
	// hintergrund zählt nebenläufige Läufe.
	loeschen    sync.Mutex
	hintergrund sync.WaitGroup
	// zugaenge hält Prüfung und Vermerk eines neuen Zugangs zusammen, damit
	// gleichzeitige Anfragen MaxNeueZugaenge nicht überschreiten.
	zugaenge sync.Mutex
	// ac ist der zuletzt beim Broker eingetragene Stand der
	// Autoconfig-Namen (acBekannt: seit dem Start gelungen).
	acMu      sync.Mutex
	ac        []string
	acBekannt bool
}

func (d *Dienst) standard() {
	if d.Logf == nil {
		d.Logf = log.Printf
	}
	if d.ZugangPfad == "" {
		d.ZugangPfad = ZugangDatei
	}
	if d.PostfachPfad == "" {
		d.PostfachPfad = PostfachDatei
	}
	if d.Gruss == nil {
		d.Gruss = SMTPBegruessung
	}
	if d.PlatteKritisch == nil {
		d.PlatteKritisch = func() bool { return false }
	}
	if d.PlatteEng == nil {
		d.PlatteEng = func() bool { return false }
	}
	if d.Frei == nil {
		d.Frei = func() (int64, error) {
			var st syscall.Statfs_t
			if err := syscall.Statfs(PostfachDir, &st); err != nil {
				return 0, err
			}
			return int64(st.Bavail) * st.Bsize, nil
		}
	}
}

// Vorbereiten richtet den Bestand ein und veröffentlicht die erste Sicht.
func (d *Dienst) Vorbereiten(ctx context.Context) error {
	d.standard()
	if err := d.S.Einrichten(ctx); err != nil {
		return err
	}
	if err := d.S.LernAliaseEinrichten(ctx); err != nil {
		return err
	}
	return d.Aktualisieren(ctx)
}

// Aktualisieren schreibt die Dovecot-Dateien und ersetzt die Sicht.
func (d *Dienst) Aktualisieren(ctx context.Context) error {
	if err := d.aktualisieren(ctx); err != nil {
		return err
	}
	d.AutoconfigAbgleichen(ctx)
	return nil
}

func (d *Dienst) aktualisieren(ctx context.Context) error {
	d.schreiben.Lock()
	defer d.schreiben.Unlock()
	ps, err := d.S.Postfaecher(ctx)
	if err != nil {
		return err
	}
	// Abgelaufene Testadressen melden sich nicht mehr an (SPEC.md 15.7).
	jetzt := d.S.jetzt()
	for i := range ps {
		if ps[i].Gesperrt(jetzt) {
			ps[i].Pruefwert = ""
		}
	}
	z, p, err := DovecotDateien(ps)
	if err != nil {
		return err
	}
	// Erst die Postfächer (userdb), dann die Zugänge: Ein neues Postfach
	// ist zustellbar, bevor es sich anmelden kann.
	if err := DateiErsetzen(d.PostfachPfad, p); err != nil {
		return fmt.Errorf("Postfachdatei: %w", err)
	}
	if err := DateiErsetzen(d.ZugangPfad, z); err != nil {
		return fmt.Errorf("Zugangsdatei: %w", err)
	}
	v, err := d.S.SichtLaden(ctx)
	if err != nil {
		return err
	}
	d.sicht.Store(v)
	return nil
}

// Tabellen liefert die Postfix-Tabellen über die aktuelle Sicht.
func (d *Dienst) Tabellen() map[string]Tabelle { return Tabellen(&d.sicht) }

// Sicht liefert die aktuelle Momentaufnahme (nil vor dem ersten Laden).
func (d *Dienst) Sicht() *Sicht { return d.sicht.Load() }

// Kontingent liefert die Kontingentprüfung beim RCPT über die aktuelle
// Sicht (SPEC.md 15.2).
func (d *Dienst) Kontingent(frage func(context.Context, string, int64) (string, error)) *KontingentPruefung {
	return &KontingentPruefung{Sicht: d.sicht.Load, Frage: frage, Logf: d.Logf}
}

// Milter liefert die gemeinsame Umgebung beider Milter. Neu angelegte
// Aliase laden die Sicht sofort neu, damit Postfix sie kennt.
func (d *Dienst) Milter() *MilterUmgebung {
	return &MilterUmgebung{S: d.S, Sicht: d.sicht.Load, DNS: d.DNS, Host: Hostname(d.K.Domain), Logf: d.Logf,
		EigeneIPs: []string{d.K.IPv4, d.K.IPv6},
		Melden:    d.melden,
		Voll:      d.voll.Load,
		PlatteEng: d.PlatteEng,
		Eingang: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := d.EingehendBelegt(ctx); err != nil {
				d.Logf("Port-25-Nachweis nicht gespeichert: %v", err)
			}
		},
		Neu: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if v, err := d.S.SichtLaden(ctx); err == nil {
				d.sicht.Store(v)
			}
		}}
}

// Laufen hält Sicht und DNS-Prüfung aktuell, bis ctx endet.
func (d *Dienst) Laufen(ctx context.Context) {
	sicht := time.NewTicker(SichtTakt)
	defer sicht.Stop()
	// Erste DNS-Prüfung kurz nach dem Start, dann alle sechs Stunden.
	dnsT := time.NewTimer(time.Minute)
	defer dnsT.Stop()
	// Abgelaufene Zuordnungen und alte Versandzähler stündlich entfernen.
	bereinigen := time.NewTicker(time.Hour)
	defer bereinigen.Stop()
	schlange := time.NewTicker(WarteschlangeTakt)
	defer schlange.Stop()
	// Kontingente und Postfachwarnungen kurz nach dem Start, dann stündlich;
	// so verschiebt ein Neustart des Maildienstes die Prüfung nicht.
	kontingent := time.NewTimer(KontingentStart)
	defer kontingent.Stop()
	// Port 25 ausgehend: kurz nach dem Start, dann täglich (SPEC.md 15.1).
	port25 := time.NewTimer(2 * time.Minute)
	defer port25.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sicht.C:
			if err := d.Aktualisieren(ctx); err != nil {
				d.Logf("Mailbestand nicht geladen: %v", err)
			}
			d.TestbloeckePruefen(ctx)
		case <-dnsT.C:
			d.AllePruefen(ctx)
			dnsT.Reset(DNSTakt)
		case <-port25.C:
			if _, err := d.AusgehendPruefen(ctx); err != nil {
				d.Logf("Port-25-Prüfung: %v", err)
			}
			port25.Reset(Port25Takt)
		case <-schlange.C:
			d.WarteschlangePruefen(ctx)
		case <-kontingent.C:
			d.KontingentePruefen(ctx)
			kontingent.Reset(KontingentTakt)
		case <-bereinigen.C:
			if err := d.S.Bereinigen(ctx); err != nil {
				d.Logf("Bereinigen: %v", err)
			}
		}
	}
}

// AllePruefen prüft die DNS-Einträge aller Domains.
func (d *Dienst) AllePruefen(ctx context.Context) {
	ds, err := d.S.Domains(ctx)
	if err != nil {
		d.Logf("DNS-Prüfung: %v", err)
		return
	}
	for _, x := range ds {
		if _, err := d.DomainPruefen(ctx, x); err != nil {
			d.Logf("DNS-Prüfung %s: %v", x.Name, err)
		}
	}
	if err := d.Aktualisieren(ctx); err != nil {
		d.Logf("Mailbestand nicht geladen: %v", err)
	}
}

// CacheLeeren entfernt vor einer angeforderten Prüfung die Einträge der
// Domain aus dem lokalen Resolver (SPEC.md 15.1), damit gerade geänderte
// Einträge sofort sichtbar sind. Misslingt das, läuft die Prüfung trotzdem;
// sie sieht dann höchstens einen älteren Stand.
func (d *Dienst) CacheLeeren(ctx context.Context, name string) {
	if d.Broker == nil {
		return
	}
	if err := d.Broker(ctx, "dns.cache_leeren", map[string]string{"domain": name}, nil); err != nil {
		d.Logf("DNS-Cache für %s nicht geleert: %v", name, err)
	}
}

// DomainPruefen prüft eine Domain und speichert das Ergebnis. Bei
// vorübergehendem DNS-Fehler bleibt der bisherige Annahmestatus.
func (d *Dienst) DomainPruefen(ctx context.Context, x Domain) (DNSErgebnis, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	p := &DNSPruefer{DNS: d.DNS, Haupt: d.K.Domain, IPv4: d.K.IPv4, IPv6: d.K.IPv6}
	e := p.Pruefen(ctx, x)
	ok := e.OK
	if e.Unvollstaendig {
		ok = x.DNSOK
		// Autoconfig bleibt ebenso, bis eine Prüfung vollständig gelingt.
		e.Autoconfig = x.autoconfig()
	}
	b, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	return e, d.S.DNSSpeichern(ctx, x.ID, string(b), ok, e.Nachweis)
}

// --- Ansichten für die Mailoberfläche -------------------------------------

// Status einer Domain (SPEC.md 15.1).
const (
	StatusNachweis   = "nachweis_offen"
	StatusFremd      = "mx_fremd"
	StatusEinrichten = "einrichtung_offen"
	StatusPort25     = "port25_offen"
	StatusAus        = "annahme_aus"
	StatusAktiv      = "aktiv"
)

// DomainAnsicht ist eine Domain für die Oberfläche (ohne Schlüssel).
type DomainAnsicht struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Anzeige     string       `json:"anzeige"`
	Primaer     bool         `json:"primaer"`
	Annahme     bool         `json:"annahme"`
	Catchall    bool         `json:"catchall"`
	Verifiziert bool         `json:"verifiziert"`
	Status      string       `json:"status"`
	Angelegt    int64        `json:"angelegt"`
	DNSGeprueft int64        `json:"dns_geprueft"`
	DNS         *DNSErgebnis `json:"dns,omitempty"`
	Aliase      int          `json:"aliase"`
	Angenommen  int64        `json:"angenommen"`
	Versendet   int64        `json:"versendet"`
}

func (d *Dienst) domainAnsicht(x Domain, port25 bool) DomainAnsicht {
	a := DomainAnsicht{ID: x.ID, Name: x.Name, Anzeige: DomainAnzeige(x.Name), Primaer: x.Primaer, Annahme: x.Annahme,
		Catchall: x.Catchall, Verifiziert: x.Verifiziert, Angelegt: x.Angelegt, DNSGeprueft: x.DNSGeprueft, Aliase: x.Aliase}
	if x.DNSZustand != "" {
		var e DNSErgebnis
		if json.Unmarshal([]byte(x.DNSZustand), &e) == nil {
			e.HostFelderSetzen(x.Name)
			a.DNS = &e
		}
	}
	switch {
	case !x.Verifiziert:
		a.Status = StatusNachweis
	case a.DNS != nil && a.DNS.MXFremd:
		a.Status = StatusFremd
	case !x.DNSOK:
		a.Status = StatusEinrichten
	case !port25:
		a.Status = StatusPort25
	case !x.Annahme:
		a.Status = StatusAus
	default:
		a.Status = StatusAktiv
	}
	return a
}

// AliasAnsicht ist ein Alias für die Oberfläche.
type AliasAnsicht struct {
	ID         int64  `json:"id"`
	Adresse    string `json:"adresse"`
	Anzeige    string `json:"anzeige"`
	Herkunft   string `json:"herkunft"`
	Gesperrt   bool   `json:"gesperrt"`
	PostfachID int64  `json:"postfach_id"`
	Angelegt   int64  `json:"angelegt"`
	Letzte     int64  `json:"letzte"`
	LetzteEin  int64  `json:"letzte_ein"`
	Angenommen int64  `json:"angenommen"`
	Versendet  int64  `json:"versendet"`
	Loeschbar  bool   `json:"loeschbar"`
	// Lernspiele: Kontaktadresse der Lernspiele (1x1@, erdkundig@ der
	// Hauptdomain); die Mailverwaltung weist deutlich darauf hin.
	Lernspiele bool `json:"lernspiele"`
}

func aliasAnsicht(a Alias) AliasAnsicht {
	return AliasAnsicht{ID: a.ID, Adresse: a.Adresse(), Anzeige: a.Lokalteil + "@" + DomainAnzeige(a.Domain), Herkunft: a.Herkunft,
		Gesperrt: a.Gesperrt, PostfachID: a.PostfachID, Angelegt: a.Angelegt, Letzte: a.Letzte(), LetzteEin: a.LetzteEin,
		Angenommen: a.Angenommen, Versendet: a.Versendet,
		Loeschbar: a.Angenommen == 0 && a.Versendet == 0 && a.PostfachID == 0}
}

// PostfachAnsicht ist ein Postfach für die Oberfläche (ohne Prüfwert).
type PostfachAnsicht struct {
	ID            int64  `json:"id"`
	Art           string `json:"art"`
	Login         string `json:"login"`
	Anzeige       string `json:"anzeige"`
	HatZugang     bool   `json:"hat_zugang"`
	Kontingent    int64  `json:"kontingent"`
	Versandgrenze int64  `json:"versandgrenze"`
	VersandHeute  int64  `json:"versand_heute"`
	// VersandHeuteIntern zählt die Nachrichten nur an Adressen dieses Servers;
	// ihre Grenze ist InternFaktor-mal Versandgrenze.
	VersandHeuteIntern int64 `json:"versand_heute_intern"`
	StandardAbsender   int64 `json:"standard_absender"`
	AliasID            int64 `json:"alias_id"`
	Angelegt           int64 `json:"angelegt"`
	Belegt             int64 `json:"belegt"`
	Mails              int64 `json:"mails"`
	// BelegungBekannt: Messung über den Broker gelungen.
	BelegungBekannt bool `json:"belegung_bekannt"`
}

func postfachAnsicht(p Postfach) PostfachAnsicht {
	anz := p.Login
	if l, dom, err := TeileAdresse(p.Login); err == nil {
		anz = l + "@" + DomainAnzeige(dom)
	}
	return PostfachAnsicht{ID: p.ID, Art: p.Art, Login: p.Login, Anzeige: anz, HatZugang: p.Pruefwert != "",
		Kontingent: p.Kontingent, Versandgrenze: p.Versandgrenze, StandardAbsender: p.StandardAbsender,
		AliasID: p.AliasID, Angelegt: p.Angelegt}
}

// belegung misst die Postfächer über den Broker; ein Ausfall lässt die
// Werte unbekannt.
func (d *Dienst) belegung(ctx context.Context, ps []PostfachAnsicht) {
	for i := range ps {
		ps[i].VersandHeute, ps[i].VersandHeuteIntern = d.S.VersandHeute(ctx, ps[i].ID)
	}
	ids := make([]int64, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	var b map[string]struct {
		Bytes int64 `json:"bytes"`
		Mails int64 `json:"mails"`
	}
	if d.Broker == nil || d.Broker(ctx, "mail.belegung", map[string][]int64{"ids": ids}, &b) != nil {
		return
	}
	for i := range ps {
		if x, ok := b[strconv.FormatInt(ps[i].ID, 10)]; ok {
			ps[i].Belegt, ps[i].Mails, ps[i].BelegungBekannt = x.Bytes, x.Mails, true
		}
	}
}

// Uebersicht ist die Startseite der Mailoberfläche.
type Uebersicht struct {
	Host       string       `json:"host"`
	Haupt      string       `json:"haupt"`
	Port25     bool         `json:"port25"`
	Port25Info Port25Status `json:"port25_info"`
	// Pruefung ist der offene Prüfzustand nach einer Wiederherstellung.
	Pruefung    *Pruefzustand      `json:"pruefung,omitempty"`
	Domains     []DomainAnsicht    `json:"domains"`
	Postfaecher []PostfachAnsicht  `json:"postfaecher"`
	Bloecke     []TestblockAnsicht `json:"bloecke"`
	Kontingente int64              `json:"kontingente"`
	// Warteschlange fehlt, solange noch nicht gemessen wurde.
	Warteschlange *Warteschlange `json:"warteschlange,omitempty"`
	Frei          int64          `json:"frei"`
	PlatteD4      bool           `json:"platte_d4"`
	// Verlauf sind die Monatssummen der letzten 12 Monate (SPEC.md 15.4).
	Verlauf Verlauf `json:"verlauf"`
}

// Fehler für die Oberfläche.
// zugangFreigeben prüft vor jedem neu erzeugten Zugang eines bestehenden
// Postfachs die Grenze und meldet ihn (Befund F-05): Die Mailverwaltung darf
// Zugänge neu erzeugen und so Postfächer lesen; maild selbst begrenzt das und
// meldet jeden neuen Zugang vorher. Ohne Meldung kein Zugang.
func (d *Dienst) zugangFreigeben(ctx context.Context) error {
	n, aeltester, err := d.S.NeueZugaenge(ctx)
	if err != nil {
		return err
	}
	if n >= MaxNeueZugaenge {
		d.melden("MAIL_ZUGANG_GRENZE")
		return eingabe(fmt.Sprintf("In den letzten 24 Stunden wurden schon %d Zugänge neu erzeugt; das ist die Grenze des Mailservers. Der nächste ist ab %s möglich.",
			n, time.Unix(aeltester+ZugangFenster+60, 0).In(berlin).Format("02.01. 15:04 Uhr")))
	}
	if d.Broker != nil {
		if err := d.Broker(ctx, "ereignis.melden", map[string]string{"code": "MAIL_ZUGANG_NEU", "param": strconv.Itoa(n + 1)}, nil); err != nil {
			return eingabe("Der neue Zugang wird vorher als Sicherheitsereignis gemeldet, und diese Meldung ging gerade nicht durch. Bitte in einer Minute erneut versuchen.")
		}
	}
	return nil
}

// zugangErneuern prüft und meldet einen neuen Zugang und vermerkt ihn mit
// setzen, ohne dass eine zweite Anfrage dazwischenkommt.
func (d *Dienst) zugangErneuern(ctx context.Context, setzen func() error) error {
	d.zugaenge.Lock()
	defer d.zugaenge.Unlock()
	if err := d.zugangFreigeben(ctx); err != nil {
		return err
	}
	return setzen()
}

func eingabe(msg string) error { return lokalrpc.NeuerFehler("MAIL_EINGABE", msg) }

func fach(err error) error {
	var f *lokalrpc.Fehler
	switch {
	case err == nil:
		return nil
	case errors.As(err, &f):
		return err
	case errors.Is(err, ErrNichtGefunden):
		return lokalrpc.NeuerFehler("MAIL_UNBEKANNT", "Diesen Eintrag gibt es nicht (mehr).")
	case errors.Is(err, ErrDomain), errors.Is(err, ErrLokalteil), errors.Is(err, ErrDomainVorhanden), errors.Is(err, ErrAliasVorhanden),
		errors.Is(err, ErrReserviert), errors.Is(err, ErrAliasGrenze), errors.Is(err, errFach):
		return lokalrpc.NeuerFehler("MAIL_FACH", err.Error())
	}
	return err
}

// errFach markiert Fehlertexte des Bestands, die die Oberfläche zeigt.
var errFach = errors.New("")

type fachFehler struct{ msg string }

func (f fachFehler) Error() string        { return f.msg }
func (f fachFehler) Is(target error) bool { return target == errFach }

var erlaubt = []string{"fw-mail", "root"}

type idArg struct {
	ID int64 `json:"id"`
}

func liesID(raw json.RawMessage) (int64, error) {
	var a idArg
	if err := strictjson.Decode(raw, 128, &a); err != nil {
		return 0, err
	}
	if a.ID <= 0 {
		return 0, eingabe("Ungültige Auswahl.")
	}
	return a.ID, nil
}

func (d *Dienst) nichtD4() error {
	if d.PlatteKritisch() {
		return lokalrpc.NeuerFehler("MAIL_PLATTE", "Die Festplatte ist fast voll (Stufe D4); bis Platz frei ist, lassen sich keine Einträge anlegen.")
	}
	return nil
}

// kontingentPruefen prüft die Summe der Kontingente gegen den freien Platz
// (SPEC.md 15.2, 20.1): Was über die heutige Belegung hinaus zugesagt ist,
// muss mit Reserve auf die Platte passen.
func (d *Dienst) kontingentPruefen(ctx context.Context, ausser, neu int64) error {
	if neu < MinKontingent || neu > MaxKontingent {
		return eingabe("Das Kontingent muss zwischen 10 MB und 1.000.000 MB liegen.")
	}
	if ausser != 0 {
		if alt, err := d.S.PostfachNach(ctx, ausser); err == nil && neu <= alt.Kontingent {
			return nil // Verkleinern geht immer.
		}
	}
	verfuegbar, err := d.zusagbar(ctx, ausser)
	if err != nil {
		return err
	}
	if neu > verfuegbar {
		return lokalrpc.NeuerFehler("MAIL_PLATTE", fmt.Sprintf(
			"Das passt nicht in den Plattenplan: Neben den bestehenden Zusagen und %s Reserve sind noch höchstens %d MB frei.",
			bedarf.GiBText(uint64(PlattenReserve)), verfuegbar/1_000_000))
	}
	return nil
}

// zusagbar liefert, wie viel Kontingent neben allen Zusagen außer der des
// Postfachs ausser (0: keines) und der Reserve noch auf die Platte passt.
func (d *Dienst) zusagbar(ctx context.Context, ausser int64) (int64, error) {
	summe, err := d.S.KontingentSumme(ctx, ausser)
	if err != nil {
		return 0, err
	}
	ps, err := d.S.Postfaecher(ctx)
	if err != nil {
		return 0, err
	}
	as := make([]PostfachAnsicht, len(ps))
	for i, p := range ps {
		as[i] = postfachAnsicht(p)
	}
	d.belegung(ctx, as)
	var belegt int64
	for _, a := range as {
		if !a.BelegungBekannt {
			return 0, lokalrpc.NeuerFehler("MAIL_PLATTE", "Die Belegung der Postfächer ist gerade nicht messbar; später erneut versuchen.")
		}
		belegt += min(a.Belegt, a.Kontingent)
	}
	frei, err := d.Frei()
	if err != nil {
		return 0, err
	}
	return max(0, frei-PlattenReserve-(summe-belegt)), nil
}

// Ops liefert die Operationen der Mailoberfläche.
func (d *Dienst) Ops() map[string]lokalrpc.Op {
	op := func(f func(ctx context.Context, raw json.RawMessage) (any, error)) lokalrpc.Op {
		return lokalrpc.Op{Erlaubt: erlaubt, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			v, err := f(ctx, raw)
			return v, fach(err)
		}}
	}
	// aendernd: Änderung, danach Dovecot-Dateien und Sicht neu.
	aendernd := func(f func(ctx context.Context, raw json.RawMessage) (any, error)) lokalrpc.Op {
		return op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			v, err := f(ctx, raw)
			if err != nil {
				return nil, err
			}
			if err := d.Aktualisieren(ctx); err != nil {
				d.Logf("Mailbestand nach Änderung nicht übernommen: %v", err)
				return nil, lokalrpc.NeuerFehler("MAIL_UEBERNAHME", "Gespeichert, aber noch nicht wirksam; der Maildienst übernimmt die Änderung innerhalb einer Minute.")
			}
			return v, nil
		})
	}
	ops := map[string]lokalrpc.Op{
		"uebersicht": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			return d.uebersicht(ctx)
		}),
		"domain": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			return d.domainSeite(ctx, id)
		}),
		"domain.anlegen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name string `json:"name"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if err := d.nichtD4(); err != nil {
				return nil, err
			}
			x, err := d.S.DomainAnlegen(ctx, a.Name)
			if err != nil {
				return nil, err
			}
			return map[string]int64{"id": x.ID}, nil
		}),
		"domain.einstellen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID       int64 `json:"id"`
				Annahme  bool  `json:"annahme"`
				Catchall bool  `json:"catchall"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			return nil, d.S.DomainEinstellen(ctx, a.ID, a.Annahme, a.Catchall)
		}),
		"domain.entfernen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			return nil, d.S.DomainEntfernen(ctx, id)
		}),
		"domain.pruefen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			x, err := d.S.DomainNach(ctx, id)
			if err != nil {
				return nil, err
			}
			d.CacheLeeren(ctx, x.Name)
			_, err = d.DomainPruefen(ctx, x)
			return nil, err
		}),
		"alias.anlegen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				DomainID  int64  `json:"domain_id"`
				Lokalteil string `json:"lokalteil"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			if err := d.nichtD4(); err != nil {
				return nil, err
			}
			l, err := NormLokalteilManuell(a.Lokalteil)
			if err != nil {
				return nil, err
			}
			if _, err := d.S.DomainNach(ctx, a.DomainID); err != nil {
				return nil, err
			}
			x, err := d.S.AliasAnlegen(ctx, a.DomainID, l, "manuell")
			if err != nil {
				return nil, err
			}
			return map[string]int64{"id": x.ID}, nil
		}),
		"alias.sperren": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID       int64 `json:"id"`
				Gesperrt bool  `json:"gesperrt"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			x, err := d.S.AliasNach(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			if x.BlockID != 0 {
				return nil, errNurBlock
			}
			if a.Gesperrt && x.PostfachID != 0 {
				return nil, fachFehler{"Ein Alias mit eigenem Postfach wird nicht gesperrt; zuerst das Postfach entfernen."}
			}
			if err := d.S.AliasSperren(ctx, a.ID, a.Gesperrt); err != nil {
				return nil, err
			}
			if a.Gesperrt {
				// Ein gesperrter Alias ist kein Standardabsender mehr.
				if s, err := d.S.Sammel(ctx); err == nil && s.StandardAbsender == a.ID {
					d.S.StandardabsenderSetzen(ctx, 0)
				}
			}
			return nil, nil
		}),
		"alias.loeschen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			if err := d.S.AliasLoeschen(ctx, id); err != nil {
				if errors.Is(err, ErrNichtGefunden) {
					return nil, err
				}
				return nil, fachFehler{err.Error()}
			}
			return nil, nil
		}),
		"postfach": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			p, err := d.S.PostfachNach(ctx, id)
			if err != nil {
				return nil, err
			}
			a := []PostfachAnsicht{postfachAnsicht(p)}
			d.belegung(ctx, a)
			out := map[string]any{"postfach": a[0], "host": Hostname(d.K.Domain)}
			if p.Art == "sammel" {
				// Auswahl des Standardabsenders: nicht gesperrte Aliase
				// ohne eigenes Postfach.
				var wahl []AliasAnsicht
				ds, err := d.S.Domains(ctx)
				if err != nil {
					return nil, err
				}
				for _, x := range ds {
					as, err := d.S.Aliase(ctx, x.ID)
					if err != nil {
						return nil, err
					}
					for _, al := range as {
						if !al.Gesperrt && al.PostfachID == 0 {
							wahl = append(wahl, aliasAnsicht(al))
						}
					}
				}
				sort.Slice(wahl, func(i, j int) bool { return wahl[i].Adresse < wahl[j].Adresse })
				out["absender"] = wahl
			}
			return out, nil
		}),
		"postfach.anlegen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				AliasID    int64 `json:"alias_id"`
				Kontingent int64 `json:"kontingent"`
				Grenze     int64 `json:"grenze"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if err := d.nichtD4(); err != nil {
				return nil, err
			}
			if a.Grenze < 0 || a.Grenze > MaxVersand {
				return nil, eingabe(fmt.Sprintf("Die Versandgrenze muss zwischen 0 und %d liegen.", MaxVersand))
			}
			if err := d.kontingentPruefen(ctx, 0, a.Kontingent); err != nil {
				return nil, err
			}
			pw := NeuesPasswort()
			p, err := d.S.PostfachAnlegen(ctx, a.AliasID, Pruefwert(pw), a.Kontingent, a.Grenze)
			if err != nil {
				if errors.Is(err, ErrNichtGefunden) {
					return nil, err
				}
				return nil, fachFehler{err.Error()}
			}
			return map[string]any{"id": p.ID, "login": p.Login, "passwort": pw}, nil
		}),
		"postfach.zugang": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			p, err := d.S.PostfachNach(ctx, id)
			if err != nil {
				return nil, err
			}
			if p.Art == "test" {
				return nil, errNurBlock
			}
			pw := NeuesPasswort()
			if err := d.zugangErneuern(ctx, func() error { return d.S.ZugangNeuSetzen(ctx, id, Pruefwert(pw)) }); err != nil {
				return nil, err
			}
			// Dateien vor dem Beenden der Sitzungen schreiben, damit die
			// Neuanmeldung schon das neue Passwort verlangt.
			if err := d.Aktualisieren(ctx); err != nil {
				return nil, err
			}
			beendet := d.Broker != nil && d.Broker(ctx, "mail.sitzungen.beenden", map[string]string{"login": p.Login}, nil) == nil
			return map[string]any{"id": p.ID, "login": p.Login, "passwort": pw, "sitzungen_beendet": beendet}, nil
		}),
		"postfach.einstellen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID         int64 `json:"id"`
				Kontingent int64 `json:"kontingent"`
				Grenze     int64 `json:"grenze"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			if err := d.nurEinzeln(ctx, a.ID); err != nil {
				return nil, err
			}
			if a.Grenze < 0 || a.Grenze > MaxVersand {
				return nil, eingabe(fmt.Sprintf("Die Versandgrenze muss zwischen 0 und %d liegen.", MaxVersand))
			}
			if err := d.kontingentPruefen(ctx, a.ID, a.Kontingent); err != nil {
				return nil, err
			}
			return nil, d.S.PostfachEinstellen(ctx, a.ID, a.Kontingent, a.Grenze)
		}),
		"postfach.entfernen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			p, err := d.S.PostfachNach(ctx, id)
			if err != nil {
				return nil, err
			}
			if p.Art == "test" {
				return nil, errNurBlock
			}
			if err := d.S.PostfachEntfernen(ctx, id); err != nil {
				if errors.Is(err, ErrNichtGefunden) {
					return nil, err
				}
				return nil, fachFehler{err.Error()}
			}
			// Erst Zustellung und Anmeldung beenden, dann die Mails löschen.
			if err := d.Aktualisieren(ctx); err != nil {
				return nil, err
			}
			if d.Broker != nil {
				if err := d.Broker(ctx, "mail.sitzungen.beenden", map[string]string{"login": p.Login}, nil); err != nil {
					d.Logf("Sitzungen von Postfach %d nicht beendet: %v", id, err)
				}
				if err := d.Broker(ctx, "mail.postfach.loeschen", idArg{ID: id}, nil); err != nil {
					d.Logf("Postfach %d nicht gelöscht: %v", id, err)
					return nil, lokalrpc.NeuerFehler("MAIL_LOESCHEN", "Das Postfach ist entfernt, seine Mails konnten aber nicht gelöscht werden. Abhilfe: im Adminbereich den Selbsttest ansehen.")
				}
			}
			return nil, nil
		}),
		"port25.pruefen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := strictjson.Decode(raw, 16, &struct{}{}); err != nil {
				return nil, err
			}
			if _, err := d.AusgehendPruefen(ctx); err != nil {
				return nil, err
			}
			return d.S.Port25(ctx), nil
		}),
		// Freigabe nach einer Wiederherstellung (SPEC.md 17.5; die Oberfläche
		// verlangt eine frische Bestätigung).
		"pruefung.beenden": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := strictjson.Decode(raw, 16, &struct{}{}); err != nil {
				return nil, err
			}
			return nil, d.S.PruefungBeenden(ctx)
		}),
		"port25.pruefadresse": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := strictjson.Decode(raw, 16, &struct{}{}); err != nil {
				return nil, err
			}
			if _, _, err := d.NeuePruefadresse(ctx); err != nil {
				return nil, err
			}
			return d.S.Port25(ctx), nil
		}),
		// Benachrichtigung des Brokers ins Sammelpostfach (nur root).
		"benachrichtigung.zustellen": {Erlaubt: []string{"root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Betreff string `json:"betreff"`
				Text    string `json:"text"`
			}
			if err := strictjson.Decode(raw, lokalrpc.MaxAnfrage, &a); err != nil {
				return nil, eingabe("Benachrichtigung ungültig")
			}
			if err := d.Benachrichtigen(ctx, a.Betreff, a.Text); err != nil {
				return nil, lokalrpc.NeuerFehler("MAIL_BENACHRICHTIGUNG", "Zustellung ins Sammelpostfach gescheitert")
			}
			return nil, nil
		}},
		// Zustellsummen aus der Protokollauswertung (nur fw-protokoll).
		"zustellungen": {Erlaubt: []string{"fw-protokoll"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Ein map[string]int64 `json:"ein"`
				Aus map[string]int64 `json:"aus"`
			}
			if err := strictjson.Decode(raw, lokalrpc.MaxAnfrage, &a); err != nil {
				return nil, eingabe("Zustellsummen ungültig")
			}
			n, err := d.S.ZustellungenBuchen(ctx, a.Ein, a.Aus)
			return map[string]int{"gebucht": n}, err
		}},
		"standardabsender": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				AliasID int64 `json:"alias_id"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			if err := d.S.StandardabsenderSetzen(ctx, a.AliasID); err != nil {
				if errors.Is(err, ErrNichtGefunden) {
					return nil, err
				}
				return nil, fachFehler{err.Error()}
			}
			return nil, nil
		}),
	}
	for k, v := range d.testblockOps(op, aendernd) {
		ops[k] = v
	}
	return ops
}

func (d *Dienst) uebersicht(ctx context.Context) (Uebersicht, error) {
	u := Uebersicht{Host: Hostname(d.K.Domain), Haupt: d.K.Domain, PlatteD4: d.PlatteKritisch()}
	u.Port25Info = d.S.Port25(ctx)
	u.Pruefung = d.S.Pruefung(ctx)
	u.Port25 = u.Port25Info.Nachgewiesen
	u.Warteschlange = d.schlange.Load()
	ds, err := d.S.Domains(ctx)
	if err != nil {
		return u, err
	}
	for _, x := range ds {
		a := d.domainAnsicht(x, u.Port25)
		a.DNS = nil
		var ein, aus int64
		d.S.DB.QueryRowContext(ctx, `SELECT coalesce(sum(received_count), 0), coalesce(sum(sent_count), 0) FROM alias WHERE domain_id = ?`, x.ID).Scan(&ein, &aus)
		a.Angenommen, a.Versendet = ein, aus
		u.Domains = append(u.Domains, a)
	}
	ps, err := d.S.Postfaecher(ctx)
	if err != nil {
		return u, err
	}
	for _, p := range ps {
		u.Kontingente += p.Kontingent
		if p.Art == "test" {
			continue // erscheinen als Block
		}
		u.Postfaecher = append(u.Postfaecher, postfachAnsicht(p))
	}
	d.belegung(ctx, u.Postfaecher)
	if u.Bloecke, err = d.testbloeckeAnsicht(ctx, 0); err != nil {
		return u, err
	}
	if u.Verlauf, err = d.S.Verlauf(ctx); err != nil {
		return u, err
	}
	if f, err := d.Frei(); err == nil {
		u.Frei = f
	}
	return u, nil
}

// DomainSeite ist die Detailseite einer Domain.
type DomainSeite struct {
	Domain DomainAnsicht  `json:"domain"`
	Aliase []AliasAnsicht `json:"aliase"`
	// Bloecke sind die Testadressen-Blöcke der Domain; ihre Adressen
	// stehen nicht in Aliase (SPEC.md 15.7).
	Bloecke []TestblockAnsicht `json:"bloecke"`
	// TestblockStandard sind die Vorgaben für einen neuen Block.
	TestblockStandard TestblockVorgaben `json:"testblock_standard"`
	Host              string            `json:"host"`
	Port25            bool              `json:"port25"`
}

func (d *Dienst) domainSeite(ctx context.Context, id int64) (DomainSeite, error) {
	x, err := d.S.DomainNach(ctx, id)
	if err != nil {
		return DomainSeite{}, err
	}
	port25 := d.S.Einstellung(ctx, EinstellungPort25, "") == "ja"
	s := DomainSeite{Domain: d.domainAnsicht(x, port25), Host: Hostname(d.K.Domain), Port25: port25}
	if s.Domain.DNS == nil {
		// Noch nie geprüft: Sollwerte trotzdem zeigen.
		p := &DNSPruefer{Haupt: d.K.Domain, IPv4: d.K.IPv4, IPv6: d.K.IPv6}
		s.Domain.DNS = &DNSErgebnis{Eintraege: p.Sollwerte(x)}
	}
	as, err := d.S.Aliase(ctx, id)
	if err != nil {
		return s, err
	}
	for _, a := range as {
		s.Domain.Angenommen += a.Angenommen
		s.Domain.Versendet += a.Versendet
		if a.BlockID == 0 {
			v := aliasAnsicht(a)
			v.Lernspiele = d.S.IstLernAlias(a)
			s.Aliase = append(s.Aliase, v)
		}
	}
	if s.Bloecke, err = d.testbloeckeAnsicht(ctx, id); err != nil {
		return s, err
	}
	s.TestblockStandard = d.testblockVorgaben()
	return s, nil
}
