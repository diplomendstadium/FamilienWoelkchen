package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func umzugTest(t *testing.T) *[]string {
	t.Helper()
	var l []string
	p, s, w, z, g, pause := sicherung.UmzugPfad, umzugSystemctl, umzugWarteschlange, umzugZustellen, umzugGewaehlt, umzugPause
	t.Cleanup(func() {
		sicherung.UmzugPfad, umzugSystemctl, umzugWarteschlange, umzugZustellen, umzugGewaehlt, umzugPause = p, s, w, z, g, pause
	})
	sicherung.UmzugPfad = filepath.Join(t.TempDir(), "umzug.json")
	umzugPause = time.Millisecond
	umzugZustellen = func(context.Context) { l = append(l, "zustellen") }
	umzugSystemctl = func(_ context.Context, args ...string) error {
		z := strings.Join(args, " ")
		if _, offen := sicherung.LeseUmzug(); offen {
			z += " (gesperrt)"
		}
		l = append(l, z)
		return nil
	}
	umzugGewaehlt = func() []string { return []string{"postfix.service", "dovecot.service", "x.socket", "x.service"} }
	return &l
}

// Erst zustellen, dann Postfix stoppen, dann sperren, dann alles übrige; kommt
// zwischendurch noch eine Mail an, wird auch sie zugestellt.
func TestUmzugAnhaltenUndFreigeben(t *testing.T) {
	l := umzugTest(t)
	unterwegs := []int{1, 0, 1, 0, 0}
	umzugWarteschlange = func() (int, int, error) {
		n := unterwegs[0]
		unterwegs = unterwegs[1:]
		return n, 2, nil
	}
	ctx := context.Background()
	if err := umzugBeginnen(ctx); err != nil {
		t.Fatal(err)
	}
	soll := []string{"zustellen", "stop postfix.service", "start postfix.service", "zustellen", "stop postfix.service",
		"stop postfix.service (gesperrt)", "stop dovecot.service (gesperrt)", "stop x.socket (gesperrt)", "stop x.service (gesperrt)",
		"reset-failed postfix.service dovecot.service x.socket x.service (gesperrt)"}
	if !slices.Equal(*l, soll) {
		t.Fatalf("%q", *l)
	}
	st, offen := sicherung.LeseUmzug()
	if !offen || st.Warteschlange != 2 || st.Fertig || !sicherung.UmzugHaelt("dovecot.service") || sicherung.UmzugHaelt("ssh.service") {
		t.Fatalf("%+v %v", st, offen)
	}
	*l = nil
	if err := umzugFreigeben(ctx); err != nil {
		t.Fatal(err)
	}
	if soll := []string{"start x.service", "start x.socket", "start dovecot.service", "start postfix.service"}; !slices.Equal(*l, soll) {
		t.Fatalf("%q", *l)
	}
	if umzugOffen() || sicherung.UmzugHaelt("dovecot.service") {
		t.Fatal("Umzug noch offen")
	}
}

// Ein ausgelieferter Umzug bleibt nach einem Neustart angehalten, ein
// abgebrochener nicht.
func TestSperrenAufhebenUmzug(t *testing.T) {
	l := umzugTest(t)
	umzugWarteschlange = func() (int, int, error) { return 0, 0, nil }
	ctx := context.Background()
	sperre := filepath.Join(t.TempDir(), "sperre.json")
	for _, fertig := range []bool{true, false} {
		*l = nil
		if err := sicherung.SchreibeUmzug(sicherung.UmzugStand{Fertig: fertig}); err != nil {
			t.Fatal(err)
		}
		if err := schreibeSperre(sperre, sicherung.VollSperreDaten{Umzug: true}); err != nil {
			t.Fatal(err)
		}
		if war, err := sperrenAufheben(ctx, sperre); !war || err != nil {
			t.Fatal(war, err)
		}
		if umzugOffen() != fertig || (len(*l) == 0) != fertig {
			t.Errorf("fertig=%v: offen %v, %q", fertig, umzugOffen(), *l)
		}
		if war, _ := sperrenAufheben(ctx, sperre); war {
			t.Error("Vermerk blieb liegen")
		}
	}
	// Stromausfall, bevor der Vermerk auf der Platte lag (gefunden im Labor).
	*l = nil
	if err := sicherung.SchreibeUmzug(sicherung.UmzugStand{}); err != nil {
		t.Fatal(err)
	}
	if war, err := verwaisteSperren(ctx, sperre, true); !war || err != nil || umzugOffen() || len(*l) == 0 {
		t.Errorf("verwaister Umzug: %v %v, offen %v, %q", war, err, umzugOffen(), *l)
	}
}

type stromStub struct {
	sicherung.StromAdapter
	gross string
}

func (s stromStub) Gross(d string) bool { return strings.Contains(s.gross, d) }

