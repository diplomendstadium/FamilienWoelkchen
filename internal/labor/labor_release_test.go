//go:build !fw_testbuild

package labor

import "testing"

// Ein Releasebuild kann kein Laborprofil laden (SPEC.md 5.7).
func TestReleaseBuildHasNoLabor(t *testing.T) {
	if Available || Load("/dev/null") == nil || Active() != nil {
		t.Fatal("Laborprofil im Releasebuild ladbar")
	}
}
