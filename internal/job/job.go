// Package job ist der Jobautomat (SPEC.md 21.3):
//
//	queued → preflight → running → verifying → succeeded
//
// zusätzlich failed, cancel_requested/cancelled und rolling_back/rolled_back.
// Jobs nehmen keine frei wählbaren Programme oder Argumente an; es gibt nur
// feste Arten. Der Ausführer schreibt alle zwei Sekunden einen Herzschlag,
// damit Anzeigen einen hängenden Job von einem langsamen unterscheiden
// können (SPEC.md 9.6, T31). Nicht abbrechbare Abschnitte sind gekennzeichnet;
// ein Abbruchwunsch wirkt erst danach.
package job

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Zustände.
const (
	Queued          = "queued"
	Preflight       = "preflight"
	Running         = "running"
	Verifying       = "verifying"
	Succeeded       = "succeeded"
	Failed          = "failed"
	CancelRequested = "cancel_requested"
	Cancelled       = "cancelled"
	RollingBack     = "rolling_back"
	RolledBack      = "rolled_back"
)

// Endzustände.
var final = map[string]bool{Succeeded: true, Failed: true, Cancelled: true, RolledBack: true}

// IsFinal meldet einen Endzustand.
func IsFinal(state string) bool { return final[state] }

// erlaubt sind die zulässigen Übergänge.
var erlaubt = map[string][]string{
	Queued:          {Preflight, CancelRequested, Cancelled, Failed},
	Preflight:       {Running, Failed, CancelRequested},
	Running:         {Verifying, Failed, CancelRequested, RollingBack, Succeeded},
	Verifying:       {Succeeded, Failed, RollingBack},
	CancelRequested: {Cancelled, Failed, RollingBack, Running, Verifying, Succeeded},
	RollingBack:     {RolledBack, Failed},
}

// Uebergang prüft einen Zustandswechsel.
func Uebergang(von, nach string) bool {
	for _, x := range erlaubt[von] {
		if x == nach {
			return true
		}
	}
	return false
}

// ZustandText übersetzt einen Zustand.
var ZustandText = map[string]string{
	Queued: "wartet", Preflight: "Vorprüfung", Running: "läuft", Verifying: "wird geprüft",
	Succeeded: "erfolgreich", Failed: "fehlgeschlagen", CancelRequested: "Abbruch angefordert",
	Cancelled: "abgebrochen", RollingBack: "wird zurückgenommen", RolledBack: "zurückgenommen",
}

// Art beschreibt eine feste Jobart.
type Art struct {
	Name       string
	Komponente string
	Schritte   []string // feste Schrittnamen für die Anzeige
	// Abbrechbar: Benutzerabbruch möglich (zwischen den Schritten).
	Abbrechbar bool
	// Exklusiv: nur ein laufender Job dieser Klasse gleichzeitig (Updates,
	// Sicherung und Wiederherstellung schließen einander aus).
	Exklusiv bool
	// EigenerDienst: Ein eigener Dienst führt die Art aus (Vollbackup als
	// Stream); der Jobausführer übernimmt sie nicht und beendet sie nur,
	// wenn der Dienst nicht mehr läuft.
	EigenerDienst bool
	// DiensteUnterbrochen: Die Art hält Dienste planmäßig an oder startet
	// sie neu (Wartung, Updates, Komponentenwechsel). Solange sie läuft und
	// kurz danach meldet die Dienstüberwachung keinen Ausfall (SPEC.md 16.4).
	DiensteUnterbrochen bool
}

