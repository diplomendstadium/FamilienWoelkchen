package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Vorwarnung und Löschung inaktiver XMPP-Konten (v2.3) werden mit der Zahl
// gemeldet, nie mit Namen; ohne Ergebnis entsteht nichts.
func TestXMPPInaktivMelden(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{})
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{Gewarnt: 3, Geloescht: 101, Angekuendigt: 3})
	rows, err := l.ev.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r.Code] = r.Param
	}
	if len(got) != 2 || got["XMPP_KONTEN_INAKTIV"] != "3" || got["XMPP_KONTEN_GELOESCHT"] != "mehr" {
		t.Errorf("Ereignisse: %v", got)
	}
	// Eine neue Vorwarnung ist ein neues Ereignis (neue Mail).
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{Gewarnt: 3, Angekuendigt: 3})
	offen, _ := l.ev.Offen(ctx, "XMPP_KONTEN_INAKTIV")
	if len(offen) != 1 || offen[0].Anzahl != 1 {
		t.Errorf("Wiederholung: %+v", offen)
	}
	// Solange angekündigte Konten ausstehen oder der Stand unbekannt ist,
	// bleibt die Vorwarnung offen; danach ist sie erledigt.
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{Angekuendigt: 2})
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{Angekuendigt: -1})
	if offen, _ := l.ev.Offen(ctx, "XMPP_KONTEN_INAKTIV"); len(offen) != 1 {
		t.Errorf("zu früh erledigt: %+v", offen)
	}
	xmppInaktivMelden(ctx, l, xmpp.TagesErgebnis{Geloescht: 2})
	if offen, _ := l.ev.Offen(ctx, "XMPP_KONTEN_INAKTIV"); len(offen) != 0 {
		t.Errorf("nicht erledigt: %+v", offen)
	}
}
