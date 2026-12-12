package mail

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/miekg/dns"
)

var (
	testSchluesselEinmal sync.Once
	testSchluessel       string
)

// testStore öffnet einen Bestand mit fester Zeit und einem einmal erzeugten
// DKIM-Schlüssel (RSA-Erzeugung ist langsam).
func testStore(t *testing.T) *Store {
	t.Helper()
	testSchluesselEinmal.Do(func() {
		k, err := neuerDKIMSchluessel()
		if err != nil {
			t.Fatal(err)
		}
		testSchluessel = k
	})
	alt := neuerDKIMSchluessel
	neuerDKIMSchluessel = func() (string, error) { return testSchluessel, nil }
	t.Cleanup(func() { neuerDKIMSchluessel = alt })
	s, err := OeffneStore(filepath.Join(t.TempDir(), "mail.db"), "example.org")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Close() })
	s.Now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	if err := s.Einrichten(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAdresspolitik(t *testing.T) {
	for _, c := range []struct{ ein, aus string }{
		{"Example.ORG", "example.org"}, {"bücher.example.", "xn--bcher-kva.example"}, {" a.b ", "a.b"},
	} {
		if got, err := NormDomain(c.ein); err != nil || got != c.aus {
			t.Errorf("NormDomain(%q) = %q, %v", c.ein, got, err)
		}
	}
	for _, s := range []string{"", "localhost", "a..b", "_dmarc.example.org", "-a.example", "a b.example"} {
		if _, err := NormDomain(s); err == nil {
			t.Errorf("NormDomain(%q) angenommen", s)
		}
	}
	for _, c := range []struct{ ein, aus string }{{"Anna", "anna"}, {"a.b+c", "a.b+c"}, {"x_y-z", "x_y-z"}} {
		if got, err := NormLokalteilManuell(c.ein); err != nil || got != c.aus {
			t.Errorf("NormLokalteilManuell(%q) = %q, %v", c.ein, got, err)
		}
	}
	for _, s := range []string{"", ".a", "a.", "a..b", "a b", "ä", strings.Repeat("a", 65), "a/b"} {
		if _, err := NormLokalteilManuell(s); err == nil {
			t.Errorf("NormLokalteilManuell(%q) angenommen", s)
		}
	}
	// Über SMTP sind weitere atext-Zeichen gültig, Unicode nie.
	if _, err := NormLokalteil("a/b"); err != nil {
		t.Error(err)
	}
	if _, err := NormLokalteil("jörg"); err == nil {
		t.Error("Unicode-Lokalteil angenommen")
	}
}

func TestBestand(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	// Einrichten ist wiederholbar.
	if err := s.Einrichten(ctx); err != nil {
		t.Fatal(err)
	}
	ds, _ := s.Domains(ctx)
	if len(ds) != 1 || !ds[0].Primaer || !ds[0].Verifiziert || ds[0].Name != "example.org" {
		t.Fatalf("Hauptdomain: %+v", ds)
	}
	sammel, err := s.Sammel(ctx)
	if err != nil || sammel.Login != "sammelpostfach@mail.example.org" || sammel.Pruefwert != "" || sammel.Kontingent != StandardKontingent {
		t.Fatalf("Sammelpostfach: %+v %v", sammel, err)
	}
	if _, err := s.DomainAnlegen(ctx, "mail.example.org"); err == nil {
		t.Error("interne Domain angelegt")
	}
	w, err := s.DomainAnlegen(ctx, "Weitere.Example")
	if err != nil || w.Verifiziert || w.Name != "weitere.example" || len(w.Token) != 32 {
		t.Fatalf("weitere Domain: %+v %v", w, err)
	}
	if _, err := s.DomainAnlegen(ctx, "weitere.example"); !errors.Is(err, ErrDomainVorhanden) {
		t.Errorf("doppelt: %v", err)
	}

	if _, err := s.AliasAnlegen(ctx, ds[0].ID, "postmaster", "manuell"); !errors.Is(err, ErrReserviert) {
		t.Errorf("reserviert: %v", err)
	}
	a, err := s.AliasAnlegen(ctx, ds[0].ID, "anna", "manuell")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AliasAnlegen(ctx, ds[0].ID, "anna", "manuell"); !errors.Is(err, ErrAliasVorhanden) {
		t.Errorf("doppelt: %v", err)
	}
	b, _ := s.AliasAnlegen(ctx, ds[0].ID, "bob", "catchall")
	s.DB.Exec(`UPDATE alias SET received_count = 1, last_incoming = 5 WHERE id = ?`, b.ID)
	if err := s.AliasLoeschen(ctx, b.ID); err == nil {
		t.Error("benutzter Alias gelöscht")
	}
	as, _ := s.Aliase(ctx, ds[0].ID)
	if len(as) != 2 || as[0].Lokalteil != "bob" {
		t.Errorf("Reihenfolge nach letzter Mail: %+v", as)
	}

	p, err := s.PostfachAnlegen(ctx, a.ID, "{ARGON2ID}x", 50_000_000, 10)
	if err != nil || p.Login != "anna@example.org" || p.Version != 1 || p.AliasID != a.ID {
		t.Fatalf("Postfach: %+v %v", p, err)
	}
	if _, err := s.PostfachAnlegen(ctx, a.ID, "x", 1, 1); err == nil {
		t.Error("zweites Postfach für denselben Alias")
	}
	if err := s.AliasLoeschen(ctx, a.ID); err == nil {
		t.Error("Alias mit Postfach gelöscht")
	}
	if err := s.DomainEntfernen(ctx, ds[0].ID); err == nil {
		t.Error("Hauptdomain entfernt")
	}
	if err := s.ZugangSetzen(ctx, p.ID, "{ARGON2ID}y"); err != nil {
		t.Fatal(err)
	}
	p2, _ := s.PostfachNach(ctx, p.ID)
	if p2.Version != 2 || p2.Pruefwert != "{ARGON2ID}y" {
		t.Errorf("Zugang: %+v", p2)
	}
	// Entfernen gibt den Alias frei; die ID wird nie wiederverwendet.
	if err := s.PostfachEntfernen(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if a2, _ := s.AliasNach(ctx, a.ID); a2.PostfachID != 0 {
		t.Errorf("Alias hängt noch am Postfach: %+v", a2)
	}
	s.Einrichten(ctx)
	p3, err := s.PostfachAnlegen(ctx, a.ID, "z", 50_000_000, 10)
	if err != nil || p3.ID != p.ID+1 {
		t.Errorf("ID wiederverwendet: %d nach %d (%v)", p3.ID, p.ID, err)
	}
	if err := s.PostfachEntfernen(ctx, sammel.ID); err == nil {
		t.Error("Sammelpostfach entfernt")
	}

	if err := s.StandardabsenderSetzen(ctx, a.ID); err == nil {
		t.Error("Alias mit Postfach als Standardabsender")
	}
	if err := s.StandardabsenderSetzen(ctx, b.ID); err != nil {
		t.Error(err)
	}
}

func TestAliasGrenze(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	tx, _ := s.DB.Begin()
	for i := range MaxAliaseJeDomain {
		tx.Exec(`INSERT INTO alias (domain_id, localpart, origin, created_at) VALUES (1, ?, 'manuell', 0)`, "a"+strconv.Itoa(i))
	}
	tx.Commit()
	if _, err := s.AliasAnlegen(ctx, 1, "neu", "manuell"); !errors.Is(err, ErrAliasGrenze) {
		t.Errorf("Grenze: %v", err)
	}
}

func TestTabellen(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	haupt, _ := s.DomainName(ctx, "example.org")
	w, _ := s.DomainAnlegen(ctx, "weitere.example")
	frei, _ := s.AliasAnlegen(ctx, haupt.ID, "frei", "manuell")
	_ = frei
	zu, _ := s.AliasAnlegen(ctx, haupt.ID, "zu", "catchall")
	s.AliasSperren(ctx, zu.ID, true)
	eigen, _ := s.AliasAnlegen(ctx, haupt.ID, "eigen", "manuell")
	s.PostfachAnlegen(ctx, eigen.ID, "x", 50_000_000, 1)
	s.AliasAnlegen(ctx, w.ID, "w", "manuell")

	v, err := s.SichtLaden(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sammel := "sammelpostfach@mail.example.org"
	pruefe := func(name string, f func(string) Antwort, k string, soll Antwort) {
		t.Helper()
		if got := f(k); got != soll {
			t.Errorf("%s(%q) = %+v, soll %+v", name, k, got, soll)
		}
	}
	nf := NichtGefunden()

	// Unverifizierte Domains sind keine Empfängerdomains (kein offenes Relay).
	pruefe("Domain", v.Domain, "example.org", Gefunden("example.org"))
	pruefe("Domain", v.Domain, "MAIL.example.org", Gefunden("mail.example.org"))
	pruefe("Domain", v.Domain, "weitere.example", nf)
	pruefe("Domain", v.Domain, "fremd.example", nf)

	pruefe("Alias", v.Alias, "frei@example.org", Gefunden(sammel))
	pruefe("Alias", v.Alias, "Frei@Example.ORG", Gefunden(sammel))
	pruefe("Alias", v.Alias, "zu@example.org", Gefunden(VerworfenAdresse))
	pruefe("Alias", v.Alias, "eigen@example.org", nf)
	pruefe("Alias", v.Alias, "postmaster@example.org", Gefunden(sammel))
	pruefe("Alias", v.Alias, "neu@example.org", Gefunden(sammel)) // Catchall
	pruefe("Alias", v.Alias, "jörg@example.org", nf)
	pruefe("Alias", v.Alias, "@example.org", nf)
	pruefe("Alias", v.Alias, "frei", nf)
	pruefe("Alias", v.Alias, sammel, nf) // keine Schleife
	pruefe("Alias", v.Alias, "w@weitere.example", nf)
	pruefe("Alias", v.Alias, VerworfenAdresse, nf)

	pruefe("Postfach", v.Postfach, sammel, Gefunden(sammel))
	pruefe("Postfach", v.Postfach, "eigen@example.org", Gefunden("eigen@example.org"))
	pruefe("Postfach", v.Postfach, "frei@example.org", nf)

	// Ohne DNS-Prüfung und Port-25-Nachweis: vorübergehend ablehnen.
	pruefe("Extern", v.Extern, "frei@example.org", Gefunden(antwortNichtAktiv))
	pruefe("Extern", v.Extern, "x@fremd.example", Gefunden("DUNNO"))
	pruefe("Extern", v.Extern, sammel, Gefunden(antwortIntern))
	pruefe("Extern", v.Extern, "example.org", nf)

	s.DNSSpeichern(ctx, haupt.ID, "", true, false)
	s.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	v, _ = s.SichtLaden(ctx)
	pruefe("Extern", v.Extern, "frei@example.org", Gefunden("DUNNO"))

	// Annahme aus: nur reservierte Adressen; Catchall aus: Unbekannte abgelehnt.
	s.DomainEinstellen(ctx, haupt.ID, false, false)
	v, _ = s.SichtLaden(ctx)
	pruefe("Extern", v.Extern, "frei@example.org", Gefunden(antwortAbgelehnt))
	pruefe("Extern", v.Extern, "abuse@example.org", Gefunden("DUNNO"))
	pruefe("Alias", v.Alias, "neu@example.org", nf)
	pruefe("Alias", v.Alias, "frei@example.org", Gefunden(sammel))
}

func TestDovecotDateien(t *testing.T) {
	ps := []Postfach{
		{ID: 1, Login: "sammelpostfach@mail.example.org", Kontingent: 1_000_000_000},
		{ID: 7, Login: "anna@example.org", Pruefwert: "{ARGON2ID}$argon2id$v=19$m=65536,t=3,p=1$c2Fseg$aGFzaA", Kontingent: 50_000_000},
	}
	z, p, err := DovecotDateien(ps)
	if err != nil {
		t.Fatal(err)
	}
	// Ohne Zugangsdaten steht ein Postfach nie in der passdb.
	if string(z) != "anna@example.org:{ARGON2ID}$argon2id$v=19$m=65536,t=3,p=1$c2Fseg$aGFzaA::::::\n" {
		t.Errorf("Zugänge:\n%s", z)
	}
	soll := "sammelpostfach@mail.example.org:::::" + PostfachDir + "/1::userdb_quota_storage_size=1000000000\n" +
		"anna@example.org:::::" + PostfachDir + "/7::userdb_quota_storage_size=50000000\n"
	if string(p) != soll {
		t.Errorf("Postfächer:\n%s\nsoll\n%s", p, soll)
	}
	// Feldaufbau: Heim im 6. Feld, Extra im 8.
	f := strings.Split(strings.TrimSpace(strings.Split(string(p), "\n")[1]), ":")
	if len(f) != 8 || f[5] != PostfachDir+"/7" || f[7] != "userdb_quota_storage_size=50000000" {
		t.Errorf("Felder: %q", f)
	}
	if _, _, err := DovecotDateien([]Postfach{{Login: "a:b@example.org"}}); err == nil {
		t.Error("Doppelpunkt im Anmeldenamen angenommen")
	}

	dir := t.TempDir()
	pfad := filepath.Join(dir, "datei")
	if err := DateiErsetzen(pfad, []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(pfad); st.Mode().Perm() != 0o640 {
		t.Errorf("Modus %v", st.Mode())
	}
}

func TestPasswort(t *testing.T) {
	a, b := NeuesPasswort(), NeuesPasswort()
	if len(a) < 32 || a == b || strings.ContainsAny(a, "0O1lI:") {
		t.Errorf("Passwörter %q %q", a, b)
	}
	h := Pruefwert(a)
	if !strings.HasPrefix(h, "{ARGON2ID}$argon2id$v=19$m=65536,t=3,p=1$") {
		t.Errorf("Prüfwert %q", h)
	}
	if !PruefwertPasst(h, a) || PruefwertPasst(h, b) {
		t.Error("Prüfwert prüft falsch")
	}
}

func TestDNSPruefung(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	haupt, _ := s.DomainName(ctx, "example.org")
	w, _ := s.DomainAnlegen(ctx, "weitere.example")
	dkim, err := DKIMWert(haupt.DKIMSchluessel)
	if err != nil {
		t.Fatal(err)
	}
	// Lange TXT-Werte stehen in DNS in Stücken zu höchstens 255 Zeichen.
	txt := func(name, wert string) string {
		var teile []string
		for len(wert) > 200 {
			teile = append(teile, `"`+wert[:200]+`"`)
			wert = wert[200:]
		}
		teile = append(teile, `"`+wert+`"`)
		return name + " 300 IN TXT " + strings.Join(teile, " ")
	}
	z := testDNS{
		"example.org. MX":                         {rr: []string{"example.org. 300 IN MX 10 mail.example.org."}},
		"example.org. TXT":                        {rr: []string{txt("example.org.", "v=spf1 a:mail.example.org -all"), txt("example.org.", "google-site-verification=x")}},
		"fw1._domainkey.example.org. TXT":         {rr: []string{txt("fw1._domainkey.example.org.", dkim)}},
		"_dmarc.example.org. TXT":                 {rr: []string{txt("_dmarc.example.org.", DMARCSoll)}},
		"mail.example.org. A":                     {rr: []string{"mail.example.org. 300 IN A 203.0.113.5"}},
		"5.113.0.203.in-addr.arpa. PTR":           {rr: []string{"5.113.0.203.in-addr.arpa. 300 IN PTR mail.example.org."}},
		"weitere.example. MX":                     {rr: []string{"weitere.example. 300 IN MX 10 mx.anderer.example."}},
		"weitere.example. TXT":                    {rr: []string{txt("weitere.example.", "v=spf1 include:anderer.example ~all")}},
		"_familienwoelkchen.weitere.example. TXT": {rr: []string{txt("_familienwoelkchen.weitere.example.", NachweisWert(w.Token))}},
		"_dmarc.weitere.example. TXT":             {rcode: dns.RcodeServerFailure},
	}
	p := &DNSPruefer{DNS: z.abfrage, Haupt: "example.org", IPv4: "203.0.113.5"}
	e := p.Pruefen(ctx, haupt)
	if !e.OK || e.Unvollstaendig || e.MXFremd {
		t.Errorf("Hauptdomain: %+v", e)
	}
	for _, x := range e.Eintraege {
		if x.Zustand != DNSOK {
			t.Errorf("%s: %s %s %q", x.Art, x.Zustand, x.Text, x.Ist)
		}
	}

	e = p.Pruefen(ctx, w)
	if e.OK || !e.Nachweis || !e.MXFremd || !e.Unvollstaendig {
		t.Errorf("weitere Domain: %+v", e)
	}
	zust := map[string]string{}
	for _, x := range e.Eintraege {
		zust[x.Art] = x.Zustand
	}
	if zust["Nachweis"] != DNSOK || zust["MX"] != DNSFremd || zust["SPF"] != DNSFalsch || zust["DKIM"] != DNSFehlt || zust["DMARC"] != DNSOffen {
		t.Errorf("Zustände: %v", zust)
	}

	// Leerzeichen vor v=DMARC1 oder v=spf1 (häufiger Abschreibfehler im
	// DNS-Formular): Empfänger verwerfen solche Einträge, die Prüfung darf sie
	// nicht als in Ordnung zeigen.
	z2 := testDNS{}
	for k, v := range z {
		z2[k] = v
	}
	z2["_dmarc.example.org. TXT"] = testAntwort{rr: []string{txt("_dmarc.example.org.", " "+DMARCSoll)}}
	z2["example.org. TXT"] = testAntwort{rr: []string{txt("example.org.", " v=spf1 a:mail.example.org -all")}}
	p2 := &DNSPruefer{DNS: z2.abfrage, Haupt: "example.org", IPv4: "203.0.113.5"}
	e2 := p2.Pruefen(ctx, haupt)
	zust2 := map[string]string{}
	for _, x := range e2.Eintraege {
		zust2[x.Art] = x.Zustand
	}
	if e2.OK || zust2["DMARC"] != DNSFalsch || zust2["SPF"] != DNSFalsch {
		t.Errorf("Leerzeichen am Anfang: %v", zust2)
	}
	for _, c := range []struct {
		t  string
		ok bool
	}{{DMARCSoll, true}, {"v = DMARC1; p=reject", true}, {"v=DMARC1", true}, {" v=DMARC1; p=reject", false}, {"p=reject; v=DMARC1", false}, {"v=dmarc1; p=reject", false}} {
		if dmarcBeginnRichtig(c.t) != c.ok {
			t.Errorf("dmarcBeginnRichtig(%q) != %v", c.t, c.ok)
		}
	}

	// Speichern: Nachweis verifiziert die Domain; ein vorübergehender
	// Fehler ändert den Annahmestatus nicht.
	d := &Dienst{K: Konfig{Domain: "example.org", IPv4: "203.0.113.5"}, S: s, DNS: z.abfrage}
	d.standard()
	if _, err := d.DomainPruefen(ctx, w); err != nil {
		t.Fatal(err)
	}
	w2, _ := s.DomainNach(ctx, w.ID)
	if !w2.Verifiziert || w2.DNSOK {
		t.Errorf("nach Prüfung: %+v", w2)
	}
	d.DomainPruefen(ctx, haupt)
	h2, _ := s.DomainNach(ctx, haupt.ID)
	if !h2.DNSOK {
		t.Error("Hauptdomain nicht aktiv")
	}
	z["_dmarc.example.org. TXT"] = testAntwort{fehler: true}
	d.DomainPruefen(ctx, h2)
	if h3, _ := s.DomainNach(ctx, haupt.ID); !h3.DNSOK {
		t.Error("vorübergehender DNS-Fehler hat die Domain abgeschaltet")
	}
	z["_dmarc.example.org. TXT"] = testAntwort{rr: []string{txt("_dmarc.example.org.", "v=DMARC1; p=none")}}
	d.DomainPruefen(ctx, h2)
	if h4, _ := s.DomainNach(ctx, haupt.ID); h4.DNSOK {
		t.Error("p=none bestanden")
	}
}

func TestSPFBewerten(t *testing.T) {
	p := &DNSPruefer{Haupt: "example.org", IPv4: "203.0.113.5", IPv6: "2001:db8::5"}
	for _, c := range []struct{ spf, soll string }{
		{"v=spf1 a:mail.example.org -all", DNSOK},
		{"v=spf1 mx -all", DNSOK},
		{"v=spf1 ip4:203.0.113.5 -all", DNSOK},
		{"v=spf1 ip6:2001:db8:0::5/128 -all", DNSOK},
		{"v=spf1 +a:mail.example.org ~all", DNSHinweis},
		{"v=spf1 a:mail.example.org ?all", DNSFalsch},
		{"v=spf1 a:mail.example.org +all", DNSFalsch},
		{"v=spf1 a:mail.example.org", DNSFalsch},
		{"v=spf1 include:x.example -all", DNSFalsch},
		{"v=spf1 ip4:203.0.113.6 -all", DNSFalsch},
	} {
		if got, _ := p.spfBewerten(c.spf); got != c.soll {
			t.Errorf("%q: %s, soll %s", c.spf, got, c.soll)
		}
	}
}

// testDienst baut einen Dienst mit Dateien im Testverzeichnis und einem
// Broker, der Aufrufe festhält.
func testDienst(t *testing.T) (*Dienst, *[]string) {
	s := testStore(t)
	dir := t.TempDir()
	var aufrufe []string
	d := &Dienst{K: Konfig{Domain: "example.org", IPv4: "203.0.113.5"}, S: s,
		ZugangPfad: filepath.Join(dir, "zugaenge"), PostfachPfad: filepath.Join(dir, "postfaecher"),
		Frei: func() (int64, error) { return 20 << 30, nil },
		Broker: func(_ context.Context, op string, args, aus any) error {
			if op == "ereignis.melden" {
				return nil // nebenläufig; hier nicht aufgezeichnet
			}
			b, _ := json.Marshal(args)
			aufrufe = append(aufrufe, op+" "+string(b))
			if op == "mail.belegung" && aus != nil {
				return json.Unmarshal([]byte(`{"1":{"bytes":1000,"mails":2}}`), aus)
			}
			return nil
		},
		Logf: t.Logf}
	if err := d.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	return d, &aufrufe
}

func aufruf(t *testing.T, d *Dienst, op string, args any, aus any) error {
	t.Helper()
	raw, _ := json.Marshal(args)
	o, ok := d.Ops()[op]
	if !ok {
		t.Fatalf("Operation %s fehlt", op)
	}
	v, err := o.Run(context.Background(), "fw-mail", raw)
	if err == nil && aus != nil {
		b, _ := json.Marshal(v)
		json.Unmarshal(b, aus)
	}
	return err
}

func TestOps(t *testing.T) {
	d, aufrufe := testDienst(t)
	var u Uebersicht
	if err := aufruf(t, d, "uebersicht", struct{}{}, &u); err != nil {
		t.Fatal(err)
	}
	if len(u.Domains) != 1 || u.Domains[0].Status != StatusEinrichten || len(u.Postfaecher) != 1 || u.Postfaecher[0].Belegt != 1000 {
		t.Fatalf("Übersicht: %+v", u)
	}
	var neu struct{ ID int64 }
	if err := aufruf(t, d, "alias.anlegen", map[string]any{"domain_id": 1, "lokalteil": "Anna"}, &neu); err != nil {
		t.Fatal(err)
	}
	var f *lokalrpc.Fehler
	err := aufruf(t, d, "alias.anlegen", map[string]any{"domain_id": 1, "lokalteil": "anna"}, nil)
	if !errors.As(err, &f) || f.Code != "MAIL_FACH" {
		t.Errorf("doppelter Alias: %v", err)
	}
	err = aufruf(t, d, "alias.anlegen", map[string]any{"domain_id": 1, "lokalteil": "a b"}, nil)
	if !errors.As(err, &f) || f.Code != "MAIL_FACH" {
		t.Errorf("ungültiger Alias: %v", err)
	}

	// Kontingent über dem Plattenplan: 20 GiB frei, 8 GiB Reserve.
	err = aufruf(t, d, "postfach.anlegen", map[string]any{"alias_id": neu.ID, "kontingent": int64(12_000_000_000), "grenze": 50}, nil)
	if !errors.As(err, &f) || f.Code != "MAIL_PLATTE" {
		t.Errorf("Plattenplan: %v", err)
	}
	var pf struct {
		ID       int64
		Login    string
		Passwort string
	}
	if err := aufruf(t, d, "postfach.anlegen", map[string]any{"alias_id": neu.ID, "kontingent": 50_000_000, "grenze": 50}, &pf); err != nil {
		t.Fatal(err)
	}
	if pf.Login != "anna@example.org" || len(pf.Passwort) < 32 {
		t.Fatalf("Postfach: %+v", pf)
	}
	z, _ := os.ReadFile(d.ZugangPfad)
	zeile := strings.TrimSpace(string(z))
	login, wert, _ := strings.Cut(zeile, ":")
	if login != "anna@example.org" || !PruefwertPasst(strings.TrimRight(wert, ":"), pf.Passwort) {
		t.Errorf("Zugangsdatei: %q", z)
	}
	p, _ := os.ReadFile(d.PostfachPfad)
	if strings.Count(string(p), "\n") != 2 {
		t.Errorf("Postfachdatei: %q", p)
	}
	// Die Sicht kennt das neue Postfach sofort.
	if got := d.sicht.Load().Postfach("anna@example.org"); got.Status != "OK" {
		t.Errorf("Sicht: %+v", got)
	}
	// Sperren eines Alias mit Postfach ist nicht möglich.
	if err := aufruf(t, d, "alias.sperren", map[string]any{"id": neu.ID, "gesperrt": true}, nil); err == nil {
		t.Error("Alias mit Postfach gesperrt")
	}

	*aufrufe = nil
	var zg struct {
		Passwort         string
		SitzungenBeendet bool `json:"sitzungen_beendet"`
	}
	if err := aufruf(t, d, "postfach.zugang", map[string]any{"id": pf.ID}, &zg); err != nil {
		t.Fatal(err)
	}
	if zg.Passwort == pf.Passwort || !zg.SitzungenBeendet || len(*aufrufe) != 1 || (*aufrufe)[0] != `mail.sitzungen.beenden {"login":"anna@example.org"}` {
		t.Errorf("Zugang neu: %+v %q", zg, *aufrufe)
	}

	*aufrufe = nil
	if err := aufruf(t, d, "postfach.entfernen", map[string]any{"id": pf.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if len(*aufrufe) != 2 || !strings.HasPrefix((*aufrufe)[1], "mail.postfach.loeschen {\"id\":") {
		t.Errorf("Entfernen: %q", *aufrufe)
	}
	if z, _ := os.ReadFile(d.ZugangPfad); len(z) != 0 {
		t.Errorf("Zugang bleibt: %q", z)
	}
	if got := d.sicht.Load().Alias("anna@example.org"); got != Gefunden("sammelpostfach@mail.example.org") {
		t.Errorf("Alias nach Entfernen: %+v", got)
	}

	// D4: nichts Neues anlegen.
	d.PlatteKritisch = func() bool { return true }
	err = aufruf(t, d, "domain.anlegen", map[string]any{"name": "neu.example"}, nil)
	if !errors.As(err, &f) || f.Code != "MAIL_PLATTE" {
		t.Errorf("D4: %v", err)
	}
}

func TestLernAliase(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.LernAliaseEinrichten(ctx); err != nil {
		t.Fatal(err)
	}
	a, err := s.AliasAdresse(ctx, "1x1", "example.org")
	if err != nil || !s.IstLernAlias(a) || a.Gesperrt || a.PostfachID != 0 {
		t.Fatalf("1x1@: %+v %v", a, err)
	}
	e, err := s.AliasAdresse(ctx, "erdkundig", "example.org")
	if err != nil || !s.IstLernAlias(e) {
		t.Fatalf("erdkundig@: %+v %v", e, err)
	}
	// Einmal angelegt, legt ein späterer Start gelöschte Aliase nicht neu an.
	if err := s.AliasLoeschen(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.LernAliaseEinrichten(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AliasAdresse(ctx, "1x1", "example.org"); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("gelöschter Alias kam zurück: %v", err)
	}
	if s.IstLernAlias(Alias{Domain: "andere.org", Lokalteil: "1x1"}) {
		t.Error("1x1@ einer anderen Domain gilt als Lernalias")
	}
}
