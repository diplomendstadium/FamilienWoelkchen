package integritaet

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func schreibe(t *testing.T, wurzel, pfad, inhalt string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(wurzel, pfad)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(inhalt), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

// testWurzel baut ein kleines System: ein Paket mit /usr/bin/passwd (SUID),
// root als einziges UID-0-Konto, ein SSH-Schlüssel, ein offener Port 443.
func testWurzel(t *testing.T) string {
	w := t.TempDir()
	schreibe(t, w, "/var/lib/dpkg/info/passwd.list", "/.\n/usr\n/usr/bin\n/usr/bin/passwd\n/etc/cron.d/paket\n", 0o644)
	schreibe(t, w, "/usr/bin/passwd", "programm", os.ModeSetuid|0o755)
	schreibe(t, w, "/etc/passwd", "root:x:0:0:root:/root:/bin/bash\nfw-admin:x:990:990::/nonexistent:/usr/sbin/nologin\n", 0o644)
	schreibe(t, w, "/root/.ssh/authorized_keys", "ssh-ed25519 AAAA betreiber\n", 0o600)
	schreibe(t, w, "/etc/systemd/system/familienwoelkchen-broker.service", "[Service]\n", 0o644)
	schreibe(t, w, "/etc/cron.d/paket", "# aus dem Paket\n", 0o644)
	schreibe(t, w, "/proc/net/tcp", "  sl  local_address rem_address   st\n   0: 00000000:01BB 00000000:0000 0A\n   1: 0100007F:0CEA 00000000:0000 0A\n", 0o644)
	schreibe(t, w, "/proc/net/tcp6", "  sl  local_address\n", 0o644)
	schreibe(t, w, "/proc/sys/kernel/tainted", "0\n", 0o644)
	return w
}

func pruefer(w string, dpkg string) *Pruefer {
	return &Pruefer{Wurzel: w, Dpkg: func(context.Context) ([]byte, error) { return []byte(dpkg), nil }}
}

func arten(e Ergebnis) string {
	var s []string
	for _, b := range e.Befunde {
		s = append(s, b.Art+"/"+b.Bereich+":"+b.Pfad)
	}
	return strings.Join(s, " ")
}

func TestSauberesSystemUndAusgangslage(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	e, err := pruefer(w, "").Pruefen(ctx, jetzt)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Neu || len(e.Befunde) != 0 {
		t.Fatalf("erste Prüfung: neu=%v, %s", e.Neu, arten(e))
	}
	e, _ = pruefer(w, "").Pruefen(ctx, jetzt.Add(time.Hour))
	if e.Neu || len(e.Befunde) != 0 {
		t.Fatalf("zweite Prüfung: %s", arten(e))
	}
	if b, err := LeseBasis(filepath.Join(w, BasisDatei)); err != nil || len(b.Ports) != 1 || b.Ports[0] != "tcp/443" {
		t.Fatalf("Ausgangslage %+v %v (Loopback-Port darf nicht zählen)", b.Ports, err)
	}
}

func TestBefunde(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	if _, err := pruefer(w, "").Pruefen(ctx, jetzt); err != nil {
		t.Fatal(err)
	}
	// Angreifer: Hintertür-SUID, zweites Root-Konto, fremder Schlüssel,
	// neuer Dienst, Preload, neuer Port, veränderte Programmdatei.
	schreibe(t, w, "/var/tmp/.x/sh", "hintertuer", os.ModeSetuid|0o755)
	schreibe(t, w, "/etc/passwd", "root:x:0:0:root:/root:/bin/bash\nfw-admin:x:990:990::/nonexistent:/usr/sbin/nologin\ntoor:x:0:0::/root:/bin/bash\n", 0o644)
	schreibe(t, w, "/root/.ssh/authorized_keys", "ssh-ed25519 AAAA betreiber\nssh-ed25519 BBBB fremd\n", 0o600)
	schreibe(t, w, "/etc/systemd/system/update-helper.service", "[Service]\nExecStart=/tmp/x\n", 0o644)
	schreibe(t, w, "/etc/ld.so.preload", "/lib/x.so\n", 0o644)
	schreibe(t, w, "/proc/net/tcp", "  sl  local_address rem_address   st\n   0: 00000000:01BB 00000000:0000 0A\n   1: 00000000:115C 00000000:0000 0A\n", 0o644)
	schreibe(t, w, "/proc/sys/kernel/tainted", "4096\n", 0o644)
	dpkg := "??5??????   /usr/bin/passwd\n??5?????? c /etc/cron.d/paket\nmissing     /usr/share/doc/x\n"
	e, err := pruefer(w, dpkg).Pruefen(ctx, jetzt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	s := arten(e)
	for _, want := range []string{"SUID/:/var/tmp/.x/sh", "UID0/:toor", "AENDERUNG/ssh:/root/.ssh/authorized_keys",
		"AENDERUNG/autostart:/etc/systemd/system/update-helper.service", "PRELOAD/:/etc/ld.so.preload",
		"AENDERUNG/ports:tcp/4444", "AENDERUNG/konten:toor", "PAKETDATEI/:/usr/bin/passwd", "KERNEL/:"} {
		if !strings.Contains(s, want) {
			t.Errorf("Befund %q fehlt in %s", want, s)
		}
	}
	for _, nicht := range []string{"SUID/:/usr/bin/passwd", "PAKETDATEI/:/etc/cron.d/paket", "/usr/share/doc/x"} {
		if strings.Contains(s, nicht) {
			t.Errorf("Fehlalarm %q in %s", nicht, s)
		}
	}
	// Änderungen werden genau einmal gemeldet; feste Regeln bleiben.
	e, _ = pruefer(w, "").Pruefen(ctx, jetzt.Add(2*time.Hour))
	if s := arten(e); strings.Contains(s, "AENDERUNG") || !strings.Contains(s, "UID0/:toor") {
		t.Errorf("dritte Prüfung: %s", s)
	}
	if a := e.Arten(); len(a[UID0]) != 1 {
		t.Errorf("Arten %v", a)
	}
}

func TestPaketupdateKeineAenderung(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	pruefer(w, "").Pruefen(ctx, jetzt)
	// Ein Debian-Update ändert eine Paketdatei; dpkg kennt den neuen Inhalt.
	schreibe(t, w, "/etc/cron.d/paket", "# neue Paketfassung\n", 0o644)
	e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(time.Hour))
	if len(e.Befunde) != 0 {
		t.Errorf("Paketupdate gemeldet: %s", arten(e))
	}
	// Von Hand veränderte Konfigurationsdatei eines Pakets wird gemeldet.
	schreibe(t, w, "/etc/cron.d/paket", "* * * * * root /tmp/x\n", 0o644)
	e, _ = pruefer(w, "??5?????? c /etc/cron.d/paket\n").Pruefen(ctx, jetzt.Add(2*time.Hour))
	if s := arten(e); s != "AENDERUNG/autostart:/etc/cron.d/paket" {
		t.Errorf("veränderte Paketkonfiguration: %s", s)
	}
}

func TestNeueBasisUebernimmtInstallation(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	pruefer(w, "").Pruefen(ctx, jetzt)
	// Ein FamilienWölkchen-Update schreibt eine neue Unit und legt danach
	// die Ausgangslage neu an: keine Meldung.
	schreibe(t, w, "/etc/systemd/system/familienwoelkchen-podcast.service", "[Service]\n", 0o644)
	if err := pruefer(w, "").NeueBasis(jetzt); err != nil {
		t.Fatal(err)
	}
	if e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(time.Hour)); len(e.Befunde) != 0 {
		t.Errorf("nach neuer Ausgangslage: %s", arten(e))
	}
}

