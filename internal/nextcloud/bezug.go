package nextcloud

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Bezug lädt Nextcloud-Server und -Apps über ihre Upstream-Wege und prüft
// sie vor jeder Verwendung (SPEC.md 18.1, 18.3): Server per OpenPGP gegen
// den Schlüssel aus der signierten Freigabe und den Fingerprint aus dem
// Komponentenrahmen, Apps per X.509-Codesignierung gegen Nextclouds
// Wurzelzertifikat, dessen Fingerprint ebenfalls im Rahmen steht.
type Bezug struct {
	Client *http.Client
	Beat   sysx.Beat
}

// Fehlerklassen (sichere Ereignisparameter).
var (
	ErrQuelle   = errors.New("quelle")   // nicht erreichbar oder unerwartete Antwort
	ErrSignatur = errors.New("signatur") // Signatur, Zertifikat oder Fingerprint passt nicht
	ErrVersion  = errors.New("version")  // keine passende Version im Rahmen
	ErrInhalt   = errors.New("inhalt")   // Archivinhalt unzulässig
)

// Grenzen.
const (
	maxListe       = 4 << 20
	maxServer      = 512 << 20
	maxAppListe    = 64 << 20
	maxApp         = 64 << 20
	maxAppEntpackt = 256 << 20
)

func (b Bezug) client() *http.Client {
	if b.Client != nil {
		return b.Client
	}
	return &http.Client{
		Timeout: 30 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) > 5 {
				return errors.New("unzulässige Weiterleitung")
			}
			return nil
		},
	}
}

// laden holt eine URL (nur https) mit Größengrenze nach w.
func (b Bezug) laden(ctx context.Context, u string, max int64, w io.Writer) error {
	pu, err := url.Parse(u)
	if err != nil || pu.Scheme != "https" || pu.Host == "" {
		return fmt.Errorf("%w: unzulässige Adresse", ErrQuelle)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "FamilienWoelkchen")
	resp, err := b.client().Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s nicht erreichbar", ErrQuelle, pu.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%w: %s antwortet %d", ErrQuelle, pu.Host, resp.StatusCode)
	}
	n, err := io.Copy(w, &beatReader{r: io.LimitReader(resp.Body, max+1), beat: b.Beat})
	if err != nil {
		return fmt.Errorf("%w: Download von %s abgebrochen", ErrQuelle, pu.Host)
	}
	if n > max {
		return fmt.Errorf("%w: Antwort von %s zu groß", ErrQuelle, pu.Host)
	}
	return nil
}

type beatReader struct {
	r    io.Reader
	beat sysx.Beat
	n    int
}

func (b *beatReader) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	b.n += n
	if b.beat != nil && b.n > 4<<20 {
		b.n = 0
		b.beat()
	}
	return n, err
}

// --- Server ------------------------------------------------------------------

var serverRe = regexp.MustCompile(`href="nextcloud-((0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4}))\.tar\.bz2"`)

