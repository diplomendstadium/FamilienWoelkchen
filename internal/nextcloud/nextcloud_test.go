package nextcloud

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestGroesse(t *testing.T) {
	const rest = 11 * GiB
	g, err := Groesse(32*GiB, rest, 20*GB)
	if err != nil || g != 20*GB/raster*raster {
		t.Fatalf("20 GB gewählt: %d %v", g, err)
	}
	if _, err := Groesse(32*GiB, rest, 22*GiB); !errors.Is(err, ErrZuWenigPlatz) {
		t.Fatal("Rest unterschritten angenommen")
	}
	if _, err := Groesse(32*GiB, rest, 4*GB); !errors.Is(err, ErrZuWenigPlatz) {
		t.Fatal("unter Mindestgröße angenommen")
	}
}

func TestWaehlbar(t *testing.T) {
	// 40-GB-Referenz vor der Installation: etwa 36,9 GiB frei, Mindestrest
	// etwa 13,5 GiB (Plattenplan ohne Nextcloud plus Spielraum).
	frei, rest := 369*GiB/10, 135*GiB/10
	p, err := Waehlbar(frei, rest, MindestGroesse)
	if err != nil {
		t.Fatal(err)
	}
	if p.Max != (frei-rest)/raster*raster || p.RestEmpfohlen != rest+Spielraum {
		t.Fatalf("%+v", p)
	}
	if p.EmpfohlenGB() != int((frei-rest-Spielraum)/GB) || p.Empfohlen%GB != 0 {
		t.Fatalf("Empfehlung %d", p.EmpfohlenGB())
	}
	if _, err := p.Waehle(4, MindestGroesse); err == nil {
		t.Fatal("4 GB angenommen")
	}
	if _, err := p.Waehle(p.MaxGB()+1, MindestGroesse); err == nil {
		t.Fatal("über Maximum angenommen")
	}
	if b, err := p.Waehle(5, MindestGroesse); err != nil || b > 5*GB || b+raster < 5*GB {
		t.Fatal("5 GB", b, err)
	}
	if b, err := p.Waehle(p.MaxGB(), MindestGroesse); err != nil || b > p.Max {
		t.Fatal("Maximum", b, err)
	}
	// Knapper Platz: Empfehlung fällt auf die Mindestgröße.
	p, err = Waehlbar(rest+6*GB, rest, MindestGroesse)
	if err != nil || p.Empfohlen != MindestGroesse {
		t.Fatalf("knapp: %+v %v", p, err)
	}
	if _, err := Waehlbar(rest+4*GB, rest, MindestGroesse); !errors.Is(err, ErrZuWenigPlatz) {
		t.Fatal("zu knapp angenommen")
	}
	if GBText(36_900_000_000) != "36,9 GB" {
		t.Fatal(GBText(36_900_000_000))
	}
}

