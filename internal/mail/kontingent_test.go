package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func kontingentSicht() *Sicht {
	vorbei := time.Now().Add(-time.Hour).Unix()
	return &Sicht{Intern: "mail.example.org", Sammel: "sammelpostfach@mail.example.org",
		Domains: map[string]DomainSicht{"example.org": {Annahme: true, Catchall: true, DNSOK: true},
			"zu.test": {Annahme: true, DNSOK: true}},
		Aliase: map[string]AliasSicht{"einkauf@example.org": {}, "kai@example.org": {Postfach: true},
			"alt@example.org": {Gesperrt: true}, "test1@example.org": {Postfach: true, Sperre: vorbei}},
		Postfaecher: map[string]PostfachSicht{"sammelpostfach@mail.example.org": {ID: 1, Art: "sammel"},
			"kai@example.org": {ID: 2, Art: "alias"}, "test1@example.org": {ID: 3, Art: "test", Sperre: vorbei}},
		Port25: true}
}

func TestKontingentziel(t *testing.T) {
	v := kontingentSicht()
	for k, soll := range map[string]string{
		"einkauf@example.org":             "sammelpostfach@mail.example.org",
		"neu@example.org":                 "sammelpostfach@mail.example.org", // Catchall
		"KAI@Example.org":                 "kai@example.org",
		"postmaster@zu.test":              "sammelpostfach@mail.example.org",
		"sammelpostfach@mail.example.org": "sammelpostfach@mail.example.org",
		"alt@example.org":                 "", // gesperrt: wird verworfen
		"test1@example.org":               "", // abgelaufene Testadresse
		"neu@zu.test":                     "", // ohne Catchall unbekannt
		"x@extern.test":                   "",
		"kaputt":                          "",
	} {
		if got := v.Kontingentziel(k); got != soll {
			t.Errorf("%s: %q, erwartet %q", k, got, soll)
		}
	}
}

func TestKontingentEntscheiden(t *testing.T) {
	var fragen []string
	antwort, fehler := AntwortPostfachVoll, error(nil)
	k := &KontingentPruefung{Sicht: kontingentSicht, Frage: func(_ context.Context, login string, size int64) (string, error) {
		fragen = append(fragen, fmt.Sprintf("%s %d", login, size))
		return antwort, fehler
	}}
	anf := func(state, rcpt, size string) map[string]string {
		return map[string]string{"request": "smtpd_access_policy", "protocol_state": state, "recipient": rcpt, "size": size}
	}
	ctx := context.Background()
	if a := k.Entscheiden(ctx, anf("DATA", "einkauf@example.org", "1")); a != "DUNNO" || len(fragen) != 0 {
		t.Errorf("DATA: %q %v", a, fragen)
	}
	if a := k.Entscheiden(ctx, anf("RCPT", "x@extern.test", "1")); a != "DUNNO" || len(fragen) != 0 {
		t.Errorf("fremd: %q %v", a, fragen)
	}
	if a := k.Entscheiden(ctx, anf("RCPT", "einkauf@example.org", "123")); a != AntwortPostfachVoll || fragen[0] != "sammelpostfach@mail.example.org 123" {
		t.Errorf("voll: %q %v", a, fragen)
	}
	if a := k.Entscheiden(ctx, anf("RCPT", "kai@example.org", "")); a != AntwortPostfachVoll || fragen[1] != "kai@example.org 0" {
		t.Errorf("ohne SIZE: %q %v", a, fragen)
	}
	for _, x := range []struct {
		antwort string
		fehler  error
		soll    string
	}{
		{"DUNNO", nil, "DUNNO"}, {AntwortZuGross, nil, AntwortZuGross}, {"", nil, antwortNichtPruefbar},
		{"OK", nil, antwortNichtPruefbar}, {"REJECT x", nil, antwortNichtPruefbar}, {"", errors.New("weg"), antwortNichtPruefbar},
	} {
		antwort, fehler = x.antwort, x.fehler
		if a := k.Entscheiden(ctx, anf("RCPT", "kai@example.org", "5")); a != x.soll {
			t.Errorf("Dovecot %q/%v: %q", x.antwort, x.fehler, a)
		}
	}
	k.Sicht = func() *Sicht { return nil }
	if a := k.Entscheiden(ctx, anf("RCPT", "kai@example.org", "5")); a != antwortNichtPruefbar {
		t.Errorf("ohne Sicht: %q", a)
	}
}

func TestLesePolicy(t *testing.T) {
	lies := func(s string) (map[string]string, error) {
		return LesePolicy(bufio.NewReaderSize(strings.NewReader(s), policyMaxZeile))
	}
	if a, err := lies("request=smtpd_access_policy\nrecipient=a=b@example.org\n\n"); err != nil || a["recipient"] != "a=b@example.org" {
		t.Errorf("gültig: %v %v", a, err)
	}
	var viele strings.Builder
	for i := 0; i <= policyMaxAttribut; i++ {
		fmt.Fprintf(&viele, "x%d=1\n", i)
	}
	for _, s := range []string{"\n", "a=1\na=2\n\n", "ohne\n\n", "=x\n\n", "a=" + strings.Repeat("x", 3000) + "\n\n", "a=1\n", viele.String() + "\n"} {
		if _, err := lies(s); err == nil {
			t.Errorf("%.40q angenommen", s)
		}
	}
}

func TestKontingentSockets(t *testing.T) {
	dir, err := os.MkdirTemp("", "kp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Dovecot-Ersatz: prüft die Anfrage und meldet ein volles Postfach.
	dl, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "qs"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	gesehen := make(chan map[string]string, 4)
	go func() {
		for {
			c, err := dl.Accept()
			if err != nil {
				return
			}
			a, _ := LesePolicy(bufio.NewReader(c))
			gesehen <- a
			fmt.Fprintf(c, "action=%s\n\n", AntwortPostfachVoll)
			c.Close()
		}
	}()
	defer dl.Close()

	pl, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "pol"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	k := &KontingentPruefung{Sicht: kontingentSicht, Frage: DovecotKontingent(filepath.Join(dir, "qs"))}
	go k.Bedienen(ctx, pl)

	c, err := net.Dial("unix", filepath.Join(dir, "pol"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	// Zwei Anfragen über dieselbe Verbindung, wie Postfix sie stellt.
	for i, x := range []struct{ rcpt, soll string }{{"einkauf@example.org", AntwortPostfachVoll}, {"x@extern.test", "DUNNO"}} {
		fmt.Fprintf(c, "request=smtpd_access_policy\nprotocol_state=RCPT\nrecipient=%s\nsize=4096\n\n", x.rcpt)
		a, err := LesePolicy(r)
		if err != nil || a["action"] != x.soll {
			t.Fatalf("Anfrage %d: %v %v", i, a, err)
		}
	}
	if a := <-gesehen; a["recipient"] != "sammelpostfach@mail.example.org" || a["size"] != "4096" || a["protocol_state"] != "RCPT" {
		t.Errorf("an Dovecot: %v", a)
	}
	if _, err := DovecotKontingent(filepath.Join(dir, "qs"))(ctx, "a\nb@example.org", 1); err == nil {
		t.Error("Zeilenumbruch im Anmeldenamen weitergegeben")
	}
}
