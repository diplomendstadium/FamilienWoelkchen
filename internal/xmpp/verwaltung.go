package xmpp

// Fachlogik der Konten (Broker und Jobausführer, beide root): Anlegen,
// Passwort, Löschen, Blöcke, PIN und die täglichen Arbeiten. Prosody erreicht
// sie über den Admin-Socket, Prosodys Datenbank nur über Daten (einen
// kurzen Prozess als Konto prosody).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testadressen"
)

// Grenzen der PIN.
const (
	PINMin       = 8
	PINMax       = 64
	PINTageMax   = 90
	PINTageStd   = 14
	PINKontenStd = 10
	PINKontenMax = 100
	// PINFehlStunde: Fehlversuche aller Quellen je Stunde; PINFehlGesamt:
	// danach wird die PIN deaktiviert.
	PINFehlStunde = 10
	PINFehlGesamt = 100
	BlockNameMax  = 40
)

// Fehlercodes für die PIN-Seite.
const (
	CodeGeschlossen = "geschlossen"
	CodeAusgelastet = "ausgelastet"
	CodePINFalsch   = "pin_falsch"
	CodeName        = "name"
	CodePasswort    = "passwort"
	CodeVoll        = "voll"
)

// Fehler mit Code für die PIN-Seite; Meldung ist für Menschen.
type Fehler struct{ Code, Meldung string }

func (f *Fehler) Error() string { return f.Meldung }

// Eingabefehler sind Fehler, deren Meldung der Adminbereich anzeigt.
type Eingabefehler struct{ Meldung string }

func (e *Eingabefehler) Error() string { return e.Meldung }

func eingabe(s string) error { return &Eingabefehler{s} }

// Zugang ist ein angelegtes Konto mit Passwort (nur einmal angezeigt).
type Zugang struct {
	Adresse  string `json:"adresse"`
	Passwort string `json:"passwort"`
}

// Dienst bündelt Register, Prosody und Zeit.
type Dienst struct {
	Domain string
	Reg    *Register
	Loc    *time.Location
	Jetzt  func() time.Time
	// Daten führt „familienwoelkchen xmpp-daten ARGS“ als Konto prosody aus.
	Daten func(ctx context.Context, args ...string) ([]byte, error)
	// Prosody: im Test ersetzbar.
	Anlegen  func(ctx context.Context, name, host, pw string) error
	Passwort func(ctx context.Context, name, host, pw string) error
	Loeschen func(ctx context.Context, name, host string) error
	// Online meldet, ob ein Konto gerade verbunden ist (Prosodys
	// mod_account_activity).
	Online func(ctx context.Context, name, host string) (bool, error)
	// Geraete entfernt alte OMEMO-Geräte (Prosody-Modul fw_geraete).
	Geraete func(ctx context.Context, host string) (int, error)
	// Argon2Sperre ist die gemeinsame Sperrdatei aller Passwortberechnungen.
	Argon2Sperre string
	// Ereignis meldet Betriebsereignisse (Mail an den Betreiber).
	Ereignis func(ctx context.Context, code string, params map[string]string)

	mu  sync.Mutex
	pin sync.Mutex
}

// NeuerDienst setzt die echten Abhängigkeiten.
func NeuerDienst(domain string, reg *Register, daten func(ctx context.Context, args ...string) ([]byte, error)) *Dienst {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		loc = time.Local
	}
	return &Dienst{Domain: domain, Reg: reg, Loc: loc, Jetzt: time.Now, Daten: daten,
		Anlegen: KontoAnlegen, Passwort: PasswortSetzen, Loeschen: KontoLoeschen, Online: KontoOnline, Geraete: GeraeteAufraeumen,
		Argon2Sperre: "/run/familienwoelkchen-argon2.lock"}
}

func (d *Dienst) adresse(name string) string { return name + "@" + Host(d.Domain) }

// KontoAnlegen legt im Adminbereich ein Konto mit gewähltem Namen an; das
// Passwort aus 5 Wörtern wird einmal angezeigt.
func (d *Dienst) KontoAnlegen(ctx context.Context, name string) (Zugang, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	name = strings.TrimSpace(name)
	if err := d.nameFrei(ctx, name); err != nil {
		return Zugang{}, eingabe(err.Error())
	}
	pw, err := Vorschlag()
	if err != nil {
		return Zugang{}, err
	}
	if err := d.anlegen(ctx, name, pw, HerkunftAdmin, 0); err != nil {
		return Zugang{}, err
	}
	return Zugang{Adresse: d.adresse(name), Passwort: pw}, nil
}

