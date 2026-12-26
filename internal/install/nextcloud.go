package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Dateien der Nextcloud-Einrichtung.
const (
	ncEtcDir      = EtcDir + "/nextcloud"
	ncFPMConf     = ncEtcDir + "/php-fpm.conf"
	ncSchluessel  = "/usr/local/lib/familienwoelkchen/nextcloud-release.asc"
	ncValkeyConf  = "/etc/valkey/valkey.conf"
	ncMariaDBConf = "/etc/mysql/mariadb.conf.d/90-familienwoelkchen.cnf"
	ncWebGruppe   = "fw-nextcloud-web"
	ncNotes       = "notes"
)

// rahmenDownload und rahmenKomponente lesen den signierten Rahmen.
func rahmenDownload(f componentframe.Frame, kind string) (componentframe.Download, error) {
	for _, d := range f.Downloads {
		if d.Kind == kind {
			return d, nil
		}
	}
	return componentframe.Download{}, fmt.Errorf("Komponentenrahmen ohne Quelle %s", kind)
}

func rahmenKomponente(f componentframe.Frame, name string) (componentframe.Component, error) {
	for _, c := range f.Components {
		if c.Name == name {
			return c, nil
		}
	}
	return componentframe.Component{}, fmt.Errorf("Komponentenrahmen ohne Komponente %s", name)
}

func freiBytes(path string) uint64 {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0
	}
	return s.Bavail * uint64(s.Bsize)
}