// VersionVergleichen vergleicht dreiteilige Versionen numerisch.
func VersionVergleichen(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// ImRahmen prüft Hauptversion und Mindestversion.
func ImRahmen(v string, majors []string, minimum string) bool {
	major, _, _ := strings.Cut(v, ".")
	return slices.Contains(majors, major) && VersionVergleichen(v, minimum) >= 0
}

// ServerVersionen liest die verfügbaren Versionen aus dem Verzeichnis der
// Releasequelle.
func (b Bezug) ServerVersionen(ctx context.Context, baseURI string) ([]string, error) {
	var buf bytes.Buffer
	if err := b.laden(ctx, baseURI, maxListe, &buf); err != nil {
		return nil, err
	}
	var vs []string
	for _, m := range serverRe.FindAllStringSubmatch(buf.String(), -1) {
		if !slices.Contains(vs, m[1]) {
			vs = append(vs, m[1])
		}
	}
	slices.SortFunc(vs, VersionVergleichen)
	return vs, nil
}

// NeuesteImRahmen wählt die höchste Version innerhalb des Rahmens.
func NeuesteImRahmen(vs []string, majors []string, minimum string) (string, error) {
	best := ""
	for _, v := range vs {
		if ImRahmen(v, majors, minimum) && (best == "" || VersionVergleichen(v, best) > 0) {
			best = v
		}
	}
	if best == "" {
		return "", fmt.Errorf("%w: keine Nextcloud-Version im erlaubten Bereich gefunden", ErrVersion)
	}
	return best, nil
}

// LadeServer lädt Archiv und Signatur einer Version nach DownloadDir.
func (b Bezug) LadeServer(ctx context.Context, baseURI, v string) (archiv, sig string, err error) {
	if err := os.MkdirAll(DownloadDir, 0o700); err != nil {
		return "", "", err
	}
	name := "nextcloud-" + v + ".tar.bz2"
	archiv, sig = filepath.Join(DownloadDir, name), filepath.Join(DownloadDir, name+".asc")
	for _, d := range []struct {
		pfad, url string
		max       int64
	}{{sig, baseURI + name + ".asc", 64 << 10}, {archiv, baseURI + name, maxServer}} {
		f, err := os.OpenFile(d.pfad+".teil", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return "", "", err
		}
		err = b.laden(ctx, d.url, d.max, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(d.pfad + ".teil")
			return "", "", err
		}
		if err := os.Rename(d.pfad+".teil", d.pfad); err != nil {
			return "", "", err
		}
	}
	return archiv, sig, nil
}

var fprZeileRe = regexp.MustCompile(`^[0-9A-F]{40}$`)

// PruefeServer prüft die OpenPGP-Signatur mit sqv (Sequoia, von apt
// genutzt) gegen den mitgelieferten Schlüssel und verlangt, dass der
// Signierer einer der Fingerprints des Rahmens ist.
func PruefeServer(ctx context.Context, archiv, sig, schluessel string, fingerprints []string) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "sqv", Args: []string{"--keyring", schluessel, "--signature-file", sig, archiv}, Timeout: 10 * time.Minute})
	if err != nil {
		return fmt.Errorf("%w: sqv nicht ausführbar", ErrSignatur)
	}
	if r.ExitCode != 0 {
		return fmt.Errorf("%w: Signatur des Nextcloud-Archivs ungültig", ErrSignatur)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(r.Stdout)), "\n") {
		l = strings.TrimSpace(l)
		if fprZeileRe.MatchString(l) && slices.Contains(fingerprints, l) {
			return nil
		}
	}
	return fmt.Errorf("%w: Signierer des Nextcloud-Archivs nicht im Komponentenrahmen", ErrSignatur)
}

// EntpackeServer entpackt ein geprüftes Archiv nach CodeRoot/<version>
// (root-eigen, für Nextcloud nur lesbar). Ein vorhandenes Verzeichnis wird
// weiterverwendet, aber seine Rechte werden wie bei einem neuen gesetzt.
func EntpackeServer(ctx context.Context, archiv, v string, beat sysx.Beat) (string, error) {
	ziel := filepath.Join(CodeRoot, v)
	if st, err := os.Stat(filepath.Join(ziel, "occ")); err == nil && st.Mode().IsRegular() {
		return ziel, CodeRechte(ctx, ziel)
	}
	if err := os.MkdirAll(CodeRoot, 0o755); err != nil {
		return "", err
	}
	tmp := ziel + ".neu"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "tar", Args: []string{"-x", "-j", "-f", archiv, "-C", tmp,
		"--strip-components=1", "--no-same-owner", "--no-same-permissions", "--delay-directory-restore"}, Timeout: 20 * time.Minute, Beat: beat}); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("Nextcloud-Archiv nicht entpackbar: %w", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "occ")); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("%w: occ fehlt im Archiv", ErrInhalt)
	}
	if err := CodeRechte(ctx, tmp); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if err := os.Rename(tmp, ziel); err != nil {
		return "", err
	}
	return ziel, nil
}

// CodeRechte macht Programmcode root-eigen und für Nextcloud nur lesbar
// (Verzeichnisse 0755, Dateien 0644, ausführbare 0755). Ausdrücklich, weil
// tar mit --no-same-permissions der umask folgt: Der Jobausführer läuft mit
// UMask=0077, und so entpackter Code war für fw-nextcloud unlesbar; jedes
// automatische Nextcloud-Update scheiterte deshalb an „occ upgrade“ und wurde
// zurückgenommen (Befund v1.7). Konfiguration liegt außerhalb.
func CodeRechte(ctx context.Context, dir string) error {
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "chown", Args: []string{"-R", "--no-dereference", "root:root", dir}, Timeout: 5 * time.Minute}); err != nil {
		return fmt.Errorf("Rechte des Nextcloud-Programmcodes: %w", err)
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "chmod", Args: []string{"-R", "u+rwX,go+rX,go-w", dir}, Timeout: 5 * time.Minute}); err != nil {
		return fmt.Errorf("Rechte des Nextcloud-Programmcodes: %w", err)
	}
	return nil
}

