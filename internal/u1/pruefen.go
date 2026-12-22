package u1

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// KandidatenDir hält vollständig authentifizierte, noch nicht installierte
// Freigaben (root, 0700). Downloads liegen dort bis zur Prüfung nur als
// nicht ausführbare Daten in einem Unterverzeichnis „laden-…“.
const KandidatenDir = "/var/lib/familienwoelkchen/kandidaten"

// MaxJeLauf begrenzt die je Prüfung geladenen Kandidaten.
const MaxJeLauf = 3

// Pruefwerk ist der Freigabeprüfer (in der Instanz immer releaseverify mit
// dem eingebauten Vertrauensanker; die Schnittstelle dient nur den Tests).
type Pruefwerk interface {
	VerifyManifest(ctx context.Context, man, sig []byte) (*manifest.Manifest, error)
	Verify(ctx context.Context, c releaseverify.Candidate, st releaseverify.State, mode releaseverify.Mode) (*releaseverify.Result, error)
}

// Pruefer findet und authentifiziert neue Freigaben.
type Pruefer struct {
	DB       *sql.DB
	Ev       *ereignis.Store
	Quelle   Quelle
	Verifier Pruefwerk
	Dir      string
	Res      *platte.Reservierungen
	Now      func() time.Time
}

// Ergebnis einer Prüfung.
type Ergebnis struct {
	Neu       []version.Version
	Abgelehnt map[string]string // Version → sicherer Fehlercode
	Fehler    string            // sichere Fehlerklasse, wenn die Quelle scheiterte
}

// AbgelehntParam ordnet Prüfcodes dem Ereignisparameter zu.
var AbgelehntParam = map[string]string{
	releaseverify.CodeSignature: "signatur", releaseverify.CodeManifest: "manifest", releaseverify.CodeBuildKind: "buildart",
	releaseverify.CodeDowngrade: "version", releaseverify.CodeSameVersion: "version", releaseverify.CodeNoPath: "pfad",
	releaseverify.CodePayload: "nutzlast", releaseverify.CodeTrustAnchor: "anker", releaseverify.CodeInputTooLarge: "groesse",
}

func (p *Pruefer) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Pruefen fragt die Quelle nach neuen Freigaben, lädt höchstens MaxJeLauf
// davon größenbegrenzt und prüft sie vollständig. Nur bestandene Freigaben
// werden Kandidaten und heben den Höchststand; eine abgelehnte verändert ihn nie.
func (p *Pruefer) Pruefen(ctx context.Context, st Stand) (Ergebnis, error) {
	e := Ergebnis{Abgelehnt: map[string]string{}}
	tags, err := p.Quelle.Tags(ctx)
	if err != nil {
		e.Fehler = "quelle_nicht_erreichbar"
		n, _ := vermerkePruefung(ctx, p.DB, p.now(), e.Fehler, false)
		if n >= 3 {
			p.Ev.RecordParam(ctx, "U1_PRUEFUNG_FEHLGESCHLAGEN", "system", "")
		}
		return e, nil
	}
	var vs []version.Version
	gesehen := map[string]bool{}
	for _, t := range tags {
		v, err := version.Parse(t)
		if err != nil || gesehen[v.String()] || !version.Less(st.Hoechste, v) {
			continue
		}
		gesehen[v.String()] = true
		vs = append(vs, v)
	}
	sort.Slice(vs, func(i, j int) bool { return version.Less(vs[j], vs[i]) })
	if len(vs) > MaxJeLauf {
		vs = vs[:MaxJeLauf]
	}
	for _, v := range vs {
		if err := ctx.Err(); err != nil {
			return e, err
		}
		code, neu, err := p.einen(ctx, v, st)
		if err != nil {
			return e, err
		}
		switch {
		case code == "U1_KEIN_PLATZ":
			e.Abgelehnt[v.String()] = code
			p.Ev.RecordParam(ctx, "U1_UPDATE_ZURUECKGESTELLT", "system", "platz")
		case code == "U1_DOWNLOAD_UNVOLLSTAENDIG":
			// Abgebrochener Download: keine Ablehnung, der nächste Lauf lädt neu.
			e.Abgelehnt[v.String()] = code
			e.Fehler = "download_unvollstaendig"
		case code != "":
			e.Abgelehnt[v.String()] = code
			p.Ev.RecordParam(ctx, "U1_FREIGABE_ABGELEHNT", "system", AbgelehntParam[code])
		case neu:
			e.Neu = append(e.Neu, v)
			p.Ev.RecordParam(ctx, "U1_FREIGABE_GEFUNDEN", "system", "")
		}
		// Der Höchststand kann gestiegen sein: ältere Hinweise sind dann veraltet.
		if s2, ok, _ := LeseStand(ctx, p.DB); ok {
			st = s2
		}
	}
	if e.Fehler != "" {
		vermerkePruefung(ctx, p.DB, p.now(), e.Fehler, false)
		return e, nil
	}
	vermerkePruefung(ctx, p.DB, p.now(), "ok", true)
	p.Ev.Resolve(ctx, "U1_PRUEFUNG_FEHLGESCHLAGEN", "system")
	return e, nil
}

