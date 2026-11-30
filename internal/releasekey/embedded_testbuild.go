//go:build fw_testbuild

package releasekey

// Testbuild (SPEC.md Abschnitt 5.7): Ein Testbuild entsteht nur mit dem
// ausdrücklichen Build-Tag fw_testbuild. Statt des Release-Schlüssels bettet
// er einen ausschließlich für Tests erzeugten Public-Key ein, der beim Bauen
// per -ldflags "-X .../releasekey.testPublicKey=..." gesetzt wird.
// Releasewerkzeug und Releaseprüfung erkennen Testbuilds an der Markierung
// testbuildMarker und am fremden Schlüssel und lehnen sie für Freigaben ab.

var testPublicKey string

var testbuildMarker = "FAMILIENWOELKCHEN-TESTBUILD-MARKER"

// Embedded liefert den in diesen Testbuild eingebauten Testschlüssel.
func Embedded() Key {
	k, err := ParseAuthorizedKey(testPublicKey)
	if err != nil {
		panic("releasekey: Testbuild ohne gültigen Testschlüssel gebaut: " + err.Error())
	}
	if IsRelease(k) {
		panic("releasekey: Testbuild darf nicht den Release-Schlüssel einbetten")
	}
	return k
}

// IsTestBuild meldet, ob dieses Programm ein Testbuild ist.
func IsTestBuild() bool { return testbuildMarker != "" }

// BuildKind liefert "release" oder "testbuild".
func BuildKind() string {
	if IsTestBuild() {
		return "testbuild"
	}
	return "release"
}
