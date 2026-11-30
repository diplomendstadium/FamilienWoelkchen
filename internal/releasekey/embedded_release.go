//go:build !fw_testbuild

package releasekey

// Releasebuild: Der eingebettete Vertrauensanker ist ausschließlich die
// Release-Schlüsselkonstante. Es gibt in diesem Build keine Variable, die per
// Linkerflag oder Konfiguration einen anderen Schlüssel setzen könnte.

// Embedded liefert den in dieses Programm eingebauten Vertrauensanker.
func Embedded() Key { return Release() }

// IsTestBuild meldet, ob dieses Programm ein Testbuild ist.
func IsTestBuild() bool { return false }

// BuildKind liefert "release" oder "testbuild".
func BuildKind() string { return "release" }
