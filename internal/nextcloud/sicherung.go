package nextcloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Adapter ist der Sicherungsadapter für Nextcloud (SPEC.md 17): Konten mit
// Zwei-Faktor-Daten, Freigaben, Notizen und Dateien. Nicht enthalten sind
// Vorschaubilder, Uploadreste und Sitzungen. Der Inhalt einer kleinen
// Sicherung liegt im Speicher; größere Bestände brauchen das Vollbackup als
// Stream. Ein zu großer Bestand wird nie gekürzt (SPEC.md 17.3).
//
// Die Größe des Speicherbereichs gehört nicht zur Sicherung: Sie passt in
// jeden Bereich, der ihre Dateien fasst, auch in einen kleineren als zuvor.
type Adapter struct {
	Occ Occ
	// Grenze ist die höchste Rohgröße (Standard sicherung.MaxKleinesArchiv).
	Grenze int64
	// Angehalten lässt Nextcloud nach dem Vollbackup im Wartungsmodus
	// (Umzug, SPEC.md 17.6).
	Angehalten bool
}

func (Adapter) Name() string { return "nextcloud" }
func (Adapter) Titel() string {
	return "Nextcloud (Konten mit Zwei-Faktor-Daten, Freigaben, Notizen und Dateien)"
}
func (Adapter) Schema() int { return 1 }

// Dateien des Adapters.
const (
	sDatenbank   = "datenbank.sql"
	sGeheimnisse = "geheimnisse.json"
	sDateien     = "dateien.tar"
	sVersion     = "version.json"
)

// geheimnisSchluessel sind die Instanzwerte, ohne die Tokens, App-Passwörter
// und gespeicherte Anmeldedaten nach dem Restore nicht mehr lesbar wären.
var geheimnisSchluessel = []string{"instanceid", "secret", "passwordsalt"}

var geheimnisWertRe = regexp.MustCompile(`^[A-Za-z0-9+/=._-]{8,256}$`)

// ausgelassen meldet Pfade im Datenverzeichnis, die nicht gesichert werden:
// Vorschaubilder, Uploadreste (Chunks), Caches und Temp.
func ausgelassen(rel string) bool {
	teile := strings.Split(rel, "/")
	if len(teile) >= 2 && strings.HasPrefix(teile[0], "appdata_") && teile[1] == "preview" {
		return true
	}
	if len(teile) >= 2 && (teile[1] == "uploads" || teile[1] == "cache") && !strings.HasPrefix(teile[0], "appdata_") {
		return true
	}
	return false
}

// Umfang summiert die zu sichernden Dateien.
func Umfang(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel != "." && ausgelassen(filepath.ToSlash(rel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			i, err := d.Info()
			if err != nil {
				return err
			}
			n += i.Size()
		}
		return nil
	})
	return n, err
}

func (a Adapter) grenze() int64 {
	if a.Grenze > 0 {
		return a.Grenze
	}
	return sicherung.MaxKleinesArchiv
}

// angaben liefert Instanzwerte und Versionen.
func (a Adapter) angaben(ctx context.Context) (gj, vj []byte, err error) {
	geheim := map[string]string{}
	for _, k := range geheimnisSchluessel {
		out, err := a.Occ.Ausfuehren(ctx, "config:system:get", k)
		v := strings.TrimSpace(string(out))
		if err != nil || !geheimnisWertRe.MatchString(v) {
			return nil, nil, fmt.Errorf("Instanzwert %s nicht lesbar", k)
		}
		geheim[k] = v
	}
	gj, _ = json.Marshal(geheim)
	vj, _ = json.Marshal(map[string]string{"nextcloud": Version(), "notes": AppVersion("notes")})
	return gj, vj, nil
}

// auszug schreibt den Datenbankauszug (eine Transaktion) in den
// Arbeitsordner von root; weg löscht ihn und ist nie nil.
func auszug(ctx context.Context) (pfad string, weg func(), err error) {
	weg = func() {}
	if pfad, err = sicherung.ArbeitsDatei(sicherung.VollArbeit, "nextcloud-"+sDatenbank); err != nil {
		return "", weg, err
	}
	return pfad, func() { os.Remove(pfad) }, DumpInDatei(ctx, pfad)
}

