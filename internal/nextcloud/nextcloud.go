// Package nextcloud bindet Nextcloud ein (SPEC.md 10.2 bis 10.4, Stufe S4):
// feste Pfade, Aufruf von occ unter dem eigenen Dienstkonto, Soll-Zustand
// der Härtung, vorab belegtes Datenvolume, Bezug und Prüfung von Server und
// Notes-App, Schreibsperre der Plattenstufen, Konten, Sicherung und Update.
//
// Aufbau (docs/dienstkonten.md):
//
//   - Programmcode unter /opt/familienwoelkchen-nextcloud/<version>, root-eigen
//     und für Nextcloud nur lesbar; „aktuell“ zeigt auf die laufende Version.
//   - Konfiguration unter /var/lib/familienwoelkchen-nextcloud/config, nur für
//     fw-nextcloud lesbar (NEXTCLOUD_CONFIG_DIR).
//   - Notes-App unter /var/lib/familienwoelkchen-nextcloud/apps, root-eigen.
//   - Dateien, Uploadreste und PHP-Temp im Volume /srv/nextcloud.
//   - PHP-FPM als eigener Dienst unter fw-nextcloud; MariaDB-Anmeldung über
//     den Unix-Socket (kein Datenbankpasswort); Valkey nur als Socket.
//   - Kein Nextcloud-Administratorkonto: hausmeister ist Gruppenadmin der
//     Gruppe „familie“ und kann so Konten, Passwörter und Kontingente
//     verwalten, aber keine Admin-Einstellungen abschwächen.
package nextcloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Pfade und Namen.
const (
	Konto       = "fw-nextcloud"
	CodeRoot    = "/opt/familienwoelkchen-nextcloud"
	CodeLink    = CodeRoot + "/aktuell"
	StateDir    = "/var/lib/familienwoelkchen-nextcloud"
	ConfigDir   = StateDir + "/config"
	AppsDir     = StateDir + "/apps"
	VolumeImage = StateDir + "/daten.img"
	Mount       = "/srv/nextcloud"
	DataDir     = Mount + "/daten"
	TmpDir      = Mount + "/tmp"
	RunDir      = "/run/familienwoelkchen-nextcloud"
	PHPSocket   = RunDir + "/php.sock"
	DownloadDir = "/var/lib/familienwoelkchen/downloads/nextcloud"
	SperreDir   = "/etc/caddy/familienwoelkchen-sperre"
	SperreDatei = SperreDir + "/nextcloud.caddy"
	Datenbank   = "nextcloud"
	PHP         = "/usr/bin/php8.4"

	PHPUnit    = "familienwoelkchen-nextcloud-php.service"
	CronUnit   = "familienwoelkchen-nextcloud-cron.timer"
	MountUnit  = "srv-nextcloud.mount"
	ValkeyUnit = "valkey-server.service"
	DBUnit     = "mariadb.service"

	// Familiengruppe; hausmeister ist ihr Gruppenadmin.
	Gruppe      = "familie"
	Hausmeister = "hausmeister"
)

// Pakete aus Debian (Komponentenrahmen: mariadb, php, valkey, php-redis).
var Pakete = []string{
	"mariadb-server", "php8.4-fpm", "php8.4-cli", "php8.4-mysql", "php8.4-gd", "php8.4-curl",
	"php8.4-mbstring", "php8.4-xml", "php8.4-zip", "php8.4-intl", "php8.4-bcmath", "php8.4-gmp",
	"php8.4-apcu", "php8.4-redis", "valkey-server", "bzip2",
}

// Units sind die Dienste von Nextcloud (Überwachung und Autostart).
var Units = []string{MountUnit, DBUnit, ValkeyUnit, PHPUnit, CronUnit}

