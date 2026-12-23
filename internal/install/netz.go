package install

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

const (
	syscallONOFOLLOW = syscall.O_NOFOLLOW
	sshdDropin       = "/etc/ssh/sshd_config.d/00-familienwoelkchen.conf"
	nftConf          = "/etc/nftables.conf"
	netzVorher       = BackupDir + "/netz-vorher"
)

// stepNetwork setzt Firewall und SSH-Härtung. Eine Änderung wird erst nach
// einer neuen SSH-Anmeldung bestätigt; ohne Bestätigung nimmt ein unabhängiger
// systemd-Timer sie zurück, auch wenn der Installer oder die Sitzung abbricht.
// netzAenderung meldet, ob stepNetwork Firewall oder SSH so ändern würde,
// dass die Bestätigung aus einer neuen SSH-Verbindung nötig ist. Eine
// Änderung nur an Kommentaren und sicheren Zeilen (sichereNetzZeilen) zählt
// nicht (SPEC.md 3.3.1, 9.4).
func (in *installer) netzAenderung(ctx context.Context) (bool, error) {
	data, err := in.netzDatenFuer(true)
	if err != nil {
		return true, err
	}
	nft, err := render("nftables.conf.tmpl", data)
	if err != nil {
		return true, err
	}
	sshd, err := render("sshd.conf.tmpl", data)
	if err != nil {
		return true, err
	}
	curNft, _ := os.ReadFile(nftConf)
	curSshd, _ := os.ReadFile(sshdDropin)
	if string(curSshd) != string(sshd) {
		return true, nil
	}
	return !nurSichereAenderung(string(curNft), string(nft), sichereNetzZeilen(data)), nil
}

// sichereNetzZeilen sind feste Zeilen der Firewallvorlage, deren Hinzukommen
// den Zugang per SSH nicht berühren kann: das Set der Komponentenports und
// seine Annahmeregel (nur zusätzliche feste Ports aus der signierten
// Freigabe; in input und seit v2.2 auch in vpn_ein, damit Chat-Apps im
// eigenen VPN XMPP erreichen), Ausgangsregeln nur für das Konto der Onion-Instanz und für
// Prosodys HTTP-Port auf lo sowie das Einbinden der Portdatei. Ein Update,
// das die Firewall nur um sie ändert, lädt die Regeln ohne Bestätigung aus
// einer neuen SSH-Verbindung (Entscheidung v2.0, SPEC.md 3.3.1, 9.4).
func sichereNetzZeilen(data map[string]any) map[string]bool {
	return map[string]bool{
		"set komponenten_tcp { type inet_service; }":                                                                            true,
		`tcp dport @komponenten_tcp accept comment "Ports gewählter Komponenten (XMPP)"`:                                        true,
		fmt.Sprintf(`meta skuid %v oifname != "lo" meta l4proto != tcp reject`, data["OnionUID"]):                               true,
		fmt.Sprintf(`oifname "lo" tcp dport %v meta skuid != %v reject with tcp reset`, data["XMPPHTTPPort"], data["CaddyUID"]): true,
		fmt.Sprintf(`include %q`, data["KomponentenNft"]):                                                                       true,
	}
}

