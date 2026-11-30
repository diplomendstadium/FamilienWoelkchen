// Package sshsig prüft OpenSSH-SSHSIG-Signaturen ausschließlich mit
// OpenSSH selbst (`ssh-keygen -Y verify`, SPEC.md Abschnitte 3.4 und 5.6).
// Es enthält keine eigene Kryptografie.
//
// Das Paket kennt keine Vertrauenspolitik: Welche allowed_signers-Zeile gilt,
// entscheidet der Aufrufer. Für Instanzen ist das allein releaseverify mit dem
// eingebauten Vertrauensanker.
package sshsig

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Grenzen für Eingaben, bevor OpenSSH aufgerufen wird.
const (
	MaxSignatureBytes = 16 << 10
	MaxMessageBytes   = 256 << 10
	timeout           = 30 * time.Second
)

// SSHKeygen ist der feste Pfad des OpenSSH-Werkzeugs auf Debian.
var SSHKeygen = "/usr/bin/ssh-keygen"

// ErrInvalid meldet eine ungültige, fremde oder nicht passende Signatur.
var ErrInvalid = errors.New("sshsig: Signatur ungültig oder nicht vom erwarteten Schlüssel")

// Request beschreibt eine einzelne Prüfung.
type Request struct {
	// AllowedSigners ist der vollständige Inhalt der allowed_signers-Datei.
	AllowedSigners string
	Principal      string
	Namespace      string
	// Fingerprint ist der erwartete SHA256-Fingerprint; OpenSSHs Ausgabe muss
	// ihn exakt nennen (zusätzliche Gegenprobe).
	Fingerprint string
	Signature   []byte
	Message     []byte
}

// Verify prüft die Signatur. Nur ein Exitcode 0 von ssh-keygen und die
// erwartete Erfolgsmeldung mit dem erwarteten Fingerprint gelten als gültig.
func Verify(ctx context.Context, r Request) error {
	if len(r.Signature) == 0 {
		return fmt.Errorf("%w: Signatur fehlt", ErrInvalid)
	}
	if len(r.Signature) > MaxSignatureBytes {
		return fmt.Errorf("%w: Signaturdatei zu groß", ErrInvalid)
	}
	if len(r.Message) > MaxMessageBytes {
		return fmt.Errorf("sshsig: Nachricht zu groß (%d Bytes)", len(r.Message))
	}
	if !bytes.HasPrefix(r.Signature, []byte("-----BEGIN SSH SIGNATURE-----")) {
		return fmt.Errorf("%w: kein SSHSIG-Format", ErrInvalid)
	}
	for _, s := range []string{r.Principal, r.Namespace, r.Fingerprint} {
		if s == "" || strings.ContainsAny(s, " \t\r\n\"\x00,*?!") {
			return errors.New("sshsig: ungültiger Prinzipal, Namespace oder Fingerprint")
		}
	}

	dir, err := os.MkdirTemp("", "fw-sshsig-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	allowed := filepath.Join(dir, "allowed_signers")
	sig := filepath.Join(dir, "message.sig")
	if err := writeExcl(allowed, []byte(r.AllowedSigners)); err != nil {
		return err
	}
	if err := writeExcl(sig, r.Signature); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, SSHKeygen, "-Y", "verify",
		"-f", allowed, "-I", r.Principal, "-n", r.Namespace, "-s", sig)
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin"}
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(r.Message)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return fmt.Errorf("sshsig: Zeitüberschreitung bei ssh-keygen")
	}
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			return fmt.Errorf("%w (ssh-keygen: %s)", ErrInvalid, firstLine(stderr.String()+stdout.String()))
		}
		return fmt.Errorf("sshsig: ssh-keygen nicht ausführbar: %w", runErr)
	}
	// Erwartet: Good "NAMESPACE" signature for PRINCIPAL with ED25519 key SHA256:...
	want := fmt.Sprintf("Good %q signature for %s with ED25519 key %s", r.Namespace, r.Principal, r.Fingerprint)
	if firstLine(stdout.String()) != want {
		return fmt.Errorf("%w: unerwartete Ausgabe von ssh-keygen", ErrInvalid)
	}
	return nil
}

func writeExcl(p string, b []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
