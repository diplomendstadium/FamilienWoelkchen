package nextcloud

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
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
// Stream (S9). Ein zu großer Bestand wird nie gekürzt (SPEC.md 17.3).
type Adapter struct {
	Occ Occ
	// Grenze ist die höchste Rohgröße (Standard sicherung.MaxKleinesArchiv).
	Grenze int64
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

// Sichern erzeugt einen konsistenten Stand: Wartungsmodus (keine
// Schreibvorgänge), Datenbankdump in einer Transaktion, Dateien, Instanzwerte.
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
	dump, err := sysx.Run(ctx, sysx.Cmd{Prog: "mariadb-dump", Args: []string{"--protocol=socket", "--single-transaction",
		"--default-character-set=utf8mb4", "--skip-dump-date", "--routines", "--events", Datenbank},
		Timeout: 30 * time.Minute, MaxOutput: int(a.grenze()) + 1})
	if err != nil || dump.ExitCode != 0 {
		return nil, errors.New("Datenbankdump fehlgeschlagen")
	}
	// sysx kürzt zu lange Ausgaben; ein voller Puffer heißt deshalb „zu groß“,
	// nie „vollständig“.
	if int64(len(dump.Stdout)) > a.grenze() || int64(len(dump.Stdout))+n > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	if !dumpVollstaendig(dump.Stdout) {
		return nil, errors.New("Datenbankdump unvollständig")
	}
	geheim := map[string]string{}
	for _, k := range geheimnisSchluessel {
		out, err := a.Occ.Ausfuehren(ctx, "config:system:get", k)
		v := strings.TrimSpace(string(out))
		if err != nil || !geheimnisWertRe.MatchString(v) {
			return nil, fmt.Errorf("Instanzwert %s nicht lesbar", k)
		}
		geheim[k] = v
	}
	var tb bytes.Buffer
	if err := tarSchreiben(&tb, DataDir, a.grenze()-int64(len(dump.Stdout))); err != nil {
		return nil, err
	}
	gj, _ := json.Marshal(geheim)
	vj, _ := json.Marshal(map[string]string{"nextcloud": Version(), "notes": AppVersion("notes")})
	return []sicherung.Datei{
		{Name: sDatenbank, Daten: dump.Stdout}, {Name: sGeheimnisse, Daten: gj},
		{Name: sDateien, Daten: tb.Bytes()}, {Name: sVersion, Daten: vj},
	}, nil
}

