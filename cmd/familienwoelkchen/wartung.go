package main

// Wartungsplan und Updates (SPEC.md 18.4): ein persistenter Plan in
// Europe/Berlin für U1 und U2, ausgeführt vom Jobausführer. Der minütliche
// Timer startet den Ausführer; er legt den Wartungslauf einmal je Berliner
// Kalendertag ab der eingestellten Uhrzeit an (verpasste Läufe werden
// nachgeholt, die Sommerzeit erzeugt keinen doppelten Lauf).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/aktualisierung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u2"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/wartungsplan"
)

// laufzeit hält den Betriebsspeicher des Jobausführers; ein Rücknahmepfad
// kann ihn ersetzen.
type laufzeit struct {
	db *sql.DB
	js *job.Store
	ev *ereignis.Store
}

func (l *laufzeit) ersetzen(quelle string) error {
	l.db.Close()
	b, err := os.ReadFile(quelle)
	if err != nil {
		return err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		os.Remove(betriebdb.Path + suf)
	}
	if _, err := sysx.WriteFileAtomic(betriebdb.Path, b, 0o600, 0, 0); err != nil {
		return err
	}
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		return err
	}
	l.db = db
	l.js.DB = db
	*l.ev = *ereignis.New(db, nil)
	return nil
}

// Einstellungsschlüssel des Wartungsplans.
const (
	keyUhrzeit       = "wartung.uhrzeit"
	keyLetzterTag    = "wartung.letzter_tag"
	keyVerzoegerung  = "u1.verzoegerung_tage"
	keyFehlgeschl    = "u1.fehlgeschlagen"
	keyU2Letzter     = "u2.letzter"
	keyNCLetzter     = "nextcloud.letzter"
	keyNCGesperrt    = "nextcloud.gesperrt"
	keyNeustart      = "wartung.neustart"
	keyLueckeAktiv   = "luecke.aktiv"
	keyLueckeTag     = "luecke.letzter_tag"
	keyLueckeTermin  = "luecke.termin"
	lueckeFensterMin = 5 * 60 // 05:00 Uhr (Fenster der Reputationsprüfung, SPEC.md 16.3)
)

// zeitplan legt fällige Aufträge an: Wartungslauf, Lückenabgleich und nach
// einem Wartungsneustart einen Selbsttest.
// Täglicher Selbsttest ab 06:00 Uhr Berliner Zeit.
const (
	keySelbsttestTag = "selbsttest.tag"
	selbsttestMinute = 6 * 60
)