// nurSichereAenderung meldet, ob sich alt und neu nur in Leerzeilen,
// Kommentaren und sicheren Zeilen unterscheiden.
func nurSichereAenderung(alt, neu string, sicher map[string]bool) bool {
	kern := func(s string) []string {
		var out []string
		for _, z := range strings.Split(s, "\n") {
			z = strings.TrimSpace(z)
			if z == "" || strings.HasPrefix(z, "#") || sicher[z] {
				continue
			}
			out = append(out, z)
		}
		return out
	}
	a, b := kern(alt), kern(neu)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// netzOhneBestaetigung lädt eine Firewall, die sich nur um sichere Zeilen
// ändert, sofort und ohne Rücknahmetimer; scheitert das Laden, gilt wieder
// die alte Datei.
func (in *installer) netzOhneBestaetigung(ctx context.Context, nft []byte) error {
	if err := sysx.BackupOnce(nftConf, BackupDir); err != nil {
		return err
	}
	alt, err := os.ReadFile(nftConf)
	if err != nil {
		return err
	}
	if err := KomponentenPortsAnwenden(ctx, false); err != nil {
		return err
	}
	zurueck := func() { sysx.WriteFileAtomic(nftConf, alt, 0o755, 0, 0) }
	if _, err := sysx.WriteFileAtomic(nftConf, nft, 0o755, 0, 0); err != nil {
		return err
	}
	if err := in.run(ctx, "nft", "-c", "-f", nftConf); err != nil {
		zurueck()
		return fmt.Errorf("Firewallregeln ungültig: %w", err)
	}
	in.disp.Activity("Firewall um feste Regeln der Freigabe ergänzen")
	if err := in.run(ctx, "nft", "-f", nftConf); err != nil {
		zurueck()
		in.run(context.Background(), "nft", "-f", nftConf)
		return fmt.Errorf("Firewall nicht ladbar: %w", err)
	}
	vpnSetsErneuern(ctx)
	return nil
}

func (in *installer) stepNetwork(ctx context.Context) error {
	data, err := in.netzDaten()
	if err != nil {
		return err
	}
	nft, err := render("nftables.conf.tmpl", data)
	if err != nil {
		return err
	}
	sshd, err := render("sshd.conf.tmpl", data)
	if err != nil {
		return err
	}
	curNft, _ := os.ReadFile(nftConf)
	curSshd, _ := os.ReadFile(sshdDropin)
	lr, lerr := sysx.Run(ctx, sysx.Cmd{Prog: "nft", Args: []string{"list", "table", "inet", "familienwoelkchen"}, Timeout: 10 * time.Second})
	loaded := lerr == nil && lr.ExitCode == 0
	enabled := unitEnabled(ctx, "nftables.service")
	if string(curNft) == string(nft) && string(curSshd) == string(sshd) && loaded && enabled {
		return nil
	}
	if string(curSshd) == string(sshd) && loaded && enabled && nurSichereAenderung(string(curNft), string(nft), sichereNetzZeilen(data)) {
		return in.netzOhneBestaetigung(ctx, nft)
	}
	// Ursprungszustand einmalig sichern, den unmittelbaren Vorzustand dieser
	// Änderung für die Rücknahme.
	for _, f := range []string{nftConf, sshdDropin} {
		if err := sysx.BackupOnce(f, BackupDir); err != nil {
			return err
		}
	}
	if err := snapshotNet(ctx, enabled); err != nil {
		return fmt.Errorf("Vorzustand nicht sicherbar: %w", err)
	}
	// Die eingebundene Datei der Komponentenports muss für die Prüfung da sein.
	if err := KomponentenPortsAnwenden(ctx, false); err != nil {
		return err
	}
	if _, err := sysx.WriteFileAtomic(nftConf, nft, 0o755, 0, 0); err != nil {
		return err
	}
	if _, err := sysx.WriteFileAtomic(sshdDropin, sshd, 0o644, 0, 0); err != nil {
		return err
	}
	if err := in.run(ctx, "nft", "-c", "-f", nftConf); err != nil {
		restoreNetFiles()
		return fmt.Errorf("Firewallregeln ungültig: %w", err)
	}
	if err := in.run(ctx, "sshd", "-t"); err != nil {
		restoreNetFiles()
		return fmt.Errorf("SSH-Konfiguration ungültig: %w", err)
	}
	if err := os.MkdirAll(RunInstall, 0o700); err != nil {
		return err
	}
	os.Remove(ConfirmFile)
	changeAt := time.Now()
	if _, err := sysx.WriteFileAtomic(ChangeFile, []byte(strconv.FormatInt(changeAt.Unix(), 10)), 0o600, 0, 0); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"stop", RollbackUnit + ".timer", RollbackUnit + ".service"}, Timeout: 30 * time.Second})
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", RollbackUnit + ".service"}, Timeout: 30 * time.Second})
	limit := in.opt.ConfirmTimeout + time.Minute
	if err := in.run(ctx, "systemd-run", "--unit", RollbackUnit, "--on-active", strconv.Itoa(int(limit.Seconds()))+"s",
		"--timer-property=AccuracySec=1s", "--description", "FamilienWölkchen: Firewall/SSH-Änderung zurücknehmen",
		BinLink, "netz-rollback"); err != nil {
		restoreNetFiles()
		return fmt.Errorf("Rücknahmetimer nicht startbar: %w", err)
	}
	in.disp.Activity("Firewall und SSH-Härtung anwenden")
	if err := in.run(ctx, "nft", "-f", nftConf); err != nil {
		NetRollback(context.Background())
		return fmt.Errorf("Firewall nicht ladbar: %w", err)
	}
	vpnSetsErneuern(ctx)
	if err := in.run(ctx, "systemctl", "enable", "nftables.service"); err != nil {
		NetRollback(context.Background())
		return err
	}
	if err := in.run(ctx, "systemctl", "reload", "ssh.service"); err != nil {
		NetRollback(context.Background())
		return err
	}
	in.disp.Println(fmt.Sprintf(`
Firewall und SSH-Härtung sind aktiv. Bitte jetzt prüfen, dass du dich weiterhin anmelden kannst:
  1. Diese Sitzung NICHT schließen.
  2. Eine ZWEITE SSH-Verbindung zum Server öffnen (Port %d, mit deinem Schlüssel).
  3. Darin als root ausführen:  familienwoelkchen install --ssh-bestaetigen
Ohne Bestätigung innerhalb von %d Minuten wird die Änderung automatisch zurückgenommen.`,
		in.st.Inputs.SSHPort, int(in.opt.ConfirmTimeout.Minutes()+0.5)))
	in.disp.Activity("warte auf Bestätigung aus einer neuen SSH-Verbindung")
	err = waitFor(ctx, in.opt.ConfirmTimeout, func() bool {
		_, err := os.Stat(ConfirmFile)
		return err == nil
	}, in.disp.Heartbeat)
	if err != nil {
		NetRollback(context.Background())
		if st, e := LoadState(); e == nil && st != nil {
			in.st.Inputs.SSHPort = st.Inputs.SSHPort
		}
		return failStep(ExitSSHNotConfirm, "keine Bestätigung aus einer neuen SSH-Verbindung; Firewall und SSH-Änderung wurden zurückgenommen",
			"Prüfen, ob in der Firewall des Anbieters der SSH-Port erlaubt ist und dein Schlüssel funktioniert.",
			"Den Aufruf wiederholen und die Bestätigung aus einer zweiten Verbindung geben.")
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"stop", RollbackUnit + ".timer"}, Timeout: 30 * time.Second})
	os.Remove(ConfirmFile)
	os.Remove(ChangeFile)
	return nil
}

