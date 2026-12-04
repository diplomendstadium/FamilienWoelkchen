package broker

import (
	"context"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/benachrichtigung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

// MailZustellweg stellt Benachrichtigungen über den Maildienst lokal ins
// Sammelpostfach zu (SPEC.md 16.4); das funktioniert auch ohne
// Port-25-Nachweis.
type MailZustellweg struct {
	Domain string
	// Aufruf ist der lokale Socketaufruf (im Test ersetzbar).
	Aufruf func(ctx context.Context, socket, op string, args, aus any) error
}

// maxBenachrichtigung lässt im 8-KiB-Rahmen des Sockets Platz für JSON.
const maxBenachrichtigung = 6000

func (m MailZustellweg) Zustellen(ctx context.Context, n benachrichtigung.Nachricht) error {
	text := n.Text
	if len(text) > maxBenachrichtigung {
		// Am Zeilenende kürzen; das Adminpanel zeigt alle Ereignisse.
		text = text[:maxBenachrichtigung]
		if i := strings.LastIndexByte(text, '\n'); i > 0 {
			text = text[:i]
		}
		text += "\n\n… weitere Ereignisse stehen im Adminpanel.\n"
	}
	aufruf := m.Aufruf
	if aufruf == nil {
		aufruf = lokalrpc.Aufruf
	}
	return aufruf(ctx, mail.Socket, "benachrichtigung.zustellen", map[string]string{"betreff": n.Betreff, "text": text}, nil)
}

func (m MailZustellweg) Beschreibung() string {
	return "Benachrichtigungen gehen ins Sammelpostfach " + mail.SammelLokalteil + "@" + mail.Hostname(m.Domain) +
		" (lokal zugestellt, auch ohne Port-25-Nachweis). Ist es voll oder der Maildienst gestört, bleibt der Zustand hier sichtbar."
}
