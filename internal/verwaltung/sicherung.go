package verwaltung

// Adminseite „Sicherung“ (SPEC.md 17): Empfängerschlüssel, kleine lokale
// Archive mit 48-Stunden-Frist, Download nur mit frischer Bestätigung,
// Erinnerung an das Vollbackup.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// archivDir ist das Verzeichnis der lokalen Archive (Tests ersetzen es).
var archivDir = sicherung.ArchivDir

type archivZeile struct {
	ID                                int64
	Erstellt, LaeuftAb, Groesse, Text string
	Abrufbar                          bool
}

type sicherungDaten struct {
	BrokerFehler      bool
	EmpfaengerGesetzt bool
	Empfaenger        string // gekürzt
	EmpfaengerAlt     bool   // klassisch, ohne Schutz vor Quantencomputern
	Archive           []archivZeile
	Laeuft            bool
	JobText           string
	JobKlasse         string
	LetztesVoll       string
	Geprueft          string // letzte bestandene Prüfung mit restore --pruefen
	NieGesichert      string
	Faellig           bool
	Tage              int
	TageAuswahl       []int
	Komponenten       []string
	Ausschluesse      []string
	// Auswahl von Nextcloud und Mail für kleine Sicherungen (SPEC.md 17.1, 17.3).
	NextcloudVorhanden bool
	NextcloudAn        bool
	MailVorhanden      bool
	MailAn             bool
	// Vollbackup (SPEC.md 17.2).
	VollLaeuft bool
	VollText   string
	VollKlasse string
	// Umzug: Der Server ist für einen Umzug angehalten (SPEC.md 17.6).
	Umzug *umzugDaten
	// UmzugText nennt einen gescheiterten Versuch, ihn abzubrechen.
	UmzugText string
	// Neuinstallation sind die Optionen, die auf einem frischen Server
	// dieselben Komponenten einrichten.
	Neuinstallation string
}

type umzugDaten struct {
	Seit          string
	Fertig, Endet bool
	Warteschlange int
}