func zeitplan(ctx context.Context, l *laufzeit, now time.Time) {
	// Während einer Installation, Wiederholung oder eines Updates plant der
	// Zeitplan nichts (die Phase ist dann „unvollständig“).
	if st, err := install.LoadState(); err != nil || st == nil || st.Phase != install.PhaseComplete {
		return
	}
	b := now.In(wartungsplan.Berlin)
	tag := wartungsplan.Tag(now)
	minute := b.Hour()*60 + b.Minute()
	// Nach der Erstinstallation läuft die erste Wartung am Folgetag: Die
	// Installation hat gerade die aktuelle Freigabe und Pakete eingerichtet.
	if betriebdb.Einstellung(ctx, l.db, keyLetzterTag, "") == "" {
		betriebdb.SetzeEinstellung(ctx, l.db, keyLetzterTag, tag, now)
	}
	if wartungsplan.Faellig(now, betriebdb.Einstellung(ctx, l.db, keyUhrzeit, wartungsplan.Standard), betriebdb.Einstellung(ctx, l.db, keyLetzterTag, "")) {
		if _, err := l.js.Anlegen(ctx, "wartung", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
			betriebdb.SetzeEinstellung(ctx, l.db, keyLetzterTag, tag, now)
		}
	}
	if betriebdb.Einstellung(ctx, l.db, keyLueckeAktiv, "an") == "an" && betriebdb.Einstellung(ctx, l.db, keyLueckeTag, "") != tag {
		// Fester zufälliger Zeitpunkt je Tag zwischen 05:00 und 05:30 Uhr.
		termin, _ := strconv.Atoi(betriebdb.Einstellung(ctx, l.db, keyLueckeTermin, ""))
		if termin < lueckeFensterMin || termin > lueckeFensterMin+30 || betriebdb.Einstellung(ctx, l.db, keyLueckeTermin+"_tag", "") != tag {
			termin = lueckeFensterMin + rand.IntN(31)
			betriebdb.SetzeEinstellung(ctx, l.db, keyLueckeTermin, strconv.Itoa(termin), now)
			betriebdb.SetzeEinstellung(ctx, l.db, keyLueckeTermin+"_tag", tag, now)
		}
		if minute >= termin {
			if _, err := l.js.Anlegen(ctx, "lueckenabgleich", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
				betriebdb.SetzeEinstellung(ctx, l.db, keyLueckeTag, tag, now)
			}
		}
	}
	reputationPlanen(ctx, l, now, tag, minute)
	integritaetPlanen(ctx, l, now, tag, minute)
	abkuerzungenPlanen(ctx, l, now, tag, minute)
	lernenPlanen(ctx, l, now, tag)
	torDateienPlanen(ctx, l, now, tag)
	xmppPlanen(ctx, l, now, tag)
	gpsPlanen(ctx, l, now, tag)
	plattenplanPruefen(ctx, l)
	// Täglicher Selbsttest nach Wartung und Lückenabgleich; er prüft unter
	// anderem die Nextcloud-Härtung (SPEC.md 10.4, 16.2).
	if minute >= selbsttestMinute && betriebdb.Einstellung(ctx, l.db, keySelbsttestTag, "") != tag {
		if _, err := l.js.Anlegen(ctx, "selbsttest", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
			betriebdb.SetzeEinstellung(ctx, l.db, keySelbsttestTag, tag, now)
		}
	}
	if betriebdb.Einstellung(ctx, l.db, keyNeustart, "") == "1" {
		if _, err := l.js.Anlegen(ctx, "selbsttest", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
			betriebdb.SetzeEinstellung(ctx, l.db, keyNeustart, "", now)
		}
	}
}

// installierteFreigabe liest Version, Manifest und Rahmen der installierten
// Freigabe (erneut mit dem eingebauten Vertrauensanker geprüft).
func installierteFreigabe(ctx context.Context) (*install.State, *manifest.Manifest, string, error) {
	st, err := install.LoadState()
	if err != nil || st == nil {
		return nil, nil, "", errors.New("Installationszustand nicht lesbar")
	}
	dir := filepath.Join(install.ReleasesDir, st.Version)
	man, err1 := os.ReadFile(filepath.Join(dir, manifest.EigenesManifest()))
	sig, err2 := os.ReadFile(filepath.Join(dir, manifest.EigeneSignatur()))
	if err1 != nil || err2 != nil || len(sig) > sshsig.MaxSignatureBytes {
		return st, nil, "", errors.New("installierte Freigabe nicht lesbar")
	}
	m, err := releaseverify.New().VerifyManifest(ctx, man, sig)
	if err != nil {
		return st, nil, "", err
	}
	return st, m, manifest.SHA256Hex(man), nil
}

type wartungsErgebnis struct {
	U1 struct {
		Zustand   string            `json:"zustand"` // keine, geplant, installiert, zurueckgestellt, zurueckgenommen, offen, fehler
		Version   string            `json:"version,omitempty"`
		Grund     string            `json:"grund,omitempty"`
		Frei      uint64            `json:"frei,omitempty"` // nur beim Grund „platz“
		Noetig    uint64            `json:"noetig,omitempty"`
		Befunde   []string          `json:"befunde,omitempty"` // nur beim Grund „vorpruefung“
		Termin    int64             `json:"termin,omitempty"`
		Neu       []string          `json:"neu,omitempty"`
		Abgelehnt map[string]string `json:"abgelehnt,omitempty"`
	} `json:"u1"`
	U2 struct {
		Zustand string   `json:"zustand"` // keine, installiert, zurueckgestellt, fehler
		Pakete  int      `json:"pakete"`
		Grund   string   `json:"grund,omitempty"`
		Befunde []string `json:"befunde,omitempty"`
	} `json:"u2"`
	Nextcloud nextcloud.UpdateErgebnis `json:"nextcloud"`
	Neustart  bool                     `json:"neustart"`
}