func (d *Dienst) nameFrei(ctx context.Context, name string) error {
	if err := NamePruefen(name); err != nil {
		return err
	}
	belegt, err := d.Reg.GrundformBelegt(ctx, Grundform(name))
	if err != nil {
		return err
	}
	if belegt {
		return ErrNameVergeben
	}
	bis, err := d.Reg.NameGesperrtBis(ctx, Grundform(name), d.Jetzt().Unix())
	if err != nil {
		return err
	}
	if bis > 0 {
		return fmt.Errorf("Dieser Name gehörte einem gelöschten Konto und ist bis %s gesperrt, damit niemand Nachrichten an die frühere Person bekommt.",
			time.Unix(bis, 0).In(d.Loc).Format("02.01.2006"))
	}
	n, err := d.Reg.Anzahl(ctx)
	if err != nil {
		return err
	}
	if n >= MaxKonten {
		return ErrZuVieleKonten
	}
	return nil
}

func (d *Dienst) anlegen(ctx context.Context, name, pw, herkunft string, block int64) error {
	if err := d.Anlegen(ctx, name, Host(d.Domain), pw); err != nil {
		if errors.Is(err, ErrKontoVorhanden) {
			return eingabe(ErrNameVergeben.Error())
		}
		return err
	}
	if err := d.Reg.KontoEintragen(ctx, name, herkunft, block, d.Jetzt().Unix()); err != nil {
		d.Loeschen(context.WithoutCancel(ctx), name, Host(d.Domain))
		return err
	}
	return nil
}

// PasswortNeu setzt ein neues Passwort aus 5 Wörtern.
func (d *Dienst) PasswortNeu(ctx context.Context, name string) (Zugang, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.Reg.KontoNach(ctx, name); err != nil {
		return Zugang{}, eingabe("Dieses Konto gibt es nicht.")
	}
	pw, err := Vorschlag()
	if err != nil {
		return Zugang{}, err
	}
	if err := d.Passwort(ctx, name, Host(d.Domain), pw); err != nil {
		return Zugang{}, err
	}
	return Zugang{Adresse: d.adresse(name), Passwort: pw}, nil
}

// KontoEntfernen löscht ein Konto mit Kontaktliste, Offline-Nachrichten und
// Uploads (auch Konten aus Blöcken und von der PIN-Seite).
func (d *Dienst) KontoEntfernen(ctx context.Context, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.Reg.KontoNach(ctx, name); err != nil {
		return eingabe("Dieses Konto gibt es nicht.")
	}
	return d.entfernen(ctx, name)
}

// entfernen löscht ein Konto und sperrt seinen Namen für SperreMonate,
// damit niemand unter dem alten Namen Nachrichten an die frühere Person
// bekommt.
func (d *Dienst) entfernen(ctx context.Context, name string) error {
	if err := d.Loeschen(ctx, name, Host(d.Domain)); err != nil && !errors.Is(err, ErrKeinKonto) {
		return err
	}
	if d.Daten != nil {
		if _, err := d.Daten(ctx, "uploads-loeschen", d.Domain, name); err != nil {
			return err
		}
	}
	bis := d.Jetzt().In(d.Loc).AddDate(0, SperreMonate, 0).Unix()
	if err := d.Reg.NameSperren(ctx, Grundform(name), bis); err != nil {
		return err
	}
	return d.Reg.KontoAustragen(ctx, name)
}

// KontoBehalten setzt den Schalter „nicht automatisch löschen“.
func (d *Dienst) KontoBehalten(ctx context.Context, name string, behalten bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.Reg.KontoBehalten(ctx, name, behalten); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return eingabe("Dieses Konto gibt es nicht.")
		}
		return err
	}
	return nil
}

// LoeschPlan ist die automatische Löschung eines Kontos ohne Aktivität.
type LoeschPlan struct {
	// Am: frühester Tag der Löschung (0: nie, Schalter „behalten“).
	Am int64
	// Warnen: jetzt die Vorwarnung an den Betreiber senden.
	Warnen bool
	// Loeschen: jetzt löschen (sofern das Konto nicht verbunden ist).
	Loeschen bool
	// Angekuendigt: In diesem Zeitraum ist (oder wird jetzt) vorgewarnt.
	Angekuendigt bool
}

