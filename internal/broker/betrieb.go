package broker

// Operationen des Betriebs (S3): Minutenmetriken, Festplattenschutz,
// Dienstüberwachung, Jobs, Fehlerübersicht, Benachrichtigungen und Anzeige
// der Live-Diagnose. Alle Argumente sind feste Schemata mit Wertebereichen;
// Messungen, die Schutzentscheidungen tragen (Platte, Dienste), nimmt der
// Broker selbst vor und übernimmt sie nicht vom Aufrufer.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/benachrichtigung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/metrik"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u2"
)

// JobsUnit ist der Dienst, der Jobs ausführt (startet bei Bedarf).
const JobsUnit = "familienwoelkchen-jobs.service"

// Ersetzbar in Tests.
var (
	Now         = time.Now
	PlattePfad  = platte.Pfad
	MessePlatte = func() (platte.Messung, error) { return platte.Messen(PlattePfad) }
	StarteJobs  = func(ctx context.Context) error {
		_, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"start", "--no-block", JobsUnit}, Timeout: 10 * time.Second})
		return err
	}
	UnitZustand                               = unitState
	UnitZustaende                             = unitStates
	Zustellweg    benachrichtigung.Zustellweg = benachrichtigung.KeinMailweg{}
	InstallState                              = "/var/lib/familienwoelkchen/installation.json"
)

// unitParam ordnet die überwachten Units ihrem Ereignisparameter zu.
var unitParam = map[string]string{
	"nftables.service": "nftables", "ssh.service": "ssh", "caddy.service": "caddy", "unbound.service": "unbound",
	"chrony.service": "chrony", "familienwoelkchen-broker.service": "broker",
	"familienwoelkchen-verwaltung@admin.service": "verwaltung-admin", "familienwoelkchen-verwaltung@mail.service": "verwaltung-mail",
	"familienwoelkchen-verwaltung@vpn.service": "verwaltung-vpn", "familienwoelkchen-monitor.service": "monitor",
	"familienwoelkchen-protokoll.service": "protokoll",
	"familienwoelkchen-vpn.service":       "tunnel", "familienwoelkchen-dns.service": "dns",
}

func unitState(ctx context.Context, u string) string {
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"show", "--property=ActiveState", "--value", u}, Timeout: 10 * time.Second})
	s := strings.TrimSpace(string(b))
	if err != nil || s == "" {
		return "unbekannt"
	}
	return s
}

// unitStates fragt die Zustände aller Units mit einem einzigen Aufruf ab
// (Befund F-10: bisher ein systemctl-Prozess je Unit und Minute). Fehlt
// eine Unit in der Antwort, gilt sie als „unbekannt“.
func unitStates(ctx context.Context, units []string) map[string]string {
	args := append([]string{"show", "--property=ActiveState"}, units...)
	b, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 20 * time.Second})
	if err != nil {
		b = nil
	}
	return zustaendeLesen(units, string(b))
}

// zustaendeLesen ordnet die Blöcke von „systemctl show“ (je Unit einer, in
// der Reihenfolge der Argumente, durch Leerzeilen getrennt) den Units zu.
func zustaendeLesen(units []string, out string) map[string]string {
	z := make(map[string]string, len(units))
	var bloecke []string
	for _, b := range strings.Split(strings.TrimSpace(out), "\n\n") {
		if strings.TrimSpace(b) != "" {
			bloecke = append(bloecke, b)
		}
	}
	for i, u := range units {
		z[u] = "unbekannt"
		if len(bloecke) != len(units) {
			continue
		}
		if s, ok := strings.CutPrefix(strings.TrimSpace(bloecke[i]), "ActiveState="); ok && s != "" && !strings.Contains(s, "\n") {
			z[u] = s
		}
	}
	return z
}

// Zustand des Festplattenschutzes im Broker (eine Instanz, persistiert).
var (
	plMu     sync.Mutex
	plAut    *platte.Automat
	plSeit   int64
	plMess   platte.Messung
	plENOSPC bool
)

// Diagnosezustand (von der vorangestellten Auswertung gemeldet).
var (
	diMu      sync.Mutex
	diDienst  string
	diSeit    time.Time
	diZuletzt time.Time
)