// Konto liefert UID und GID von fw-nextcloud sowie die Zusatzgruppe valkey.
func kontoIDs() (*syscall.Credential, error) {
	u, err := user.Lookup(Konto)
	if err != nil {
		return nil, fmt.Errorf("Dienstkonto %s fehlt", Konto)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	c := &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	if g, err := user.LookupGroup("valkey"); err == nil {
		vg, _ := strconv.Atoi(g.Gid)
		c.Groups = []uint32{uint32(vg)}
	}
	return c, nil
}

// KontoUIDGID liefert UID und GID von fw-nextcloud.
func KontoUIDGID() (int, int, error) {
	c, err := kontoIDs()
	if err != nil {
		return 0, 0, err
	}
	return int(c.Uid), int(c.Gid), nil
}

// Occ führt occ als fw-nextcloud aus. Geheimnisse gehen nur über env
// (OC_PASS), nie über Argumente.
type Occ struct {
	Beat sysx.Beat
	// Run ist ersetzbar (Tests).
	Run func(ctx context.Context, c sysx.Cmd) (sysx.Result, error)
	// Code ist das Programmverzeichnis (Standard CodeLink).
	Code string
}

// ErrOcc meldet einen fehlgeschlagenen occ-Aufruf.
var ErrOcc = errors.New("occ meldet einen Fehler")

func (o Occ) cmd(env []string, args ...string) (sysx.Cmd, error) {
	cred, err := kontoIDs()
	if err != nil {
		return sysx.Cmd{}, err
	}
	code := o.Code
	if code == "" {
		code = CodeLink
	}
	a := append([]string{"-d", "sys_temp_dir=" + TmpDir, "-d", "memory_limit=512M", "-d", "apc.enable_cli=1",
		filepath.Join(code, "occ"), "--no-interaction", "--no-ansi"}, args...)
	return sysx.Cmd{Prog: PHP, Args: a, Env: append([]string{"NEXTCLOUD_CONFIG_DIR=" + ConfigDir}, env...),
		Timeout: 30 * time.Minute, Beat: o.Beat, Cred: cred, Dir: "/", MaxOutput: 32 << 20}, nil
}

// Ausfuehren ruft occ auf und liefert die Standardausgabe.
func (o Occ) Ausfuehren(ctx context.Context, args ...string) ([]byte, error) {
	return o.MitEnv(ctx, nil, args...)
}

// MitEnv ruft occ mit zusätzlicher Umgebung auf (etwa OC_PASS).
func (o Occ) MitEnv(ctx context.Context, env []string, args ...string) ([]byte, error) {
	c, err := o.cmd(env, args...)
	if err != nil {
		return nil, err
	}
	run := sysx.Run
	if o.Run != nil {
		run = o.Run
	}
	r, err := run(ctx, c)
	if err != nil {
		return r.Stdout, err
	}
	if r.ExitCode != 0 {
		return r.Stdout, fmt.Errorf("%w (occ %s, Code %d): %s", ErrOcc, strings.Join(sichereArgs(args), " "), r.ExitCode, sysx.Short(r.Stderr))
	}
	// Manche Startfehler meldet Nextcloud mit Exitcode 0 (S4-Laborbefund).
	for _, m := range fatalMeldungen {
		if bytes.Contains(r.Stdout, m) || bytes.Contains(r.Stderr, m) {
			return r.Stdout, fmt.Errorf("%w (occ %s): %s", ErrOcc, strings.Join(sichereArgs(args), " "), m)
		}
	}
	return r.Stdout, nil
}

var fatalMeldungen = [][]byte{
	[]byte(`Cannot write into "config" directory`), []byte("apps directory not found"),
	[]byte("An unhandled exception has been thrown"),
}

// AppsPfadeSetzen setzt apps_paths in einem Schritt über config:import.
func (o Occ) AppsPfadeSetzen(ctx context.Context) error {
	j, _ := json.Marshal(map[string]any{"system": map[string]any{"apps_paths": []map[string]any{
		{"path": CodeLink + "/apps", "url": "/apps", "writable": false},
		{"path": AppsDir, "url": "/apps-extra", "writable": false},
	}}})
	c, err := o.cmd(nil, "config:import")
	if err != nil {
		return err
	}
	c.Stdin = bytes.NewReader(j)
	run := sysx.Run
	if o.Run != nil {
		run = o.Run
	}
	r, err := run(ctx, c)
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return fmt.Errorf("%w (config:import, Code %d)", ErrOcc, r.ExitCode)
	}
	return nil
}

// sichereArgs kürzt Argumente für Fehlermeldungen (keine Werte nach --value).
func sichereArgs(a []string) []string {
	out := make([]string, 0, len(a))
	for _, x := range a {
		if strings.HasPrefix(x, "--value=") {
			x = "--value=…"
		}
		out = append(out, x)
	}
	return out
}

// Status ist der Zustand aus „occ status“.
type Status struct {
	Installiert bool   `json:"installed"`
	Wartung     bool   `json:"maintenance"`
	DBUpgrade   bool   `json:"needsDbUpgrade"`
	Version     string `json:"versionstring"`
}

// LeseStatus liest „occ status“.
func (o Occ) LeseStatus(ctx context.Context) (Status, error) {
	var s Status
	out, err := o.Ausfuehren(ctx, "status", "--output=json")
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(jsonTeil(out), &s); err != nil {
		return s, fmt.Errorf("occ status unlesbar")
	}
	return s, nil
}

// jsonTeil schneidet Warnzeilen vor einer JSON-Ausgabe ab.
func jsonTeil(b []byte) []byte {
	for i, c := range b {
		if c == '{' || c == '[' {
			return b[i:]
		}
	}
	return b
}

// Markierung schreibt der Installer nach erfolgreicher Einrichtung und
// Prüfung. Sie ist für alle lesbar: Der Broker läuft als root ohne
// Capabilities und darf das Konfigurationsverzeichnis von fw-nextcloud
// nicht betreten (S4-Laborbefund).
const Markierung = StateDir + "/eingerichtet"

// Installiert meldet, ob Nextcloud eingerichtet und geprüft ist.
func Installiert() bool {
	st, err := os.Stat(Markierung)
	return err == nil && st.Mode().IsRegular()
}

// KonfigInstalliert prüft config.php direkt (nur mit vollen Root-Rechten,
// etwa im Installer).
func KonfigInstalliert() bool {
	b, err := os.ReadFile(filepath.Join(ConfigDir, "config.php"))
	return err == nil && installedRe.Match(b)
}

var installedRe = regexp.MustCompile(`'installed'\s*=>\s*true`)

// Version liefert die laufende Programmversion aus dem Verweis „aktuell“.
func Version() string {
	z, err := os.Readlink(CodeLink)
	if err != nil {
		return ""
	}
	return filepath.Base(z)
}
