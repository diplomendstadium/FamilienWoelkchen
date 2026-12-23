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

// stand erzeugt im Wartungsmodus Datenbankdump (in einer Transaktion),
// Instanzwerte und Versionen.
func (a Adapter) stand(ctx context.Context, grenze int64) (dump, gj, vj []byte, err error) {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "mariadb-dump", Args: []string{"--protocol=socket", "--single-transaction",
		"--default-character-set=utf8mb4", "--skip-dump-date", "--routines", "--events", Datenbank},
		Timeout: 30 * time.Minute, MaxOutput: int(grenze) + 1})
	if err != nil || r.ExitCode != 0 {
		return nil, nil, nil, errors.New("Datenbankdump fehlgeschlagen")
	}
	// sysx kürzt zu lange Ausgaben; ein voller Puffer heißt deshalb „zu groß“,
	// nie „vollständig“.
	if int64(len(r.Stdout)) > grenze {
		return nil, nil, nil, sicherung.ErrZuGross
	}
	if !dumpVollstaendig(r.Stdout) {
		return nil, nil, nil, errors.New("Datenbankdump unvollständig")
	}
	geheim := map[string]string{}
	for _, k := range geheimnisSchluessel {
		out, err := a.Occ.Ausfuehren(ctx, "config:system:get", k)
		v := strings.TrimSpace(string(out))
		if err != nil || !geheimnisWertRe.MatchString(v) {
			return nil, nil, nil, fmt.Errorf("Instanzwert %s nicht lesbar", k)
		}
		geheim[k] = v
	}
	gj, _ = json.Marshal(geheim)
	vj, _ = json.Marshal(map[string]string{"nextcloud": Version(), "notes": AppVersion("notes")})
	return r.Stdout, gj, vj, nil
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
	dump, gj, vj, err := a.stand(ctx, a.grenze())
	if err != nil {
		return nil, err
	}
	if int64(len(dump))+n > a.grenze() {
		return nil, sicherung.ErrZuGross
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

// Gross: Die Dateien sind im Vollbackup ein Strom.
func (Adapter) Gross(d string) bool { return d == sDateien }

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
	frei = func() { a.Occ.Ausfuehren(context.Background(), "maintenance:mode", "--off") }
	dump, gj, vj, err := a.stand(ctx, sicherung.MaxDatei)
	if err != nil {
		return nil, nil, frei, err
	}
	return []sicherung.Datei{{Name: sDatenbank, Daten: dump}, {Name: sGeheimnisse, Daten: gj}, {Name: sVersion, Daten: vj}},
		[]sicherung.Quelle{{Name: sDateien, Schreiben: func(w io.Writer, trocken bool) error {
			return sicherung.BaumTar(w, DataDir, ausgelassen, trocken, 0)
		}}}, frei, nil
}

// inhalt ist der geprüfte Inhalt einer Nextcloud-Sicherung.
type inhalt struct {
	geheim  map[string]string
	version map[string]string
}

var versionRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

// leseKlein prüft die kleinen Dateien (alles außer dem Dateiarchiv).
func (a Adapter) leseKlein(dateien map[string][]byte) (inhalt, error) {
	var in inhalt
	if len(dateien) != 3 {
		return in, sicherung.ErrInhalt
	}
	for _, n := range []string{sDatenbank, sGeheimnisse, sVersion} {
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
	return in, nil
}

// teilen trennt das Dateiarchiv einer kleinen Sicherung von den übrigen
// Dateien.
func teilen(dateien map[string][]byte) ([]byte, map[string][]byte, error) {
	b, ok := dateien[sDateien]
	if !ok {
		return nil, nil, fmt.Errorf("%w (Nextcloud: %s fehlt)", sicherung.ErrInhalt, sDateien)
	}
	klein := map[string][]byte{}
	for k, v := range dateien {
		if k != sDateien {
			klein[k] = v
		}
	}
	return b, klein, nil
}

func (a Adapter) lese(dateien map[string][]byte) (inhalt, error) {
	b, klein, err := teilen(dateien)
	if err != nil {
		return inhalt{}, err
	}
	in, err := a.leseKlein(klein)
	if err != nil {
		return in, err
	}
	return in, tarPruefen(b)
}

// tarPruefen prüft das innere Archiv vollständig (SPEC.md 17.5).
func tarPruefen(b []byte) error { return tarPruefenStrom(bytes.NewReader(b)) }

func tarPruefenStrom(r io.Reader) error {
	if err := sicherung.BaumLesen(r, func(sicherung.BaumEintrag) error { return nil }); err != nil {
		return fmt.Errorf("Nextcloud-Dateiarchiv: %w", err)
	}
	return nil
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

// PruefenKlein prüft die kleinen Dateien eines Vollbackups.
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

// BereitDir ist das Dateisystem des Datenverzeichnisses.
func (Adapter) BereitDir(string) string { return Mount }

// Bereitstellen prüft das Dateiarchiv und entpackt es (ohne nurPruefen)
// neben das Datenverzeichnis, mit Eigentümer fw-nextcloud.
func (a Adapter) Bereitstellen(ctx context.Context, d string, r io.Reader, nurPruefen bool) error {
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

// Verwerfen entfernt bereitgestellte Dateien.
func (Adapter) Verwerfen() { os.RemoveAll(bereitPfad()) }

// Wiederherstellen stellt eine kleine Sicherung wieder her: Dateien neben
// dem Bestand bereitstellen, dann wie beim Vollbackup austauschen.
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, klein, err := teilen(dateien)
	if err != nil {
		return err
	}
	if _, err := a.leseKlein(klein); err != nil {
		return err
	}
	if err := a.Bereitstellen(ctx, sDateien, bytes.NewReader(b), false); err != nil {
		return err
	}
	defer a.Verwerfen()
	return a.WiederherstellenBereit(ctx, klein)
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
	domain, err := a.domain(ctx)
	if err != nil {
		return err
	}
	st := Steuerung{}
	st.systemctl(ctx, "stop", CronUnit, "familienwoelkchen-nextcloud-cron.service")
	if err := st.systemctl(ctx, "stop", PHPUnit); err != nil {
		return err
	}
	if err := datenbankErsetzen(ctx, bytes.NewReader(klein[sDatenbank])); err != nil {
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

// datenbankErsetzen leert die Datenbank und spielt einen Dump ein.
func datenbankErsetzen(ctx context.Context, dump io.Reader) error {
	sql := "DROP DATABASE IF EXISTS `" + Datenbank + "`; CREATE DATABASE `" + Datenbank + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;"
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", "-e", sql}, Timeout: 5 * time.Minute}); err != nil {
		return fmt.Errorf("Datenbank nicht zurücksetzbar: %w", err)
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mariadb", Args: []string{"--protocol=socket", Datenbank},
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
