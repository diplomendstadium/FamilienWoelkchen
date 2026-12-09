package releasekey

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const docAllowedSigners = `familienwoelkchen-release namespaces="familienwoelkchen-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k`

// SPEC.md 5.6: Build und Tests schlagen fehl, wenn Konstante,
// allowed_signers-Zeile und dokumentierter Fingerprint nicht übereinstimmen.
func TestConstantFingerprintAndAllowedSignersAgree(t *testing.T) {
	k := Release()
	if got := k.Fingerprint(); got != ReleaseFingerprint {
		t.Fatalf("Fingerprint der Konstante %q weicht vom dokumentierten %q ab", got, ReleaseFingerprint)
	}
	if got := ReleaseAllowedSignersLine(); got != docAllowedSigners {
		t.Fatalf("allowed_signers-Zeile weicht ab:\n%s\n%s", got, docAllowedSigners)
	}
	if k.String() != ReleasePublicKey {
		t.Fatalf("Normalform weicht ab: %s", k.String())
	}
}

// Die Dokumente müssen denselben Schlüssel, Fingerprint und dieselben
// allowed_signers-Zeilen nennen wie der Code.
func TestDocumentsAgreeWithConstant(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return string(b)
	}
	spec, readme, prompt := read("SPEC.md"), read("README.md"), read("PROMPT.md")
	for name, doc := range map[string]string{"SPEC.md": spec, "README.md": readme, "PROMPT.md": prompt} {
		if !strings.Contains(doc, ReleaseFingerprint) {
			t.Errorf("%s nennt den Fingerprint %s nicht", name, ReleaseFingerprint)
		}
		if n := strings.Count(doc, "SHA256:"); n != strings.Count(doc, ReleaseFingerprint) {
			t.Errorf("%s nennt einen abweichenden SHA256-Fingerprint", name)
		}
	}
	if !strings.Contains(spec, ReleasePublicKey+" diplomendstadium") {
		t.Error("SPEC.md nennt den Public-Key nicht exakt")
	}
	if !strings.Contains(spec, docAllowedSigners) {
		t.Error("SPEC.md nennt die allowed_signers-Zeile nicht exakt")
	}
	if !strings.Contains(spec, BootstrapAllowedSignersLine()) {
		t.Error("SPEC.md nennt die Bootstrap-allowed_signers-Zeile nicht exakt")
	}
	// Jede in SPEC.md genannte ssh-ed25519-Schlüsselzeile muss der Release-Schlüssel sein.
	for _, f := range strings.Split(spec, "ssh-ed25519 ")[1:] {
		b64 := strings.FieldsFunc(f, func(r rune) bool { return r == ' ' || r == '`' || r == '\n' || r == '|' })[0]
		if "ssh-ed25519 "+b64 != ReleasePublicKey {
			t.Errorf("SPEC.md enthält einen fremden Schlüssel: %s", b64)
		}
	}
}

// Gegenprobe mit OpenSSH: ssh-keygen berechnet denselben Fingerprint.
func TestFingerprintMatchesOpenSSH(t *testing.T) {
	p := filepath.Join(t.TempDir(), "release.pub")
	if err := os.WriteFile(p, []byte(ReleasePublicKey+" diplomendstadium\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ssh-keygen", "-l", "-E", "sha256", "-f", p).Output()
	if err != nil {
		t.Fatalf("ssh-keygen: %v", err)
	}
	f := strings.Fields(string(out))
	if len(f) < 4 || f[0] != "256" || f[1] != ReleaseFingerprint || f[len(f)-1] != "(ED25519)" {
		t.Fatalf("ssh-keygen meldet %q", out)
	}
}

func TestParseRejectsOtherTypesAndMalformed(t *testing.T) {
	for _, line := range []string{
		"",
		"ssh-ed25519",
		"ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQ== x",
		"ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTY= x",
		"sk-ssh-ed25519@openssh.com AAAAGnNrLXNzaC1lZDI1NTE5QG9wZW5zc2guY29t x",
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6", // gekürzt
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6kAAAA",
		"ssh-ed25519 AAAAC3NzaC1yc2EAAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k", // Typ im Blob falsch
		`command="x" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k`,
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k\x00",
	} {
		if _, err := ParseAuthorizedKey(line); err == nil {
			t.Errorf("ParseAuthorizedKey(%q) hätte abgelehnt werden müssen", line)
		}
	}
}

// Der Kommentar ist keine Identität: Ein anderer Ed25519-Schlüssel mit dem
// Kommentar diplomendstadium ist ein fremder Schlüssel.
func TestCommentIsNotIdentity(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "k")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "diplomendstadium", "-f", p).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	pub, _ := os.ReadFile(p + ".pub")
	k, err := ParseAuthorizedKey(string(pub))
	if err != nil {
		t.Fatal(err)
	}
	if IsRelease(k) || k.Fingerprint() == ReleaseFingerprint {
		t.Fatal("fremder Schlüssel mit gleichem Kommentar wurde als Release-Schlüssel erkannt")
	}
	same, _ := ParseAuthorizedKey(ReleasePublicKey + " irgendein anderer Kommentar")
	if !IsRelease(same) {
		t.Fatal("Release-Schlüssel mit anderem Kommentar muss erkannt werden")
	}
}
