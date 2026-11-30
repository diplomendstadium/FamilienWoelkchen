// Command familienwoelkchen ist das Programm auf dem Server. In S0 enthält es
// nur die Versionsausgabe und den Freigabeprüfer; Installer, account-reset und
// diagnose folgen in späteren Stufen.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/buildinfo"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, buildinfo.Describe())
		fmt.Fprintln(stdout, "Quellcommit:", buildinfo.SourceCommit())
		fmt.Fprintln(stdout, "Build-Art:", releasekey.BuildKind())
		fmt.Fprintln(stdout, "Vertrauensanker:", releasekey.Embedded().Fingerprint())
		return 0
	case "verify-release":
		return verifyRelease(args[1:], stdout, stderr)
	case "install":
		fmt.Fprintln(stderr, "Der Installer ist noch nicht implementiert (Stufe S1). Es wurden keine Änderungen vorgenommen.")
		return 3
	default:
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Aufruf: familienwoelkchen version | verify-release --dir VERZEICHNIS")
}

// verifyRelease prüft eine lokal bereitgestellte Freigabe mit dem eingebauten
// Vertrauensanker, ohne etwas zu installieren oder zu speichern.
func verifyRelease(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify-release", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "Verzeichnis mit release.json, release.json.sig und den Nutzlastdateien")
	if err := fs.Parse(args); err != nil || *dir == "" || fs.NArg() != 0 {
		usage(stderr)
		return 2
	}
	man, err := readLimited(filepath.Join(*dir, manifest.ManifestName), manifest.MaxBytes)
	if err != nil {
		fmt.Fprintln(stderr, "Manifest nicht lesbar:", err)
		return 1
	}
	sig, err := readLimited(filepath.Join(*dir, manifest.SignatureName), sshsig.MaxSignatureBytes)
	if err != nil {
		fmt.Fprintln(stderr, "Signatur nicht lesbar:", err)
		return 1
	}
	res, err := releaseverify.New().Verify(context.Background(),
		releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: *dir},
		releaseverify.State{}, releaseverify.ModeInstall)
	if err != nil {
		fmt.Fprintf(stderr, "Freigabe abgelehnt (%s): %v\n", releaseverify.CodeOf(err), err)
		return 1
	}
	fmt.Fprintf(stdout, "Freigabe %s gültig signiert (%s), Quellcommit %s, veröffentlicht %s UTC.\n",
		res.Manifest.Version, releaseverify.New().Anchor().Fingerprint(), res.Manifest.SourceCommit,
		res.Published.Format("2006-01-02 15:04"))
	if res.OldReleaseHint {
		fmt.Fprintln(stdout, "Hinweis: Diese Freigabe ist älter als 180 Tage. Bitte die Freigabelage beim Herausgeber prüfen.")
	}
	return 0
}

func readLimited(p string, max int) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("Datei überschreitet die Größengrenze")
	}
	return b, nil
}