// Sichern erzeugt einen konsistenten Stand für eine kleine Sicherung:
// Wartungsmodus (keine Schreibvorgänge), Datenbankdump, Dateien,
// Instanzwerte.
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	if !Installiert() {
		return nil, errors.New("Nextcloud ist nicht eingerichtet")
	}
	n, err := Umfang(DataDir)
	if err != nil {
		return nil, err
	}
	if n > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	if _, err := a.Occ.Ausfuehren(ctx, "maintenance:mode", "--on"); err != nil {
		return nil, err
	}
	defer a.Occ.Ausfuehren(context.Background(), "maintenance:mode", "--off")
	gj, vj, err := a.angaben(ctx)
	if err != nil {
		return nil, err
	}
	p, weg, err := auszug(ctx)
	defer weg()
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(p); err != nil {
		return nil, err
	} else if st.Size()+n > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	dump, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var tb bytes.Buffer
	if err := sicherung.BaumTar(&tb, DataDir, ausgelassen, false, a.grenze()-int64(len(dump))); err != nil {
		return nil, err
	}
	return []sicherung.Datei{
		{Name: sDatenbank, Daten: dump}, {Name: sGeheimnisse, Daten: gj},
		{Name: sDateien, Daten: tb.Bytes()}, {Name: sVersion, Daten: vj},
	}, nil
}

// Gross: Dateien und Datenbankauszug sind im Vollbackup ein Strom.
func (Adapter) Gross(d string) bool { return d == sDateien || d == sDatenbank }

// StromSichern hält Nextcloud bis zum Ende des Vollbackups im Wartungsmodus
// (SPEC.md 17.2: ohne Snapshot bleiben Änderungen bis zum Ende gesperrt).
func (a Adapter) StromSichern(ctx context.Context) ([]sicherung.Datei, []sicherung.Quelle, func(), error) {
	frei := func() {}
	if !Installiert() {
		return nil, nil, frei, errors.New("Nextcloud ist nicht eingerichtet")
	}
	if _, err := a.Occ.Ausfuehren(ctx, "maintenance:mode", "--on"); err != nil {
		return nil, nil, frei, err
	}
	wieder := func() {
		if !a.Angehalten {
			a.Occ.Ausfuehren(context.Background(), "maintenance:mode", "--off")
		}
	}
	gj, vj, err := a.angaben(ctx)
	if err != nil {
		return nil, nil, wieder, err
	}
	p, weg, err := auszug(ctx)
	frei = func() { weg(); wieder() }
	if err != nil {
		return nil, nil, frei, err
	}
	db, err := sicherung.DateiQuelle(sDatenbank, p)
	if err != nil {
		return nil, nil, frei, err
	}
	return []sicherung.Datei{{Name: sGeheimnisse, Daten: gj}, {Name: sVersion, Daten: vj}},
		[]sicherung.Quelle{db, {Name: sDateien, Schreiben: func(w io.Writer, trocken bool) error {
			return sicherung.BaumTar(w, DataDir, ausgelassen, trocken, 0)
		}}}, frei, nil
}

// inhalt ist der geprüfte Inhalt einer Nextcloud-Sicherung.
type inhalt struct {
	geheim  map[string]string
	version map[string]string
}

var versionRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

// leseKlein prüft die kleinen Dateien (Instanzwerte und Versionen).
func (a Adapter) leseKlein(dateien map[string][]byte) (inhalt, error) {
	var in inhalt
	if len(dateien) != 2 {
		return in, sicherung.ErrInhalt
	}
	for _, n := range []string{sGeheimnisse, sVersion} {
		if _, ok := dateien[n]; !ok {
			return in, fmt.Errorf("%w (Nextcloud: %s fehlt)", sicherung.ErrInhalt, n)
		}
	}
	if err := json.Unmarshal(dateien[sGeheimnisse], &in.geheim); err != nil || len(in.geheim) != len(geheimnisSchluessel) {
		return in, sicherung.ErrFormat
	}
	for _, k := range geheimnisSchluessel {
		if !geheimnisWertRe.MatchString(in.geheim[k]) {
			return in, fmt.Errorf("%w (Nextcloud: Instanzwert %s)", sicherung.ErrInhalt, k)
		}
	}
	if err := json.Unmarshal(dateien[sVersion], &in.version); err != nil || !versionRe.MatchString(in.version["nextcloud"]) {
		return in, sicherung.ErrFormat
	}
	return in, nil
}

// tarPruefenStrom prüft das innere Archiv vollständig (SPEC.md 17.5).
func tarPruefenStrom(r io.Reader) error {
	if err := sicherung.BaumLesen(r, func(sicherung.BaumEintrag) error { return nil }); err != nil {
		return fmt.Errorf("Nextcloud-Dateiarchiv: %w", err)
	}
	return nil
}

