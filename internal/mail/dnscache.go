package mail

import "strings"

// lokaleZonen sind Namen, die nie als Maildomain eingetragen sein können;
// ihren Cache leert der Broker nicht (SPEC.md 6.1).
var lokaleZonen = []string{"arpa", "localhost", "local", "internal", "onion", "invalid"}

// CacheName prüft einen Namen, dessen Eintrag im lokalen Resolver geleert
// werden soll (SPEC.md 15.1 „DNS jetzt prüfen“): eine gültige Domain mit
// mindestens zwei Labels, keine Wurzel, keine Toplevel-Domain und keine
// lokale oder reservierte Zone. Liefert die gespeicherte ASCII-Form.
func CacheName(s string) (string, error) {
	a, err := NormDomain(s)
	if err != nil {
		return "", err
	}
	for _, z := range lokaleZonen {
		if a == z || strings.HasSuffix(a, "."+z) {
			return "", ErrDomain
		}
	}
	return a, nil
}