// einen lädt und prüft eine Freigabe. code ist der sichere Ablehnungsgrund.
func (p *Pruefer) einen(ctx context.Context, v version.Version, st Stand) (code string, neu bool, err error) {
	if !version.Less(st.Hoechste, v) {
		return "", false, nil
	}
	tag := v.String()
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return "", false, err
	}
	lade, err := os.MkdirTemp(p.Dir, "laden-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(lade)
	if err := ladeDatei(ctx, p.Quelle, tag, manifest.EigenesManifest(), filepath.Join(lade, manifest.EigenesManifest()), manifest.MaxBytes); err != nil {
		return quellFehler(err), false, nil
	}
	if err := ladeDatei(ctx, p.Quelle, tag, manifest.EigeneSignatur(), filepath.Join(lade, manifest.EigeneSignatur()), sshsig.MaxSignatureBytes); err != nil {
		return quellFehler(err), false, nil
	}
	man, _ := os.ReadFile(filepath.Join(lade, manifest.EigenesManifest()))
	sig, _ := os.ReadFile(filepath.Join(lade, manifest.EigeneSignatur()))
	m, err := p.Verifier.VerifyManifest(ctx, man, sig)
	if err != nil {
		return releaseverify.CodeOf(err), false, nil
	}
	// Größe aller Nutzlastdateien aus dem geprüften Manifest; Platz reservieren.
	var summe int64
	for _, f := range m.Payload {
		summe += f.SizeBytes()
	}
	if p.Res != nil {
		id, err := p.Res.Reservieren(ctx, "u1-download", uint64(summe)+1<<20, time.Hour)
		if errors.Is(err, platte.ErrKeinPlatz) {
			return "U1_KEIN_PLATZ", false, nil
		}
		if err != nil {
			return "", false, err
		}
		defer p.Res.Freigeben(context.Background(), id)
	}
	for _, f := range m.Payload {
		if err := ladeDatei(ctx, p.Quelle, tag, f.Name, filepath.Join(lade, f.Name), f.SizeBytes()); err != nil {
			return quellFehler(err), false, nil
		}
	}
	res, err := p.Verifier.Verify(ctx, releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: lade},
		releaseverify.State{InstalledVersion: st.Installiert, InstalledManifestSHA256: st.InstalliertSHA256,
			HighestVersion: st.Hoechste, HighestManifestSHA256: st.HoechsteSHA256}, releaseverify.ModeUpdate)
	if err != nil {
		return releaseverify.CodeOf(err), false, nil
	}
	ziel := filepath.Join(p.Dir, res.Manifest.Version.String())
	os.RemoveAll(ziel)
	if err := os.Rename(lade, ziel); err != nil {
		return "", false, err
	}
	neu, err = merkeKandidat(ctx, p.DB, Kandidat{Version: res.Manifest.Version, ManifestSHA256: res.ManifestSHA256,
		Veroeffentlicht: res.Published, ErstmalsGeprueft: p.now()})
	return "", neu, err
}

// quellFehler übersetzt Ladefehler: Übergröße ist ein Ablehnungsgrund, ein
// abgebrochener Download eine unvollständige Nutzlast (wird beim nächsten Lauf neu geladen).
func quellFehler(err error) string {
	if errors.Is(err, ErrZuGross) {
		return releaseverify.CodeInputTooLarge
	}
	return "U1_DOWNLOAD_UNVOLLSTAENDIG"
}

// Verzeichnis liefert das geprüfte Verzeichnis eines Kandidaten.
func Verzeichnis(dir string, v version.Version) string { return filepath.Join(dir, v.String()) }

// Aufraeumen entfernt Kandidatenverzeichnisse, die nicht mehr gespeichert
// sind (installiert oder überholt), und abgebrochene Downloads.
func Aufraeumen(ctx context.Context, db *sql.DB, dir string) error {
	ks, err := Kandidaten(ctx, db)
	if err != nil {
		return err
	}
	behalten := map[string]bool{}
	for _, k := range ks {
		behalten[k.Version.String()] = true
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range ents {
		if !behalten[e.Name()] || strings.HasPrefix(e.Name(), "laden-") {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return fmt.Errorf("Aufräumen: %w", err)
			}
		}
	}
	return nil
}