func groesseText(b int64) string {
	switch {
	case b < 1<<10:
		return fmt.Sprintf("%d Byte", b)
	case b < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
}

func (s *Server) sicherungDaten(ctx context.Context) (sicherungDaten, int) {
	d := sicherungDaten{Ausschluesse: sicherung.Ausschluesse,
		Komponenten: []string{sicherung.Betrieb{}.Titel()}}
	for _, t := range []int{7, 14, 21, 30, 45, 60, 90} {
		d.TageAuswahl = append(d.TageAuswahl, t)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, "status.sicherung", nil)
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d, 0
	}
	b, _ := json.Marshal(r.Daten)
	var roh struct {
		Empfaenger        string              `json:"empfaenger"`
		EmpfaengerGesetzt bool                `json:"empfaenger_gesetzt"`
		ErinnerungTage    int                 `json:"erinnerung_tage"`
		LetztesVoll       int64               `json:"letztes_voll"`
		Faellig           bool                `json:"erinnerung_faellig"`
		Geprueft          *sicherung.Geprueft `json:"geprueft"`
		Archive           []sicherung.Archiv  `json:"archive"`
		Job               *job.Job            `json:"job"`
		VollJob           *job.Job            `json:"voll_job"`
		Nextcloud         bool                `json:"nextcloud"`
		NextcloudInst     bool                `json:"nextcloud_installiert"`
		Weitere           []string            `json:"weitere"`
		Mail              bool                `json:"mail"`
		MailInst          bool                `json:"mail_installiert"`

		Umzug           *sicherung.UmzugStand `json:"umzug"`
		UmzugEnde       *job.Job              `json:"umzug_ende"`
		Neuinstallation string                `json:"neuinstallation"`
	}
	if json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d, 0
	}
	d.EmpfaengerAlt = roh.EmpfaengerGesetzt && !sicherung.Quantensicher(roh.Empfaenger)
	d.EmpfaengerGesetzt, d.Empfaenger, d.Tage, d.Faellig = roh.EmpfaengerGesetzt, sicherung.Kurz(roh.Empfaenger), roh.ErinnerungTage, roh.Faellig
	d.NextcloudVorhanden, d.NextcloudAn = roh.NextcloudInst, roh.Nextcloud
	d.Ausschluesse = append([]string{}, sicherung.Ausschluesse...)
	if d.NextcloudVorhanden && d.NextcloudAn {
		d.Komponenten = append(d.Komponenten, "Nextcloud (Konten mit Zwei-Faktor-Daten, Freigaben, Notizen und Dateien)")
		d.Ausschluesse = append(d.Ausschluesse, sicherung.AusschlussNextcloudTeile)
	} else if d.NextcloudVorhanden {
		d.Ausschluesse = append(d.Ausschluesse, sicherung.AusschlussNextcloudAbgewaehlt)
	}
	d.Komponenten = append(d.Komponenten, roh.Weitere...)
	d.MailVorhanden, d.MailAn = roh.MailInst, roh.Mail
	if d.MailVorhanden && d.MailAn {
		d.Komponenten = append(d.Komponenten, mail.SicherungAdapter{}.Titel())
	} else if d.MailVorhanden {
		d.Ausschluesse = append(d.Ausschluesse, sicherung.AusschlussMailAbgewaehlt)
	}
	d.LetztesVoll = "noch keines"
	if roh.LetztesVoll > 0 {
		d.LetztesVoll = datum(roh.LetztesVoll)
	}
	d.NieGesichert = sicherung.NieGesichert
	if g := roh.Geprueft; g != nil {
		von := g.Erstellt
		if t, err := time.Parse(time.RFC3339, von); err == nil {
			von = datum(t.Unix())
		}
		d.Geprueft = datum(g.Zeit) + " (" + g.Art + " vom " + von + ")"
	}
	now := s.cfg.Now()
	for _, a := range roh.Archive {
		z := archivZeile{ID: a.ID, Erstellt: datum(a.Erstellt), LaeuftAb: datum(a.LaeuftAb), Groesse: groesseText(a.Bytes)}
		switch {
		case a.Zustand == "bereit" && now.Unix() < a.LaeuftAb:
			z.Abrufbar, z.Text = true, "abrufbar bis "+z.LaeuftAb
		case a.Zustand == "fehlt":
			z.Text = "Datei fehlt auf dem Server, neu erstellen"
		case a.Zustand == "geloescht":
			z.Text = "nach 48 Stunden gelöscht"
		default:
			z.Text = "abgelaufen, Zugriff gesperrt"
		}
		d.Archive = append(d.Archive, z)
	}
	refresh := 0
	d.Neuinstallation = roh.Neuinstallation
	endet := roh.UmzugEnde != nil && !job.IsFinal(roh.UmzugEnde.Zustand)
	if u := roh.Umzug; u != nil || endet {
		d.Umzug = &umzugDaten{Endet: endet}
		if u != nil {
			d.Umzug.Seit, d.Umzug.Fertig, d.Umzug.Warteschlange = datum(u.Seit), u.Fertig, u.Warteschlange
		}
		if endet {
			refresh = 3
		}
	} else if j := roh.UmzugEnde; j != nil && j.Zustand == job.Failed {
		d.UmzugText = "Nach dem abgebrochenen Umzug starteten nicht alle Dienste. „Selbsttest“ zeigt, welcher fehlt."
	}
	if j := roh.Job; j != nil {
		switch {
		case !job.IsFinal(j.Zustand):
			d.Laeuft, d.JobText, d.JobKlasse, refresh = true, "Sicherung wird erstellt …", "warn", 3
		case j.Zustand == job.Failed:
			d.JobText, d.JobKlasse = "Letzte Sicherung fehlgeschlagen ("+j.Fehlercode+").", "schlecht"
			if j.Fehlercode == "SICHERUNG_KEIN_EMPFAENGER" {
				d.JobText = "Letzte Sicherung fehlgeschlagen: Es ist noch kein Empfängerschlüssel hinterlegt."
			}
			if j.Fehlercode == "SICHERUNG_ZU_GROSS" {
				d.JobText = "Letzte Sicherung fehlgeschlagen: Das Archiv wäre größer als 256 MiB oder die Ablage (512 MiB) ist voll. Es wird nicht gekürzt; bitte ältere Archive ablaufen lassen oder das Vollbackup verwenden."
			}
		}
	}
	if j := roh.VollJob; j != nil {
		switch {
		case !job.IsFinal(j.Zustand):
			d.VollLaeuft, d.VollText, d.VollKlasse = true, "Ein Vollbackup wird gerade übertragen ("+strconv.Itoa(j.Fortschritt/10)+" %).", "warn"
		case j.Zustand == job.Failed:
			d.VollText, d.VollKlasse = "Das letzte Vollbackup wurde nicht vollständig ausgeliefert ("+j.Fehlercode+"). Es zählt nicht als Sicherung.", "schlecht"
		}
	}
	return d, refresh
}