func sollKonfig() Konfig {
	k := Konfig{System: map[string]any{}, Apps: map[string]map[string]any{}}
	for _, w := range append(append([]Wert{}, SystemSoll...), DomainSoll("familie.test")...) {
		var v any = w.Soll
		if w.Typ == "integer" {
			n, _ := strconv.Atoi(w.Soll)
			v = float64(n)
		}
		switch w.Soll {
		case "true":
			v = true
		case "false":
			v = false
		}
		if strings.HasPrefix(w.Soll, "[") {
			v = []any{}
			if w.Soll != "[]" {
				var l []any
				for _, x := range strings.Split(strings.Trim(w.Soll, "[]"), ",") {
					x = strings.Trim(x, `"`)
					l = append(l, strings.ReplaceAll(x, `\\`, `\`))
				}
				v = l
			}
		}
		k.System[w.Schluessel] = v
	}
	for _, w := range AppSoll {
		if k.Apps[w.Bereich] == nil {
			k.Apps[w.Bereich] = map[string]any{}
		}
		v := w.Soll
		switch v {
		case "true":
			v = "yes"
		case "false":
			v = "no"
		}
		k.Apps[w.Bereich][w.Schluessel] = v
	}
	k.An = append([]string{"files", "dav"}, AppsAn...)
	return k
}

func TestVergleichen(t *testing.T) {
	k := sollKonfig()
	if ab := Vergleichen(k, "familie.test"); len(ab) != 0 {
		t.Fatalf("Soll weicht ab: %v", ab)
	}
	// Abschwächungen, wie sie ein Admin per occ oder Datenbank vornehmen könnte.
	k.Apps["core"]["shareapi_enforce_links_password"] = false
	k.Apps["core"]["shareapi_expire_after_n_days"] = "30"
	k.Apps["files_sharing"]["outgoing_server2server_share_enabled"] = "yes"
	k.System["twofactor_enforced_excluded_groups"] = []any{"familie"}
	k.System["has_internet_connection"] = true
	delete(k.System, "lost_password_link")
	k.An = append(k.An, "files_trashbin", "suspicious_login")
	ab := Vergleichen(k, "familie.test")
	regeln := map[string]bool{}
	for _, a := range ab {
		regeln[a.Regel] = true
	}
	for _, r := range []string{RegelLinks, RegelFoederation, RegelTOTP, RegelAussen, RegelMail, RegelSpeicher, RegelDaten} {
		if !regeln[r] {
			t.Errorf("Regel %q nicht erkannt: %v", r, ab)
		}
	}
	if len(ab) != 8 {
		t.Errorf("Anzahl %d: %v", len(ab), ab)
	}
	// Andere Domain: trusted_domains und Überschreibungen weichen ab.
	if ab := Vergleichen(sollKonfig(), "andere.test"); len(ab) != 3 {
		t.Errorf("Domainwechsel: %v", ab)
	}
	for _, r := range Regeln {
		if _, ok := RegelSchluessel[r]; !ok {
			t.Errorf("Regel ohne Ereignisparameter: %s", r)
		}
	}
}

func TestRollenPruefen(t *testing.T) {
	if ab := RollenPruefen(Rollen{Gruppenadmins: []string{"hausmeister@familie"}}); len(ab) != 0 {
		t.Fatal(ab)
	}
	ab := RollenPruefen(Rollen{Admins: []string{"x"}, Gruppenadmins: []string{"hausmeister@familie", "anna@familie"}, TokensMitPasswort: 2})
	if len(ab) != 3 {
		t.Fatal(ab)
	}
}

func TestVersionen(t *testing.T) {
	vs := []string{"34.0.9", "35.0.1", "35.0.3", "35.0.10", "36.0.0"}
	v, err := NeuesteImRahmen(vs, []string{"35"}, "35.0.3")
	if err != nil || v != "35.0.10" {
		t.Fatal(v, err)
	}
	if _, err := NeuesteImRahmen([]string{"35.0.2", "36.0.0"}, []string{"35"}, "35.0.3"); !errors.Is(err, ErrVersion) {
		t.Fatal("unter Mindestversion angenommen")
	}
	html := `<a href="nextcloud-35.0.3.tar.bz2">x</a><a href="nextcloud-35.0.3.tar.bz2.asc">x</a><a href="nextcloud-035.0.4.tar.bz2">x</a><a href="latest.tar.bz2">`
	m := serverRe.FindAllStringSubmatch(html, -1)
	if len(m) != 1 || m[0][1] != "35.0.3" {
		t.Fatal(m)
	}
}

type testCA struct {
	key  *rsa.PrivateKey
	cert *x509.Certificate
	pem  []byte
}

func neueCA(t *testing.T) testCA {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test Code Signing"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return testCA{k, c, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

func (ca testCA) fp() string {
	s := sha256.Sum256(ca.cert.Raw)
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

func (ca testCA) app(t *testing.T, cn string, serial int64) ([]byte, *rsa.PrivateKey) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: cn},
		// Abgelaufen: Nextcloud prüft bei Codesignierung keine Gültigkeitsdaten.
		NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(-24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &k.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), k
}

func (ca testCA) crl(t *testing.T, widerrufen ...int64) []byte {
	var e []x509.RevocationListEntry
	for _, s := range widerrufen {
		e = append(e, x509.RevocationListEntry{SerialNumber: big.NewInt(s), RevocationTime: time.Now()})
	}
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: time.Now(),
		NextUpdate: time.Now().Add(time.Hour), RevokedCertificateEntries: e}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der})
}

func signiere(k *rsa.PrivateKey, b []byte) string {
	h := sha512.Sum512(b)
	s, _ := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA512, h[:])
	return base64.StdEncoding.EncodeToString(s)
}

func TestAppZertifikatUndSignatur(t *testing.T) {
	ca, fremd := neueCA(t), neueCA(t)
	cert, key := ca.app(t, "notes", 7)
	crl := ca.crl(t, 99)
	c, err := PruefeAppZertifikat(cert, ca.pem, crl, []string{ca.fp()}, "notes")
	if err != nil {
		t.Fatal(err)
	}
	archiv := []byte("archiv")
	if err := PruefeAppSignatur(c, archiv, signiere(key, archiv)); err != nil {
		t.Fatal(err)
	}
	if err := PruefeAppSignatur(c, []byte("verändert"), signiere(key, archiv)); !errors.Is(err, ErrSignatur) {
		t.Fatal("veränderte Daten angenommen")
	}
	fremdCert, fremdKey := fremd.app(t, "notes", 7)
	for name, f := range map[string]func() error{
		"Wurzel nicht im Rahmen": func() error { _, e := PruefeAppZertifikat(cert, ca.pem, crl, []string{fremd.fp()}, "notes"); return e },
		"fremde Ausstellerin": func() error {
			_, e := PruefeAppZertifikat(fremdCert, ca.pem, crl, []string{ca.fp()}, "notes")
			return e
		},
		"falsche App-ID": func() error { _, e := PruefeAppZertifikat(cert, ca.pem, crl, []string{ca.fp()}, "files"); return e },
		"widerrufen": func() error {
			_, e := PruefeAppZertifikat(cert, ca.pem, ca.crl(t, 7), []string{ca.fp()}, "notes")
			return e
		},
		"Sperrliste fremd signiert": func() error {
			_, e := PruefeAppZertifikat(cert, ca.pem, fremd.crl(t), []string{ca.fp()}, "notes")
			return e
		},
		"Signatur mit fremdem Schlüssel": func() error { return PruefeAppSignatur(c, archiv, signiere(fremdKey, archiv)) },
	} {
		if err := f(); !errors.Is(err, ErrSignatur) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func tgz(t *testing.T, eintraege map[string]string, extra ...*tar.Header) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for n, inhalt := range eintraege {
		tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(inhalt)), Typeflag: tar.TypeReg})
		tw.Write([]byte(inhalt))
	}
	for _, h := range extra {
		tw.WriteHeader(h)
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

func TestEntpacken(t *testing.T) {
	d := t.TempDir()
	ok := tgz(t, map[string]string{"notes/appinfo/info.xml": "<id>notes</id><version>6.1.1</version>", "notes/js/a.js": "x"})
	if err := entpackeTarGz(ok, "notes", filepath.Join(d, "ok")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "ok", "js", "a.js")); string(b) != "x" {
		t.Fatal("Inhalt fehlt")
	}
	for name, a := range map[string][]byte{
		"Traversal":      tgz(t, map[string]string{"notes/../../boese": "x"}),
		"fremdes Präfix": tgz(t, map[string]string{"files/x": "x"}),
		"absoluter Pfad": tgz(t, map[string]string{"/etc/x": "x"}),
		"Symlink":        tgz(t, nil, &tar.Header{Name: "notes/l", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink}),
		"Gerätedatei":    tgz(t, nil, &tar.Header{Name: "notes/d", Typeflag: tar.TypeChar}),
		"kein gzip":      []byte("kein archiv"),
	} {
		if err := entpackeTarGz(a, "notes", filepath.Join(d, strings.ReplaceAll(name, " ", "-"))); !errors.Is(err, ErrInhalt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(d), "boese")); err == nil {
		t.Fatal("Datei außerhalb geschrieben")
	}
}

func TestSperreText(t *testing.T) {
	if !strings.Contains(SperreText(Schreibsperre), "507") || strings.Contains(SperreText(Schreibsperre), "PROPFIND REPORT") == false {
		t.Fatal("Schreibsperre")
	}
	if !strings.Contains(SperreText(Angehalten), "503") || strings.Contains(SperreText(Offen), "respond") {
		t.Fatal("Stufen")
	}
	for _, m := range []string{"GET", "HEAD", "PROPFIND", "DELETE"} {
		if !strings.Contains(SperreText(Schreibsperre), " "+m) {
			t.Errorf("%s bleibt nicht erlaubt", m)
		}
	}
}

func TestNorm(t *testing.T) {
	for in, want := range map[any]string{true: "true", "yes": "true", "no": "false", nil: "", float64(14): "14", "14": "14", `\OC\Memcache\Redis`: `\OC\Memcache\Redis`} {
		if got := norm(in); got != want {
			t.Errorf("%v: %q", in, got)
		}
	}
	if sollNorm(`["account","sharing"]`) != `["account","sharing"]` || norm([]any{}) != "[]" {
		t.Fatal("Listen")
	}
}

func TestDumpVollstaendig(t *testing.T) {
	for in, want := range map[string]bool{
		"/*M!999999\\- enable the sandbox mode */\n-- MariaDB dump\nINSERT ...;\n-- Dump completed\n": true,
		"-- MariaDB dump\nINSERT ...;\n-- Dump completed on 2026-12-03 10:00:00\n":                    true,
		"-- MariaDB dump\nINSERT ...;\nINSERT (abgeschnitten":                                         false,
		"":                               false,
		"kein dump\n-- Dump completed\n": false,
	} {
		if dumpVollstaendig([]byte(in)) != want {
			t.Errorf("%q", in)
		}
	}
}

func TestZiel(t *testing.T) {
	vs := []string{"35.0.3", "35.0.4", "35.0.10", "36.0.0", "36.0.2", "37.0.1"}
	if z := Ziel(vs, "35.0.3", []string{"35"}, "35.0.3"); z != "35.0.10" {
		t.Fatal(z)
	}
	if z := Ziel(vs, "35.0.10", []string{"35"}, "35.0.3"); z != "" {
		t.Fatal("Hauptversion außerhalb des Rahmens gewählt:", z)
	}
	if z := Ziel(vs, "35.0.10", []string{"35", "36", "37"}, "35.0.3"); z != "36.0.2" {
		t.Fatal("Hauptversion übersprungen oder nicht gewählt:", z)
	}
}

func TestSichererPfadUndTar(t *testing.T) {
	for n, ok := range map[string]bool{"anna/files/x.txt": true, "a/": true, "../x": false, "a/../../x": false, "/etc": false, "": false, ".": false, "a\\b": false} {
		if sichererPfad(n) != ok {
			t.Errorf("%q", n)
		}
	}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	tw.WriteHeader(&tar.Header{Name: "anna/files/l", Linkname: "/etc/shadow", Typeflag: tar.TypeSymlink})
	tw.Close()
	if err := tarPruefen(b.Bytes()); err == nil {
		t.Fatal("Link im Dateiarchiv angenommen")
	}
	if !ausgelassen("appdata_x/preview/1/2.png") || !ausgelassen("anna/uploads/web-1/00001") || ausgelassen("anna/files/uploads/x") {
		t.Fatal("Auslassungen")
	}
}

// Der Jobausführer läuft mit UMask=0077; entpackte Apps müssen trotzdem für
// fw-nextcloud lesbar sein (Befund v1.7: unlesbarer Code ließ jedes
// automatische Nextcloud-Update scheitern).
func TestEntpackenUnabhaengigVonUmask(t *testing.T) {
	alt := syscall.Umask(0o077)
	defer syscall.Umask(alt)
	d := filepath.Join(t.TempDir(), "app")
	a := tgz(t, map[string]string{"notes/appinfo/info.xml": "<id>notes</id>", "notes/js/tief/a.js": "x"})
	if err := entpackeTarGz(a, "notes", d); err != nil {
		t.Fatal(err)
	}
	for p, w := range map[string]os.FileMode{"appinfo": 0o755, "js/tief": 0o755, "js/tief/a.js": 0o644, "appinfo/info.xml": 0o644} {
		st, err := os.Stat(filepath.Join(d, p))
		if err != nil || st.Mode().Perm() != w {
			t.Errorf("%s: %v %v, erwartet %v", p, st.Mode().Perm(), err, w)
		}
	}
}

func TestGesperrtesZiel(t *testing.T) {
	e := UpdateErgebnis{Von: "35.0.3", Nach: "35.0.4", Notizen: "6.1.2"}
	if e.Ziel() != "35.0.4/6.1.2" {
		t.Fatal(e.Ziel())
	}
	nurApp := UpdateErgebnis{Von: "35.0.4", Notizen: "6.1.3"}
	if nurApp.Ziel() != "35.0.4/6.1.3" {
		t.Fatal(nurApp.Ziel())
	}
	for _, f := range []struct {
		u    Updater
		e    UpdateErgebnis
		will bool
	}{
		{Updater{Gesperrt: "35.0.4/6.1.2"}, e, true},
		{Updater{Gesperrt: "35.0.4/6.1.2", Sofort: true}, e, false},
		{Updater{Gesperrt: "35.0.4/6.1.2"}, UpdateErgebnis{Von: "35.0.3", Nach: "35.0.5", Notizen: "6.1.2"}, false},
		{Updater{Gesperrt: "35.0.4/6.1.2"}, UpdateErgebnis{Von: "35.0.3", Nach: "35.0.4", Notizen: "6.1.3"}, false},
		{Updater{}, e, false},
	} {
		if g := f.u.gesperrt(f.e); g != f.will {
			t.Errorf("%+v %+v: %v", f.u, f.e, g)
		}
	}
}
