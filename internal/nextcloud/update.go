package nextcloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// CheckpointDir enthält den Wartungscheckpoint eines Nextcloud-Updates
// (SPEC.md 17.4): Datenbankdump, config.php und die vorherige Notizen-App.
// Der vorherige Programmcode bleibt unter CodeRoot/<alte Version>.
const CheckpointDir = StateDir + "/checkpoint"

// Schluessel ist der mitgelieferte OpenPGP-Schlüssel der Releasequelle.
const Schluessel = "/usr/local/lib/familienwoelkchen/nextcloud-release.asc"

// UpdateErgebnis beschreibt ein Nextcloud-Update (U2, SPEC.md 18.3).
type UpdateErgebnis struct {
	// Zustand: keine, installiert, zurueckgestellt, zurueckgenommen, offen, fehler.
	Zustand string `json:"zustand"`
	// Grund ist ein Allowlistwert von ereignis.UpdateGrund.
	Grund   string `json:"grund,omitempty"`
	Von     string `json:"von,omitempty"`
	Nach    string `json:"nach,omitempty"`
	Notizen string `json:"notizen,omitempty"`
	// Schritt nennt den gescheiterten Schritt (Allowlistwert von
	// ereignis.NCSchritt), damit eine Rücknahme nachvollziehbar bleibt.
	Schritt string `json:"schritt,omitempty"`
}

// Ziel kennzeichnet die angestrebte Kombination aus Server- und Notizenversion;
// eine zurückgenommene Kombination versucht der Wartungslauf nicht erneut.
func (e UpdateErgebnis) Ziel() string {
	n := e.Nach
	if n == "" {
		n = e.Von
	}
	return n + "/" + e.Notizen
}

// schrittFehler ist ein Fehler beim Umschalten mit sicherem Schrittcode.
type schrittFehler struct {
	schritt string
	err     error
}

func (f schrittFehler) Error() string { return f.schritt + ": " + f.err.Error() }
func (f schrittFehler) Unwrap() error { return f.err }

func beiSchritt(schritt string, err error) error {
	if err == nil {
		return nil
	}
	return schrittFehler{schritt, err}
}

// Updater aktualisiert Server und Notizen-App innerhalb des Rahmens.
type Updater struct {
	Occ   Occ
	Bezug Bezug
	Frame componentframe.Frame
	// Reservieren reserviert Platz für Download, Code und Checkpoint und
	// liefert die Freigabe (SPEC.md 19.1).
	Reservieren func(ctx context.Context, bytes uint64) (func(), error)
	// HTTPPruefen prüft Nextcloud über das Frontend (im Test ersetzbar).
	HTTPPruefen func(ctx context.Context) error
	// Gesperrt ist das Ziel (UpdateErgebnis.Ziel) eines zurückgenommenen
	// Updates. Der automatische Lauf versucht es nicht erneut (SPEC.md 18.3);
	// eine neuere Version oder die manuelle Sofortinstallation schon.
	Gesperrt string
	// Sofort ist die manuelle Sofortinstallation; sie übergeht Gesperrt.
	Sofort bool
}

// UpdateReserve ist der Platzbedarf eines Updates.
const UpdateReserve = 2 << 30

func (u Updater) quellen() (srv componentframe.Download, apps componentframe.Download, kSrv, kNotes componentframe.Component, err error) {
	for _, d := range u.Frame.Downloads {
		switch d.Kind {
		case "nextcloud-server":
			srv = d
		case "nextcloud-apps":
			apps = d
		}
	}
	for _, c := range u.Frame.Components {
		switch c.Name {
		case "nextcloud":
			kSrv = c
		case "nextcloud-notes":
			kNotes = c
		}
	}
	if srv.BaseURI == "" || apps.BaseURI == "" || kSrv.Name == "" || kNotes.Name == "" {
		err = errors.New("Komponentenrahmen ohne Nextcloud-Quellen")
	}
	return
}