func (s *Server) sicherungSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d, refresh := s.sicherungDaten(r.Context())
	if d.VollLaeuft && refresh == 0 {
		refresh = 10
	}
	s.renderRefresh(w, http.StatusOK, "sicherung", "Sicherung", ss, "", d, refresh)
}

func (s *Server) sicherungErstellen(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.adminPost(w, r)
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "sicherung-klein"}); !ok {
		ss.Hinweis = "Die Sicherung konnte nicht gestartet werden (Systembroker nicht erreichbar)."
	}
	redirect(w, r, "/sicherung")
}

// sicherungAuswahl speichert, ob kleine Sicherungen Nextcloud und Mail
// enthalten; das Formular enthält nur die installierten Komponenten.
func (s *Server) sicherungAuswahl(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "nextcloud", "mail")
	if !ok {
		return
	}
	if !sicherung.AuswahlWert(f["nextcloud"]) || !sicherung.AuswahlWert(f["mail"]) || f["nextcloud"]+f["mail"] == "" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Auswahl.")
		return
	}
	args := map[string]string{}
	for _, k := range []string{"nextcloud", "mail"} {
		if f[k] != "" {
			args[k] = f[k]
		}
	}
	if _, ok := s.brokerOK(r.Context(), "sicherung.auswahl", args); ok {
		ss.Hinweis = "Auswahl gespeichert."
	}
	redirect(w, r, "/sicherung")
}

func (s *Server) sicherungErinnerung(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "tage")
	if !ok {
		return
	}
	n, err := strconv.Atoi(f["tage"])
	if err != nil || n < 7 || n > 90 {
		s.fehler(w, r, http.StatusBadRequest, "Die Frist muss zwischen 7 und 90 Tagen liegen.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "sicherung.erinnerung", map[string]int{"tage": n}); ok {
		ss.Hinweis = "Frist gespeichert."
	}
	redirect(w, r, "/sicherung")
}

// sicherungUmzugEnde bricht einen Umzug ab: Alle angehaltenen Dienste starten
// wieder (Auftrag umzug-ende).
func (s *Server) sicherungUmzugEnde(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.adminPost(w, r)
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": sicherung.UmzugEndeJob}); !ok {
		ss.Hinweis = "Der Umzug ließ sich nicht abbrechen (Systembroker nicht erreichbar). Bitte erneut versuchen."
	}
	redirect(w, r, "/sicherung")
}

// sicherungHerunterladen liefert ein Archiv nach frischer Bestätigung aus
// (SPEC.md 17.3): keine statischen Pfade, kein Geheimnis in der URL.
func (s *Server) sicherungHerunterladen(w http.ResponseWriter, r *http.Request) {
	_, f, ok := s.adminSensibel(w, r, "id")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(f["id"], 10, 64)
	if err != nil || id <= 0 {
		s.fehler(w, r, http.StatusBadRequest, "Unbekanntes Archiv.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	resp, err := s.cfg.Broker(ctx, "sicherung.datei", map[string]int64{"id": id})
	cancel()
	if err != nil || !resp.OK {
		s.fehler(w, r, http.StatusNotFound, "Das Archiv ist abgelaufen, gelöscht oder unbekannt.")
		return
	}
	b, _ := json.Marshal(resp.Daten)
	var a sicherung.Archiv
	if json.Unmarshal(b, &a) != nil || !sicherung.GueltigerDateiname(a.Datei) {
		s.fehler(w, r, http.StatusNotFound, "Das Archiv ist nicht verfügbar.")
		return
	}
	fd, err := syscall.Open(filepath.Join(archivDir, a.Datei), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		s.fehler(w, r, http.StatusNotFound, "Das Archiv ist nicht verfügbar.")
		return
	}
	file := os.NewFile(uintptr(fd), a.Datei)
	defer file.Close()
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != a.Bytes {
		s.fehler(w, r, http.StatusNotFound, "Das Archiv ist nicht verfügbar.")
		return
	}
	name := "familienwoelkchen-sicherung-" + time.Unix(a.Erstellt, 0).In(berlin).Format("2006-01-02-1504") + ".age"
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Minute))
	io.Copy(w, file)
}