func TestFreigabeUndProzesse(t *testing.T) {
	w := testWurzel(t)
	p := pruefer(w, "")
	p.Freigabe = func(context.Context) ([]string, error) { return []string{"bin/familienwoelkchen"}, nil }
	os.MkdirAll(filepath.Join(w, "/proc/4711"), 0o755)
	os.Symlink("/dev/shm/.miner (deleted)", filepath.Join(w, "/proc/4711/exe"))
	os.MkdirAll(filepath.Join(w, "/proc/1"), 0o755)
	os.Symlink("/usr/lib/systemd/systemd", filepath.Join(w, "/proc/1/exe"))
	schreibe(t, w, "/usr/sbin/qemu-ga", "agent", 0o755)
	e, err := p.Pruefen(context.Background(), time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	s := arten(e)
	for _, want := range []string{"FREIGABE/:bin/familienwoelkchen", "PROZESS/:/dev/shm/.miner", "GASTAGENT/:/usr/sbin/qemu-ga"} {
		if !strings.Contains(s, want) {
			t.Errorf("Befund %q fehlt in %s", want, s)
		}
	}
	if strings.Contains(s, "systemd") {
		t.Errorf("Fehlalarm: %s", s)
	}
}

func TestUnitsAngleichen(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	// Ohne Ausgangslage: nichts zu tun.
	if err := pruefer(w, "").UnitsAngleichen("x.socket"); err != nil {
		t.Fatal(err)
	}
	pruefer(w, "").Pruefen(ctx, jetzt)
	// Ein Auftrag aktiviert eine Komponente; gleichzeitig taucht ein fremder
	// Autostart-Eintrag auf. Nur der eigene wird übernommen.
	os.MkdirAll(filepath.Join(w, "/etc/systemd/system/sockets.target.wants"), 0o755)
	os.Symlink("/etc/systemd/system/familienwoelkchen-lernen.socket", filepath.Join(w, "/etc/systemd/system/sockets.target.wants/familienwoelkchen-lernen.socket"))
	schreibe(t, w, "/etc/cron.d/fremd", "* * * * * root /tmp/x\n", 0o644)
	if err := pruefer(w, "").UnitsAngleichen("familienwoelkchen-lernen.socket", "familienwoelkchen-lernen.service"); err != nil {
		t.Fatal(err)
	}
	e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(time.Hour))
	if s := arten(e); strings.Contains(s, "lernen") || !strings.Contains(s, "cron.d/fremd") {
		t.Errorf("Befunde nach Angleichen: %s", s)
	}
	// Abwahl: Eintrag verschwindet, keine Meldung.
	os.Remove(filepath.Join(w, "/etc/systemd/system/sockets.target.wants/familienwoelkchen-lernen.socket"))
	if err := pruefer(w, "").UnitsAngleichen("familienwoelkchen-lernen.socket"); err != nil {
		t.Fatal(err)
	}
	if e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(2*time.Hour)); strings.Contains(arten(e), "lernen") {
		t.Errorf("nach Abwahl: %s", arten(e))
	}
}