// Aktivieren lässt „aktuell“ atomar auf eine Programmversion zeigen.
func Aktivieren(v string) error {
	tmp := CodeLink + ".neu"
	os.Remove(tmp)
	if err := os.Symlink(v, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, CodeLink)
}

// --- Apps --------------------------------------------------------------------

// AppRelease ist ein Release aus der App-Store-Liste.
type AppRelease struct {
	Version   string `json:"version"`
	Download  string `json:"download"`
	Signature string `json:"signature"`
	Nightly   bool   `json:"isNightly"`
}

type appEintrag struct {
	ID          string       `json:"id"`
	Certificate string       `json:"certificate"`
	Releases    []AppRelease `json:"releases"`
}

var stabilRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

// LadeAppListe holt die App-Liste des Stores für eine Serverversion.
func (b Bezug) LadeAppListe(ctx context.Context, baseURI, serverVersion string) ([]byte, error) {
	if !stabilRe.MatchString(serverVersion) {
		return nil, fmt.Errorf("%w: Serverversion", ErrVersion)
	}
	var buf bytes.Buffer
	if err := b.laden(ctx, baseURI+"platform/"+serverVersion+"/apps.json", maxAppListe, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WaehleApp wählt das höchste stabile Release im Rahmen.
func WaehleApp(liste []byte, appID string, majors []string, minimum string) (AppRelease, string, error) {
	var apps []appEintrag
	if err := json.Unmarshal(liste, &apps); err != nil {
		return AppRelease{}, "", fmt.Errorf("%w: App-Liste unlesbar", ErrQuelle)
	}
	for _, a := range apps {
		if a.ID != appID {
			continue
		}
		var best *AppRelease
		for i, r := range a.Releases {
			if r.Nightly || !stabilRe.MatchString(r.Version) || !ImRahmen(r.Version, majors, minimum) {
				continue
			}
			if best == nil || VersionVergleichen(r.Version, best.Version) > 0 {
				best = &a.Releases[i]
			}
		}
		if best == nil {
			return AppRelease{}, "", fmt.Errorf("%w: kein passendes Release von %s", ErrVersion, appID)
		}
		return *best, a.Certificate, nil
	}
	return AppRelease{}, "", fmt.Errorf("%w: %s nicht im App Store für diese Serverversion", ErrVersion, appID)
}

// PruefeAppZertifikat prüft wie Nextclouds eigener Installer: Wurzel mit
// Fingerprint aus dem Rahmen, App-Zertifikat von der Wurzel signiert,
// nicht widerrufen (CRL der Wurzel), Common Name gleich der App-ID.
// Gültigkeitsdaten prüft Nextcloud bei Codesignierung nicht; wir auch nicht.
func PruefeAppZertifikat(certPEM, rootPEM, crlPEM []byte, rootFingerprints []string, appID string) (*x509.Certificate, error) {
	root, err := parsePEMCert(rootPEM)
	if err != nil {
		return nil, fmt.Errorf("%w: Wurzelzertifikat unlesbar", ErrSignatur)
	}
	fp := sha256.Sum256(root.Raw)
	if !slices.Contains(rootFingerprints, strings.ToUpper(hex.EncodeToString(fp[:]))) {
		return nil, fmt.Errorf("%w: Wurzelzertifikat nicht im Komponentenrahmen", ErrSignatur)
	}
	cert, err := parsePEMCert(certPEM)
	if err != nil {
		return nil, fmt.Errorf("%w: App-Zertifikat unlesbar", ErrSignatur)
	}
	if err := cert.CheckSignatureFrom(root); err != nil {
		return nil, fmt.Errorf("%w: App-Zertifikat nicht von der Nextcloud-Wurzel ausgestellt", ErrSignatur)
	}
	if cert.Subject.CommonName != appID {
		return nil, fmt.Errorf("%w: App-Zertifikat gehört nicht zu %s", ErrSignatur, appID)
	}
	blk, _ := pem.Decode(crlPEM)
	if blk == nil {
		return nil, fmt.Errorf("%w: Sperrliste unlesbar", ErrSignatur)
	}
	crl, err := x509.ParseRevocationList(blk.Bytes)
	if err != nil || crl.CheckSignatureFrom(root) != nil {
		return nil, fmt.Errorf("%w: Sperrliste ungültig", ErrSignatur)
	}
	for _, e := range crl.RevokedCertificateEntries {
		if e.SerialNumber.Cmp(cert.SerialNumber) == 0 {
			return nil, fmt.Errorf("%w: App-Zertifikat widerrufen", ErrSignatur)
		}
	}
	return cert, nil
}

func parsePEMCert(b []byte) (*x509.Certificate, error) {
	blk, _ := pem.Decode(b)
	if blk == nil || blk.Type != "CERTIFICATE" {
		return nil, errors.New("kein Zertifikat")
	}
	return x509.ParseCertificate(blk.Bytes)
}

// PruefeAppSignatur prüft die RSA-SHA512-Signatur über das App-Archiv.
func PruefeAppSignatur(cert *x509.Certificate, archiv []byte, sigB64 string) error {
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("%w: unerwarteter Schlüsseltyp", ErrSignatur)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil {
		return fmt.Errorf("%w: Signatur unlesbar", ErrSignatur)
	}
	h := sha512.Sum512(archiv)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA512, h[:], sig); err != nil {
		return fmt.Errorf("%w: Signatur des App-Archivs ungültig", ErrSignatur)
	}
	return nil
}

// LadeApp lädt ein App-Archiv (nur https, Größengrenze).
func (b Bezug) LadeApp(ctx context.Context, r AppRelease) ([]byte, error) {
	var buf bytes.Buffer
	if err := b.laden(ctx, r.Download, maxApp, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var infoIDRe = regexp.MustCompile(`<id>\s*([a-z0-9_]+)\s*</id>`)
var infoVersionRe = regexp.MustCompile(`<version>\s*([0-9.]+)\s*</version>`)

// EntpackeApp entpackt ein geprüftes App-Archiv sicher nach AppsDir/<appID>:
// nur reguläre Dateien und Verzeichnisse unterhalb von „<appID>/“, keine
// Links, keine absoluten Pfade oder „..“, begrenzte Größe. Danach muss
// appinfo/info.xml dieselbe ID und Version nennen. Der Wechsel ist atomar.
func EntpackeApp(archiv []byte, appID, v string) error {
	if err := os.MkdirAll(AppsDir, 0o755); err != nil {
		return err
	}
	ziel := filepath.Join(AppsDir, appID)
	tmp := ziel + ".neu"
	os.RemoveAll(tmp)
	if err := entpackeTarGz(archiv, appID, tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	info, err := os.ReadFile(filepath.Join(tmp, "appinfo", "info.xml"))
	if err != nil {
		os.RemoveAll(tmp)
		return fmt.Errorf("%w: appinfo/info.xml fehlt", ErrInhalt)
	}
	if m := infoIDRe.FindSubmatch(info); m == nil || string(m[1]) != appID {
		os.RemoveAll(tmp)
		return fmt.Errorf("%w: App-ID im Archiv passt nicht", ErrInhalt)
	}
	if m := infoVersionRe.FindSubmatch(info); m == nil || string(m[1]) != v {
		os.RemoveAll(tmp)
		return fmt.Errorf("%w: App-Version im Archiv passt nicht", ErrInhalt)
	}
	alt := ziel + ".alt"
	os.RemoveAll(alt)
	if _, err := os.Stat(ziel); err == nil {
		if err := os.Rename(ziel, alt); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, ziel); err != nil {
		os.Rename(alt, ziel)
		return err
	}
	os.RemoveAll(alt)
	return nil
}

// CodeRechteReparieren setzt die Rechte aller vorhandenen Versionen unter
// CodeRoot (wie CodeRechte) und macht die Apps unter AppsDir lesbar. Halb
// entpackte Verzeichnisse (*.neu) bleiben unberührt.
func CodeRechteReparieren(ctx context.Context) error {
	for _, w := range []struct {
		dir  string
		code bool
	}{{CodeRoot, true}, {AppsDir, false}} {
		es, err := os.ReadDir(w.dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		for _, e := range es {
			if !e.IsDir() || strings.HasSuffix(e.Name(), ".neu") {
				continue
			}
			p := filepath.Join(w.dir, e.Name())
			if w.code {
				err = CodeRechte(ctx, p)
			} else {
				_, err = sysx.Output(ctx, sysx.Cmd{Prog: "chmod", Args: []string{"-R", "u+rwX,go+rX,go-w", p}, Timeout: 5 * time.Minute})
			}
			if err != nil {
				return fmt.Errorf("Rechte von %s: %w", p, err)
			}
		}
	}
	return nil
}

// mkdirLesbar legt Verzeichnisse bis dir mit 0755 an, unabhängig von der
// umask (Apps müssen für fw-nextcloud lesbar sein).
func mkdirLesbar(wurzel, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for d := dir; ; d = filepath.Dir(d) {
		if err := os.Chmod(d, 0o755); err != nil {
			return err
		}
		if d == wurzel || len(d) <= len(wurzel) {
			return nil
		}
	}
}

func entpackeTarGz(archiv []byte, appID, ziel string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archiv))
	if err != nil {
		return fmt.Errorf("%w: kein gzip-Archiv", ErrInhalt)
	}
	tr := tar.NewReader(gz)
	var summe int64
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil || n > 20000 {
			return fmt.Errorf("%w: Archiv beschädigt oder zu groß", ErrInhalt)
		}
		name := path.Clean(h.Name)
		if name == appID && h.Typeflag == tar.TypeDir {
			continue
		}
		if !strings.HasPrefix(name, appID+"/") || strings.Contains(name, "..") || path.IsAbs(name) {
			return fmt.Errorf("%w: unzulässiger Pfad im Archiv", ErrInhalt)
		}
		rel := strings.TrimPrefix(name, appID+"/")
		dst := filepath.Join(ziel, filepath.FromSlash(rel))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := mkdirLesbar(ziel, dst); err != nil {
				return err
			}
		case tar.TypeReg:
			summe += h.Size
			if h.Size < 0 || summe > maxAppEntpackt {
				return fmt.Errorf("%w: Archiv entpackt zu groß", ErrInhalt)
			}
			if err := mkdirLesbar(ziel, filepath.Dir(dst)); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return fmt.Errorf("%w: doppelte oder unzulässige Datei", ErrInhalt)
			}
			_, err = io.Copy(f, io.LimitReader(tr, h.Size))
			if err == nil {
				// Unabhängig von der umask des Aufrufers (Jobausführer: 0077).
				err = f.Chmod(mode)
			}
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		case tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("%w: Links oder Sonderdateien im Archiv", ErrInhalt)
		}
	}
	return nil
}

