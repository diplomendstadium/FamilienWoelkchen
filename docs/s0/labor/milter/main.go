// Labor-Prototyp für den S0-Nachweis „Absenderkorrektur per Milter vor der
// DKIM-Signatur“ (SPEC.md 15.3). Nicht Teil einer Freigabe.
//
// Ein einziger Milter erledigt in fester Reihenfolge: Absenderkorrektur
// (Envelope und From), Entfernen von Sender-, Received- und fremden
// DKIM-Signature-Headern und danach die eigene DKIM-Signatur über den
// endgültigen Kopf und Rumpf.
//
// Aufruf:
//
//	milter -listen unix:/run/fw-milter/milter.sock -config labor.json
//	milter -hash '<id@example>' -secret-file geheim   (Prüfwert für Zuordnungen)
package main

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/textproto"
	"os"
	"strings"

	"github.com/emersion/go-milter"
	"github.com/emersion/go-msgauth/dkim"
)

const maxRumpf = 32 << 20

type konfig struct {
	Standard   string            `json:"standard"`    // Standardabsender des Sammelpostfachs
	Postfach   string            `json:"postfach"`    // SASL-Name des Sammelpostfachs
	Zuordnung  map[string]string `json:"zuordnung"`   // HMAC(Message-ID) -> Alias
	Domain     string            `json:"domain"`      // DKIM d=
	Selector   string            `json:"selector"`    // DKIM s=
	KeyFile    string            `json:"key_file"`    // PKCS#8-PEM (RSA oder Ed25519)
	SecretFile string            `json:"secret_file"` // Schlüssel für die Prüfwerte
	signer     crypto.Signer
	geheim     []byte
}

type kopfzeile struct{ name, wert string }

type sitzung struct {
	k       *konfig
	envFrom string
	authen  string
	kopf    []kopfzeile
	rumpf   bytes.Buffer
	zuGross bool
}

func pruefwert(geheim []byte, messageID string) string {
	m := hmac.New(sha256.New, geheim)
	m.Write([]byte(strings.TrimSpace(messageID)))
	return hex.EncodeToString(m.Sum(nil))
}

func adresse(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "<")
	s = strings.TrimSuffix(s, ">")
	return strings.ToLower(s)
}

func (s *sitzung) Connect(string, string, uint16, net.IP, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *sitzung) Helo(string, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *sitzung) MailFrom(from string, m *milter.Modifier) (milter.Response, error) {
	s.envFrom = adresse(from)
	s.authen = m.Macros["{auth_authen}"]
	return milter.RespContinue, nil
}

func (s *sitzung) RcptTo(string, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *sitzung) Header(name, wert string, _ *milter.Modifier) (milter.Response, error) {
	s.kopf = append(s.kopf, kopfzeile{name, wert})
	return milter.RespContinue, nil
}

func (s *sitzung) Headers(textproto.MIMEHeader, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *sitzung) BodyChunk(b []byte, _ *milter.Modifier) (milter.Response, error) {
	if s.rumpf.Len()+len(b) > maxRumpf {
		s.zuGross = true
		return milter.RespContinue, nil
	}
	s.rumpf.Write(b)
	return milter.RespContinue, nil
}

// korrektur liefert den Alias, auf den Envelope und From gesetzt werden, oder "".
func (s *sitzung) korrektur() string {
	if s.authen == "" || s.authen != s.k.Postfach || s.envFrom != s.k.Standard {
		return ""
	}
	var from, irt, refs []string
	for _, h := range s.kopf {
		switch strings.ToLower(h.name) {
		case "from":
			from = append(from, h.wert)
		case "in-reply-to":
			irt = append(irt, h.wert)
		case "references":
			refs = append(refs, h.wert)
		}
	}
	if len(from) != 1 {
		return ""
	}
	a, err := mail.ParseAddress(from[0])
	if err != nil || strings.ToLower(a.Address) != s.k.Standard {
		return "" // bewusst gewählter anderer Absender bleibt unverändert
	}
	var id string
	switch {
	case len(irt) == 1:
		id = strings.TrimSpace(irt[0])
	case len(irt) == 0 && len(refs) == 1:
		f := strings.Fields(refs[0])
		if len(f) > 0 {
			id = f[len(f)-1]
		}
	}
	if id == "" {
		return ""
	}
	return s.k.Zuordnung[pruefwert(s.k.geheim, id)]
}