// stepNextcloud richtet Nextcloud ein (SPEC.md 10.2 bis 10.4). Nextcloud ist
// erst nach dem HTTPS-Schritt von außen erreichbar; Härtung und
// auth.storeCryptedPassword=false stehen vorher fest (keine ungeschützte
// Zwischenphase). Jeder Teil ist wiederholbar.
func (in *installer) stepNextcloud(ctx context.Context) error {
	if !in.st.Inputs.Nextcloud() {
		// Ohne Nextcloud (v2.1): nur die Speicherbereiche der übrigen
		// Komponenten; Datenbank, Cache und PHP-FPM bleiben installiert, aber
		// maskiert, damit auch ein Paketupdate sie nicht startet.
		in.disp.Activity("Speicherbereiche anlegen")
		if err := in.speicherbereiche(ctx); err != nil {
			return err
		}
		return in.ncRuhen(ctx)
	}
	occ := nextcloud.Occ{Beat: in.disp.Heartbeat}
	if err := in.ncKonten(ctx); err != nil {
		return err
	}
	in.disp.Activity("Datenbank und Cache einrichten")
	if err := in.ncDienste(ctx); err != nil {
		return err
	}
	in.disp.Activity("Nextcloud beziehen und Signatur prüfen")
	srv, err := rahmenDownload(in.frame, "nextcloud-server")
	if err != nil {
		return err
	}
	if nextcloud.Version() == "" {
		if err := in.ncServer(ctx, srv); err != nil {
			return err
		}
	}
	// Vorhandenen Programmcode und Apps für Nextcloud lesbar machen: Bis v1.6
	// entpackte der Jobausführer Updates mit seiner umask 0077 (Befund v1.7).
	if err := nextcloud.CodeRechteReparieren(ctx); err != nil {
		return err
	}
	in.disp.Activity("Datenvolume anlegen")
	if err := in.ncVolume(ctx); err != nil {
		return err
	}
	if err := in.ncDateien(); err != nil {
		return err
	}
	if !nextcloud.KonfigInstalliert() {
		in.disp.Activity("Nextcloud installieren")
		if _, err := occ.Ausfuehren(ctx, "maintenance:install", "--database=mysql", "--database-name="+nextcloud.Datenbank,
			"--database-user="+nextcloud.Konto, "--database-pass=", "--database-host=localhost:/run/mysqld/mysqld.sock",
			"--disable-admin-user", "--data-dir="+nextcloud.DataDir); err != nil {
			return failStep(ExitStep, "Nextcloud-Einrichtung fehlgeschlagen: "+err.Error(),
				"Den Aufruf wiederholen. Bleibt der Fehler, mit „sudo familienwoelkchen diagnose nextcloud“ die Ursache ansehen.")
		}
		// occ meldet manche Fehler (etwa ein nicht beschreibbares
		// Konfigurationsverzeichnis) mit Exitcode 0; deshalb das Ergebnis prüfen.
		if !nextcloud.KonfigInstalliert() {
			return failStep(ExitStep, "Nextcloud-Einrichtung ohne Ergebnis (keine gültige config.php)",
				"Den Aufruf wiederholen. Bleibt der Fehler, mit „sudo familienwoelkchen diagnose nextcloud“ die Ursache ansehen.")
		}
		// Sofort nach der Installation, vor jeder Anmeldung (SPEC.md 10.2, S0 N1).
		if _, err := occ.Ausfuehren(ctx, "config:system:set", "auth.storeCryptedPassword", "--value=false", "--type=boolean"); err != nil {
			return err
		}
	}
	if err := in.ncAppsPfade(ctx, occ); err != nil {
		return err
	}
	// Bis zur Umstellung auf syslog schreibt Nextcloud ein eigenes Log ins
	// Datenverzeichnis; es darf nicht liegen bleiben (SPEC.md 8.2).
	os.Remove(filepath.Join(nextcloud.DataDir, "nextcloud.log"))
	in.disp.Activity("Nextcloud härten")
	if err := occ.Anwenden(ctx, in.st.Inputs.Domain); err != nil {
		return failStep(ExitStep, "Härtung von Nextcloud fehlgeschlagen: "+err.Error(), "Den Aufruf wiederholen.")
	}
	// Erscheinungsbild (SPEC.md 10.2): nur Aussehen, deshalb kein Abbruch.
	in.disp.Activity("Erscheinungsbild von Nextcloud setzen")
	bild, _ := gespeichertesErscheinungsbild()
	if err := occ.ThemaAnwenden(ctx, in.st.Inputs.Domain, bild); err != nil {
		in.disp.Println("Hinweis: Das Erscheinungsbild von Nextcloud ließ sich nicht setzen (" + err.Error() + "); Nextcloud funktioniert trotzdem. Der nächste Aufruf von install versucht es erneut.")
	}
	if nextcloud.AppVersion(ncNotes) == "" {
		in.disp.Activity("Notizen-App beziehen und Signatur prüfen")
		apps, err := rahmenDownload(in.frame, "nextcloud-apps")
		if err != nil {
			return err
		}
		k, err := rahmenKomponente(in.frame, "nextcloud-notes")
		if err != nil {
			return err
		}
		code, _ := filepath.EvalSymlinks(nextcloud.CodeLink)
		if _, err := (nextcloud.Bezug{Beat: in.disp.Heartbeat}).AppInstallieren(ctx, apps.BaseURI, nextcloud.Version(), ncNotes,
			k.AllowedMajorVersions, k.MinimumVersion, apps.SigningKeyFingerprints, code); err != nil {
			return failStep(ExitStep, "Notizen-App nicht installierbar: "+err.Error(),
				"Verbindung zu apps.nextcloud.com und github.com prüfen und den Aufruf wiederholen.")
		}
	}
	if _, err := occ.Ausfuehren(ctx, "app:enable", ncNotes); err != nil {
		return err
	}
	in.disp.Activity("Nextcloud starten und prüfen")
	if err := os.MkdirAll(nextcloud.SperreDir, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(nextcloud.SperreDatei); errors.Is(err, os.ErrNotExist) {
		// Den Zustand setzt danach allein der Broker (Festplattenschutz).
		if _, err := sysx.WriteFileAtomic(nextcloud.SperreDatei, []byte(nextcloud.SperreText(nextcloud.Offen)), 0o644, 0, 0); err != nil {
			return err
		}
	}
	for _, u := range []string{nextcloud.PHPUnit, nextcloud.CronUnit} {
		if err := in.run(ctx, "systemctl", "enable", "--now", u); err != nil {
			return err
		}
	}
	if in.phpGeaendert {
		// Neue Workerzahl oder Opcache-Größe gilt erst nach einem Neustart.
		if err := in.run(ctx, "systemctl", "restart", nextcloud.PHPUnit); err != nil {
			return err
		}
		in.phpGeaendert = false
	}
	ab, err := occ.Pruefen(ctx, in.st.Inputs.Domain)
	if err != nil {
		return err
	}
	if len(ab) > 0 {
		return failStep(ExitStep, fmt.Sprintf("Nextcloud weicht nach der Härtung vom Sollzustand ab (%s: %s)", ab[0].Regel, ab[0].Objekt),
			"Den Aufruf wiederholen; er setzt die Einstellungen erneut.")
	}
	r, err := occ.LeseRollen(ctx)
	if err != nil {
		return err
	}
	if len(r.Admins) > 0 || r.TokensMitPasswort > 0 {
		return failStep(ExitStep, "Nextcloud hat unerwartete Administratoren oder gespeicherte Passwörter in Tokens",
			"Den Zustand mit „sudo familienwoelkchen selbsttest“ prüfen.")
	}
	os.Remove(filepath.Join(nextcloud.DataDir, "nextcloud.log"))
	_, err = sysx.WriteFileAtomic(nextcloud.Markierung, []byte("Nextcloud eingerichtet und geprüft\n"), 0o644, 0, 0)
	return err
}

// ncRuheUnits laufen ohne Nextcloud nie: Debians Dienste maskiert, die
// eigenen Units (falls aus einer früheren Wahl vorhanden) deaktiviert.
var (
	ncRuheMaskiert = []string{nextcloud.DBUnit, nextcloud.ValkeyUnit, "php8.4-fpm.service"}
	ncRuheEigene   = []string{nextcloud.CronUnit, nextcloud.PHPUnit, nextcloud.MountUnit}
)

// ncRuhen hält die Nextcloud-Dienste einer Installation ohne Nextcloud an.
func (in *installer) ncRuhen(ctx context.Context) error {
	if nextcloud.Installiert() {
		return failStep(ExitStep, "Nextcloud ist eingerichtet, aber laut Installationszustand nicht gewählt",
			"Im Adminbereich unter „Nextcloud“ die Wahl prüfen; abgewählt wird sie dort mit Löschung aller Dateien.")
	}
	for _, u := range ncRuheEigene {
		if dateiVorhanden("/etc/systemd/system/" + u) {
			if err := in.run(ctx, "systemctl", "disable", "--now", u); err != nil {
				return err
			}
		}
	}
	return in.run(ctx, "systemctl", append([]string{"mask", "--now"}, ncRuheMaskiert...)...)
}

// ncKonten legt die Gruppe fw-nextcloud-web an (Zugang von Caddy zum
// PHP-Socket) und ordnet die Konten zu. fw-nextcloud selbst entsteht im
// Schritt Dienstkonten.
func (in *installer) ncKonten(ctx context.Context) error {
	defer eigeneKonten()()
	if _, err := user.LookupGroup(ncWebGruppe); err != nil {
		if err := in.run(ctx, "groupadd", "--system", ncWebGruppe); err != nil {
			return err
		}
	}
	for _, z := range []struct{ konto, gruppe string }{
		{nextcloud.Konto, "valkey"}, {nextcloud.Konto, ncWebGruppe}, {"caddy", ncWebGruppe},
	} {
		if err := in.run(ctx, "usermod", "--append", "--groups", z.gruppe, z.konto); err != nil {
			return err
		}
	}
	return nil
}

// ncDienste konfiguriert Valkey (nur Socket, ohne Persistenz) und MariaDB
// (nur Socket) und legt Datenbank und Socket-Anmeldung an.
func (in *installer) ncDienste(ctx context.Context) error {
	// Eine Installation ohne Nextcloud hat sie maskiert (ncRuhen).
	if err := in.run(ctx, "systemctl", "unmask", nextcloud.ValkeyUnit, nextcloud.DBUnit); err != nil {
		return err
	}
	if err := in.dienstGrenzen(ctx, "valkey-server.service", "mariadb.service"); err != nil {
		return err
	}
	ch, err := put(ncValkeyConf, file("valkey.conf"), 0o640)
	if err != nil {
		return err
	}
	if g, err := user.LookupGroup("valkey"); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		os.Chown(ncValkeyConf, 0, gid)
	}
	verb := "start"
	if ch {
		verb = "restart"
	}
	if err := in.run(ctx, "systemctl", "enable", "valkey-server.service"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", verb, "valkey-server.service"); err != nil {
		return err
	}
	ch, err = put(ncMariaDBConf, profilVorlage("mariadb.cnf", file("mariadb.cnf"), in.st.Inputs.Profil), 0o644)
	if err != nil {
		return err
	}
	verb = "start"
	if ch {
		verb = "restart"
	}
	if err := in.run(ctx, "systemctl", "enable", "mariadb.service"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", verb, "mariadb.service"); err != nil {
		return err
	}
	sql := "CREATE DATABASE IF NOT EXISTS `" + nextcloud.Datenbank + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci; " +
		"CREATE USER IF NOT EXISTS `" + nextcloud.Konto + "`@`localhost` IDENTIFIED VIA unix_socket; " +
		"GRANT ALL PRIVILEGES ON `" + nextcloud.Datenbank + "`.* TO `" + nextcloud.Konto + "`@`localhost`;"
	if err := in.run(ctx, "mariadb", "--protocol=socket", "-e", sql); err != nil {
		return fmt.Errorf("Datenbank für Nextcloud nicht anlegbar: %w", err)
	}
	// Debians gemeinsamer PHP-FPM-Dienst wird nicht gebraucht.
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", "php8.4-fpm.service"}, Timeout: time.Minute})
	return nil
}

