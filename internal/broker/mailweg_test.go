package broker

import (
	"context"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/benachrichtigung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

func TestMailZustellweg(t *testing.T) {
	var got map[string]string
	w := MailZustellweg{Domain: "example.org", Aufruf: func(_ context.Context, socket, op string, args, _ any) error {
		if socket != mail.Socket || op != "benachrichtigung.zustellen" {
			t.Errorf("%s %s", socket, op)
		}
		got = args.(map[string]string)
		return nil
	}}
	lang := strings.Repeat("Ereigniszeile mit Erklärung und Abhilfe.\n", 400)
	if err := w.Zustellen(context.Background(), benachrichtigung.Nachricht{Betreff: "B", Text: lang}); err != nil {
		t.Fatal(err)
	}
	if len(got["text"]) > maxBenachrichtigung+100 || !strings.HasSuffix(got["text"], "stehen im Adminpanel.\n") || got["betreff"] != "B" {
		t.Errorf("gekürzt: %d Bytes", len(got["text"]))
	}
	if !strings.Contains(w.Beschreibung(), "sammelpostfach@mail.example.org") {
		t.Error(w.Beschreibung())
	}
}
