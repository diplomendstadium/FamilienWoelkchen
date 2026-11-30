package sshsig

import (
	"context"
	"errors"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
)

func TestVerify(t *testing.T) {
	k := testutil.NewKey(t, "t")
	msg := []byte("nachricht\n")
	sig := k.Sign(t, msg, "familienwoelkchen-release")
	req := Request{
		AllowedSigners: k.Public.AllowedSignersLine("familienwoelkchen-release", "familienwoelkchen-release") + "\n",
		Principal:      "familienwoelkchen-release", Namespace: "familienwoelkchen-release",
		Fingerprint: k.Public.Fingerprint(), Signature: sig, Message: msg,
	}
	if err := Verify(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	other := testutil.NewKey(t, "t")
	for name, mut := range map[string]func(*Request){
		"falscher Prinzipal":   func(r *Request) { r.Principal = "jemand" },
		"falscher Namespace":   func(r *Request) { r.Namespace = "familienwoelkchen-bootstrap" },
		"andere Nachricht":     func(r *Request) { r.Message = []byte("anders") },
		"falscher Fingerprint": func(r *Request) { r.Fingerprint = other.Public.Fingerprint() },
		"fremde Signers-Zeile": func(r *Request) {
			r.AllowedSigners = other.Public.AllowedSignersLine("familienwoelkchen-release", "familienwoelkchen-release") + "\n"
		},
		"Prinzipal-Muster": func(r *Request) { r.Principal = "*" },
		"leere Signatur":   func(r *Request) { r.Signature = nil },
	} {
		r := req
		mut(&r)
		if err := Verify(context.Background(), r); err == nil {
			t.Errorf("%s: hätte abgelehnt werden müssen", name)
		} else if name != "Prinzipal-Muster" && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Fehler %v ist kein ErrInvalid", name, err)
		}
	}
}
