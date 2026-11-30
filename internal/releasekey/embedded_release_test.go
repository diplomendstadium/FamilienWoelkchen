//go:build !fw_testbuild

package releasekey

import "testing"

// Ein Releasebuild bettet ausschließlich den Release-Schlüssel ein.
func TestReleaseBuildEmbedsReleaseKey(t *testing.T) {
	if IsTestBuild() || BuildKind() != "release" {
		t.Fatal("Releasebuild meldet sich als Testbuild")
	}
	if !IsRelease(Embedded()) {
		t.Fatal("Releasebuild bettet nicht den Release-Schlüssel ein")
	}
}
