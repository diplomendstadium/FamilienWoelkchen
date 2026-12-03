package selbsttest

import (
	"net/netip"
	"strings"
	"testing"
)

func TestFremdeDNSAdressen(t *testing.T) {
	erlaubt := []netip.Addr{netip.MustParseAddr("10.218.0.1"), netip.MustParseAddr("fd12:3456:789a:1::1")}
	ausgabe := strings.Join([]string{
		"UNCONN 0      0          127.0.0.1:53        0.0.0.0:*",
		"UNCONN 0      0      127.0.0.53%lo:53        0.0.0.0:*",
		"UNCONN 0      0         10.218.0.1:53        0.0.0.0:*",
		"UNCONN 0      0   [fd12:3456:789a:1::1]:53      [::]:*",
		"UNCONN 0      0              [::1]:53           [::]:*",
		"UNCONN 0      0            0.0.0.0:53        0.0.0.0:*",
		"LISTEN 0      4096            [::]:53           [::]:*",
		"UNCONN 0      0        203.0.113.5:53        0.0.0.0:*",
		"",
	}, "\n")
	got := fremdeDNSAdressen(ausgabe, erlaubt)
	if strings.Join(got, " ") != "0.0.0.0:53 [::]:53 203.0.113.5:53" {
		t.Fatal(got)
	}
	if fremdeDNSAdressen("", erlaubt) != nil {
		t.Fatal("leere Ausgabe")
	}
}