// Ziel wählt die nächste Serverversion: zuerst die neueste der laufenden
// Hauptversion, danach die nächste Hauptversion. Hauptversionen werden nie
// übersprungen (SPEC.md 18.3).
func Ziel(vs []string, aktuell string, majors []string, minimum string) string {
	am, _, _ := strings.Cut(aktuell, ".")
	naechste := fmt.Sprint(atoi(am) + 1)
	for _, m := range []string{am, naechste} {
		best := ""
		for _, v := range vs {
			vm, _, _ := strings.Cut(v, ".")
			if vm == m && ImRahmen(v, majors, minimum) && VersionVergleichen(v, aktuell) > 0 && (best == "" || VersionVergleichen(v, best) > 0) {
				best = v
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

// Aktualisieren prüft und installiert verfügbare Updates. Ohne sicheren
// Rückweg wird nichts geändert; bei einem Fehler nach dem Umschalten werden
// Code, Datenbank, Konfiguration und App gemeinsam zurückgesetzt.
func (u Updater) Aktualisieren(ctx context.Context) UpdateErgebnis {
	e := UpdateErgebnis{Zustand: "keine", Von: Version()}
	if !Installiert() || e.Von == "" {
		return e
	}
	srv, apps, kSrv, kNotes, err := u.quellen()
	if err != nil {
		return UpdateErgebnis{Zustand: "fehler", Grund: "rahmen", Von: e.Von}
	}
	vs, err := u.Bezug.ServerVersionen(ctx, srv.BaseURI)
	if err != nil {
		return UpdateErgebnis{Zustand: "fehler", Grund: "quelle", Von: e.Von, Schritt: "versionsliste"}
	}
	if !ImRahmen(e.Von, kSrv.AllowedMajorVersions, "0") {
		// Laufende Hauptversion nicht mehr im Rahmen: nicht automatisch wechseln.
		return UpdateErgebnis{Zustand: "zurueckgestellt", Grund: "hauptversion", Von: e.Von}
	}
	ziel := Ziel(vs, e.Von, kSrv.AllowedMajorVersions, kSrv.MinimumVersion)
	serverZiel := ziel
	if serverZiel == "" {
		serverZiel = e.Von
	}
	// Notizen-App passend zur Zielversion des Servers.
	liste, err := u.Bezug.LadeAppListe(ctx, apps.BaseURI, serverZiel)
	if err != nil {
		return UpdateErgebnis{Zustand: "fehler", Grund: "quelle", Von: e.Von, Nach: ziel, Schritt: "appliste"}
	}
	rel, cert, err := WaehleApp(liste, "notes", kNotes.AllowedMajorVersions, kNotes.MinimumVersion)
	notesNeu := err == nil && VersionVergleichen(rel.Version, AppVersion("notes")) > 0
	if ziel == "" && !notesNeu {
		return e
	}
	e.Nach, e.Notizen = ziel, AppVersion("notes")
	if notesNeu {
		e.Notizen = rel.Version
	}
	if u.gesperrt(e) {
		e.Zustand, e.Grund = "zurueckgestellt", "gesperrt"
		return e
	}
	if u.Reservieren != nil {
		frei, err := u.Reservieren(ctx, UpdateReserve)
		if err != nil {
			e.Zustand, e.Grund = "zurueckgestellt", "platz"
			return e
		}
		defer frei()
	}
	code := CodeLink
	if ziel != "" {
		archiv, sig, err := u.Bezug.LadeServer(ctx, srv.BaseURI, ziel)
		if err != nil {
			e.Zustand, e.Grund, e.Schritt = "fehler", "quelle", "download"
			return e
		}
		defer os.Remove(archiv)
		defer os.Remove(sig)
		if err := PruefeServer(ctx, archiv, sig, Schluessel, srv.SigningKeyFingerprints); err != nil {
			e.Zustand, e.Grund, e.Schritt = "fehler", "signatur", "signatur"
			return e
		}
		if code, err = EntpackeServer(ctx, archiv, ziel, u.Occ.Beat); err != nil {
			e.Zustand, e.Grund, e.Schritt = "fehler", "signatur", "entpacken"
			return e
		}
	}
	var notesArchiv []byte
	if notesNeu || ziel != "" {
		if !notesNeu {
			rel.Version = AppVersion("notes")
		}
		if notesNeu {
			root, _ := os.ReadFile(filepath.Join(code, "resources", "codesigning", "root.crt"))
			crl, _ := os.ReadFile(filepath.Join(code, "resources", "codesigning", "root.crl"))
			c, err := PruefeAppZertifikat([]byte(cert), root, crl, apps.SigningKeyFingerprints, "notes")
			if err == nil {
				notesArchiv, err = u.Bezug.LadeApp(ctx, rel)
			}
			if err == nil {
				err = PruefeAppSignatur(c, notesArchiv, rel.Signature)
			}
			if err != nil {
				e.Zustand, e.Grund, e.Schritt = "fehler", "signatur", "app"
				return e
			}
		}
	}
	// Checkpoint: Wartungsmodus, Dump, Konfiguration, App.
	if err := u.checkpoint(ctx, e.Von); err != nil {
		// Nichts umgeschaltet: Wartungsmodus aus und den angehaltenen Cron
		// wieder starten (sonst liefe Nextcloud ohne Hintergrundaufgaben).
		u.Occ.Ausfuehren(context.Background(), "maintenance:mode", "--off")
		Steuerung{}.systemctl(context.Background(), "start", CronUnit)
		vermerk{Von: e.Von, Phase: phaseFertig}.schreiben(CheckpointDir)
		e.Schritt = "checkpoint"
		e.Zustand, e.Grund = "zurueckgestellt", "checkpoint"
		return e
	}
	if err := u.umschalten(ctx, ziel, notesArchiv, e.Notizen); err != nil {
		e.Schritt = "umschalten"
		var sf schrittFehler
		if errors.As(err, &sf) {
			e.Schritt = sf.schritt
		}
		if rerr := u.zuruecknehmen(context.Background(), e.Von); rerr != nil {
			vermerk{Von: e.Von, Phase: phaseOffen}.schreiben(CheckpointDir)
			e.Zustand, e.Grund = "offen", "offen"
			return e
		}
		vermerk{Von: e.Von, Phase: phaseFertig}.schreiben(CheckpointDir)
		e.Zustand, e.Grund = "zurueckgenommen", "zurueckgenommen"
		return e
	}
	// Alter Code bleibt bis zur Aufräumfrist des Checkpoints (48 Stunden).
	vermerk{Von: e.Von, Phase: phaseFertig}.schreiben(CheckpointDir)
	e.Zustand = "installiert"
	return e
}

// checkpoint sichert alles, was die Rücknahme braucht. Scheitert er, ist noch
// nichts verändert.
func (u Updater) checkpoint(ctx context.Context, von string) error {
	os.RemoveAll(CheckpointDir)
	if err := os.MkdirAll(CheckpointDir, 0o700); err != nil {
		return err
	}
	v := vermerk{Von: von, Phase: phaseSichern}
	if err := v.schreiben(CheckpointDir); err != nil {
		return err
	}
	u.Occ.Ausfuehren(ctx, "maintenance:mode", "--on")
	Steuerung{}.systemctl(ctx, "stop", CronUnit)
	if err := DumpInDatei(ctx, filepath.Join(CheckpointDir, "datenbank.sql")); err != nil {
		return err
	}
	if err := kopieren(filepath.Join(ConfigDir, "config.php"), filepath.Join(CheckpointDir, "config.php")); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(AppsDir, "notes")); err == nil {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "cp", Args: []string{"-a", filepath.Join(AppsDir, "notes"), filepath.Join(CheckpointDir, "notes")}, Timeout: 5 * time.Minute}); err != nil {
			return err
		}
	}
	v.Phase = phaseUmschalten
	return v.schreiben(CheckpointDir)
}

// DumpInDatei schreibt einen konsistenten Datenbankdump direkt in eine Datei
// (ohne Zwischenpuffer) und verlangt das Abschlusskennzeichen.
func DumpInDatei(ctx context.Context, pfad string) error {
	f, err := os.OpenFile(pfad, os.O_CREATE|os.O_TRUNC|os.O_WRONLY|syscallNoFollow, 0o600)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/mariadb-dump", "--protocol=socket", "--single-transaction",
		"--default-character-set=utf8mb4", "--routines", "--events", Datenbank)
	cmd.Env = []string{"PATH=" + sysx.SafePath, "LC_ALL=C.UTF-8", "HOME=/root"}
	cmd.Stdout = f
	err = cmd.Run()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("Datenbankdump fehlgeschlagen: %w", err)
	}
	b, err := os.ReadFile(pfad)
	if err != nil || !dumpVollstaendig(b) {
		return errors.New("Datenbankdump unvollständig")
	}
	return nil
}