// AppInstallieren lädt, prüft und entpackt eine App aus dem Store. Wurzel
// und Sperrliste stammen aus dem geprüften Serverarchiv.
func (b Bezug) AppInstallieren(ctx context.Context, baseURI, serverVersion, appID string, majors []string, minimum string, rootFingerprints []string, code string) (string, error) {
	liste, err := b.LadeAppListe(ctx, baseURI, serverVersion)
	if err != nil {
		return "", err
	}
	rel, cert, err := WaehleApp(liste, appID, majors, minimum)
	if err != nil {
		return "", err
	}
	rootPEM, err1 := os.ReadFile(filepath.Join(code, "resources", "codesigning", "root.crt"))
	crlPEM, err2 := os.ReadFile(filepath.Join(code, "resources", "codesigning", "root.crl"))
	if err1 != nil || err2 != nil {
		return "", fmt.Errorf("%w: Wurzelzertifikat im Serverarchiv fehlt", ErrSignatur)
	}
	c, err := PruefeAppZertifikat([]byte(cert), rootPEM, crlPEM, rootFingerprints, appID)
	if err != nil {
		return "", err
	}
	archiv, err := b.LadeApp(ctx, rel)
	if err != nil {
		return "", err
	}
	if err := PruefeAppSignatur(c, archiv, rel.Signature); err != nil {
		return "", err
	}
	return rel.Version, EntpackeApp(archiv, appID, rel.Version)
}

// AppVersion liest die installierte Version einer App aus AppsDir.
func AppVersion(appID string) string {
	b, err := os.ReadFile(filepath.Join(AppsDir, appID, "appinfo", "info.xml"))
	if err != nil {
		return ""
	}
	if m := infoVersionRe.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}
