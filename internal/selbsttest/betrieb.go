package selbsttest

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/reputation"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u2"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Prüfungen „Updates/Versionen“ und „Backupstatus“ (SPEC.md 16.2) aus dem
// Zustand der Betriebsdatenbank. Die Bewertung ist von der Datenquelle
// getrennt, damit sie ohne Server prüfbar ist.

// updateZustand ist der für die Bewertung nötige Update-Zustand.
type updateZustand struct {
	Installiert    string    // installierte Version laut Installationszustand
	Stand          *u1.Stand // nil: noch keine Freigabeprüfung gespeichert
	Fehlgeschlagen string    // zurückgenommene Version (u1.fehlgeschlagen)
	U2Erfolg       int64     // letzter erfolgreicher Debian-Updatelauf (Unix, 0: keiner)
	U2Seit         int64     // Beginn der Überwachung ohne bisherigen Erfolg (Unix, 0: unbekannt)
	Uhrzeit        string    // Beginn der täglichen Wartung
}

func datum(u int64) string {
	return time.Unix(u, 0).In(berlin()).Format("02.01.2006 15:04")
}

func berlin() *time.Location {
	if l, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return l
	}
	return time.UTC
}

// schlechter liefert den schwereren von zwei Status.
func schlechter(a, b string) string {
	rang := map[string]int{OK: 0, NichtPruefbar: 1, Hinweis: 2, Problem: 3}
	if rang[b] > rang[a] {
		return b
	}
	return a
}

func bewerteUpdates(now time.Time, z updateZustand) Pruefung {
	p := Pruefung{Bereich: "Updates", Titel: "Updates und Versionen", Status: OK}
	var text, schritte []string
	text = append(text, "Installiert ist Version "+z.Installiert+".")

	// U1: signierte FamilienWölkchen-Freigaben.
	switch {
	case z.Fehlgeschlagen != "":
		p.Status = schlechter(p.Status, Problem)
		text = append(text, "Das Update auf "+z.Fehlgeschlagen+" ist fehlgeschlagen und wurde zurückgenommen; es wird nicht täglich erneut versucht.")
		schritte = append(schritte, "Im Adminbereich unter „Updates“ die Ursache ansehen und das Update dort erneut starten oder auf die nächste Freigabe warten.")
	case z.Stand == nil || z.Stand.LetztePruefung.IsZero():
		p.Status = schlechter(p.Status, Hinweis)
		text = append(text, "Nach neuen Freigaben wurde noch nicht gesucht.")
		schritte = append(schritte, "Nichts zu tun: Die tägliche Wartung ab "+z.Uhrzeit+" Uhr sucht danach.")
	case z.Stand.FehlgeschlagenInFolge >= 3:
		p.Status = schlechter(p.Status, Problem)
		text = append(text, fmt.Sprintf("Die Suche nach neuen Freigaben ist %d-mal in Folge gescheitert (zuletzt erfolgreich: %s).",
			z.Stand.FehlgeschlagenInFolge, erfolgText(z.Stand.LetzterErfolg)))
		schritte = append(schritte, "Im Adminbereich unter „Updates“ den Grund ansehen; meist ist die Verbindung zu GitHub gestört.")
	default:
		t := "Freigaben zuletzt geprüft am " + datum(z.Stand.LetztePruefung.Unix()) + "."
		if !z.Stand.Hoechste.IsZero() && z.Installiert != "" {
			if inst, err := version.Parse(z.Installiert); err == nil && version.Less(inst, z.Stand.Hoechste) {
				t += " Version " + z.Stand.Hoechste.String() + " ist verfügbar und wird nach der eingestellten Wartezeit installiert."
			}
		}
		text = append(text, t)
	}

	// U2: Debian- und externe Komponentenupdates.
	ref := z.U2Erfolg
	if ref == 0 {
		ref = z.U2Seit
	}
	switch {
	case ref != 0 && now.Sub(time.Unix(ref, 0)) > u2.Frist:
		p.Status = schlechter(p.Status, Problem)
		if z.U2Erfolg == 0 {
			text = append(text, "Seit der Installation hat noch kein Wartungslauf die Debian-Updates erfolgreich installiert.")
		} else {
			text = append(text, "Debian-Updates liefen zuletzt am "+datum(z.U2Erfolg)+" erfolgreich, vor mehr als drei Tagen.")
		}
		schritte = append(schritte, "Im Adminbereich unter „Updates“ den letzten Wartungslauf ansehen; Sicherheitsupdates kommen nur über ihn.")
	case z.U2Erfolg == 0:
		p.Status = schlechter(p.Status, Hinweis)
		text = append(text, "Debian-Updates: noch kein Wartungslauf seit der Installation.")
		if len(schritte) == 0 {
			schritte = append(schritte, "Nichts zu tun: Der erste Wartungslauf beginnt ab "+z.Uhrzeit+" Uhr.")
		}
	default:
		text = append(text, "Debian-Updates zuletzt erfolgreich am "+datum(z.U2Erfolg)+".")
	}
	p.Text = strings.Join(text, " ")
	p.Schritt = strings.Join(schritte, " ")
	return p
}

func erfolgText(t time.Time) string {
	if t.IsZero() {
		return "noch nie"
	}
	return datum(t.Unix())
}