// wartungAusfuehren ist der Wartungslauf (SPEC.md 18.4). sofort installiert
// die höchste authentifizierte Freigabe ohne Wartezeit.
func wartungAusfuehren(ctx context.Context, l *laufzeit, j job.Job, sofort bool, beat func()) (string, string, string) {
	var e wartungsErgebnis
	fp := &jobFortschritt{ctx: ctx, js: l.js, id: j.ID, n: len(job.WartungSchritte)}
	schritt := func(i int) { l.js.Fortschritt(ctx, j.ID, i, i*1000/len(job.WartungSchritte)) }
	ergebnis := func() string { b, _ := json.Marshal(e); return string(b) }
	now := time.Now()

	// 1. Freigaben prüfen.
	schritt(job.WSFreigaben)
	st, m, sha, err := installierteFreigabe(ctx)
	if err != nil {
		return job.Failed, "WARTUNG_FREIGABE_UNLESBAR", ergebnis()
	}
	inst := version.MustParse(st.Version)
	stand, err := u1.Abgleichen(ctx, l.db, inst, sha, mustPublished(m))
	if err != nil {
		return job.Failed, "WARTUNG_FREIGABESTAND", ergebnis()
	}
	res := &platte.Reservierungen{DB: l.db, Messen: func() (platte.Messung, error) { return platte.Messen(platte.Pfad) }}
	pr := &u1.Pruefer{DB: l.db, Ev: l.ev, Quelle: u1.StandardQuelle(), Verifier: releaseverify.New(), Dir: u1.KandidatenDir, Res: res}
	pe, err := pr.Pruefen(ctx, stand)
	if err != nil {
		return job.Failed, "WARTUNG_U1_PRUEFUNG", ergebnis()
	}
	for _, v := range pe.Neu {
		e.U1.Neu = append(e.U1.Neu, v.String())
	}
	e.U1.Abgelehnt = pe.Abgelehnt
	if l.js.AbbruchGewuenscht(ctx, j.ID) {
		return job.Cancelled, "", ergebnis()
	}

	// 2. Debian-Updates ermitteln (APT prüft die Signaturen).
	schritt(job.WSDebianErmitteln)
	// Hat ein Werkzeug des Anbieters seine Spiegel wieder eingetragen, gelten
	// trotzdem die Hauptserver von Debian (SPEC.md 18.3).
	if _, err := install.DebianQuellen(); err != nil {
		log.Printf("Paketquellen nicht hergestellt: %v", err)
	}
	lauf := &u2.Lauf{Frame: m.ComponentFrame, Beat: beat}
	erm, err := lauf.Ermitteln(ctx)
	if err != nil {
		return job.Failed, "WARTUNG_U2_ERMITTLUNG", ergebnis()
	}
	if l.js.AbbruchGewuenscht(ctx, j.ID) {
		return job.Cancelled, "", ergebnis()
	}

	// 3.–5. FamilienWölkchen aktualisieren, wenn fällig.
	e.U1.Zustand = "keine"
	stand, _, _ = u1.LeseStand(ctx, l.db)
	ks, _ := u1.Kandidaten(ctx, l.db)
	tage, _ := strconv.Atoi(betriebdb.Einstellung(ctx, l.db, keyVerzoegerung, "3"))
	termin, ok := u1.Plan(stand.Installiert, ks, time.Duration(tage)*24*time.Hour)
	if ok {
		e.U1.Version, e.U1.Termin = termin.Version.String(), termin.Zeit.Unix()
		fehlgeschlagen := betriebdb.Einstellung(ctx, l.db, keyFehlgeschl, "")
		switch {
		case !sofort && !termin.Faellig(now):
			e.U1.Zustand = "geplant"
		case !sofort && fehlgeschlagen == termin.Version.String():
			// Einmal zurückgenommene Version nicht täglich erneut versuchen.
			e.U1.Zustand, e.U1.Grund = "zurueckgestellt", "zurueckgenommen"
		default:
			l.js.Checkpoint(ctx, j.ID, "u1-installation", false)
			// Der zurückgespielte Betriebsspeicher enthält die Reservierung
			// dieses Laufs noch; sie wird dort freigegeben, nicht in der
			// geschlossenen alten Datei.
			ersetzen := func(quelle string) error {
				err := l.ersetzen(quelle)
				res.DB = l.db
				return err
			}
			up := &aktualisierung.Updater{DB: l.db, Verifier: releaseverify.New(), Dir: u1.KandidatenDir, Res: res,
				BetriebErsetzen: ersetzen, Uhr: preflight.InstalledClock, SchrittBasis: job.WSCheckpoint, NetzBestaetigen: j.Art == "update-netz"}
			a, err := up.Installieren(ctx, j.ID, termin.Version, fp)
			l.js.Checkpoint(ctx, j.ID, "nach-u1", true)
			if err != nil {
				e.U1.Zustand = "fehler"
				return job.Failed, "WARTUNG_U1_INSTALLATION", ergebnis()
			}
			e.U1.Zustand, e.U1.Grund, e.U1.Frei, e.U1.Noetig, e.U1.Befunde = a.Zustand, a.Grund, a.Frei, a.Noetig, a.Befunde
			switch a.Zustand {
			case "installiert":
				l.ev.Resolve(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system")
				l.ev.Resolve(ctx, "U1_UPDATE_ZURUECKGESTELLT", "system")
				l.ev.Resolve(ctx, "U1_FREIGABE_GEFUNDEN", "system")
				betriebdb.SetzeEinstellung(ctx, l.db, keyFehlgeschl, "", time.Now())
			case "zurueckgestellt":
				l.ev.RecordParam(ctx, "U1_UPDATE_ZURUECKGESTELLT", "system", a.Grund)
			case "zurueckgenommen":
				l.ev.RecordParam(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system", "zurueckgenommen")
				betriebdb.SetzeEinstellung(ctx, l.db, keyFehlgeschl, termin.Version.String(), time.Now())
				// Zustand des Jobs nach Rücknahme der Datenbank neu setzen.
				return job.RolledBack, "U1_UPDATE_ZURUECKGENOMMEN", ergebnis()
			case "offen":
				l.ev.RecordParam(ctx, "U1_UPDATE_FEHLGESCHLAGEN", "system", "offen")
				// Sonst begänne jede Nacht derselbe Fehlversuch, und die
				// Debian-Updates danach fielen jedes Mal aus.
				betriebdb.SetzeEinstellung(ctx, l.db, keyFehlgeschl, termin.Version.String(), time.Now())
				return job.Failed, "U1_RUECKNAHME_OFFEN", ergebnis()
			}
		}
	}

	// 6. Debian-Updates installieren.
	schritt(job.WSDebianInstallieren)
	e.U2.Zustand = "keine"
	e.U2.Pakete = len(erm.Pakete)
	switch {
	case erm.Fehler != "":
		e.U2.Zustand, e.U2.Grund = "fehler", erm.Fehler
		l.ev.RecordParam(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system", erm.Fehler)
	case len(erm.Befunde) > 0:
		e.U2.Zustand, e.U2.Grund = "zurueckgestellt", erm.Befunde[0].Grund
		for _, b := range erm.Befunde {
			if len(e.U2.Befunde) < 20 {
				e.U2.Befunde = append(e.U2.Befunde, b.Grund+": "+b.Detail)
			}
		}
		l.ev.RecordParam(ctx, "U2_UPDATE_ZURUECKGESTELLT", "system", erm.Befunde[0].Grund)
	case len(erm.Pakete) > 0:
		id, rerr := res.Reservieren(ctx, "u2-update", 1<<30, time.Hour)
		if rerr != nil {
			e.U2.Zustand, e.U2.Grund = "zurueckgestellt", "platz"
			l.ev.RecordParam(ctx, "U2_UPDATE_ZURUECKGESTELLT", "system", "platz")
			break
		}
		l.js.Checkpoint(ctx, j.ID, "u2-installation", false)
		neustart, err := lauf.Installieren(ctx)
		res.Freigeben(context.Background(), id)
		l.js.Checkpoint(ctx, j.ID, "nach-u2", true)
		if err != nil {
			e.U2.Zustand, e.U2.Grund = "fehler", "apt"
			l.ev.RecordParam(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system", "apt")
			break
		}
		e.U2.Zustand, e.Neustart = "installiert", neustart
		// Prosody läuft unter eigener Unit (die des Pakets ist maskiert):
		// nach neuen Paketen von Prosody oder Lua selbst neu starten.
		xmppNachPaketen(ctx, erm.Pakete)
		l.ev.Resolve(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system")
		l.ev.Resolve(ctx, "U2_UPDATE_ZURUECKGESTELLT", "system")
	default:
		l.ev.Resolve(ctx, "U2_UPDATE_ZURUECKGESTELLT", "system")
		l.ev.Resolve(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system")
	}
	if e.U2.Zustand == "keine" || e.U2.Zustand == "installiert" {
		// Erfolgreicher Debian-Lauf: Grundlage der Drei-Tage-Überwachung (SPEC.md 18.3).
		betriebdb.SetzeEinstellung(ctx, l.db, "u2.letzter_erfolg", strconv.FormatInt(time.Now().Unix(), 10), time.Now())
	}
	if b, err := json.Marshal(e.U2); err == nil {
		betriebdb.SetzeEinstellung(ctx, l.db, keyU2Letzter, fmt.Sprintf(`{"zeit":%d,"ergebnis":%s}`, time.Now().Unix(), b), time.Now())
	}

	// Nextcloud-Server und Notizen-App (U2 über die Upstream-Signaturen,
	// SPEC.md 18.3) mit eigenem Checkpoint und Rückweg.
	// Eigene Ereigniscodes, damit ein Debian-Lauf Nextcloud-Probleme weder
	// verdeckt noch aufhebt. Eine zurückgenommene Version wird nur manuell
	// oder mit einer neueren Version erneut versucht (SPEC.md 18.3).
	gesperrt := betriebdb.Einstellung(ctx, l.db, keyNCGesperrt, "")
	e.Nextcloud = nextcloudAktualisieren(ctx, m, res, beat, gesperrt, sofort)
	switch e.Nextcloud.Zustand {
	case "keine", "installiert":
		l.ev.Resolve(ctx, "NC_UPDATE_FEHLGESCHLAGEN", "nextcloud")
		l.ev.Resolve(ctx, "NC_UPDATE_ZURUECKGESTELLT", "nextcloud")
		if gesperrt != "" {
			betriebdb.SetzeEinstellung(ctx, l.db, keyNCGesperrt, "", time.Now())
		}
	case "zurueckgestellt":
		if e.Nextcloud.Grund != "gesperrt" {
			l.ev.RecordParam(ctx, "NC_UPDATE_ZURUECKGESTELLT", "nextcloud", e.Nextcloud.Grund)
		}
	case "zurueckgenommen", "offen":
		betriebdb.SetzeEinstellung(ctx, l.db, keyNCGesperrt, e.Nextcloud.Ziel(), time.Now())
		l.ev.Resolve(ctx, "NC_UPDATE_ZURUECKGESTELLT", "nextcloud")
		grund := e.Nextcloud.Schritt
		if e.Nextcloud.Zustand == "offen" || grund == "" {
			grund = e.Nextcloud.Grund
		}
		l.ev.RecordParam(ctx, "NC_UPDATE_FEHLGESCHLAGEN", "nextcloud", grund)
	case "fehler":
		grund := e.Nextcloud.Schritt
		if grund == "" {
			grund = e.Nextcloud.Grund
		}
		l.ev.RecordParam(ctx, "NC_UPDATE_FEHLGESCHLAGEN", "nextcloud", grund)
	}
	if b, err := json.Marshal(e.Nextcloud); err == nil {
		betriebdb.SetzeEinstellung(ctx, l.db, keyNCLetzter, fmt.Sprintf(`{"zeit":%d,"ergebnis":%s}`, time.Now().Unix(), b), time.Now())
	}

	// Funktion der Dienste nach Updates.
	if e.U1.Zustand == "installiert" || e.U2.Zustand == "installiert" || e.Nextcloud.Zustand == "installiert" {
		time.Sleep(5 * time.Second)
		if aus := ausgefalleneDienste(ctx); len(aus) > 0 {
			l.ev.RecordParam(ctx, "U2_UPDATE_FEHLGESCHLAGEN", "system", "dienst")
		}
	}

	// 7. Aufräumen: überholte Kandidaten, alte Checkpoints, alte Programme.
	schritt(job.WSAufraeumen)
	u1.Aufraeumen(ctx, l.db, u1.KandidatenDir)
	aktualisierung.CheckpointsAufraeumen(time.Now())
	nextcloud.Aufraeumen(time.Now())
	alteVersionenAufraeumen()
	if e.Neustart {
		betriebdb.SetzeEinstellung(ctx, l.db, keyNeustart, "1", time.Now())
		l.ev.RecordParam(ctx, "U2_NEUSTART", "system", "")
	}
	return job.Succeeded, "", ergebnis()
}

// nextcloudAktualisieren führt das Nextcloud-Update mit Platzreservierung aus.
// Ab Festplattenschutzstufe D1 wird nichts begonnen (SPEC.md 19.2).
func nextcloudAktualisieren(ctx context.Context, m *manifest.Manifest, res *platte.Reservierungen, beat func(), gesperrt string, sofort bool) nextcloud.UpdateErgebnis {
	if !nextcloud.Installiert() {
		return nextcloud.UpdateErgebnis{Zustand: "keine"}
	}
	u := nextcloud.Updater{Occ: nextcloud.Occ{Beat: beat}, Bezug: nextcloud.Bezug{Beat: beat}, Frame: m.ComponentFrame, Gesperrt: gesperrt, Sofort: sofort,
		Reservieren: func(ctx context.Context, b uint64) (func(), error) {
			id, err := res.Reservieren(ctx, "nextcloud-update", b, 2*time.Hour)
			if err != nil {
				return nil, err
			}
			return func() { res.Freigeben(context.Background(), id) }, nil
		}}
	return u.Aktualisieren(ctx)
}

func mustPublished(m *manifest.Manifest) time.Time {
	t, _ := m.Published()
	return t
}

// ausgefalleneDienste prüft die feste Unit-Liste.
func ausgefalleneDienste(ctx context.Context) []string {
	var aus []string
	zustand := func(u string) string {
		b, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", u}, Timeout: 10 * time.Second})
		return strings.TrimSpace(string(b))
	}
	for _, u := range broker.FixedUnits {
		// Dienste nicht gewählter Komponenten laufen nie; sie zählten bis v2.2
		// nach jedem Update als ausgefallen (Laborbefund v2.3).
		if broker.AbsichtlichGestoppt(u) {
			continue
		}
		if !install.LaeuftNach(ctx, u, zustand, 30*time.Second, time.Second) {
			aus = append(aus, u)
		}
	}
	return aus
}

// alteVersionenAufraeumen behält die installierte und die vorherige Version
// (Programm und Freigabedateien); ältere werden entfernt.
func alteVersionenAufraeumen() {
	st, err := install.LoadState()
	if err != nil || st == nil {
		return
	}
	cur, err := version.Parse(st.Version)
	if err != nil {
		return
	}
	for _, dir := range []string{install.OptDir, install.ReleasesDir} {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var vs []version.Version
		for _, e := range ents {
			if v, err := version.Parse(e.Name()); err == nil && !version.Less(cur, v) {
				vs = append(vs, v)
			}
		}
		sort.Slice(vs, func(i, j int) bool { return version.Less(vs[j], vs[i]) })
		for i, v := range vs {
			if i >= 2 {
				os.RemoveAll(filepath.Join(dir, v.String()))
			}
		}
	}
}

// kandidatSBOM liefert die höchste bereitliegende, vollständig
// authentifizierte Freigabe über der installierten und die Bestandteile ihrer
// signierten SBOM; ok ist false, wenn die SBOM nicht lesbar oder nicht
// nachweisbar ist.
func kandidatSBOM(ctx context.Context, l *laufzeit, installiert string) (string, []luecke.Abfrage, bool) {
	inst, err := version.Parse(installiert)
	if err != nil {
		return "", nil, false
	}
	ks, err := u1.Kandidaten(ctx, l.db)
	if err != nil {
		return "", nil, false
	}
	var hoechste *version.Version
	for i := range ks {
		if version.Less(inst, ks[i].Version) && (hoechste == nil || version.Less(*hoechste, ks[i].Version)) {
			hoechste = &ks[i].Version
		}
	}
	if hoechste == nil {
		return "", nil, false
	}
	kv := hoechste.String()
	dir := u1.Verzeichnis(u1.KandidatenDir, *hoechste)
	man, err1 := os.ReadFile(filepath.Join(dir, manifest.EigenesManifest()))
	sig, err2 := os.ReadFile(filepath.Join(dir, manifest.EigeneSignatur()))
	if err1 != nil || err2 != nil || len(sig) > sshsig.MaxSignatureBytes {
		return kv, nil, false
	}
	m, err := releaseverify.New().VerifyManifest(ctx, man, sig)
	if err != nil {
		return kv, nil, false
	}
	sb, ok := m.File(manifest.RoleSBOM)
	if !ok {
		return kv, nil, false
	}
	p := filepath.Join(dir, sb.Name)
	if manifest.VerifyFile(p, sb.SizeBytes(), sb.SHA256) != nil {
		return kv, nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return kv, nil, false
	}
	qs, err := luecke.AusSBOM(b)
	return kv, qs, err == nil
}

// lueckenabgleichAusfuehren gleicht die SBOM der installierten Freigabe mit osv.dev ab.
func lueckenabgleichAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	if betriebdb.Einstellung(ctx, l.db, keyLueckeAktiv, "an") != "an" {
		return job.Succeeded, "", `{"zustand":"nicht_geprueft"}`
	}
	st, err := install.LoadState()
	if err != nil || st == nil {
		return job.Failed, "LUECKE_SBOM", ""
	}
	_, m, _, err := installierteFreigabe(ctx)
	if err != nil {
		return job.Failed, "LUECKE_SBOM", ""
	}
	sb, ok := m.File(manifest.RoleSBOM)
	if !ok {
		return job.Failed, "LUECKE_SBOM", ""
	}
	p := filepath.Join(install.ReleasesDir, st.Version, sb.Name)
	if err := manifest.VerifyFile(p, sb.SizeBytes(), sb.SHA256); err != nil {
		return job.Failed, "LUECKE_SBOM", ""
	}
	b, _ := os.ReadFile(p)
	qs, err := luecke.AusSBOM(b)
	if err != nil {
		return job.Failed, "LUECKE_SBOM", ""
	}
	l.js.Fortschritt(ctx, j.ID, 1, 250)
	es, aerr := luecke.AbgleichenMit(ctx, luecke.URL(), qs, luecke.Optionen{Pakete: luecke.GoPakete(b)})
	l.js.Fortschritt(ctx, j.ID, 2, 500)
	// Liegt eine höhere Freigabe bereit, zeigt ihr Vergleich, ob ein Update
	// auf dem Server die Funde behebt oder eine neue Version nötig ist.
	var ps luecke.Pruefstand
	if aerr == nil {
		if kv, kqs, ok := kandidatSBOM(ctx, l, st.Version); kv != "" {
			ps.Kandidat = kv
			ps.Geprueft = ok && luecke.KandidatPruefen(ctx, luecke.URL(), es, kqs, kv) == nil
		}
	}
	l.js.Fortschritt(ctx, j.ID, 3, 750)
	_, _, alt, _ := luecke.LesenMit(ctx, l.db)
	ps.Klasse = luecke.Klasse(es)
	neu, err := luecke.SpeichernMit(ctx, l.db, es, ps, time.Now())
	if err != nil {
		return job.Failed, "LUECKE_SPEICHERN", ""
	}
	n := 0
	for _, e := range es {
		if e.Zustand == luecke.Betroffen {
			n++
		}
	}
	// Das Ereignis trägt als Parameter, ob ein Update auf dem Server genügt
	// („update“) oder eine neue Version nötig ist („version“); ein Wechsel
	// benachrichtigt erneut.
	switch {
	case aerr != nil:
		l.ev.RecordParam(ctx, "LUECKE_PRUEFUNG_FEHLER", "system", "")
	case n > 0:
		l.ev.ResolveParam(ctx, "LUECKE_PRUEFUNG_FEHLER", "system", "")
		for _, p := range []string{"", "update", "version"} {
			if p != ps.Klasse {
				l.ev.ResolveParam(ctx, "LUECKE_GEFUNDEN", "system", p)
			}
		}
		if neu || alt.Klasse != ps.Klasse {
			l.ev.RecordParam(ctx, "LUECKE_GEFUNDEN", "system", ps.Klasse)
		}
	default:
		l.ev.ResolveParam(ctx, "LUECKE_PRUEFUNG_FEHLER", "system", "")
		for _, p := range []string{"", "update", "version"} {
			l.ev.ResolveParam(ctx, "LUECKE_GEFUNDEN", "system", p)
		}
	}
	zustand := "geprueft"
	if aerr != nil {
		zustand = "fehler"
	}
	return job.Succeeded, "", fmt.Sprintf(`{"zustand":%q,"betroffen":%d,"bestandteile":%d}`, zustand, n, len(es))
}
