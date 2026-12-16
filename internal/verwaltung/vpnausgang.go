package verwaltung

// Geräteliste, Verbindungszeit und ausgehender Verkehr des Servers in der
// VPN-Verwaltung (SPEC.md 12.3).

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// sortiereGeraete ordnet die Geräte nach der letzten Verbindung: zuletzt
// gesehen zuerst, nie verbundene am Ende, Gleichstand nach Name.
func sortiereGeraete(l []geraetZeile) {
	c := collate.New(language.German, collate.IgnoreCase)
	slices.SortStableFunc(l, func(a, b geraetZeile) int {
		if a.handshake != b.handshake {
			if a.handshake > b.handshake {
				return -1
			}
			return 1
		}
		if k := c.CompareString(a.Name, b.Name); k != 0 {
			return k
		}
		return strings.Compare(a.ID, b.ID)
	})
}

// onlineText formatiert die Verbindungszeit („3,4 h“, „–“ ohne Messung) und
// nennt den ersten Messtag, solange die 14 Tage noch nicht erfasst sind.
func onlineText(o vpn.Online, now time.Time) (wert, seit string) {
	h, ok := o.StundenProTag()
	if !ok {
		return "–", ""
	}
	wert = strings.Replace(fmt.Sprintf("%.1f h", h), ".", ",", 1)
	ab := now.In(berlin).AddDate(0, 0, -(vpn.OnlineTage - 1)).Format("2006-01-02")
	if o.Seit > ab {
		if t, err := time.ParseInLocation("2006-01-02", o.Seit, berlin); err == nil {
			seit = t.Format("02.01.")
		}
	}
	return wert, seit
}

// tbText zeigt eine Datenmenge in TB (10¹² Byte), unter 1 TB in GB.
func tbText(b int64) string {
	if b < vpn.TB {
		return gbText(float64(b))
	}
	return strings.Replace(fmt.Sprintf("%.2f TB", float64(b)/vpn.TB), ".", ",", 1)
}

// zehntelText zeigt eine Schwelle in Zehntel-TB als Eingabewert („10“, „2,5“).
func zehntelText(z int) string {
	if z%10 == 0 {
		return strconv.Itoa(z / 10)
	}
	return fmt.Sprintf("%d,%d", z/10, z%10)
}

// zehntelLesen liest eine Eingabe in TB mit höchstens einer Nachkommastelle.
func zehntelLesen(s string) (int, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "TB"))
	s = strings.Replace(s, ",", ".", 1)
	ganz, bruch, hat := strings.Cut(s, ".")
	if ganz == "" || len(ganz) > 4 || (hat && len(bruch) != 1) {
		return 0, false
	}
	g, err := strconv.Atoi(ganz)
	if err != nil || g < 0 {
		return 0, false
	}
	z := g * 10
	if hat {
		b, err := strconv.Atoi(bruch)
		if err != nil || b < 0 {
			return 0, false
		}
		z += b
	}
	return z, z >= vpn.SchwelleMin && z <= vpn.SchwelleMax
}

type ausgangDaten struct {
	Monat, Bytes, Hochrechnung, Vormonat string
	Schwelle                             string
	// Ueber: Schwelle erreicht; HochUeber: Hochrechnung darüber.
	Ueber, HochUeber bool
	// Seit nennt den Beginn der Erfassung, solange der Monat nicht ganz
	// erfasst ist; Keine: noch keine Messung.
	Seit  string
	Keine bool
}

var monatsNamen = []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

func ausgangAnsicht(a vpn.Ausgang, now time.Time) ausgangDaten {
	d := ausgangDaten{Bytes: tbText(a.Bytes), Schwelle: zehntelText(a.Schwelle), Keine: a.Seit == 0}
	if t, err := time.ParseInLocation("2006-01", a.Monat, berlin); err == nil {
		d.Monat = fmt.Sprintf("%s %d", monatsNamen[t.Month()-1], t.Year())
	}
	if a.Hochrechnung > 0 {
		d.Hochrechnung = tbText(a.Hochrechnung)
		d.HochUeber = a.Hochrechnung > a.SchwelleBytes()
	}
	if a.Vormonat >= 0 {
		d.Vormonat = tbText(a.Vormonat)
	}
	d.Ueber = a.Seit > 0 && a.Bytes >= a.SchwelleBytes()
	if a.Seit > 0 && !a.MonatVollstaendig {
		d.Seit = zeit(time.Unix(a.Seit, 0))
	}
	return d
}

func (s *Server) vpnAusgangSchwelle(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "schwelle")
	if !ok {
		return
	}
	z, gueltig := zehntelLesen(f["schwelle"])
	if !gueltig {
		ss.Hinweis = "Die Warnschwelle muss eine Zahl zwischen 0,1 und 1.000 TB mit höchstens einer Nachkommastelle sein."
		redirect(w, r, "/#verkehr")
		return
	}
	if err := s.lokal(r.Context(), vpn.Socket, "ausgang.schwelle", map[string]int{"zehntel_tb": z}, nil); err != nil {
		ss.Hinweis = fachText(err, nichtErreichbar)
	} else {
		ss.Hinweis = "Die Warnschwelle ist jetzt " + zehntelText(z) + " TB im Monat."
	}
	redirect(w, r, "/#verkehr")
}