// bewerteSicherung bewertet den Backupstatus (SPEC.md 17.1, 17.2): Hinweis,
// solange kein Vollbackup heruntergeladen wurde oder die Erinnerungsfrist
// überschritten ist. Ein fehlendes Vollbackup ist kein Betriebsfehler.
func bewerteSicherung(now time.Time, letztesVoll int64, tage int) Pruefung {
	p := Pruefung{Bereich: "Sicherung", Titel: "Backupstatus"}
	switch {
	case letztesVoll == 0:
		p.Status = Hinweis
		p.Text = "Es wurde noch kein Vollbackup vollständig ausgeliefert."
		p.Schritt = "Falls noch kein Sicherungsschlüssel hinterlegt ist: sudo familienwoelkchen sicherungsschluessel neu. Dann im Adminbereich unter „Sicherung“ ein Vollbackup herunterladen."
	case tage > 0 && now.Sub(time.Unix(letztesVoll, 0)) > time.Duration(tage)*24*time.Hour:
		p.Status = Hinweis
		p.Text = fmt.Sprintf("Das letzte Vollbackup ist vom %s, älter als die eingestellten %d Tage.", datum(letztesVoll), tage)
		p.Schritt = "Im Adminbereich unter „Sicherung“ ein neues Vollbackup herunterladen."
	default:
		p.Status = OK
		p.Text = "Letztes vollständig ausgeliefertes Vollbackup am " + datum(letztesVoll) + "."
	}
	return p
}

// betrieb liest den Zustand aus der Betriebsdatenbank und fügt beide
// Prüfungen an. Ohne Datenbank sind sie ehrlich „nicht prüfbar“.
func (r *runner) betrieb(ctx context.Context, db *sql.DB) {
	if db == nil {
		for _, p := range []Pruefung{{Bereich: "Updates", Titel: "Updates und Versionen"}, {Bereich: "Sicherung", Titel: "Backupstatus"}} {
			p.Status, p.Text, p.Schritt = NichtPruefbar, "Die Betriebsdatenbank war nicht lesbar.", "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen und den Selbsttest wiederholen."
			r.add(p)
		}
		return
	}
	z := updateZustand{Installiert: r.st.Version, Uhrzeit: betriebdb.Einstellung(ctx, db, "wartung.uhrzeit", "04:00"),
		Fehlgeschlagen: betriebdb.Einstellung(ctx, db, "u1.fehlgeschlagen", "")}
	if s, ok, err := u1.LeseStand(ctx, db); err == nil && ok {
		z.Stand = &s
	}
	z.U2Erfolg, _ = strconv.ParseInt(betriebdb.Einstellung(ctx, db, "u2.letzter_erfolg", "0"), 10, 64)
	z.U2Seit, _ = strconv.ParseInt(betriebdb.Einstellung(ctx, db, "u2.ueberwachung_seit", "0"), 10, 64)
	r.add(bewerteUpdates(r.now, z))
	letzte, _ := strconv.ParseInt(betriebdb.Einstellung(ctx, db, "sicherung.letztes_voll", "0"), 10, 64)
	tage, _ := strconv.Atoi(betriebdb.Einstellung(ctx, db, "sicherung.erinnerung_tage", "30"))
	r.add(bewerteSicherung(r.now, letzte, tage))
	es, err := reputation.Lesen(ctx, db)
	r.add(bewerteReputation(r.now, es, err))
}

// bewerteReputation zeigt den Stand der letzten täglichen Reputationsprüfung
// (SPEC.md 16.3); der Selbsttest fragt die Listen nicht selbst ab.
func bewerteReputation(now time.Time, es []reputation.Ergebnis, err error) Pruefung {
	p := Pruefung{Bereich: "Mail", Titel: "Reputation der Server-IP (Sperrlisten)"}
	z := reputation.Zusammenfassen(es)
	switch {
	case err != nil:
		p.Status, p.Text = NichtPruefbar, "Der gespeicherte Stand war nicht lesbar."
	case len(es) == 0:
		p.Status, p.Text = Hinweis, "Noch nicht geprüft; die Prüfung läuft täglich zwischen 05:00 und 05:30 Uhr."
		p.Schritt = "Im Adminbereich „Reputation jetzt prüfen“ wählen oder bis morgen warten."
	case z.Gelistet > 0:
		p.Status, p.Text = Problem, z.Text()+". Empfänger, die diese Listen nutzen, lehnen Mails des Servers ab."
		p.Schritt = "In der Übersicht des Adminbereichs je Liste die Austragung beantragen."
	case z.Unbekannt > 0:
		p.Status, p.Text = Hinweis, z.Text()+"."
	default:
		p.Status, p.Text = OK, z.Text()+"."
	}
	if len(es) > 0 && err == nil {
		alt := now.Sub(time.Unix(es[0].Geprueft, 0))
		p.Text += " Geprüft am " + datum(es[0].Geprueft) + "; Spamhaus und Domainlisten sind nicht enthalten."
		if alt > 48*time.Hour && p.Status == OK {
			p.Status, p.Schritt = Hinweis, "Die letzte Prüfung ist älter als zwei Tage; die Aufträge im Adminbereich ansehen."
		}
	}
	return p
}