func (u Updater) umschalten(ctx context.Context, ziel string, notes []byte, notesVersion string) error {
	if err := (Steuerung{}).systemctl(ctx, "stop", PHPUnit); err != nil {
		return beiSchritt("dienst", err)
	}
	if ziel != "" {
		if err := Aktivieren(ziel); err != nil {
			return beiSchritt("aktivieren", err)
		}
	}
	if notes != nil {
		if err := EntpackeApp(notes, "notes", notesVersion); err != nil {
			return beiSchritt("app", err)
		}
	}
	if _, err := u.Occ.Ausfuehren(ctx, "upgrade"); err != nil {
		return beiSchritt("upgrade", err)
	}
	if out, err := u.Occ.Ausfuehren(ctx, "integrity:check-core", "--output=json"); err != nil || len(strings.TrimSpace(string(jsonTeil(out)))) > 2 {
		return beiSchritt("integritaet", errors.New("Integritätsprüfung von Nextcloud fehlgeschlagen"))
	}
	domain, err := Adapter{Occ: u.Occ}.domain(ctx)
	if err != nil {
		return beiSchritt("haertung", err)
	}
	if err := u.Occ.Anwenden(ctx, domain); err != nil {
		return beiSchritt("haertung", err)
	}
	u.Occ.Ausfuehren(ctx, "app:enable", "notes")
	u.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
	if err := (Steuerung{}).systemctl(ctx, "start", PHPUnit); err != nil {
		return beiSchritt("dienst", err)
	}
	s, err := u.Occ.LeseStatus(ctx)
	if err != nil || !s.Installiert || s.Wartung || s.DBUpgrade {
		return beiSchritt("status", errors.New("Nextcloud nach dem Update nicht betriebsbereit"))
	}
	if ab, err := u.Occ.Pruefen(ctx, domain); err != nil || len(ab) > 0 {
		return beiSchritt("haertung", errors.New("Härtung nach dem Update nicht im Sollzustand"))
	}
	if u.HTTPPruefen != nil {
		if err := u.HTTPPruefen(ctx); err != nil {
			return beiSchritt("http", err)
		}
	}
	Steuerung{}.systemctl(ctx, "start", CronUnit)
	return nil
}