// dumpDateiVollstaendig prüft Anfang und Ende eines Auszugs auf der Platte.
func dumpDateiVollstaendig(pfad string) bool {
	f, err := os.Open(pfad)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	const rand = 4096
	if st.Size() <= 2*rand {
		b, err := io.ReadAll(f)
		return err == nil && dumpVollstaendig(b)
	}
	b := make([]byte, 2*rand)
	if _, err := f.ReadAt(b[:rand], 0); err != nil {
		return false
	}
	if _, err := f.ReadAt(b[rand:], st.Size()-rand); err != nil {
		return false
	}
	return dumpVollstaendig(b)
}

// dumpVollstaendig verlangt Anfang und Abschlusskennzeichen von mariadb-dump.
func dumpVollstaendig(b []byte) bool {
	t := bytes.TrimRight(b, "\n ")
	letzte := t
	if i := bytes.LastIndexByte(t, '\n'); i >= 0 {
		letzte = t[i+1:]
	}
	anfang := bytes.HasPrefix(b, []byte("/*")) || bytes.HasPrefix(b, []byte("-- "))
	// Mit --skip-dump-date endet der Dump mit „-- Dump completed“, sonst folgt das Datum.
	return anfang && bytes.HasPrefix(letzte, []byte("-- Dump completed"))
}

func sichererPfad(n string) bool { return sicherung.SichererPfad(n) }

// PruefenKlein prüft Instanzwerte und Versionen. Eine Sicherung einer neueren
// Nextcloud-Version als der installierten wird abgelehnt; eine ältere derselben
// oder der vorherigen Hauptversion migriert „occ upgrade“.
func (a Adapter) PruefenKlein(k sicherung.Komponente, klein map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	in, err := a.leseKlein(klein)
	if err != nil {
		return err
	}
	inst := Version()
	if inst == "" {
		return fmt.Errorf("%w: Nextcloud ist auf diesem Server nicht eingerichtet", sicherung.ErrVersion)
	}
	return versionPassend(in.version["nextcloud"], inst)
}

func versionPassend(gesichert, installiert string) error {
	if VersionVergleichen(gesichert, installiert) > 0 {
		return fmt.Errorf("%w: Die Sicherung stammt von Nextcloud %s, installiert ist %s; zuerst aktualisieren", sicherung.ErrVersion, gesichert, installiert)
	}
	gm, _, _ := strings.Cut(gesichert, ".")
	im, _, _ := strings.Cut(installiert, ".")
	if VersionVergleichen(gm, im) < 0 && VersionVergleichen(gm+".0.0", fmt.Sprint(atoi(im)-1)+".0.0") < 0 {
		return fmt.Errorf("%w: Nextcloud %s lässt sich nicht direkt auf %s migrieren (Hauptversionen werden nicht übersprungen)", sicherung.ErrVersion, gesichert, installiert)
	}
	return nil
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// bereitPfad nimmt die Dateien einer Wiederherstellung neben dem
// Datenverzeichnis auf (gleiches Dateisystem: Austausch per Umbenennen).
func bereitPfad() string { return DataDir + ".wiederherstellung" }

// bereitDump nimmt den Datenbankauszug einer Wiederherstellung auf.
func bereitDump() string { return filepath.Join(sicherung.BereitOrdner, "nextcloud-"+sDatenbank) }

// BereitDir ist das Dateisystem, in dem eine große Datei bereitgestellt wird.
func (Adapter) BereitDir(d string) string {
	if d == sDatenbank {
		return filepath.Dir(filepath.Dir(sicherung.BereitOrdner)) // besteht immer
	}
	return Mount
}

// Bereitstellen prüft den Datenbankauszug und das Dateiarchiv; ohne nurPruefen
// legt es sie neben den Bestand, die Dateien mit Eigentümer fw-nextcloud.
func (a Adapter) Bereitstellen(ctx context.Context, d string, r io.Reader, nurPruefen bool) error {
	if d == sDatenbank {
		p, err := sicherung.BereitDatei(sicherung.BereitOrdner, filepath.Base(bereitDump()), nurPruefen)
		if err != nil {
			return err
		}
		if err := sicherung.DateiBereitstellen(p, r); err != nil {
			return err
		}
		if nurPruefen {
			defer os.Remove(p)
		}
		if !dumpDateiVollstaendig(p) {
			return fmt.Errorf("%w (Nextcloud: Datenbankauszug unvollständig)", sicherung.ErrFormat)
		}
		return nil
	}
	if d != sDateien {
		return sicherung.ErrInhalt
	}
	if nurPruefen {
		return tarPruefenStrom(r)
	}
	uid, gid, err := KontoUIDGID()
	if err != nil {
		return err
	}
	ziel := bereitPfad()
	z, err := sicherung.NeuerZielbaum(ziel, 0o750, 0o640, uid, gid)
	if err != nil {
		return err
	}
	defer z.Close()
	if err := dateienAnlegen(ctx, z, r); err != nil {
		os.RemoveAll(ziel)
		return fmt.Errorf("Nextcloud-Dateiarchiv: %w", err)
	}
	return nil
}

// dateienAnlegen entpackt das Dateiarchiv nach z und ergänzt die
// Markierungsdatei .ocdata. Nach einer früheren Wiederherstellung enthält das
// Archiv sie bereits.
func dateienAnlegen(ctx context.Context, z *sicherung.Zielbaum, r io.Reader) error {
	markiert := false
	err := sicherung.BaumLesen(r, func(e sicherung.BaumEintrag) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.Name == ".ocdata" {
			markiert = true
		}
		return z.Anlegen(e)
	})
	if err != nil || markiert {
		return err
	}
	return z.Anlegen(sicherung.BaumEintrag{Name: ".ocdata"})
}