// ncServer lädt das Serverarchiv, prüft es und entpackt es.
func (in *installer) ncServer(ctx context.Context, srv componentframe.Download) error {
	k, err := rahmenKomponente(in.frame, "nextcloud")
	if err != nil {
		return err
	}
	if _, err := put(ncSchluessel, file("nextcloud-release.asc"), 0o644); err != nil {
		return err
	}
	b := nextcloud.Bezug{Beat: in.disp.Heartbeat}
	vs, err := b.ServerVersionen(ctx, srv.BaseURI)
	if err != nil {
		return failStep(ExitStep, "Nextcloud-Releasequelle nicht erreichbar: "+err.Error(), "Verbindung zu download.nextcloud.com prüfen und den Aufruf wiederholen.")
	}
	v, err := nextcloud.NeuesteImRahmen(vs, k.AllowedMajorVersions, k.MinimumVersion)
	if err != nil {
		return failStep(ExitStep, err.Error(), "Eine neuere FamilienWölkchen-Freigabe abwarten.")
	}
	archiv, sig, err := b.LadeServer(ctx, srv.BaseURI, v)
	if err != nil {
		return failStep(ExitStep, "Nextcloud-Download fehlgeschlagen: "+err.Error(), "Den Aufruf wiederholen.")
	}
	defer os.Remove(archiv)
	defer os.Remove(sig)
	if err := nextcloud.PruefeServer(ctx, archiv, sig, ncSchluessel, srv.SigningKeyFingerprints); err != nil {
		return failStep(ExitStep, "Nextcloud-Archiv abgelehnt: "+err.Error(),
			"Nichts wurde installiert. Den Aufruf später wiederholen; bleibt der Fehler, ist die Quelle oder der Download manipuliert.")
	}
	if _, err := nextcloud.EntpackeServer(ctx, archiv, v, in.disp.Heartbeat); err != nil {
		return failStep(ExitStep, err.Error(), "Mit „df -h /“ prüfen, ob noch mindestens 2 GB frei sind.",
			"Denselben Aufruf wiederholen; das unvollständige Verzeichnis entfernt er selbst.",
			"Bleibt der Fehler, zeigt „sudo familienwoelkchen diagnose nextcloud“ mehr.")
	}
	return nextcloud.Aktivieren(v)
}