func (s *sitzung) Body(m *milter.Modifier) (milter.Response, error) {
	if s.zuGross {
		return milter.RespTempFail, nil
	}
	alias := s.korrektur()
	zaehler := map[string]int{}
	var endKopf []kopfzeile
	for _, h := range s.kopf {
		n := textproto.CanonicalMIMEHeaderKey(h.name)
		zaehler[n]++
		idx := zaehler[n]
		switch n {
		case "Sender", "Received", "Dkim-Signature":
			if err := m.ChangeHeader(idx, h.name, ""); err != nil {
				return nil, err
			}
			continue
		case "From":
			if alias != "" {
				a, _ := mail.ParseAddress(h.wert)
				neu := (&mail.Address{Name: a.Name, Address: alias}).String()
				if err := m.ChangeHeader(idx, h.name, neu); err != nil {
					return nil, err
				}
				endKopf = append(endKopf, kopfzeile{h.name, neu})
				continue
			}
		}
		endKopf = append(endKopf, h)
	}
	if alias != "" {
		if err := m.ChangeFrom("<" + alias + ">"); err != nil {
			return nil, err
		}
	}
	var nachricht bytes.Buffer
	for _, h := range endKopf {
		fmt.Fprintf(&nachricht, "%s: %s\r\n", h.name, strings.ReplaceAll(h.wert, "\n", "\r\n"))
	}
	nachricht.WriteString("\r\n")
	nachricht.Write(s.rumpf.Bytes())
	sig, err := s.signatur(nachricht.Bytes())
	if err != nil {
		return nil, err
	}
	if err := m.InsertHeader(0, "DKIM-Signature", sig); err != nil {
		return nil, err
	}
	log.Printf("authen=%q envfrom=%s korrektur=%q kopfzeilen=%d rumpf=%d", s.authen, s.envFrom, alias, len(s.kopf), s.rumpf.Len())
	return milter.RespAccept, nil
}

func (s *sitzung) signatur(nachricht []byte) (string, error) {
	sg, err := dkim.NewSigner(&dkim.SignOptions{
		Domain:                 s.k.Domain,
		Selector:               s.k.Selector,
		Signer:                 s.k.signer,
		HeaderCanonicalization: dkim.CanonicalizationRelaxed,
		BodyCanonicalization:   dkim.CanonicalizationRelaxed,
		HeaderKeys:             []string{"From", "To", "Cc", "Subject", "Date", "Message-ID", "In-Reply-To", "References", "MIME-Version", "Content-Type", "Content-Transfer-Encoding"},
	})
	if err != nil {
		return "", err
	}
	if _, err := sg.Write(nachricht); err != nil {
		return "", err
	}
	if err := sg.Close(); err != nil {
		return "", err
	}
	v := strings.TrimPrefix(sg.Signature(), "DKIM-Signature: ")
	return strings.TrimRight(v, "\r\n"), nil
}

func (s *sitzung) Abort(*milter.Modifier) error {
	return nil
}

func ladeKonfig(pfad string) (*konfig, error) {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return nil, err
	}
	k := &konfig{}
	if err := json.Unmarshal(b, k); err != nil {
		return nil, err
	}
	k.Standard = strings.ToLower(k.Standard)
	pb, err := os.ReadFile(k.KeyFile)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(pb)
	if blk == nil {
		return nil, errors.New("kein PEM-Block im DKIM-Schlüssel")
	}
	key, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	sg, ok := key.(crypto.Signer)
	if !ok {
		return nil, errors.New("Schlüssel kann nicht signieren")
	}
	if _, isEd := key.(ed25519.PrivateKey); isEd {
		log.Print("Ed25519-Schlüssel")
	}
	k.signer = sg
	if k.geheim, err = os.ReadFile(k.SecretFile); err != nil {
		return nil, err
	}
	return k, nil
}

func main() {
	listen := flag.String("listen", "unix:/run/fw-milter/milter.sock", "unix:PFAD oder tcp:ADRESSE")
	konfPfad := flag.String("config", "labor.json", "Konfigurationsdatei")
	hash := flag.String("hash", "", "nur Prüfwert für diese Message-ID ausgeben")
	geheimPfad := flag.String("secret-file", "", "Schlüssel für -hash")
	flag.Parse()
	if *hash != "" {
		g, err := os.ReadFile(*geheimPfad)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(pruefwert(g, *hash))
		return
	}
	k, err := ladeKonfig(*konfPfad)
	if err != nil {
		log.Fatal(err)
	}
	netz, adr, _ := strings.Cut(*listen, ":")
	if netz == "unix" {
		_ = os.Remove(adr)
	}
	ln, err := net.Listen(netz, adr)
	if err != nil {
		log.Fatal(err)
	}
	if netz == "unix" {
		_ = os.Chmod(adr, 0o660)
	}
	srv := milter.Server{
		NewMilter: func() milter.Milter { return &sitzung{k: k} },
		Actions:   milter.OptAddHeader | milter.OptChangeHeader | milter.OptChangeFrom,
		Protocol:  milter.OptNoConnect | milter.OptNoHelo | milter.OptNoRcptTo,
	}
	log.Fatal(srv.Serve(ln))
}
