package sysx

import "runtime"

// Triplett ist das Multiarch-Verzeichnis von Debian für dieses Programm
// (Bibliotheken unter /usr/lib/TRIPLETT), etwa x86_64-linux-gnu oder
// aarch64-linux-gnu (SPEC.md 5.6, v2.2).
func Triplett() string { return triplett(runtime.GOARCH) }

func triplett(goarch string) string {
	if goarch == "arm64" {
		return "aarch64-linux-gnu"
	}
	return "x86_64-linux-gnu"
}

// KernelPaket ist Debians Standardkernel für diese Architektur.
func KernelPaket() string { return "linux-image-" + runtime.GOARCH }