func unitEnabled(ctx context.Context, unit string) bool {
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-enabled", unit}, Timeout: 10 * time.Second})
	return strings.TrimSpace(string(out)) == "enabled"
}

// snapshotNet sichert den unmittelbaren Vorzustand vor einer Netzänderung.
func snapshotNet(ctx context.Context, nftEnabled bool) error {
	os.RemoveAll(netzVorher)
	if err := os.MkdirAll(netzVorher, 0o700); err != nil {
		return err
	}
	for _, f := range []string{nftConf, sshdDropin} {
		if err := sysx.BackupOnce(f, netzVorher); err != nil {
			return err
		}
	}
	rules, err := sysx.Output(ctx, sysx.Cmd{Prog: "nft", Args: []string{"list", "ruleset"}, Timeout: 20 * time.Second})
	if err != nil {
		return err
	}
	if _, err := sysx.WriteFileAtomic(filepath.Join(netzVorher, "ruleset.nft"), rules, 0o600, 0, 0); err != nil {
		return err
	}
	if _, err := sysx.WriteFileAtomic(filepath.Join(netzVorher, "ssh-port"), []byte(strconv.Itoa(currentSSHPort())), 0o600, 0, 0); err != nil {
		return err
	}
	flag := "0"
	if nftEnabled {
		flag = "1"
	}
	_, err = sysx.WriteFileAtomic(filepath.Join(netzVorher, "nftables-aktiv"), []byte(flag), 0o600, 0, 0)
	return err
}

func restoreNetFiles() {
	sysx.RestoreBackup(nftConf, netzVorher)
	sysx.RestoreBackup(sshdDropin, netzVorher)
}

// NetRollback stellt den Vorzustand der letzten Netzänderung wieder her
// (Firewallregeln, nftables-Aktivierung, SSH-Konfiguration) und markiert die
// Installation als unvollständig. Aufruf durch den Rücknahmetimer oder den
// Installer selbst.
func NetRollback(ctx context.Context) error {
	if _, err := os.Stat(netzVorher); err != nil {
		return errors.New("kein gesicherter Vorzustand vorhanden")
	}
	var errs []string
	restoreNetFiles()
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "nft", Args: []string{"flush", "ruleset"}, Timeout: 20 * time.Second}); err != nil {
		errs = append(errs, err.Error())
	}
	if b, err := os.ReadFile(filepath.Join(netzVorher, "ruleset.nft")); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "nft", Args: []string{"-f", filepath.Join(netzVorher, "ruleset.nft")}, Timeout: 20 * time.Second}); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if b, _ := os.ReadFile(filepath.Join(netzVorher, "nftables-aktiv")); string(b) != "1" {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "nftables.service"}, Timeout: 30 * time.Second})
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", "ssh.service"}, Timeout: 30 * time.Second}); err != nil {
		errs = append(errs, err.Error())
	}
	if st, err := LoadState(); err == nil && st != nil {
		if b, err := os.ReadFile(filepath.Join(netzVorher, "ssh-port")); err == nil {
			if p, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && p > 0 {
				st.Inputs.SSHPort = p
			}
		}
		st.Steps["netz"] = "zurueckgenommen"
		st.Phase = PhaseIncomplete
		st.Save()
	}
	os.Remove(ChangeFile)
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// BestaetigungsFrist ist die Standardfrist für die Bestätigung einer
// Netzänderung aus einer neuen SSH-Verbindung.
const BestaetigungsFrist = 9 * time.Minute