// ncVolume legt die Speicherbereiche an (install/speicher.go) und hängt das
// Nextcloud-Volume ein.
func (in *installer) ncVolume(ctx context.Context) error {
	if err := in.speicherbereiche(ctx); err != nil {
		return err
	}
	ch, err := put("/etc/systemd/system/"+nextcloud.MountUnit, []byte(nextcloud.MountUnitText()), 0o644)
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "systemctl", "enable", "--now", nextcloud.MountUnit); err != nil {
		return err
	}
	if !nextcloud.Eingehaengt() {
		return errors.New("Nextcloud-Datenvolume nicht eingehängt")
	}
	// Beim Einhängen nullt ext4 Bereiche über den Loop-Treiber, der sie in der
	// Datei freigibt (S4-Laborbefund); danach vollständig nachbelegen.
	if _, _, err := nextcloud.Nachbelegen(ctx); err != nil {
		return fmt.Errorf("Nextcloud-Datenvolume nicht vollständig belegbar: %w", err)
	}
	uid, gid, err := nextcloud.KontoUIDGID()
	if err != nil {
		return err
	}
	for _, d := range []struct {
		pfad string
		mode os.FileMode
	}{{nextcloud.DataDir, 0o750}, {nextcloud.TmpDir, 0o700}} {
		if err := ensureDir(d.pfad, d.mode, uid, gid); err != nil {
			return err
		}
	}
	return os.Chmod(nextcloud.Mount, 0o755)
}