// Feste Ports einer Komponente: XMPP-Wahl und Föderationsschalter melden
// nichts, ein fremder neuer Port weiterhin.
func TestPortsAngleichen(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	jetzt := time.Unix(1_800_000_000, 0)
	alle := []int{5222, 5223, 5269}
	if err := pruefer(w, "").PortsAngleichen(alle, alle); err != nil {
		t.Fatal(err)
	}
	pruefer(w, "").Pruefen(ctx, jetzt)
	tcp := func(ports ...int) {
		z := "  sl  local_address rem_address   st\n   0: 00000000:01BB 00000000:0000 0A\n"
		for i, p := range ports {
			z += fmt.Sprintf("   %d: 00000000:%04X 00000000:0000 0A\n", i+1, p)
		}
		schreibe(t, w, "/proc/net/tcp", z, 0o644)
	}
	// Wahl mit Föderation; zugleich lauscht ein fremder Port.
	tcp(5222, 5223, 5269, 4444)
	if err := pruefer(w, "").PortsAngleichen(alle, alle); err != nil {
		t.Fatal(err)
	}
	e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(time.Hour))
	if s := arten(e); strings.Contains(s, "tcp/52") || !strings.Contains(s, "tcp/4444") {
		t.Errorf("nach Wahl: %s", s)
	}
	// Föderation aus, tägliche Prüfung, wieder an: keine Meldung.
	tcp(5222, 5223, 4444)
	pruefer(w, "").PortsAngleichen(alle, []int{5222, 5223})
	pruefer(w, "").Pruefen(ctx, jetzt.Add(2*time.Hour))
	tcp(5222, 5223, 5269, 4444)
	pruefer(w, "").PortsAngleichen(alle, alle)
	if e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(3*time.Hour)); strings.Contains(arten(e), "tcp/") {
		t.Errorf("nach Föderation an: %s", arten(e))
	}
	// Ohne Angleichen bleibt ein neuer Port eine Meldung.
	pruefer(w, "").PortsAngleichen(alle, nil)
	if e, _ := pruefer(w, "").Pruefen(ctx, jetzt.Add(4*time.Hour)); !strings.Contains(arten(e), "tcp/5222") {
		t.Errorf("Port ohne Angleichen nicht gemeldet: %s", arten(e))
	}
}