// vollVerbinden ist im Test ersetzbar.
var vollVerbinden = func(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", sicherung.VollSocket)
}

// vollWartezeit begrenzt das Warten auf Dienst und Vorbereitung.
var vollWartezeit = struct{ Start, Kopf time.Duration }{30 * time.Second, 15 * time.Minute}

// sicherungVoll streamt ein Vollbackup direkt verschlüsselt an den Browser
// (SPEC.md 17.2): frische Bestätigung, kein Geheimnis in der URL, keine
// Kopie auf dem Server. Erst wenn alle Bytes ausgeliefert sind, meldet die
// Verwaltung den Erfolg an den Dienst.
func (s *Server) sicherungVoll(w http.ResponseWriter, r *http.Request) {
	_, f, ok := s.adminSensibel(w, r, "nextcloud", "mail", "umzug")
	if !ok {
		return
	}
	for _, k := range []string{"nextcloud", "mail", "umzug"} {
		if f[k] != "" && f[k] != "an" {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Auswahl.")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	args := map[string]bool{"nextcloud": f["nextcloud"] == "an", "mail": f["mail"] == "an"}
	if f["umzug"] == "an" {
		args["umzug"] = true
	}
	resp, err := s.cfg.Broker(ctx, "sicherung.voll.starten", args)
	cancel()
	if err != nil || !resp.OK {
		s.fehler(w, r, http.StatusServiceUnavailable, "Das Vollbackup konnte nicht gestartet werden (Systembroker nicht erreichbar).")
		return
	}
	b, _ := json.Marshal(resp.Daten)
	var start struct {
		Token  string `json:"token"`
		Fehler string `json:"fehler"`
	}
	json.Unmarshal(b, &start)
	switch {
	case start.Fehler == "SICHERUNG_KEIN_EMPFAENGER":
		s.fehler(w, r, http.StatusConflict, "Zuerst im Terminal einen Sicherungsschlüssel hinterlegen (sudo familienwoelkchen sicherungsschluessel neu); ohne ihn kann der Server nichts verschlüsseln.")
		return
	case start.Fehler == "SICHERUNG_VOLL_BELEGT":
		s.fehler(w, r, http.StatusConflict, "Gerade läuft schon ein Vollbackup, ein Update oder eine kleine Sicherung. Bitte danach erneut starten.")
		return
	case len(start.Token) != 64:
		s.fehler(w, r, http.StatusServiceUnavailable, "Das Vollbackup konnte nicht gestartet werden.")
		return
	}
	// Der Dienst startet gerade; kurz auf seinen Socket warten.
	var c net.Conn
	frist := time.Now().Add(vollWartezeit.Start)
	for {
		if c, err = vollVerbinden(r.Context()); err == nil || time.Now().After(frist) || r.Context().Err() != nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, "Der Sicherungsdienst ist nicht erreichbar; es wurde nichts gesperrt.")
		return
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if sicherung.SchreibeToken(c, start.Token) != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, "Der Sicherungsdienst ist nicht erreichbar.")
		return
	}
	// Sperren, Dumps und Größenbestimmung brauchen bei großen Beständen
	// einige Zeit.
	c.SetDeadline(time.Now().Add(vollWartezeit.Kopf))
	br := bufio.NewReaderSize(c, 64<<10)
	k, err := sicherung.LeseKopf(br)
	if err != nil || k.Fehler != "" {
		code := k.Fehler
		if code == "" {
			code = "SICHERUNG_VOLL_ABGEBROCHEN"
		}
		s.fehler(w, r, http.StatusInternalServerError, "Das Vollbackup konnte nicht erstellt werden ("+code+"). Sperren sind aufgehoben; es wurde nichts verändert.")
		return
	}
	c.SetDeadline(time.Time{})
	name := "familienwoelkchen-vollbackup-" + s.cfg.Now().In(berlin).Format("2006-01-02-1504") + ".age"
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Content-Length", strconv.FormatInt(k.Laenge, 10))
	h.Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Time{})
	w.WriteHeader(http.StatusOK)
	n, _ := io.CopyN(w, br, k.Laenge)
	if rc.Flush() != nil {
		n = 0
	}
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	sicherung.SchreibeFertig(c, n)
}