// loeschPlan berechnet die Löschung nach InaktivMonate ohne An- oder
// Abmeldung (aktiv; nie benutzt: ab der Anlage). Gelöscht wird frühestens
// VorwarnTage nach der Vorwarnung dieses Zeitraums; eine Vorwarnung vor
// erneuter Aktivität zählt nicht mehr.
func (d *Dienst) loeschPlan(k Konto, aktiv int64, jetzt time.Time) LoeschPlan {
	if k.Behalten {
		return LoeschPlan{}
	}
	letzte := max(aktiv, k.Erstellt)
	frist := time.Unix(letzte, 0).In(d.Loc).AddDate(0, InaktivMonate, 0)
	vorwarnung := frist.AddDate(0, 0, -VorwarnTage)
	gewarnt := k.Gewarnt > 0 && !time.Unix(k.Gewarnt, 0).Before(vorwarnung)
	var p LoeschPlan
	switch {
	case gewarnt:
		p.Angekuendigt = true
		p.Am = max(frist.Unix(), time.Unix(k.Gewarnt, 0).In(d.Loc).AddDate(0, 0, VorwarnTage).Unix())
		p.Loeschen = !jetzt.Before(time.Unix(p.Am, 0))
	case !jetzt.Before(vorwarnung):
		p.Warnen, p.Angekuendigt = true, true
		p.Am = max(frist.Unix(), jetzt.In(d.Loc).AddDate(0, 0, VorwarnTage).Unix())
	default:
		p.Am = frist.Unix()
	}
	return p
}

// inaktiveKonten warnt vor und löscht Konten ohne Aktivität. Verbundene
// Konten und solche, deren Zustand nicht feststeht, bleiben. Fehlt ein
// Registerkonto in der lesbaren Übersicht aus Prosody (Rest eines Teilfehlers),
// gilt es als nie benutzt und durchläuft dieselbe Frist samt Vorwarnung, statt
// für immer zu bleiben. offen ist die Zahl angekündigter, noch nicht gelöschter
// Konten.
func (d *Dienst) inaktiveKonten(ctx context.Context, u Uebersicht, jetzt time.Time) (gewarnt, geloescht, offen int, fehler []string) {
	reg, err := d.Reg.Konten(ctx)
	if err != nil {
		return 0, 0, -1, []string{err.Error()}
	}
	aktiv := map[string]int64{}
	for _, k := range u.Konten {
		aktiv[k.Name] = k.Aktiv
	}
	for _, k := range reg {
		a, bekannt := aktiv[k.Name]
		p := d.loeschPlan(k, a, jetzt)
		if p.Angekuendigt {
			offen++
		}
		switch {
		case p.Warnen:
			if err := d.Reg.KontoGewarnt(ctx, k.Name, jetzt.Unix()); err != nil {
				fehler = append(fehler, err.Error())
				continue
			}
			gewarnt++
		case p.Loeschen:
			if bekannt {
				if d.Online == nil {
					continue
				}
				online, err := d.Online(ctx, k.Name, Host(d.Domain))
				if err != nil || online {
					continue
				}
			}
			if err := d.entfernen(ctx, k.Name); err != nil {
				fehler = append(fehler, k.Name+": "+err.Error())
				continue
			}
			geloescht++
			offen--
		}
	}
	return gewarnt, geloescht, offen, fehler
}

// BlockNamePruefen prüft den Namen eines Blocks (auch Gruppe in den
// Kontaktlisten).
func BlockNamePruefen(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > BlockNameMax {
		return "", eingabe(fmt.Sprintf("Der Name des Blocks muss 1 bis %d Zeichen haben.", BlockNameMax))
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == 0xfffd {
			return "", eingabe("Der Name des Blocks enthält ungültige Zeichen.")
		}
	}
	return s, nil
}