func TestEigeneAktivierung(t *testing.T) {
	for rel, ziel := range map[string]string{
		"/etc/systemd/system/multi-user.target.wants/familienwoelkchen-toronion.service":         "/etc/systemd/system/familienwoelkchen-toronion.service",
		"/etc/systemd/system/multi-user.target.wants/familienwoelkchen-verwaltung@admin.service": "/etc/systemd/system/familienwoelkchen-verwaltung@.service",
	} {
		if !eigeneAktivierung(rel, ziel) {
			t.Errorf("%s nicht als eigene Aktivierung erkannt", rel)
		}
	}
	for rel, ziel := range map[string]string{
		"/etc/systemd/system/multi-user.target.wants/familienwoelkchen-tor.service": "/dev/null",
		"/etc/systemd/system/multi-user.target.wants/familienwoelkchen-x.service":   "/tmp/x.service",
		"/etc/systemd/system/multi-user.target.wants/fremd.service":                 "/etc/systemd/system/fremd.service",
		"/etc/systemd/system/familienwoelkchen-tor.service":                         "/etc/systemd/system/familienwoelkchen-tor.service",
		"/etc/systemd/system/multi-user.target.wants/familienwoelkchen-a.service":   "/etc/systemd/system/familienwoelkchen-b.service",
	} {
		if eigeneAktivierung(rel, ziel) {
			t.Errorf("%s -> %s fälschlich übergangen", rel, ziel)
		}
	}
}

// Audit v2.3, M-9: Gruppen, Passwortprüfwerte und Entfernungen.
func TestKontozeilen(t *testing.T) {
	w := testWurzel(t)
	ctx := context.Background()
	pw := "root:x:0:0:root:/root:/bin/bash\nfw-admin:x:990:990::/nonexistent:/usr/sbin/nologin\n"
	schreibe(t, w, "/etc/group", "root:x:0:\nsudo:x:27:\nfw-admin:x:990:\n", 0o644)
	schreibe(t, w, "/etc/gshadow", "root:*::\nsudo:*::\nfw-admin:!::\n", 0o640)
	schreibe(t, w, "/etc/shadow", "root:$y$geheim:20000::::::\nfw-admin:!:20000::::::\n", 0o640)
	jetzt := time.Unix(1_800_000_000, 0)
	pruefe := func() string {
		t.Helper()
		e, err := pruefer(w, "").Pruefen(ctx, jetzt)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, b := range e.Befunde {
			s = append(s, b.Pfad+"="+b.Text)
		}
		return strings.Join(s, "; ")
	}
	if s := pruefe(); s != "" {
		t.Fatal(s)
	}
	if b, _ := os.ReadFile(filepath.Join(w, BasisDatei)); strings.Contains(string(b), "geheim") {
		t.Fatal("Passwortprüfwert in der Ausgangslage")
	}
	schreibe(t, w, "/etc/group", "root:x:0:\nsudo:x:27:fw-admin\nfw-admin:x:990:\nneu:x:991:\n", 0o644)
	schreibe(t, w, "/etc/shadow", "root:$y$anders:20001::::::\nfw-admin:!:20000::::::\n", 0o640)
	if s := pruefe(); s != "neu=Gruppe neu; root=Passwort oder Kontosperre geändert; sudo=Gruppe geändert" {
		t.Error(s)
	}
	if s := pruefe(); s != "" {
		t.Error("zweimal gemeldet:", s)
	}
	schreibe(t, w, "/etc/passwd", "root:x:0:0:root:/root:/bin/bash\n", 0o644)
	schreibe(t, w, "/etc/group", "root:x:0:\nsudo:x:27:\n", 0o644)
	if s := pruefe(); s != "fw-admin=Konto entfernt; neu=Gruppe entfernt; sudo=Gruppe geändert" {
		t.Error(s)
	}
	// Eigene Änderungen gelten sofort, eine fremde davor bleibt sichtbar.
	schreibe(t, w, "/etc/group", "root:x:0:labor\nsudo:x:27:\n", 0o644)
	p := pruefer(w, "")
	vorher := p.Kontozeilen()
	schreibe(t, w, "/etc/passwd", pw, 0o644)
	schreibe(t, w, "/etc/group", "root:x:0:labor\nsudo:x:27:\nfw-admin:x:990:\n", 0o644)
	if err := p.KontenAngleichen(vorher); err != nil {
		t.Fatal(err)
	}
	if s := pruefe(); s != "root=Gruppe geändert" {
		t.Error(s)
	}
	// Eine zweite Zeile mit gleichem Namen fällt auf.
	schreibe(t, w, "/etc/passwd", pw+"fw-admin:x:0:0::/root:/bin/bash\n", 0o644)
	if s := pruefe(); !strings.Contains(s, "fw-admin=Konto geändert") {
		t.Error(s)
	}
	// Ausgangslage vor v2.4: keine Meldungsflut.
	b, _ := LeseBasis(filepath.Join(w, BasisDatei))
	b.Kontozeilen = nil
	p.schreibeBasis(b)
	if s := pruefe(); strings.Contains(s, "geändert") {
		t.Error(s)
	}
}