// tarSchreiben sichert reguläre Dateien und Verzeichnisse (keine Links).
func tarSchreiben(w io.Writer, dir string, max int64) error {
	tw := tar.NewWriter(w)
	var summe int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if ausgelassen(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return tw.WriteHeader(&tar.Header{Name: rel + "/", Typeflag: tar.TypeDir, Mode: 0o750, ModTime: info.ModTime()})
		case d.Type().IsRegular():
			summe += info.Size()
			if summe > max {
				return sicherung.ErrZuGross
			}
			if err := tw.WriteHeader(&tar.Header{Name: rel, Typeflag: tar.TypeReg, Mode: 0o640, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.CopyN(tw, f, info.Size())
			return err
		}
		return nil // Links und Sonderdateien werden nicht gesichert
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// inhalt ist der geprüfte Inhalt einer Nextcloud-Sicherung.
type inhalt struct {
	geheim  map[string]string
	version map[string]string
}

var versionRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func (a Adapter) lese(dateien map[string][]byte) (inhalt, error) {
	var in inhalt
	if len(dateien) != 4 {
		return in, sicherung.ErrInhalt
	}
	for _, n := range []string{sDatenbank, sGeheimnisse, sDateien, sVersion} {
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
	if !dumpVollstaendig(dateien[sDatenbank]) {
		return in, fmt.Errorf("%w (Nextcloud: Datenbankdump unvollständig)", sicherung.ErrFormat)
	}
	if err := tarPruefen(dateien[sDateien]); err != nil {
		return in, err
	}
	return in, nil
}

// tarPruefen prüft das innere Archiv vollständig (SPEC.md 17.5): nur
// reguläre Dateien und Verzeichnisse, relative Pfade ohne „..“, begrenzte
// Größe und Anzahl.
func tarPruefen(b []byte) error {
	tr := tar.NewReader(bytes.NewReader(b))
	var summe int64
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil || n > 200000 {
			return fmt.Errorf("%w (Nextcloud: Dateiarchiv beschädigt)", sicherung.ErrFormat)
		}
		if !sichererPfad(h.Name) {
			return fmt.Errorf("%w (Nextcloud: unzulässiger Pfad)", sicherung.ErrInhalt)
		}
		switch h.Typeflag {
		case tar.TypeDir:
		case tar.TypeReg:
			summe += h.Size
			if h.Size < 0 || summe > sicherung.MaxEntpackt {
				return fmt.Errorf("%w (Nextcloud: Dateiarchiv zu groß)", sicherung.ErrInhalt)
			}
		default:
			return fmt.Errorf("%w (Nextcloud: Links oder Sonderdateien)", sicherung.ErrInhalt)
		}
	}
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

func sichererPfad(n string) bool {
	if n == "" || strings.HasPrefix(n, "/") || strings.ContainsRune(n, 0) || strings.Contains(n, "\\") {
		return false
	}
	c := path.Clean(strings.TrimSuffix(n, "/"))
	return c != "." && c != ".." && !strings.HasPrefix(c, "../") && !strings.Contains("/"+c+"/", "/../")
}

// Pruefen prüft die Dateien vollständig, ohne etwas zu ändern. Eine Sicherung
// einer neueren Nextcloud-Version als der installierten wird abgelehnt; eine
// ältere derselben oder der vorherigen Hauptversion migriert „occ upgrade“.
func (a Adapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	in, err := a.lese(dateien)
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

// Wiederherstellen ersetzt Datenbank, Dateien und Instanzwerte, stellt die
// Härtung wieder her und entfernt regelwidrige Freigaben, bevor Nextcloud
// wieder erreichbar ist (SPEC.md 10.4, 17.5). Zwei-Faktor-Daten kommen mit
// der Datenbank; die Erzwingung bleibt an.
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	in, err := a.lese(dateien)
	if err != nil {
		return err
	}
	if err := versionPassend(in.version["nextcloud"], Version()); err != nil {
		return err
	}
	domain, err := a.domain(ctx)
	if err != nil {
		return err
	}
	st := Steuerung{}
	st.systemctl(ctx, "stop", CronUnit, "familienwoelkchen-nextcloud-cron.service")
	if err := st.systemctl(ctx, "stop", PHPUnit); err != nil {
		return err
	}
	// Datenbank ersetzen.
	sql := "DROP DATABASE IF EXISTS `" + Datenbank + "`; CREATE DATABASE `" + Datenbank + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;"
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", "-e", sql}, Timeout: 5 * time.Minute}); err != nil {
		return fmt.Errorf("Datenbank nicht zurücksetzbar: %w", err)
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", Datenbank},
		Stdin: bytes.NewReader(dateien[sDatenbank]), Timeout: 30 * time.Minute}); err != nil {
		return fmt.Errorf("Datenbankdump nicht einspielbar: %w", err)
	}
	// Dateien ersetzen.
	if err := a.dateienErsetzen(dateien[sDateien]); err != nil {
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
	for _, u := range r.Admins {
		if KontoRe.MatchString(u) {
			a.Occ.Ausfuehren(ctx, "group:removeuser", "admin", u)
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

// dateienErsetzen leert das Datenverzeichnis und entpackt das geprüfte
// innere Archiv mit Eigentümer fw-nextcloud.
func (a Adapter) dateienErsetzen(b []byte) error {
	uid, gid, err := KontoUIDGID()
	if err != nil {
		return err
	}
	eintraege, err := os.ReadDir(DataDir)
	if err != nil {
		return err
	}
	for _, e := range eintraege {
		if err := os.RemoveAll(filepath.Join(DataDir, e.Name())); err != nil {
			return err
		}
	}
	tr := tar.NewReader(bytes.NewReader(b))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !sichererPfad(h.Name) {
			return sicherung.ErrInhalt
		}
		ziel := filepath.Join(DataDir, filepath.FromSlash(path.Clean(strings.TrimSuffix(h.Name, "/"))))
		if !strings.HasPrefix(ziel, DataDir+string(os.PathSeparator)) {
			return sicherung.ErrInhalt
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := mkdirBesitz(ziel, uid, gid); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := mkdirBesitz(filepath.Dir(ziel), uid, gid); err != nil {
				return err
			}
			f, err := os.OpenFile(ziel, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscallNoFollow, 0o640)
			if err != nil {
				return err
			}
			_, err = io.CopyN(f, tr, h.Size)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			if err := os.Chown(ziel, uid, gid); err != nil {
				return err
			}
			os.Chtimes(ziel, h.ModTime, h.ModTime)
		default:
			return sicherung.ErrInhalt
		}
	}
	oc := filepath.Join(DataDir, ".ocdata")
	if err := os.WriteFile(oc, nil, 0o640); err != nil {
		return err
	}
	return os.Chown(oc, uid, gid)
}

const syscallNoFollow = syscall.O_NOFOLLOW

func mkdirBesitz(d string, uid, gid int) error {
	if st, err := os.Lstat(d); err == nil {
		if !st.IsDir() {
			return sicherung.ErrInhalt
		}
		return nil
	}
	if err := mkdirBesitz(filepath.Dir(d), uid, gid); err != nil {
		return err
	}
	if err := os.Mkdir(d, 0o750); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chown(d, uid, gid)
}