// zuruecknehmen setzt Code, Datenbank, Konfiguration und App gemeinsam auf
// den Checkpoint zurück.
func (u Updater) zuruecknehmen(ctx context.Context, alt string) error {
	st := Steuerung{}
	st.systemctl(ctx, "stop", PHPUnit)
	var fehler []error
	fehler = append(fehler, Aktivieren(alt))
	sql := "DROP DATABASE IF EXISTS `" + Datenbank + "`; CREATE DATABASE `" + Datenbank + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;"
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", "-e", sql}, Timeout: 5 * time.Minute})
	fehler = append(fehler, err)
	if err == nil {
		f, err := os.Open(filepath.Join(CheckpointDir, "datenbank.sql"))
		if err == nil {
			_, err = sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", Datenbank}, Stdin: f, Timeout: 30 * time.Minute})
			f.Close()
		}
		fehler = append(fehler, err)
	}
	uid, gid, _ := KontoUIDGID()
	if b, err := os.ReadFile(filepath.Join(CheckpointDir, "config.php")); err == nil {
		_, err = sysx.WriteFileAtomic(filepath.Join(ConfigDir, "config.php"), b, 0o640, uid, gid)
		fehler = append(fehler, err)
	} else {
		fehler = append(fehler, err)
	}
	if _, err := os.Stat(filepath.Join(CheckpointDir, "notes")); err == nil {
		os.RemoveAll(filepath.Join(AppsDir, "notes"))
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "cp", Args: []string{"-a", filepath.Join(CheckpointDir, "notes"), filepath.Join(AppsDir, "notes")}, Timeout: 5 * time.Minute})
		fehler = append(fehler, err)
	}
	u.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
	fehler = append(fehler, st.systemctl(ctx, "start", PHPUnit))
	st.systemctl(ctx, "start", CronUnit)
	if err := errors.Join(fehler...); err != nil {
		return err
	}
	s, err := u.Occ.LeseStatus(ctx)
	if err != nil || !s.Installiert || s.Version != alt || s.Wartung || s.DBUpgrade {
		return errors.New("Rücknahme nicht vollständig")
	}
	return nil
}

func kopieren(von, nach string) error {
	b, err := os.ReadFile(von)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(nach, b, 0o600, 0, 0)
	return err
}

// Aufraeumen entfernt Checkpoint und ältere Programmversionen 48 Stunden
// nach einem abgeschlossenen Update (SPEC.md 17.4). Bei einem unterbrochenen
// oder nicht vollständig zurückgenommenen Update ist er der einzige Rückweg.
func Aufraeumen(now time.Time) {
	if v, ok := leseVermerk(CheckpointDir); ok && v.Phase != phaseFertig {
		return
	}
	if st, err := os.Stat(CheckpointDir); err == nil && now.Sub(st.ModTime()) >= 48*time.Hour {
		os.RemoveAll(CheckpointDir)
	}
	if _, err := os.Stat(CheckpointDir); err == nil {
		return // Rückweg noch nötig: alten Code behalten.
	}
	aktuell := Version()
	eintraege, _ := os.ReadDir(CodeRoot)
	for _, e := range eintraege {
		n := e.Name()
		if e.IsDir() && versionRe.MatchString(n) && n != aktuell {
			os.RemoveAll(filepath.Join(CodeRoot, n))
		}
		if strings.HasSuffix(n, ".neu") {
			os.RemoveAll(filepath.Join(CodeRoot, n))
		}
	}
}

// gesperrt meldet, ob der automatische Lauf genau dieses Ziel nach einer
// Rücknahme auslässt. Eine neuere Server- oder Notizen-Version ergibt ein
// anderes Ziel und wird wieder versucht, die Sofortinstallation immer.
func (u Updater) gesperrt(e UpdateErgebnis) bool {
	return !u.Sofort && u.Gesperrt != "" && e.Ziel() == u.Gesperrt
}
