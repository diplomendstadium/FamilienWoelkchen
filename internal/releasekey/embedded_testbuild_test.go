//go:build fw_testbuild

package releasekey

import "testing"

// Ein Testbuild bettet den Testschlüssel ein, nie den Release-Schlüssel,
// und weist sich als Testbuild aus. Aufruf über tools/test.
func TestTestbuildEmbedsTestKey(t *testing.T) {
	if !IsTestBuild() || BuildKind() != "testbuild" {
		t.Fatal("Testbuild meldet sich nicht als Testbuild")
	}
	if IsRelease(Embedded()) {
		t.Fatal("Testbuild bettet den Release-Schlüssel ein")
	}
}

func TestTestbuildRejectsReleaseKeyAsTestKey(t *testing.T) {
	saved := testPublicKey
	defer func() { testPublicKey = saved }()
	testPublicKey = ReleasePublicKey
	defer func() {
		if recover() == nil {
			t.Fatal("Release-Schlüssel als Testschlüssel wurde nicht abgewiesen")
		}
	}()
	Embedded()
}
