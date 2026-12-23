// Package netzadresse unterscheidet öffentliche von lokalen und reservierten
// Adressen.
package netzadresse

import "net/netip"

// nichtOeffentlich sind Adressbereiche, die nie Ziel eines Abrufs oder Tunnels sein
// dürfen: lokale, private, gemeinsam genutzte und reservierte Netze sowie
// Metadatendienste der Hoster (169.254.169.254, fd00:ec2::254).
var nichtOeffentlich = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// Oeffentlich meldet, ob a eine öffentliche Adresse ist.
func Oeffentlich(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() {
		return false
	}
	for _, p := range nichtOeffentlich {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