func setting(ctx context.Context, key string) string {
	st, err := events()
	if err != nil {
		return ""
	}
	var v string
	st.DB().QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	return v
}

func setSetting(ctx context.Context, key, value string) error {
	st, err := events()
	if err != nil {
		return err
	}
	_, err = st.DB().ExecContext(ctx, `INSERT INTO setting (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, value, Now().Unix())
	return err
}

func jobs() (*job.Store, error) {
	st, err := events()
	if err != nil {
		return nil, err
	}
	return &job.Store{DB: st.DB(), Now: Now}, nil
}

// plattePruefen misst, führt den Automaten und vermerkt Stufenwechsel.
func plattePruefen(ctx context.Context) (map[string]any, error) {
	st, err := events()
	if err != nil {
		return nil, err
	}
	m, err := MessePlatte()
	if err != nil {
		return nil, err
	}
	res := &platte.Reservierungen{DB: st.DB(), Now: Now, Messen: MessePlatte}
	if m.Reserviert, err = res.Summe(ctx); err != nil {
		return nil, err
	}
	plMu.Lock()
	defer plMu.Unlock()
	if plAut == nil {
		// Nach einem Neustart zuerst den gespeicherten Zustand übernehmen:
		// Lockerung braucht wieder fünf stabile Minuten (SPEC.md 19.2). Die
		// Maßnahmen der Stufe werden erneut hergestellt, bevor öffentliche
		// Schreibzugriffe wieder möglich sind.
		plAut = &platte.Automat{}
		if s, ok := platte.ParseStufe(setting(ctx, "platte.stufe")); ok {
			plAut.Stufe, plAut.Grund = s, setting(ctx, "platte.grund")
			plSeit, _ = strconv.ParseInt(setting(ctx, "platte.seit"), 10, 64)
		}
		anwenden(ctx, plAut.Stufe, plAut.Stufe)
	}
	m.ENOSPC = plENOSPC
	plENOSPC = false
	alt := plAut.Stufe
	now := Now()
	if plAut.Schritt(m, now) {
		plSeit = now.Unix()
		setSetting(ctx, "platte.stufe", plAut.Stufe.String())
		setSetting(ctx, "platte.grund", plAut.Grund)
		setSetting(ctx, "platte.seit", strconv.FormatInt(plSeit, 10))
		// Ereignisse: neue Stufe öffnen, mildere/strengere alte schließen.
		for s := platte.D1; s <= platte.D4; s++ {
			code := "DISK_GUARD_" + s.String()
			if s == plAut.Stufe {
				st.RecordParam(ctx, code, "system", plAut.Grund)
			} else {
				st.Resolve(ctx, code, "system")
			}
		}
		anwenden(ctx, alt, plAut.Stufe)
	}
	epAbgleichen(plAut.Stufe)
	plMess = m
	return platteDaten(), nil
}

// anwenden setzt die Maßnahmen der Stufe um: Nextcloud (S4) und Etherpad
// (S5) und Mail (S8). Jobs mit Platzbedarf prüfen die Stufe selbst
// und reservieren (platte.Reservierungen).
func anwenden(ctx context.Context, alt, neu platte.Stufe) {
	stufeVeroeffentlichen(neu)
	ncAnwenden(ctx, alt, neu)
	epAnwenden(ctx, alt, neu)
	mailAnwenden(ctx, alt, neu)
}

func platteDaten() map[string]any {
	return map[string]any{
		"stufe": plAut.Stufe.String(), "grund": plAut.Grund, "seit": plSeit,
		"frei": plMess.FreiBytes, "reserviert": plMess.Reserviert, "gesamt": plMess.GesamtBytes,
		"inoden_frei": plMess.FreiInoden, "inoden_gesamt": plMess.GesamtInoden,
	}
}

// U2Frist ist die Zeit ohne erfolgreichen Debian-Updatelauf, nach der die
// Überwachung ein Problem meldet (SPEC.md 18.3).
const U2Frist = u2.Frist

// u2Ueberfaellig prüft unabhängig vom Jobausführer, ob Debian-Updates
// regelmäßig erfolgreich laufen. Ohne bisherigen Erfolg zählt die Frist ab
// dem ersten Aufruf nach der Installation.
func u2Ueberfaellig(ctx context.Context, st *ereignis.Store) {
	db := st.DB()
	now := Now()
	ref, _ := strconv.ParseInt(betriebdb.Einstellung(ctx, db, "u2.letzter_erfolg", "0"), 10, 64)
	if ref == 0 {
		seit, _ := strconv.ParseInt(betriebdb.Einstellung(ctx, db, "u2.ueberwachung_seit", "0"), 10, 64)
		if seit == 0 {
			betriebdb.SetzeEinstellung(ctx, db, "u2.ueberwachung_seit", strconv.FormatInt(now.Unix(), 10), now)
			seit = now.Unix()
		}
		ref = seit
	}
	if now.Sub(time.Unix(ref, 0)) > U2Frist {
		if offen, _ := st.Offen(ctx, "U2_UPDATES_UEBERFAELLIG"); len(offen) == 0 {
			st.RecordParam(ctx, "U2_UPDATES_UEBERFAELLIG", "system", "")
		}
		return
	}
	st.ResolveParam(ctx, "U2_UPDATES_UEBERFAELLIG", "system", "")
}

func diagnoseDaten() map[string]any {
	diMu.Lock()
	defer diMu.Unlock()
	if diDienst == "" || Now().Sub(diZuletzt) > 90*time.Second {
		return map[string]any{"aktiv": false}
	}
	return map[string]any{"aktiv": true, "dienst": diDienst, "seit": diSeit.Unix()}
}

type installStand struct {
	Phase    string `json:"phase"`
	Version  string `json:"version"`
	Eingaben struct {
		Domain   string `json:"domain"`
		IPv4     string `json:"ipv4"`
		IPv6     string `json:"ipv6"`
		UseIPv6  bool   `json:"ipv6_aktiv"`
		Etherpad bool   `json:"etherpad"`
		// DNSFilter ist die Wahl der Erstinstallation (Sperrlisten).
		DNSFilter bool `json:"dnsfilter"`
		// OhneNextcloud: seit v2.1 wählbar (fehlt bei früheren Zuständen).
		OhneNextcloud bool `json:"ohne_nextcloud"`
	} `json:"eingaben"`
}

func leseInstallStand() installStand {
	var s installStand
	if b, err := os.ReadFile(InstallState); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func domain() string { return leseInstallStand().Eingaben.Domain }

// ncGewaehlt meldet, ob Nextcloud gewählt ist (eingerichtet oder laut
// Installationszustand vorgesehen); austauschbar für Tests.
var ncGewaehlt = func() bool { return ncInstalliert() || !leseInstallStand().Eingaben.OhneNextcloud }

func phase() string { return leseInstallStand().Phase }

var herkunft = map[string]string{"root": "root", "fw-admin": "admin"}

type idArgs struct {
	ID int64 `json:"id"`
}

func decodeID(raw json.RawMessage) (int64, error) {
	var a idArgs
	if err := strictjson.Decode(raw, 64, &a); err != nil {
		return 0, err
	}
	if a.ID <= 0 {
		return 0, errors.New("strictjson: ID ungültig")
	}
	return a.ID, nil
}

func init() {
	ops := map[string]operation{
		"metrik.melden": {
			allowed: []string{"fw-monitor"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var w metrik.Wert
				if err := strictjson.Decode(raw, 256, &w); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				if err := metrik.Speichern(ctx, st.DB(), w, Now()); err != nil {
					return nil, errors.New("strictjson: " + err.Error())
				}
				return nil, nil
			},
		},
		"platte.pruefen": {
			allowed: []string{"root", "fw-monitor"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				return plattePruefen(ctx)
			},
		},
		"platte.enospc": {
			// Meldet einen Schreibfehler „kein Platz“; die nächste Prüfung geht
			// sofort in D4 (SPEC.md 19.2). Nur root: D4 hält Mail und Web an,
			// kein Dienstkonto braucht die Operation (Audit v2.3, M-10).
			allowed: []string{"root"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				plMu.Lock()
				plENOSPC = true
				plMu.Unlock()
				return plattePruefen(ctx)
			},
		},
		"dienste.pruefen": {
			allowed: []string{"root", "fw-monitor"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				// Während einer Installation oder Wiederholung starten Dienste
				// planmäßig neu oder existieren noch nicht: keine Ausfallmeldung.
				// Eine abgebrochene Installation schweigt nicht auf Dauer: Nur
				// solange der Installer seinen Zustand noch schreibt, gilt das.
				if installationLaeuft() {
					return map[string]any{"ausgefallen": []string{}, "uebersprungen": "installation"}, nil
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				u2Ueberfaellig(ctx, st)
				// Wartung, Updates und Systemstart halten Dienste planmäßig an
				// oder starten sie erst noch (SPEC.md 16.4): Laufende Dienste
				// gelten weiter als behoben, ein Ausfall wird aber nicht
				// vermerkt und löst keine Mail aus.
				ruhe := ruhegrund(ctx)
				aus := []string{}
				zustaende := UnitZustaende(ctx, FixedUnits)
				for _, u := range FixedUnits {
					p := unitParam[u]
					if AbsichtlichGestoppt(u) {
						st.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", p)
						continue
					}
					switch zustaende[u] {
					case "active", "reloading":
						st.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", p)
					case "failed", "inactive":
						if ruhe != "" {
							continue
						}
						if zustaende[u] == "inactive" && selbstStarten(ctx, u) {
							st.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", p)
							continue
						}
						st.RecordParam(ctx, "DIENST_AUSGEFALLEN", "system", p)
						aus = append(aus, p)
					}
				}
				if ruhe != "" {
					return map[string]any{"ausgefallen": aus, "uebersprungen": ruhe}, nil
				}
				return map[string]any{"ausgefallen": aus}, nil
			},
		},
		"status.betrieb": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				z, err := metrik.Zusammenfassen(ctx, st.DB(), Now())
				if err != nil {
					return nil, err
				}
				pl, err := plattePruefen(ctx)
				if err != nil {
					return nil, err
				}
				arten := map[string]bool{}
				for a := range benachrichtigung.Arten {
					arten[a] = benachrichtigung.Aktiv(ctx, st.DB(), a)
				}
				offen, _ := benachrichtigung.Offen(ctx, st.DB())
				out := map[string]any{
					"metrik": map[string]any{"cpu": z.CPU, "ram": z.RAM, "messzeit": int64(z.Messzeit / time.Second),
						"zeitraum": int64(z.Zeitraum / time.Second), "luecke": int64(z.Luecke / time.Second), "erste": z.Erste.Unix()},
					"platte":           pl,
					"diagnose":         diagnoseDaten(),
					"benachrichtigung": map[string]any{"weg": Zustellweg.Beschreibung(), "offen": offen, "arten": arten},
				}
				_, out["umzug"] = sicherung.LeseUmzug()
				js, _ := jobs()
				if j, err := js.Letzter(ctx, "selbsttest"); err == nil {
					out["selbsttest"] = j
				}
				return out, nil
			},
		},
		"job.starten": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Art string `json:"art"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				// „restore“ legt nur der Root-Befehl restore selbst an.
				if _, ok := job.Arten[a.Art]; !ok || a.Art == "restore" {
					return nil, errors.New("strictjson: unbekannte Jobart")
				}
				js, err := jobs()
				if err != nil {
					return nil, err
				}
				id, err := js.Anlegen(ctx, a.Art, herkunft[callerFrom(ctx)])
				if err != nil && !errors.Is(err, job.ErrBelegt) {
					return nil, err
				}
				if serr := StarteJobs(ctx); serr != nil && err == nil {
					return nil, serr
				}
				return map[string]any{"id": id, "bereits_laufend": errors.Is(err, job.ErrBelegt)}, nil
			},
		},
		"job.status": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				id, err := decodeID(raw)
				if err != nil {
					return nil, err
				}
				js, err := jobs()
				if err != nil {
					return nil, err
				}
				j, err := js.Holen(ctx, id)
				if errors.Is(err, job.ErrNichtDa) {
					return nil, errors.New("strictjson: Auftrag nicht gefunden")
				}
				j.WartetAuf = js.WartetAuf(ctx, j)
				return j, err
			},
		},
		"jobs.liste": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				js, err := jobs()
				if err != nil {
					return nil, err
				}
				l, err := js.Liste(ctx, 20)
				for i := range l {
					l[i].Ergebnis = "" // Ergebnisse nur über job.status
					l[i].WartetAuf = js.WartetAuf(ctx, l[i])
				}
				return l, err
			},
		},
		"job.abbrechen": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				id, err := decodeID(raw)
				if err != nil {
					return nil, err
				}
				js, err := jobs()
				if err != nil {
					return nil, err
				}
				if err := js.Abbrechen(ctx, id); err != nil {
					if errors.Is(err, job.ErrNichtDa) || errors.Is(err, job.ErrNichtAbbrechbar) {
						return nil, errors.New("strictjson: " + err.Error())
					}
					return nil, err
				}
				return nil, nil
			},
		},
		"ereignis.behoben": {
			allowed: []string{"root", "fw-admin", "fw-wg", "fw-dns", "fw-maild"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Code       string `json:"code"`
					Komponente string `json:"komponente"`
					Param      string `json:"param"`
				}
				if err := strictjson.Decode(raw, 256, &a); err != nil {
					return nil, err
				}
				code, comp, param := ereignis.NormalizeParam(a.Code, a.Komponente, a.Param)
				if code != a.Code || comp != a.Komponente || param != a.Param {
					return nil, errors.New("strictjson: Ereignis unbekannt")
				}
				if c := callerFrom(ctx); eigeneKomponente[c] && comp != callerComponent[c] {
					return nil, errForbidden
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				ok, err := st.ResolveParam(ctx, code, comp, param)
				return map[string]bool{"geaendert": ok}, err
			},
		},
		"benachrichtigung.einstellen": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Art string `json:"art"`
					An  bool   `json:"an"`
				}
				if err := strictjson.Decode(raw, 128, &a); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				if err := benachrichtigung.Einstellen(ctx, st.DB(), a.Art, a.An, Now()); err != nil {
					return nil, errors.New("strictjson: " + err.Error())
				}
				return nil, nil
			},
		},
		"benachrichtigung.pruefen": {
			allowed: []string{"root", "fw-monitor"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				return benachrichtigung.Pruefen(ctx, st.DB(), st, Zustellweg, domain(), Now())
			},
		},
		"diagnose.melden": {
			allowed: []string{"fw-protokoll"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Dienst  string `json:"dienst"`
					Zustand string `json:"zustand"`
				}
				if err := strictjson.Decode(raw, 128, &a); err != nil {
					return nil, err
				}
				if _, ok := ereignis.DiagnoseDienste[a.Dienst]; !ok {
					return nil, errors.New("strictjson: unbekannter Dienst")
				}
				diMu.Lock()
				defer diMu.Unlock()
				now := Now()
				switch a.Zustand {
				case "beginn":
					st, err := events()
					if err != nil {
						return nil, err
					}
					if _, err := st.RecordParam(ctx, "DIAGNOSE_LIVE", "system", a.Dienst); err != nil {
						return nil, err
					}
					diDienst, diSeit, diZuletzt = a.Dienst, now, now
				case "laeuft":
					if diDienst == a.Dienst {
						diZuletzt = now
					}
				case "ende":
					if diDienst == a.Dienst {
						diDienst = ""
					}
				default:
					return nil, errors.New("strictjson: unbekannter Zustand")
				}
				return nil, nil
			},
		},
	}
	for k, v := range ops {
		operations[k] = v
	}
	callerComponent["fw-protokoll"] = "system"
	em := operations["ereignis.melden"]
	em.allowed = append(em.allowed, "fw-protokoll")
	operations["ereignis.melden"] = em
	FixedUnits = append(FixedUnits, "familienwoelkchen-monitor.service", "familienwoelkchen-protokoll.service")
}

// AbsichtlichGestoppt meldet Units aus FixedUnits, die planmäßig nicht laufen:
// Dienste nicht gewählter Komponenten, Notbetrieb bei voller Platte (nur im
// Broker bekannt) und Dovecot während einer Vollsicherung.
func AbsichtlichGestoppt(u string) bool {
	return ncAbsichtlichGestoppt(u) || epAbsichtlichGestoppt(u) || torAbsichtlichGestoppt(u) || lernenAbsichtlichGestoppt(u) ||
		torDateienAbsichtlichGestoppt(u) || xmppAbsichtlichGestoppt(u) || gpsAbsichtlichGestoppt(u) || mailAbsichtlichGestoppt(u) || vollbackupGesperrt(u)
}