// Verwerfen entfernt Bereitgestelltes.
func (Adapter) Verwerfen() {
	os.RemoveAll(bereitPfad())
	os.Remove(bereitDump())
}

// WiederherstellenBereit ersetzt Datenbank, Dateien und Instanzwerte, stellt
// die Härtung wieder her und entfernt regelwidrige Freigaben, bevor Nextcloud
// wieder erreichbar ist (SPEC.md 10.4, 17.5). Zwei-Faktor-Daten kommen mit
// der Datenbank; die Erzwingung bleibt an.
func (a Adapter) WiederherstellenBereit(ctx context.Context, klein map[string][]byte) error {
	in, err := a.leseKlein(klein)
	if err != nil {
		return err
	}
	if err := versionPassend(in.version["nextcloud"], Version()); err != nil {
		return err
	}
	if st, err := os.Lstat(bereitPfad()); err != nil || !st.IsDir() {
		return errors.New("Nextcloud-Dateien sind nicht bereitgestellt")
	}
	dump, err := os.Open(bereitDump())
	if err != nil {
		return errors.New("Nextcloud-Datenbank ist nicht bereitgestellt")
	}
	defer dump.Close()
	domain, err := a.domain(ctx)
	if err != nil {
		return err
	}
	st := Steuerung{}
	st.systemctl(ctx, "stop", CronUnit, "familienwoelkchen-nextcloud-cron.service")
	if err := st.systemctl(ctx, "stop", PHPUnit); err != nil {
		return err
	}
	if err := datenbankErsetzen(ctx, dump); err != nil {
		return err
	}
	// Dateien austauschen; der bisherige Bestand bleibt bis RueckwegEntfernen
	// als Rückweg liegen.
	if err := sicherung.OrdnerTauschen(DataDir, bereitPfad()); err != nil {
		return err
	}
	for _, k := range geheimnisSchluessel {
		if _, err := a.Occ.Ausfuehren(ctx, "config:system:set", k, "--value="+in.geheim[k]); err != nil {
			return err
		}
	}
	if s, err := a.Occ.LeseStatus(ctx); err == nil && s.DBUpgrade {
		if _, err := a.Occ.Ausfuehren(ctx, "upgrade"); err != nil {
			return fmt.Errorf("Migration der Sicherung fehlgeschlagen: %w", err)
		}
	}
	if err := a.Occ.Anwenden(ctx, domain); err != nil {
		return err
	}
	if _, err := a.Occ.hilfe(ctx, "links-bereinigen"); err != nil {
		return err
	}
	if err := a.rollenHerstellen(ctx); err != nil {
		return err
	}
	a.Occ.Ausfuehren(ctx, "maintenance:data-fingerprint")
	a.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
	if err := st.systemctl(ctx, "start", PHPUnit); err != nil {
		return err
	}
	st.systemctl(ctx, "start", CronUnit)
	ab, err := a.Occ.Pruefen(ctx, domain)
	if err == nil && len(ab) > 0 {
		err = fmt.Errorf("Nextcloud weicht nach der Wiederherstellung von der Härtung ab (%s)", ab[0].Regel)
	}
	return err
}

