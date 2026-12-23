package netzadresse

import (
	"net/netip"
	"testing"
)

func TestOeffentlich(t *testing.T) {
	for s, soll := range map[string]bool{
		"9.9.9.9": true, "2620:fe::fe": true, "::ffff:9.9.9.9": true,
		"127.0.0.1": false, "10.1.2.3": false, "100.64.0.1": false, "169.254.169.254": false,
		"172.31.255.255": false, "172.32.0.1": true, "192.168.1.1": false, "::ffff:192.168.1.1": false,
		"::1": false, "fd00:ec2::254": false, "fe80::1": false, "64:ff9b::a00:1": false, "ff02::1": false,
		"0.0.0.0": false, "255.255.255.255": false,
	} {
		if Oeffentlich(netip.MustParseAddr(s)) != soll {
			t.Errorf("%s: erwartet %v", s, soll)
		}
	}
	if Oeffentlich(netip.Addr{}) {
		t.Error("ungültige Adresse gilt als öffentlich")
	}
}