// ncDateien schreibt Konfigurationsverzeichnis, Hilfsskript, PHP-FPM und Units.
func (in *installer) ncDateien() error {
	uid, gid, err := nextcloud.KontoUIDGID()
	if err != nil {
		return err
	}
	if err := ensureDir(nextcloud.ConfigDir, 0o750, uid, gid); err != nil {
		return err
	}
	if err := os.MkdirAll(nextcloud.AppsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(ncEtcDir, 0o755); err != nil {
		return err
	}
	dateien := []struct {
		pfad, vorlage string
	}{
		{nextcloud.HilfeSkript, "nextcloud-hilfe.php"}, {ncFPMConf, "nextcloud-php-fpm.conf"},
		{"/etc/systemd/system/" + nextcloud.PHPUnit, "nextcloud-php.service"},
		{"/etc/systemd/system/familienwoelkchen-nextcloud-cron.service", "nextcloud-cron.service"},
		{"/etc/systemd/system/" + nextcloud.CronUnit, "nextcloud-cron.timer"},
	}
	geaendert := false
	for _, d := range dateien {
		if err := os.MkdirAll(filepath.Dir(d.pfad), 0o755); err != nil {
			return err
		}
		ch, err := put(d.pfad, profilVorlage(d.vorlage, file(d.vorlage), in.st.Inputs.Profil), 0o644)
		if err != nil {
			return err
		}
		geaendert = geaendert || ch
		if ch && (d.pfad == ncFPMConf || d.vorlage == "nextcloud-php.service") {
			in.phpGeaendert = true
		}
	}
	if geaendert {
		return in.run(context.Background(), "systemctl", "daemon-reload")
	}
	return nil
}

// profilErsetzungen sind die Werte der gemessenen 2-GB-Auswahl (SPEC.md 20.1,
// S0 E-C9 A) je Vorlage; die Vorlagen enthalten das Standardprofil.
var profilErsetzungen = map[string][][2]string{
	"nextcloud-php-fpm.conf": {{"pm.max_children = 6", "pm.max_children = 4"}},
	"nextcloud-php.service":  {{"-d opcache.memory_consumption=96", "-d opcache.memory_consumption=64"}},
	"mariadb.cnf":            {{"innodb_buffer_pool_size = 128M", "innodb_buffer_pool_size = 64M"}},
}

// profilVorlage setzt für die 2-GB-Auswahl die kleineren Werte ein; das
// Standardprofil behält die Vorlage.
func profilVorlage(vorlage string, b []byte, profil string) []byte {
	if profil != string(preflight.ProfilKlein) {
		return b
	}
	s := string(b)
	for _, e := range profilErsetzungen[vorlage] {
		s = strings.Replace(s, e[0], e[1], 1)
	}
	return []byte(s)
}

// ncAppsPfade trägt das schreibgeschützte Verzeichnis der Notizen-App ein.
// Die Liste wird in einem Schritt importiert: Einzelwerte ließen Nextcloud
// zwischendurch ohne gültigen Appspfad zurück.
func (in *installer) ncAppsPfade(ctx context.Context, occ nextcloud.Occ) error {
	return occ.AppsPfadeSetzen(ctx)
}

// waehleNextcloud fragt vor der ersten Änderung, wie viel Platz Nextcloud
// erhält (SPEC.md 10.3). Besteht das Volume schon, gilt seine Größe; dann
// vergrößert nur „familienwoelkchen nextcloud volume-vergroessern“.
func (in *installer) waehleNextcloud() int {
	if _, err := os.Stat(nextcloud.VolumeImage); err == nil {
		if in.opt.NextcloudGB != 0 {
			fmt.Fprintln(in.out, "Hinweis: Das Nextcloud-Volume besteht bereits; --nextcloud-gb wird ignoriert. Vergrößern: sudo familienwoelkchen nextcloud volume-vergroessern")
		}
		return 0
	}
	// Neben Nextcloud: alle übrigen Posten des Plans, die kleinen Volumes der
	// Wahl und die noch zu installierenden Programme (F-01).
	if in.opt.NoNextcloud {
		return 0
	}
	wahl := in.volumeWahl()
	neben := bedarf.NebenNextcloud(wahl, VolumesVorhanden(), false)
	if in.st != nil && in.st.Steps["pakete"] == "erledigt" {
		// Nachträgliche Wahl: Die übrigen Programme sind installiert, nur der
		// Code von Nextcloud kommt hinzu.
		neben = bedarf.NebenNextcloud(wahl, VolumesVorhanden(), true) + bedarf.NextcloudCode
	}
	p, err := nextcloud.Waehlbar(freiBytes("/var/lib"), neben, nextcloud.MindestGroesse)
	if err != nil {
		fmt.Fprintln(in.out, err)
		fmt.Fprintln(in.out, "Die Festplatte des Servers beim Anbieter vergrößern und den Aufruf wiederholen. Es wurde nichts verändert.")
		return ExitPreflight
	}
	fmt.Fprint(in.out, NextcloudPlatzText(p))
	if in.opt.NextcloudGB != 0 {
		b, err := p.Waehle(in.opt.NextcloudGB, nextcloud.MindestGroesse)
		if err != nil {
			fmt.Fprintf(in.out, "--nextcloud-gb %d: %v. Es wurde nichts verändert.\n", in.opt.NextcloudGB, err)
			return ExitUsage
		}
		in.ncWahl = b
		fmt.Fprintf(in.out, "Nextcloud erhält %d GB (--nextcloud-gb).\n\n", in.opt.NextcloudGB)
		return 0
	}
	if in.opt.NonInteractive {
		in.ncWahl = p.Empfohlen
		fmt.Fprintf(in.out, "Nextcloud erhält die Empfehlung von %d GB (ohne Rückfrage; andere Größe mit --nextcloud-gb N).\n\n", p.EmpfohlenGB())
		return 0
	}
	for i := 0; i < 5; i++ {
		a := in.ask(fmt.Sprintf("Wie viele GB soll Nextcloud erhalten? [%d]: ", p.EmpfohlenGB()))
		gb := p.EmpfohlenGB()
		if a != "" {
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(strings.ToLower(a), "gb")), " "))
			if err != nil {
				fmt.Fprintln(in.out, "  Bitte eine ganze Zahl eingeben, etwa", p.EmpfohlenGB())
				continue
			}
			gb = n
		}
		b, err := p.Waehle(gb, nextcloud.MindestGroesse)
		if err != nil {
			fmt.Fprintln(in.out, "  Nicht möglich:", err)
			continue
		}
		in.ncWahl = b
		fmt.Fprintf(in.out, "Nextcloud erhält %d GB.\n\n", gb)
		return 0
	}
	fmt.Fprintln(in.out, "Keine gültige Größe angegeben. Es wurde nichts verändert.")
	return ExitUsage
}

// NextcloudPlatzText erklärt die Auswahl der Volumegröße.
func NextcloudPlatzText(p nextcloud.Platzwahl) string {
	return fmt.Sprintf(`
Speicherplatz für Nextcloud
  Freier Platz auf der Festplatte jetzt:          %s
  Mindestens frei für alle übrigen Bereiche:      %s
    (Programme, Mailpostfächer, Etherpad, Updates und Wartungscheckpoint,
     Datenbanken und die Sicherheitsreserve von 4 GiB)
  Sinnvoll frei, damit größere Updates und weitere
    Postfächer Platz haben:                       %s
  Möglich für Nextcloud: %d bis %d GB, Empfehlung %d GB.
Der Platz wird fest für Nextcloud reserviert. Vergrößern geht später
(sudo familienwoelkchen nextcloud volume-vergroessern), Verkleinern nicht.
`, nextcloud.GBText(p.Frei), nextcloud.GBText(p.RestMin), nextcloud.GBText(p.RestEmpfohlen),
		nextcloud.MindestGroesse/nextcloud.GB, p.MaxGB(), p.EmpfohlenGB())
}