func (d *Dienst) ablauf(s string) (string, int64, error) {
	t, err := time.ParseInLocation("2006-01-02", s, d.Loc)
	if err != nil {
		return "", 0, eingabe("Das Ablaufdatum ist ungültig.")
	}
	if err := testadressen.PruefeAblauf(t, d.Jetzt(), d.Loc); err != nil {
		return "", 0, eingabe("Das Ablaufdatum muss frühestens morgen und höchstens ein Jahr in der Zukunft liegen.")
	}
	return t.Format("2006-01-02"), testadressen.SperrZeitpunkt(t, d.Loc).Unix(), nil
}

// BlockAnlegen legt 1 bis 200 Konten mit gewürfelten Namen und Passwörtern
// an, die sich gegenseitig in der Kontaktliste haben. Bis zum Ablaufdatum
// gültig; danach wird alles gelöscht.
func (d *Dienst) BlockAnlegen(ctx context.Context, name string, anzahl int, ablaufText string) (Block, []Zugang, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	name, err := BlockNamePruefen(name)
	if err != nil {
		return Block{}, nil, err
	}
	if anzahl < 1 || anzahl > BlockMax {
		return Block{}, nil, eingabe(fmt.Sprintf("Ein Block hat 1 bis %d Konten.", BlockMax))
	}
	ablauf, sperre, err := d.ablauf(ablaufText)
	if err != nil {
		return Block{}, nil, err
	}
	n, err := d.Reg.Anzahl(ctx)
	if err != nil {
		return Block{}, nil, err
	}
	if n+anzahl > MaxKonten {
		return Block{}, nil, eingabe(fmt.Sprintf("Auf dem Server sind höchstens %d Konten möglich; frei sind noch %d.", MaxKonten, MaxKonten-n))
	}
	id, err := d.Reg.BlockAnlegen(ctx, name, ablauf, sperre, d.Jetzt().Unix())
	if err != nil {
		return Block{}, nil, err
	}
	var zugaenge []Zugang
	var namen []string
	neu := map[string]bool{}
	aufraeumen := func() {
		c := context.WithoutCancel(ctx)
		for _, n := range namen {
			d.entfernen(c, n)
		}
		d.Reg.BlockEntfernen(c, id)
	}
	for i := 0; i < anzahl; i++ {
		kn, err := NeuerName(func(g string) bool {
			if neu[g] {
				return true
			}
			b, err := d.Reg.GrundformBelegt(ctx, g)
			if err != nil || b {
				return true
			}
			bis, err := d.Reg.NameGesperrtBis(ctx, g, d.Jetzt().Unix())
			return err != nil || bis > 0
		})
		if err != nil {
			aufraeumen()
			return Block{}, nil, err
		}
		pw, err := Vorschlag()
		if err != nil {
			aufraeumen()
			return Block{}, nil, err
		}
		if err := d.anlegen(ctx, kn, pw, HerkunftBlock, id); err != nil {
			aufraeumen()
			return Block{}, nil, err
		}
		neu[Grundform(kn)] = true
		namen = append(namen, kn)
		zugaenge = append(zugaenge, Zugang{Adresse: d.adresse(kn), Passwort: pw})
	}
	if len(namen) > 1 && d.Daten != nil {
		if _, err := d.Daten(ctx, append([]string{"kontakte", d.Domain, name}, namen...)...); err != nil {
			aufraeumen()
			return Block{}, nil, fmt.Errorf("Kontaktlisten: %w", err)
		}
	}
	b, err := d.Reg.BlockNach(ctx, id)
	return b, zugaenge, err
}

// BlockVerlaengern setzt ein neues Ablaufdatum.
func (d *Dienst) BlockVerlaengern(ctx context.Context, id int64, ablaufText string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.Reg.BlockNach(ctx, id); err != nil {
		return eingabe("Diesen Block gibt es nicht.")
	}
	ablauf, sperre, err := d.ablauf(ablaufText)
	if err != nil {
		return err
	}
	return d.Reg.BlockAblaufSetzen(ctx, id, ablauf, sperre)
}