// datenbankErsetzen leert die Datenbank und spielt einen Dump ein. --sandbox
// sperrt Clientbefehle, die Dateien lesen oder Programme starten: Der Dump
// kommt aus einem Archiv.
func datenbankErsetzen(ctx context.Context, dump io.Reader) error {
	sql := "DROP DATABASE IF EXISTS `" + Datenbank + "`; CREATE DATABASE `" + Datenbank + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;"
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", "-e", sql}, Timeout: 5 * time.Minute}); err != nil {
		return fmt.Errorf("Datenbank nicht zurücksetzbar: %w", err)
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--sandbox", "--protocol=socket", Datenbank},
		Stdin: dump, Timeout: 30 * time.Minute}); err != nil {
		return fmt.Errorf("Datenbankdump nicht einspielbar: %w", err)
	}
	return nil
}

func anhalten(ctx context.Context) error {
	st := Steuerung{}
	st.systemctl(ctx, "stop", CronUnit, "familienwoelkchen-nextcloud-cron.service")
	return st.systemctl(ctx, "stop", PHPUnit)
}

// RueckwegAnlegen hält Nextcloud an und sichert Datenbank und config.php; die
// Dateien behält der Austausch selbst.
func (a Adapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := anhalten(ctx); err != nil {
		return err
	}
	if err := sicherung.OrdnerVorbereiten(DataDir); err != nil {
		return err
	}
	if err := sicherung.DateienSichern(dir, filepath.Join(ConfigDir, "config.php")); err != nil {
		return err
	}
	return DumpInDatei(ctx, filepath.Join(dir, "datenbank.sql"))
}

func (a Adapter) Zuruecknehmen(ctx context.Context, dir string) error {
	if err := anhalten(ctx); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(dir, "datenbank.sql"))
	if err != nil {
		return err
	}
	defer f.Close()
	return errors.Join(datenbankErsetzen(ctx, f), sicherung.OrdnerZurueck(DataDir), sicherung.DateienZurueck(dir))
}

func (a Adapter) Freigeben(ctx context.Context) error {
	if !Installiert() {
		return nil
	}
	_, err := a.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
	st := Steuerung{}
	return errors.Join(err, st.systemctl(ctx, "start", PHPUnit), st.systemctl(ctx, "start", CronUnit))
}

func (Adapter) RueckwegEntfernen() error { return os.RemoveAll(DataDir + ".alt") }

func (a Adapter) domain(ctx context.Context) (string, error) {
	out, err := a.Occ.Ausfuehren(ctx, "config:system:get", "overwritehost")
	h := strings.TrimSpace(string(out))
	if err != nil || !strings.HasPrefix(h, "cloud.") {
		return "", errors.New("Domain der Installation nicht lesbar")
	}
	return strings.TrimPrefix(h, "cloud."), nil
}

// rollenHerstellen entfernt Administratoren und stellt hausmeister als
// Gruppenadmin her: Eine Sicherung darf keine neue Berechtigung erteilen.
func (a Adapter) rollenHerstellen(ctx context.Context) error {
	r, err := a.Occ.LeseRollen(ctx)
	if err != nil {
		return err
	}
	// Jeden Namen, auch ungewöhnliche: Ein präpariertes Archiv behielte sonst
	// einen Administrator (Audit v2.3, H-3). „--“ trennt Namen von Optionen.
	for _, u := range r.Admins {
		if _, err := a.Occ.Ausfuehren(ctx, "group:removeuser", "--", "admin", u); err != nil {
			return errors.New("Administrator aus der Sicherung nicht entfernbar")
		}
	}
	if ok, _ := a.Occ.KontoVorhanden(ctx, Hausmeister); ok {
		a.Occ.Ausfuehren(ctx, "group:add", Gruppe)
		a.Occ.Ausfuehren(ctx, "group:adduser", Gruppe, Hausmeister)
		if _, err := a.Occ.hilfe(ctx, "gruppenadmin", Hausmeister, Gruppe); err != nil {
			return err
		}
	}
	if _, err := a.Occ.hilfe(ctx, "gruppenadmins-bereinigen", Hausmeister, Gruppe); err != nil {
		return err
	}
	r, err = a.Occ.LeseRollen(ctx)
	if err != nil {
		return err
	}
	if ab := RollenPruefen(r); len(ab) > 0 {
		return fmt.Errorf("Rollen nach der Wiederherstellung nicht im Sollzustand (%s)", ab[0].Objekt)
	}
	return nil
}

const syscallNoFollow = syscall.O_NOFOLLOW