// NetzWarten beschreibt, ob gerade eine Netzänderung auf ihre Bestätigung
// wartet. Der Installer eines Updates läuft im Hintergrund und kann selbst
// nichts im Terminal zeigen; „familienwoelkchen update“ liest den Stand hier
// (nur root).
type NetzWarten struct {
	// Seit ist der Zeitpunkt der Änderung, null ohne wartende Änderung.
	Seit time.Time
	// Port ist der SSH-Port, auf dem die zweite Verbindung ankommt.
	Port int
	// Bestaetigt: Die Bestätigung liegt vor, der Installer übernimmt sie gleich.
	Bestaetigt bool
	// Zurueckgenommen: Die letzte Netzänderung wurde zurückgenommen.
	Zurueckgenommen bool
}

// LeseNetzWarten liefert den aktuellen Stand.
func LeseNetzWarten() NetzWarten {
	var w NetzWarten
	if b, err := os.ReadFile(ChangeFile); err == nil {
		if s, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil {
			w.Seit, w.Port = time.Unix(s, 0), currentSSHPort()
		}
	}
	if _, err := os.Stat(ConfirmFile); err == nil {
		w.Bestaetigt = true
	}
	if st, err := LoadState(); err == nil && st != nil {
		w.Zurueckgenommen = st.Steps["netz"] == "zurueckgenommen"
	}
	return w
}

// ConfirmSSH bestätigt eine Netzänderung. Zulässig nur aus einer SSH-Sitzung,
// die nach der Änderung aufgebaut wurde: Das beweist, dass neue Anmeldungen
// durch Firewall und SSH-Konfiguration hindurch funktionieren.
func ConfirmSSH() error {
	if os.Geteuid() != 0 {
		return errors.New("nur als root möglich (sudo -i)")
	}
	b, err := os.ReadFile(ChangeFile)
	if err != nil {
		return errors.New("es wartet keine Netzänderung auf Bestätigung")
	}
	changeAt, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return errors.New("Änderungszeitpunkt unlesbar")
	}
	start, err := sshSessionStart(os.Getpid())
	if err != nil {
		return err
	}
	if start < changeAt {
		return errors.New("diese SSH-Sitzung bestand schon vor der Änderung; bitte eine NEUE SSH-Verbindung öffnen und den Befehl dort ausführen")
	}
	_, err = sysx.WriteFileAtomic(ConfirmFile, []byte(strconv.FormatInt(time.Now().Unix(), 10)), 0o600, 0, 0)
	return err
}

// sshSessionStart sucht unter den Elternprozessen die SSH-Sitzung und liefert
// deren Startzeit (Unixzeit).
func sshSessionStart(pid int) (int64, error) {
	btime := bootTime()
	for i := 0; i < 64 && pid > 1; i++ {
		comm, ppid, start, err := procStat(pid)
		if err != nil {
			break
		}
		if comm == "sshd-session" || (comm == "sshd" && ppid > 1) {
			return btime + start/100, nil
		}
		pid = ppid
	}
	return 0, errors.New("dieser Befehl läuft nicht in einer SSH-Sitzung; bitte per SSH anmelden")
}

func procStat(pid int) (comm string, ppid int, start int64, err error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", 0, 0, err
	}
	s := string(b)
	i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if i < 0 || j < i {
		return "", 0, 0, errors.New("stat unlesbar")
	}
	comm = s[i+1 : j]
	f := strings.Fields(s[j+2:])
	if len(f) < 20 {
		return "", 0, 0, errors.New("stat unlesbar")
	}
	ppid, _ = strconv.Atoi(f[1])
	start, _ = strconv.ParseInt(f[19], 10, 64)
	return comm, ppid, start, nil
}

func bootTime() int64 {
	b, _ := os.ReadFile("/proc/stat")
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "btime "); ok {
			t, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return t
		}
	}
	return 0
}

// hstsClient verbindet sich für jeden Namen direkt mit addr:443.
func hstsClient(pool *x509.CertPool, addr netip.Addr) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	return &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, 443).String())
		},
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}
}

// vpnSetsErneuern bittet den VPN-Adapter nach dem Laden der Firewall, seine
// Peer-Sets sofort neu zu schreiben (Befund F-10: er schreibt sonst nur bei
// Änderung und prüft den Kernel einmal je Minute). Läuft er nicht oder kennt
// er die Operation noch nicht (Update), genügt diese Prüfung; deshalb
// zählt ein Fehler hier nicht.
var vpnSetsErneuern = func(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	lokalrpc.Aufruf(c, vpn.Socket, "sets.erneuern", nil, nil)
}