// BlockZugaengeNeu setzt für alle Konten eines Blocks neue Passwörter (die
// alten gelten nicht mehr) und liefert die neue Druckliste.
func (d *Dienst) BlockZugaengeNeu(ctx context.Context, id int64) (Block, []Zugang, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, err := d.Reg.BlockNach(ctx, id)
	if err != nil {
		return Block{}, nil, eingabe("Diesen Block gibt es nicht.")
	}
	namen, err := d.Reg.BlockKonten(ctx, id)
	if err != nil {
		return b, nil, err
	}
	var out []Zugang
	for _, n := range namen {
		pw, err := Vorschlag()
		if err != nil {
			return b, nil, err
		}
		if err := d.Passwort(ctx, n, Host(d.Domain), pw); err != nil {
			return b, nil, err
		}
		out = append(out, Zugang{Adresse: d.adresse(n), Passwort: pw})
	}
	return b, out, nil
}

// BlockLoeschen löscht alle Konten eines Blocks und den Block.
func (d *Dienst) BlockLoeschen(ctx context.Context, id int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.Reg.BlockNach(ctx, id); err != nil {
		return eingabe("Diesen Block gibt es nicht.")
	}
	return d.blockLoeschen(ctx, id)
}

func (d *Dienst) blockLoeschen(ctx context.Context, id int64) error {
	namen, err := d.Reg.BlockKonten(ctx, id)
	if err != nil {
		return err
	}
	for _, n := range namen {
		if err := d.entfernen(ctx, n); err != nil {
			return err
		}
	}
	return d.Reg.BlockEntfernen(ctx, id)
}

// PINSetzen setzt eine neue PIN (mindestens 8 Zeichen), gültig 1 bis 90
// Tage, für höchstens maxKonten Konten.
func (d *Dienst) PINSetzen(ctx context.Context, pin string, tage, maxKonten int) error {
	if utf8.RuneCountInString(pin) < PINMin || len(pin) > PINMax || !utf8.ValidString(pin) {
		return eingabe(fmt.Sprintf("Die PIN muss %d bis %d Zeichen haben.", PINMin, PINMax))
	}
	for _, r := range pin {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return eingabe("Die PIN darf keine Leer- oder Steuerzeichen enthalten.")
		}
	}
	if tage < 1 || tage > PINTageMax {
		return eingabe(fmt.Sprintf("Die PIN gilt 1 bis %d Tage.", PINTageMax))
	}
	if maxKonten < 1 || maxKonten > PINKontenMax {
		return eingabe(fmt.Sprintf("Mit einer PIN lassen sich 1 bis %d Konten anlegen.", PINKontenMax))
	}
	var pruefwert string
	var herr error
	if err := d.argon2(ctx, func() { pruefwert, herr = konto.Hash(pin, PINParams) }); err != nil {
		return err
	}
	if herr != nil {
		return herr
	}
	jetzt := d.Jetzt()
	return d.Reg.PINSetzen(ctx, pruefwert, jetzt.Unix(), jetzt.Add(time.Duration(tage)*24*time.Hour).Unix(), maxKonten)
}

// PINParams sind die Argon2id-Parameter der PIN: Prüfung und Setzen laufen
// im Broker (MemoryMax 64 MiB), daher die zulässige Untergrenze von
// SPEC.md 7.2 statt 64 MiB. Den Prüfwert liest nur root; gegen Raten online
// schützen die Fehlversuchsgrenzen.
var PINParams = konto.Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

// PINSchliessen schließt die PIN-Seite sofort.
func (d *Dienst) PINSchliessen(ctx context.Context) error {
	return d.Reg.PINSchliessen(ctx, "vom Betreiber geschlossen")
}

// argon2 führt fn aus, während kein anderer Dienst ein Passwort berechnet
// (höchstens eine Berechnung gleichzeitig im System, SPEC.md 7.2).
func (d *Dienst) argon2(ctx context.Context, fn func()) error {
	d.pin.Lock()
	defer d.pin.Unlock()
	if d.Argon2Sperre != "" {
		if f, err := os.Open(d.Argon2Sperre); err == nil {
			defer f.Close()
			ende := time.Now().Add(10 * time.Second)
			for {
				err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
				if err == nil {
					break
				}
				if time.Now().After(ende) || ctx.Err() != nil {
					return &Fehler{CodeAusgelastet, "Der Server ist gerade ausgelastet. Bitte in einer Minute erneut versuchen."}
				}
				time.Sleep(25 * time.Millisecond)
			}
			defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		}
	}
	fn()
	debug.FreeOSMemory()
	return nil
}