// Arten ist die vollständige Liste der Jobarten dieser Stufe.
var Arten = map[string]Art{
	"selbsttest": {Name: "Selbsttest", Komponente: "system", Abbrechbar: true,
		Schritte: []string{"Systemzustand und Dienste", "Vorprüfung gegen die laufende Installation", "Zertifikate, Firewall und SSH", "Ergebnis zusammenstellen"}},
	"wartung":       {Name: "Wartung und Updates", Komponente: "system", Abbrechbar: true, Exklusiv: true, DiensteUnterbrochen: true, Schritte: WartungSchritte},
	"update-sofort": {Name: "Update jetzt installieren", Komponente: "system", Abbrechbar: true, Exklusiv: true, DiensteUnterbrochen: true, Schritte: WartungSchritte},
	// update-netz: wie update-sofort, lässt aber eine Firewall-/SSH-Änderung
	// mit Bestätigung aus einer zweiten SSH-Verbindung zu (nur root im Terminal).
	"update-netz": {Name: "Update mit Firewall-/SSH-Änderung", Komponente: "system", Abbrechbar: false, Exklusiv: true, DiensteUnterbrochen: true, Schritte: WartungSchritte},
	"lueckenabgleich": {Name: "Lückenabgleich", Komponente: "system", Abbrechbar: true,
		Schritte: []string{"Bestandteile aus der SBOM lesen", "Abgleich mit osv.dev", "Ergebnis speichern"}},
	"integritaet": {Name: "Integritätsprüfung", Komponente: "system", Abbrechbar: true,
		Schritte: []string{"Paketdateien und Freigabe prüfen", "Rechte, Konten und Prozesse prüfen", "Mit der Ausgangslage vergleichen", "Ergebnis speichern"}},
	"reputation": {Name: "Reputationsprüfung", Komponente: "system", Abbrechbar: true,
		Schritte: []string{"Sperrlisten abfragen", "Ergebnis speichern"}},
	"sicherung-klein": {Name: "Kleine Sicherung", Komponente: "system", Abbrechbar: true, Exklusiv: true,
		Schritte: []string{"Größe prüfen und Platz reservieren", "Komponenten sichern", "Verschlüsseln und bereitstellen"}},
	// Die Wiederherstellung führt der Root-Befehl restore selbst aus; der
	// Auftrag schließt Updates und Sicherungen aus und hält die
	// Ausfallmeldungen der Dienstüberwachung ruhig (v2.2).
	"restore": {Name: "Wiederherstellung", Komponente: "system", Exklusiv: true, EigenerDienst: true, DiensteUnterbrochen: true,
		Schritte: []string{"Komponenten wiederherstellen"}},
	"sicherung-voll": {Name: "Vollbackup", Komponente: "system", Exklusiv: true, EigenerDienst: true,
		Schritte: []string{"Auf den Browser warten", "Schreibzugriffe sperren und Stand sichern", "Größe bestimmen", "Verschlüsselt übertragen"}},
	"umzug-ende": {Name: "Umzug abbrechen", Komponente: "system", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Dienste wieder starten"}},
	"etherpad-anwahl": {Name: "Etherpad wieder wählen", Komponente: "etherpad", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Vorprüfung und Einrichtung", "Ergebnis prüfen"}},
	"nextcloud-vergroessern": {Name: "Nextcloud-Speicher vergrößern", Komponente: "nextcloud", Exklusiv: true,
		Schritte: []string{"Platz prüfen", "Speicher vergrößern"}},
	"nextcloud-anwahl": {Name: "Nextcloud wählen", Komponente: "nextcloud", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Vorprüfung und Einrichtung", "Ergebnis prüfen"}},
	"nextcloud-abwahl": {Name: "Nextcloud abwählen", Komponente: "nextcloud", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Hintergrundjobs anhalten und Datenbank löschen", "Dateien, Speicherbereich und Programmcode löschen", "Konfiguration ohne cloud. schreiben"}},
	"erscheinungsbild": {Name: "Erscheinungsbild umstellen", Komponente: "system",
		Schritte: []string{"Stylesheet der Seiten schreiben", "Erscheinungsbild von Nextcloud setzen"}},
	"abkuerzungen": {Name: "Domain-Abkürzungen prüfen", Komponente: "system",
		Schritte: []string{"DNS-Einträge prüfen", "Weiterleitungen einrichten"}},
	"etherpad-abwahl": {Name: "Etherpad abwählen", Komponente: "etherpad", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Alle Pads aus dem Livebestand löschen", "Dienst und Datenvolume entfernen", "Konfiguration ohne pad. schreiben"}},
	"lernen-pruefen": {Name: "Lernspiele prüfen", Komponente: "lernen",
		Schritte: []string{"DNS von lernen. prüfen", "HTTPS-Frontend und Startseite schreiben", "Zertifikat prüfen"}},
	"lernen-anwahl": {Name: "Lernspiele wählen", Komponente: "lernen", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Dienst starten", "DNS prüfen und HTTPS-Frontend schreiben"}},
	"lernen-abwahl": {Name: "Lernspiele abwählen", Komponente: "lernen", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Weiterleitung beenden", "Dienst stoppen", "Konten, Spielstände und Codes löschen"}},
	"tordateien-pruefen": {Name: "Tor-Freigaben prüfen", Komponente: "tordateien",
		Schritte: []string{"DNS von tor. prüfen", "HTTPS-Frontend schreiben", "Zertifikat prüfen"}},
	"tordateien-anwahl": {Name: "Tor-Freigaben wählen", Komponente: "tordateien", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Arbeitsspeicher und Platz prüfen", "Speicher anlegen und Dienste starten", "DNS prüfen und HTTPS-Frontend schreiben"}},
	"tordateien-abwahl": {Name: "Tor-Freigaben abwählen", Komponente: "tordateien", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Verwaltung unter tor. beenden", "Onion-Dienste und Ablage stoppen", "Freigaben, Schlüssel, Speicher und Zugang löschen"}},
	"tordateien-vergroessern": {Name: "Speicher der Tor-Freigaben vergrößern", Komponente: "tordateien", Exklusiv: true,
		Schritte: []string{"Platz prüfen", "Speicher vergrößern"}},
	"xmpp-pruefen": {Name: "XMPP prüfen", Komponente: "xmpp",
		Schritte: []string{"DNS von xmpp. und gruppen.xmpp. prüfen und HTTPS-Frontend schreiben", "Zertifikate prüfen", "Aufräumen und Tagesstatistik"}},
	"xmpp-anwahl": {Name: "XMPP wählen", Komponente: "xmpp", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Arbeitsspeicher und Platz prüfen", "Speicher anlegen und Prosody starten", "DNS prüfen, HTTPS-Frontend und Firewall schreiben"}},
	"xmpp-abwahl": {Name: "XMPP abwählen", Komponente: "xmpp", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Öffentliche Seite beenden", "Prosody stoppen und Firewall schließen", "Konten, Nachrichten, Uploads und Speicher löschen"}},
	"xmpp-einstellungen": {Name: "XMPP-Föderation umstellen", Komponente: "xmpp", Exklusiv: true,
		Schritte: []string{"Prosody-Konfiguration schreiben", "Firewall anpassen und Prosody neu laden"}},
	"xmpp-vergroessern": {Name: "Speicher von XMPP vergrößern", Komponente: "xmpp", Exklusiv: true,
		Schritte: []string{"Platz prüfen", "Speicher vergrößern"}},
	"gps-pruefen": {Name: "GPS prüfen", Komponente: "gps",
		Schritte: []string{"DNS von gps. prüfen und HTTPS-Frontend schreiben", "Zertifikat prüfen"}},
	"gps-anwahl": {Name: "GPS wählen", Komponente: "gps", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Arbeitsspeicher und Platz prüfen", "Dienste starten", "DNS prüfen und HTTPS-Frontend schreiben", "Karte von Deutschland laden"}},
	"gps-abwahl": {Name: "GPS abwählen", Komponente: "gps", Exklusiv: true, DiensteUnterbrochen: true,
		Schritte: []string{"Seite unter gps. beenden", "Dienste stoppen", "Geräte, Standorte, Links, Karte und Zugang löschen"}},
	// Exklusiv wegen der längeren Frist; ein laufendes Update geht vor.
	"gps-karte": {Name: "Karte für GPS laden", Komponente: "gps", Exklusiv: true,
		Schritte: []string{"Karte von Deutschland laden und prüfen"}},
	"etherpad-vergroessern": {Name: "Speicher von Etherpad vergrößern", Komponente: "etherpad", Exklusiv: true,
		Schritte: []string{"Platz prüfen", "Speicher vergrößern"}},
}

// WartungSchritte sind die Schritte des Wartungslaufs (SPEC.md 18.4).
var WartungSchritte = []string{
	"Neue FamilienWölkchen-Freigaben prüfen", "Debian-Updates ermitteln und prüfen", "Wartungscheckpoint",
	"FamilienWölkchen aktualisieren", "Ergebnis prüfen", "Debian-Updates installieren", "Aufräumen",
}

// Schrittindizes des Wartungslaufs.
const (
	WSFreigaben = iota
	WSDebianErmitteln
	WSCheckpoint
	WSAktualisieren
	WSPruefen
	WSDebianInstallieren
	WSAufraeumen
)

// Job ist ein gespeicherter Job.
type Job struct {
	ID          int64  `json:"id"`
	Art         string `json:"art"`
	Komponente  string `json:"komponente"`
	Zustand     string `json:"zustand"`
	Herkunft    string `json:"herkunft"`
	Schritt     int    `json:"schritt"`
	Schritte    int    `json:"schritte"`
	Fortschritt int    `json:"fortschritt"` // Promille, -1 unbekannt
	Abbrechbar  bool   `json:"abbrechbar"`
	Checkpoint  string `json:"checkpoint,omitempty"`
	Fehlercode  string `json:"fehlercode,omitempty"`
	Ergebnis    string `json:"ergebnis,omitempty"`
	Erstellt    int64  `json:"erstellt"`
	Gestartet   int64  `json:"gestartet,omitempty"`
	Herzschlag  int64  `json:"herzschlag,omitempty"`
	Beendet     int64  `json:"beendet,omitempty"`
	// WartetAuf nennt bei einem wartenden Auftrag den laufenden davor; nur in
	// der Anzeige gesetzt, nicht gespeichert.
	WartetAuf string `json:"wartet_auf,omitempty"`
}

// Fehler.
var (
	ErrUnbekannt       = errors.New("unbekannte Jobart")
	ErrBelegt          = errors.New("ein gleichartiger Auftrag läuft bereits")
	ErrNichtDa         = errors.New("Auftrag nicht gefunden")
	ErrUebergang       = errors.New("Zustandswechsel nicht erlaubt")
	ErrNichtAbbrechbar = errors.New("Auftrag ist gerade nicht abbrechbar")
)

// Store verwaltet Jobs im Betriebsspeicher.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

func (s *Store) now() int64 {
	if s.Now != nil {
		return s.Now().Unix()
	}
	return time.Now().Unix()
}

const cols = `id, kind, component, state, origin, step_index, step_count, progress, cancellable, checkpoint, safe_error_code, result,
	created_at, COALESCE(started_at, 0), COALESCE(heartbeat_at, 0), COALESCE(finished_at, 0)`

func scan(r interface{ Scan(...any) error }) (Job, error) {
	var j Job
	var c int
	err := r.Scan(&j.ID, &j.Art, &j.Komponente, &j.Zustand, &j.Herkunft, &j.Schritt, &j.Schritte, &j.Fortschritt, &c,
		&j.Checkpoint, &j.Fehlercode, &j.Ergebnis, &j.Erstellt, &j.Gestartet, &j.Herzschlag, &j.Beendet)
	j.Abbrechbar = c == 1
	return j, err
}

// Anlegen legt einen Job an. Läuft bereits ein nicht beendeter Job derselben
// Art (oder bei exklusiven Arten ein beliebiger exklusiver Job), wird dessen
// ID mit ErrBelegt geliefert.
func (s *Store) Anlegen(ctx context.Context, art, herkunft string) (int64, error) {
	return s.AnlegenMit(ctx, art, herkunft, "", "")
}

// AnlegenMit legt einen Job an und schreibt in derselben Transaktion eine
// Einstellung (leerer Schlüssel: keine). So gilt eine Eingabe des Auftrags
// genau dann, wenn er angelegt wurde; ein abgelehnter zweiter Auftrag ändert
// sie nicht.
func (s *Store) AnlegenMit(ctx context.Context, art, herkunft, schluessel, wert string) (int64, error) {
	a, ok := Arten[art]
	if !ok {
		return 0, ErrUnbekannt
	}
	if herkunft != "admin" && herkunft != "root" && herkunft != "zeitplan" {
		return 0, errors.New("unbekannte Herkunft")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, kind FROM job WHERE state NOT IN ('succeeded','failed','cancelled','rolled_back')`)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			rows.Close()
			return 0, err
		}
		if k == art || (a.Exklusiv && Arten[k].Exklusiv) {
			rows.Close()
			return id, ErrBelegt
		}
	}
	rows.Close()
	c := 0
	if a.Abbrechbar {
		c = 1
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO job (kind, component, state, origin, step_count, cancellable, created_at) VALUES (?, ?, 'queued', ?, ?, ?, ?)`,
		art, a.Komponente, herkunft, len(a.Schritte), c, s.now())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if schluessel != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, schluessel, wert, s.now()); err != nil {
			return 0, err
		}
	}
	// Höchstens 200 beendete Jobs aufbewahren, höchstens 90 Tage.
	if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE state IN ('succeeded','failed','cancelled','rolled_back') AND
		(finished_at < ? OR id NOT IN (SELECT id FROM job ORDER BY id DESC LIMIT 200))`, s.now()-90*86400); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Holen liefert einen Job.
func (s *Store) Holen(ctx context.Context, id int64) (Job, error) {
	j, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM job WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNichtDa
	}
	return j, err
}

// Liste liefert die neuesten n Jobs (höchstens 50).
func (s *Store) Liste(ctx context.Context, n int) ([]Job, error) {
	if n <= 0 || n > 50 {
		n = 50
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM job ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		j, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Letzter liefert den neuesten Job einer Art (ErrNichtDa ohne).
func (s *Store) Letzter(ctx context.Context, art string) (Job, error) {
	j, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM job WHERE kind = ? ORDER BY id DESC LIMIT 1`, art))
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNichtDa
	}
	return j, err
}

// Laufend liefert den laufenden Auftrag des Jobausführers oder (eigen) eines
// eigenen Dienstes; ErrNichtDa ohne. Ein Auftrag, der seit HerzschlagFrist
// kein Lebenszeichen gibt, zählt nicht.
func (s *Store) Laufend(ctx context.Context, eigen bool) (Job, error) {
	in := "NOT IN"
	if eigen {
		in = "IN"
	}
	j, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM job WHERE kind `+in+` (`+eigeneDienste()+`)
		AND state IN ('preflight','running','verifying','cancel_requested','rolling_back')
		AND COALESCE(heartbeat_at, started_at, 0) >= ? ORDER BY id LIMIT 1`, s.now()-int64(HerzschlagFrist/time.Second)))
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNichtDa
	}
	return j, err
}

// WartetAuf nennt für einen wartenden Auftrag den gerade laufenden: Der
// Jobausführer arbeitet einen nach dem anderen ab (Prüfung v2.6, Hinweis).
func (s *Store) WartetAuf(ctx context.Context, j Job) string {
	if j.Zustand != Queued || Arten[j.Art].EigenerDienst {
		return ""
	}
	l, err := s.Laufend(ctx, false)
	if err != nil {
		return ""
	}
	return Arten[l.Art].Name
}

// Naechster übernimmt den ältesten wartenden Job (queued → preflight).
// eigeneDienste ist die SQL-Liste der Arten mit eigenem Dienst (feste
// Namen aus Arten, keine Eingaben).
func eigeneDienste() string {
	l := []string{"''"}
	for k, a := range Arten {
		if a.EigenerDienst {
			l = append(l, "'"+k+"'")
		}
	}
	return strings.Join(l, ",")
}

func (s *Store) Naechster(ctx context.Context) (Job, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback()
	j, err := scan(tx.QueryRowContext(ctx, `SELECT `+cols+` FROM job WHERE state = 'queued' AND kind NOT IN (`+eigeneDienste()+`) ORDER BY id LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNichtDa
	}
	if err != nil {
		return j, err
	}
	now := s.now()
	if _, err := tx.ExecContext(ctx, `UPDATE job SET state = 'preflight', started_at = ?, heartbeat_at = ? WHERE id = ?`, now, now, j.ID); err != nil {
		return j, err
	}
	j.Zustand, j.Gestartet, j.Herzschlag = Preflight, now, now
	return j, tx.Commit()
}

// Setze wechselt den Zustand, wenn der Übergang erlaubt ist.
func (s *Store) Setze(ctx context.Context, id int64, nach string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var von string
	if err := tx.QueryRowContext(ctx, `SELECT state FROM job WHERE id = ?`, id).Scan(&von); err != nil {
		return ErrNichtDa
	}
	if !Uebergang(von, nach) {
		return fmt.Errorf("%w: %s → %s", ErrUebergang, von, nach)
	}
	fin := sql.NullInt64{}
	if IsFinal(nach) {
		fin = sql.NullInt64{Int64: s.now(), Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET state = ?, heartbeat_at = ?, finished_at = COALESCE(?, finished_at) WHERE id = ?`, nach, s.now(), fin, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Fortschritt meldet Schritt, Promille (-1 unbekannt) und Herzschlag.
func (s *Store) Fortschritt(ctx context.Context, id int64, schritt, promille int) error {
	if promille < -1 || promille > 1000 {
		promille = -1
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE job SET step_index = ?, progress = CASE WHEN ? >= 0 THEN max(progress, ?) ELSE progress END, heartbeat_at = ? WHERE id = ?`,
		schritt, promille, promille, s.now(), id)
	return err
}

// Herzschlag bestätigt, dass der Ausführer lebt.
func (s *Store) Herzschlag(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE job SET heartbeat_at = ? WHERE id = ?`, s.now(), id)
	return err
}

// Checkpoint hält einen sicheren Zwischenstand und die Abbrechbarkeit fest.
func (s *Store) Checkpoint(ctx context.Context, id int64, cp string, abbrechbar bool) error {
	if len(cp) > 32 {
		return errors.New("Checkpoint zu lang")
	}
	c := 0
	if abbrechbar {
		c = 1
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE job SET checkpoint = ?, cancellable = ?, heartbeat_at = ? WHERE id = ?`, cp, c, s.now(), id)
	return err
}

// Abschluss setzt Endzustand, sicheren Fehlercode und Ergebnis.
func (s *Store) Abschluss(ctx context.Context, id int64, nach, fehlercode, ergebnis string) error {
	if !IsFinal(nach) || len(fehlercode) > 64 || len(ergebnis) > 65536 {
		return ErrUebergang
	}
	if nach == RolledBack {
		// Der Weg führt über „wird zurückgenommen“. Nach einem Absturz steht der
		// Auftrag noch auf „läuft“; ohne diesen Schritt bliebe er dort für immer
		// und blockierte jedes weitere Update (Laborbefund v2.4).
		if j, err := s.Holen(ctx, id); err != nil {
			return err
		} else if j.Zustand != RollingBack {
			if err := s.Setze(ctx, id, RollingBack); err != nil {
				return err
			}
		}
	}
	// Ergebnis vor dem Endzustand: Wer auf das Ende wartet, liest sonst dazwischen
	// einen fertigen Auftrag ohne Ergebnis (Laborbefund v2.8).
	if j, err := s.Holen(ctx, id); err != nil {
		return err
	} else if IsFinal(j.Zustand) {
		return ErrUebergang
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE job SET safe_error_code = ?, result = ?, progress = CASE WHEN ? = 'succeeded' THEN 1000 ELSE progress END WHERE id = ?`,
		fehlercode, ergebnis, nach, id); err != nil {
		return err
	}
	return s.Setze(ctx, id, nach)
}

// Abbrechen fordert den Abbruch an. Ein wartender Job endet sofort.
func (s *Store) Abbrechen(ctx context.Context, id int64) error {
	j, err := s.Holen(ctx, id)
	if err != nil {
		return err
	}
	if IsFinal(j.Zustand) || j.Zustand == CancelRequested {
		return nil
	}
	if !j.Abbrechbar {
		return ErrNichtAbbrechbar
	}
	if j.Zustand == Queued {
		return s.Setze(ctx, id, Cancelled)
	}
	return s.Setze(ctx, id, CancelRequested)
}

// AbbruchGewuenscht meldet einen angeforderten Abbruch.
func (s *Store) AbbruchGewuenscht(ctx context.Context, id int64) bool {
	j, err := s.Holen(ctx, id)
	return err == nil && j.Zustand == CancelRequested
}

// Verwaist liefert Jobs, die beim Start des Ausführers noch als laufend
// gelten (der Ausführer läuft nur einmal; jeder solche Job ist verwaist).
func (s *Store) Verwaist(ctx context.Context) ([]Job, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM job WHERE state IN ('preflight','running','verifying','cancel_requested','rolling_back') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		j, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// OhneRueckmeldung: Ab diesem Alter des Herzschlags zeigt die Oberfläche
// „keine Rückmeldung“ (der Ausführer schreibt alle zwei Sekunden).
const OhneRueckmeldung = 15 * time.Second

// Ruhezeiten der Dienstüberwachung (SPEC.md 16.4): Ein Auftrag, der Dienste
// planmäßig anhält, gilt als laufend, solange sein Herzschlag höchstens
// HerzschlagFrist alt ist (ein hängender oder verwaister Auftrag schaltet die
// Überwachung so nicht dauerhaft ab), und wirkt nach seinem Ende noch
// Nachlauf lang nach, bis die Dienste wieder gestartet sind.
const (
	HerzschlagFrist = 10 * time.Minute
	Nachlauf        = 10 * time.Minute
)

// unterbrechendeArten ist die SQL-Liste der Arten mit DiensteUnterbrochen
// (feste Namen aus Arten, keine Eingaben).
func unterbrechendeArten() string {
	l := []string{"''"}
	for k, a := range Arten {
		if a.DiensteUnterbrochen {
			l = append(l, "'"+k+"'")
		}
	}
	return strings.Join(l, ",")
}

// DiensteUnterbrochen meldet, ob gerade ein Auftrag Dienste planmäßig anhält
// oder ein solcher vor weniger als Nachlauf endete. Wartende Aufträge zählen
// nicht: Sie haben noch nichts angehalten.
func (s *Store) DiensteUnterbrochen(ctx context.Context) (bool, error) {
	now := s.now()
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM job WHERE kind IN (`+unterbrechendeArten()+`) AND (
		(state NOT IN ('queued','succeeded','failed','cancelled','rolled_back') AND COALESCE(heartbeat_at, started_at, 0) >= ?)
		OR (state IN ('succeeded','failed','cancelled','rolled_back') AND COALESCE(finished_at, 0) >= ?))`,
		now-int64(HerzschlagFrist/time.Second), now-int64(Nachlauf/time.Second)).Scan(&n)
	return n > 0, err
}