func TestRestorePlatz(t *testing.T) {
	const gb = 1_000_000_000
	alt, host := restoreBereiche, restoreHostFrei
	t.Cleanup(func() { restoreBereiche, restoreHostFrei = alt, host })
	hostFrei := int64(30 * gb)
	restoreHostFrei = func() (int64, error) { return hostFrei, nil }
	setze := func(name string, frei, gesamt uint64) {
		b := alt[name]
		b.frei = func() (uint64, uint64, error) { return frei, gesamt, nil }
		m := map[string]restoreBereich{}
		for k, v := range restoreBereiche {
			m[k] = v
		}
		m[name] = b
		restoreBereiche = m
	}
	ad := map[string]sicherung.Adapter{"nextcloud": stromStub{gross: "dateien.tar datenbank.sql"}, "etherpad": stromStub{gross: "etherpad.db"}, "mail": stromStub{gross: "postfaecher.tar"}}
	m := func(name string, dateien map[string]int64) sicherung.Manifest {
		k := sicherung.Komponente{Name: name}
		for n, g := range dateien {
			k.Dateien = append(k.Dateien, sicherung.DateiEintrag{Name: n, Groesse: g})
		}
		return sicherung.Manifest{Komponenten: []sicherung.Komponente{k}}
	}
	nc := m("nextcloud", map[string]int64{"dateien.tar": 5 * gb, "datenbank.sql": gb / 10})

	// Kleinerer Bereich als auf dem alten Server, aber groß genug.
	setze("nextcloud", 6*gb, 7*gb)
	if l, err := restorePlatz(nc, ad); err != nil || len(l) != 0 {
		t.Errorf("kleinerer Bereich: %v %v", l, err)
	}
	// Zu klein: wird vergrößert, in ganzen GB und so, dass es danach reicht.
	setze("nextcloud", 4*gb, 5*gb)
	l, err := restorePlatz(nc, ad)
	if err != nil || len(l) != 1 || l[0].um != 2*gb {
		t.Errorf("zu klein: %v %v", l, err)
	}
	// Groß genug, aber belegt: nicht ungefragt verdoppeln.
	setze("nextcloud", 2*gb, 20*gb)
	if _, err := restorePlatz(nc, ad); err == nil || !strings.Contains(err.Error(), "liegen schon Daten") {
		t.Errorf("belegt: %v", err)
	}
	// Festplatte zu klein für die Vergrößerung.
	setze("nextcloud", 4*gb, 5*gb)
	hostFrei = 5 * gb
	if _, err := restorePlatz(nc, ad); err == nil || !strings.Contains(err.Error(), "Festplatte") {
		t.Errorf("Festplatte: %v", err)
	}
	hostFrei = 30 * gb
	setze("etherpad", 450_000_000, 480_000_000)
	if l, err := restorePlatz(m("etherpad", map[string]int64{"etherpad.db": 700_000_000}), ad); err != nil || len(l) != 1 || l[0].um != gb {
		t.Errorf("Etherpad: %v %v", l, err)
	}
	// Postfächer liegen direkt auf der Festplatte.
	if _, err := restorePlatz(m("mail", map[string]int64{"postfaecher.tar": 29 * gb}), ad); err == nil {
		t.Error("Postfächer passen nicht, trotzdem angenommen")
	}
	if _, err := restorePlatz(m("mail", map[string]int64{"postfaecher.tar": -1}), ad); !errors.Is(err, sicherung.ErrGroesse) {
		t.Errorf("negative Größe: %v", err)
	}
}

func TestRestorePasst(t *testing.T) {
	alt := restoreKomponenten
	t.Cleanup(func() { restoreKomponenten = alt })
	da := false
	restoreKomponenten = map[string]restoreKomponente{"xmpp": {"XMPP", func() bool { return da }}}
	st := &install.State{Inputs: install.StoredInputs{Domain: "familie.test"}}
	m := sicherung.Manifest{Domain: "familie.test", Komponenten: []sicherung.Komponente{{Name: "betrieb"}, {Name: "xmpp"}}}
	if err := restorePasst(m, st); err == nil || !strings.Contains(err.Error(), "XMPP") {
		t.Errorf("fehlende Komponente: %v", err)
	}
	da = true
	if err := restorePasst(m, st); err != nil {
		t.Error(err)
	}
	m.Domain = "andere.test"
	if err := restorePasst(m, st); err == nil || !strings.Contains(err.Error(), "--domain andere.test") {
		t.Errorf("andere Domain: %v", err)
	}
	m.Domain, m.Wahl = "familie.test", "tor,xmpp"
	if err := restorePasst(m, st); err == nil || !strings.Contains(err.Error(), "Tor-Modus") {
		t.Errorf("Tor-Modus fehlt: %v", err)
	}
	if wahlHat("torfreigaben", "tor") {
		t.Error("torfreigaben gilt als tor")
	}
}