// PINKonto legt über die öffentliche Seite ein Konto an. Gezählt wird vor
// der teuren Prüfung; nach PINFehlGesamt Fehlversuchen wird die PIN
// deaktiviert und der Betreiber benachrichtigt.
func (d *Dienst) PINKonto(ctx context.Context, pin, name, passwort string) (Zugang, error) {
	geschlossen := &Fehler{CodeGeschlossen, "Die Kontoerstellung ist gerade geschlossen. Bitte beim Betreiber nach einer neuen PIN fragen."}
	jetzt := d.Jetzt().Unix()
	p, pruefwert, ok, err := d.Reg.PINLesen(ctx)
	if err != nil {
		return Zugang{}, err
	}
	if !ok || !p.Offen(jetzt) {
		return Zugang{}, geschlossen
	}
	gesamt, frei, err := d.Reg.VersuchBuchen(ctx, jetzt, PINFehlStunde)
	if err != nil {
		return Zugang{}, err
	}
	if !frei {
		return Zugang{}, &Fehler{CodeAusgelastet, "Zu viele Versuche. Bitte in einer Stunde erneut versuchen."}
	}
	if len(pin) > PINMax {
		pin = pin[:PINMax]
	}
	var richtig bool
	err = d.argon2(ctx, func() { richtig, _ = konto.Verify(pin, pruefwert) })
	if err != nil || richtig {
		// Auch nach Abbruch der Anfrage: Sonst zählte sie als Fehlversuch.
		if zerr := d.Reg.VersuchZurueck(context.WithoutCancel(ctx), jetzt, pruefwert); err == nil {
			err = zerr
		}
	}
	if err != nil {
		return Zugang{}, err
	}
	if !richtig {
		if gesamt >= PINFehlGesamt {
			d.Reg.PINSchliessen(ctx, "nach 100 Fehlversuchen automatisch deaktiviert")
			if d.Ereignis != nil {
				d.Ereignis(ctx, "XMPP_PIN_GESPERRT", map[string]string{"FEHLVERSUCHE": strconv.Itoa(gesamt)})
			}
		}
		return Zugang{}, &Fehler{CodePINFalsch, "Die PIN ist falsch."}
	}
	if err := PasswortPruefen(passwort); err != nil {
		return Zugang{}, &Fehler{CodePasswort, err.Error()}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	// Nach der Prüfung erneut lesen: Zwei gleichzeitige Anfragen dürfen die
	// Höchstzahl nicht überschreiten, und eine inzwischen ersetzte PIN gilt
	// nicht mehr.
	if p, neu, ok, err := d.Reg.PINLesen(ctx); err != nil || !ok || neu != pruefwert || !p.Offen(d.Jetzt().Unix()) {
		return Zugang{}, geschlossen
	}
	name = strings.TrimSpace(name)
	if err := d.nameFrei(ctx, name); err != nil {
		if errors.Is(err, ErrZuVieleKonten) {
			return Zugang{}, &Fehler{CodeVoll, "Auf diesem Server sind keine weiteren Konten möglich."}
		}
		return Zugang{}, &Fehler{CodeName, err.Error()}
	}
	if err := d.anlegen(ctx, name, passwort, HerkunftPIN, 0); err != nil {
		var e *Eingabefehler
		if errors.As(err, &e) {
			return Zugang{}, &Fehler{CodeName, e.Meldung}
		}
		return Zugang{}, err
	}
	if err := d.Reg.PINKontoGezaehlt(ctx, d.Jetzt().In(d.Loc).Format("2006-01-02")); err != nil {
		return Zugang{}, err
	}
	return Zugang{Adresse: d.adresse(name), Passwort: passwort}, nil
}

// Daten aus Prosody über den Hilfsprozess.
func (d *Dienst) uebersicht(ctx context.Context) (Uebersicht, error) {
	var u Uebersicht
	if d.Daten == nil {
		return u, errors.New("keine Prosody-Daten")
	}
	b, err := d.Daten(ctx, "uebersicht", d.Domain)
	if err != nil {
		return u, err
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return u, err
	}
	if u.Tage == nil {
		u.Tage = map[string]*TagDaten{}
	}
	return u, nil
}

// KontoAnsicht ist ein Konto der Liste im Adminbereich.
type KontoAnsicht struct {
	Konto
	Aktiv   int64 `json:"aktiv"`
	Uploads int64 `json:"uploads"`
	// LoeschtAm: frühester Tag der automatischen Löschung (0: nie oder
	// unbekannt).
	LoeschtAm int64 `json:"loescht_am,omitempty"`
	// Unbekannt: im Register, aber nicht (mehr) in Prosody.
	Unbekannt bool `json:"unbekannt,omitempty"`
}

// Ansicht ist der Zustand für den Adminbereich.
type Ansicht struct {
	Konten         []KontoAnsicht `json:"konten"`
	Bloecke        []Block        `json:"bloecke"`
	PIN            *PIN           `json:"pin,omitempty"`
	PINOffen       bool           `json:"pin_offen"`
	Statistik      []Statistik    `json:"statistik"`
	UploadBelegung int64          `json:"upload_belegung"`
	// Fremd: Konten in Prosody ohne Registereintrag (sollte es nicht geben).
	Fremd []string `json:"fremd"`
	// Sperren: Zahl der gesperrten Namen gelöschter Konten.
	Sperren int `json:"sperren"`
	// DatenFehler: Prosodys Daten waren nicht lesbar (Prosody angehalten).
	DatenFehler string `json:"daten_fehler,omitempty"`
}

// Ansehen liefert Konten, Blöcke, PIN und die Statistik der letzten 31 Tage.
func (d *Dienst) Ansehen(ctx context.Context, belegung int64) (Ansicht, error) {
	a := Ansicht{Konten: []KontoAnsicht{}, Fremd: []string{}, Statistik: []Statistik{}}
	reg, err := d.Reg.Konten(ctx)
	if err != nil {
		return a, err
	}
	if a.Bloecke, err = d.Reg.Bloecke(ctx); err != nil {
		return a, err
	}
	if p, _, ok, err := d.Reg.PINLesen(ctx); err != nil {
		return a, err
	} else if ok {
		a.PIN = &p
		a.PINOffen = p.Offen(d.Jetzt().Unix())
	}
	u, uerr := d.uebersicht(ctx)
	if uerr != nil {
		a.DatenFehler = uerr.Error()
	}
	pk := map[string]KontoDaten{}
	for _, k := range u.Konten {
		pk[k.Name] = k
	}
	for _, k := range reg {
		v := KontoAnsicht{Konto: k}
		if p, ok := pk[k.Name]; ok {
			v.Aktiv, v.Uploads = p.Aktiv, p.Uploads
			v.LoeschtAm = d.loeschPlan(k, p.Aktiv, d.Jetzt()).Am
			delete(pk, k.Name)
		} else if uerr == nil {
			v.Unbekannt = true
		}
		a.Konten = append(a.Konten, v)
	}
	for n := range pk {
		a.Fremd = append(a.Fremd, n)
	}
	sort.Strings(a.Fremd)
	if a.Sperren, err = d.Reg.Sperren(ctx, d.Jetzt().Unix()); err != nil {
		return a, err
	}
	a.UploadBelegung = u.UploadBelegung
	heute := d.Jetzt().In(d.Loc)
	aeltester := heute.AddDate(0, 0, -(StatistikTage - 1)).Format("2006-01-02")
	gespeichert, err := d.Reg.StatistikLesen(ctx, aeltester)
	if err != nil {
		return a, err
	}
	for i := StatistikTage - 1; i >= 0; i-- {
		t := heute.AddDate(0, 0, -i).Format("2006-01-02")
		s, ok := gespeichert[t]
		if !ok || i == 0 {
			// Heute und fehlende Tage live aus Prosodys Zählern.
			s = Statistik{Tag: t}
			if td := u.Tage[t]; td != nil {
				s.Einzel, s.Gruppe, s.Aktiv, s.Uploads = td.Einzel, td.Gruppe, td.Aktiv, td.Uploads
			}
			if i == 0 {
				s.Konten, s.Belegung = int64(len(reg)), belegung
			}
		}
		a.Statistik = append(a.Statistik, s)
	}
	return a, nil
}

// TagesErgebnis ist das Ergebnis des täglichen Auftrags.
type TagesErgebnis struct {
	// PINTage: neue PIN-Konten je noch nicht gemeldetem Tag (Sammelmail).
	PINTage map[string]int
	// Gewarnt: Konten mit neuer Vorwarnung; Geloescht: wegen Inaktivität
	// gelöschte Konten; Geraete: entfernte OMEMO-Geräte.
	Gewarnt, Geloescht, Geraete int
	// Angekuendigt: vorgewarnte, noch nicht gelöschte Konten (-1:
	// unbekannt, etwa weil Prosodys Daten nicht lesbar waren).
	Angekuendigt int
}

// Taeglich räumt auf und hält die Statistik fest: nicht abgeholte
// Nachrichten nach 30 Tagen, abgelaufene Blöcke, Konten ohne Aktivität
// (Vorwarnung, Löschung), alte OMEMO-Geräte, abgelaufene Namenssperren,
// abgelaufene PIN, die Tageswerte von gestern und heute.
func (d *Dienst) Taeglich(ctx context.Context, belegung int64) (TagesErgebnis, error) {
	jetzt := d.Jetzt()
	e := TagesErgebnis{Angekuendigt: -1}
	var fehler []string
	if d.Daten != nil {
		if _, err := d.Daten(ctx, "aufraeumen", d.Domain); err != nil {
			fehler = append(fehler, "Aufräumen: "+err.Error())
		}
	}
	if ids, err := d.Reg.AbgelaufeneBloecke(ctx, jetzt.Unix()); err != nil {
		fehler = append(fehler, err.Error())
	} else {
		d.mu.Lock()
		for _, id := range ids {
			if err := d.blockLoeschen(ctx, id); err != nil {
				fehler = append(fehler, "Block "+strconv.FormatInt(id, 10)+": "+err.Error())
			}
		}
		d.mu.Unlock()
	}
	if err := d.Reg.SperrenAufraeumen(ctx, jetzt.Unix()); err != nil {
		fehler = append(fehler, err.Error())
	}
	if d.Geraete != nil {
		n, err := d.Geraete(ctx, Host(d.Domain))
		e.Geraete = n
		if err != nil {
			fehler = append(fehler, err.Error())
		}
	}
	if p, _, ok, err := d.Reg.PINLesen(ctx); err == nil && ok && p.Aktiv && jetzt.Unix() >= p.GueltigBis {
		d.Reg.PINSchliessen(ctx, "abgelaufen")
	}
	if u, err := d.uebersicht(ctx); err == nil {
		// Ohne lesbare Aktivität aus Prosody wird nichts gelöscht.
		d.mu.Lock()
		var f []string
		e.Gewarnt, e.Geloescht, e.Angekuendigt, f = d.inaktiveKonten(ctx, u, jetzt)
		d.mu.Unlock()
		fehler = append(fehler, f...)
		n, _ := d.Reg.Anzahl(ctx)
		heute := jetzt.In(d.Loc)
		aeltester := heute.AddDate(0, 0, -(StatistikTage + 5)).Format("2006-01-02")
		for i, t := range []string{heute.AddDate(0, 0, -1).Format("2006-01-02"), heute.Format("2006-01-02")} {
			s := Statistik{Tag: t}
			if td := u.Tage[t]; td != nil {
				s.Einzel, s.Gruppe, s.Aktiv, s.Uploads = td.Einzel, td.Gruppe, td.Aktiv, td.Uploads
			}
			if alt, err := d.Reg.StatistikLesen(ctx, t); err == nil {
				if a, ok := alt[t]; ok && i == 0 {
					// Gestern: Konten und Belegung vom letzten Lauf behalten.
					s.Konten, s.Belegung = a.Konten, a.Belegung
				}
			}
			if i == 1 {
				s.Konten, s.Belegung = int64(n), belegung
			}
			if err := d.Reg.StatistikSetzen(ctx, s, aeltester); err != nil {
				fehler = append(fehler, err.Error())
			}
		}
	} else {
		fehler = append(fehler, "Prosody-Daten: "+err.Error())
	}
	offen, err := d.Reg.PINTageOffen(ctx, jetzt.In(d.Loc).Format("2006-01-02"))
	if err != nil {
		fehler = append(fehler, err.Error())
	}
	e.PINTage = offen
	if len(fehler) > 0 {
		return e, errors.New(strings.Join(fehler, "; "))
	}
	return e, nil
}

// Leeren löscht alle Konten in Prosody und das Register (Abwahl, Prosody
// läuft noch).
func (d *Dienst) Leeren(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Reg.Leeren(ctx)
}
