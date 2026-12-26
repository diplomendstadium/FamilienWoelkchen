package verwaltung

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/schutz"
)

func (s *Server) routes() {
	m := http.NewServeMux()
	m.HandleFunc("GET /stil.css", s.stil)
	m.HandleFunc("GET /{$}", s.start)
	m.HandleFunc("GET /anmelden", s.anmeldenForm)
	m.HandleFunc("POST /anmelden", s.anmelden)
	m.HandleFunc("GET /anmelden/faktor", s.faktorForm)
	m.HandleFunc("POST /anmelden/faktor", s.faktor)
	m.HandleFunc("GET /einrichtung/passwort", s.erstwechselForm)
	m.HandleFunc("POST /einrichtung/passwort", s.erstwechsel)
	m.HandleFunc("GET /einrichtung/faktor", s.totpForm)
	m.HandleFunc("GET /einrichtung/faktor/qr.png", s.totpQR)
	m.HandleFunc("POST /einrichtung/faktor", s.totpAktivieren)
	m.HandleFunc("GET /einrichtung/codes", s.codesZeigen)
	m.HandleFunc("POST /abmelden", s.abmelden)
	m.HandleFunc("GET /konto", s.kontoSeite)
	m.HandleFunc("POST /konto/passwort", s.passwortAendern)
	m.HandleFunc("POST /konto/codes-neu", s.codesNeu)
	m.HandleFunc("POST /konto/faktor-ersetzen", s.faktorErsetzen)
	m.HandleFunc("POST /konto/faktor-entfernen", s.faktorEntfernen)
	m.HandleFunc("GET /bestaetigen", s.bestaetigenForm)
	m.HandleFunc("POST /bestaetigen", s.bestaetigen)
	m.HandleFunc("GET /api/v1/sitzung", s.apiSitzung)
	m.HandleFunc("GET /api/v1/status", s.apiStatus)
	m.HandleFunc("GET /api/v1/ereignisse", s.apiEreignisse)
	m.HandleFunc("POST /ereignis/behoben", s.ereignisBehoben)
	m.HandleFunc("GET /selbsttest", s.selbsttestSeite)
	m.HandleFunc("POST /selbsttest", s.selbsttestStarten)
	m.HandleFunc("POST /reputation", s.reputationStarten)
	m.HandleFunc("POST /selbsttest/abbrechen", s.selbsttestAbbrechen)
	m.HandleFunc("GET /benachrichtigungen", s.benachrichtigungenSeite)
	m.HandleFunc("POST /benachrichtigungen", s.benachrichtigungenSetzen)
	m.HandleFunc("GET /updates", s.updatesSeite)
	m.HandleFunc("GET /updates/stand", s.updatesStand)
	m.HandleFunc("GET /updates.js", s.skriptFuer("admin", "updates.js"))
	m.HandleFunc("POST /updates/sofort", s.updatesSofort)
	m.HandleFunc("POST /updates/verzoegerung", s.updatesVerzoegerung)
	m.HandleFunc("POST /updates/uhrzeit", s.updatesUhrzeit)
	m.HandleFunc("POST /updates/luecke", s.updatesLuecke)
	m.HandleFunc("GET /sicherung", s.sicherungSeite)
	m.HandleFunc("GET /nextcloud", s.nextcloudSeite)
	m.HandleFunc("GET /etherpad", s.etherpadSeite)
	m.HandleFunc("POST /etherpad/aktion", s.etherpadAktion)
	m.HandleFunc("POST /etherpad/abwaehlen", s.etherpadAbwaehlen)
	m.HandleFunc("POST /etherpad/waehlen", s.etherpadWaehlen)
	m.HandleFunc("POST /nextcloud/waehlen", s.nextcloudWaehlen)
	m.HandleFunc("POST /nextcloud/abwaehlen", s.nextcloudAbwaehlen)
	m.HandleFunc("POST /etherpad/vergroessern", s.etherpadVergroessern)
	m.HandleFunc("POST /nextcloud/vergroessern", s.nextcloudVergroessern)
	m.HandleFunc("POST /dns-filter", s.dnsFilterWaehlen)
	m.HandleFunc("POST /tor", s.torWaehlen)
	m.HandleFunc("GET /lernen", s.lernenSeite)
	m.HandleFunc("GET /torfreigaben", s.torFreigabenSeite)
	m.HandleFunc("POST /torfreigaben", s.torFreigabenAuftrag)
	m.HandleFunc("POST /torfreigaben/vergroessern", s.torFreigabenVergroessern)
	m.HandleFunc("GET /xmpp", s.xmppSeite)
	m.HandleFunc("POST /xmpp", s.xmppAuftrag)
	m.HandleFunc("POST /xmpp/konto", s.xmppKonto)
	m.HandleFunc("POST /xmpp/block", s.xmppBlock)
	m.HandleFunc("POST /xmpp/pin", s.xmppPIN)
	m.HandleFunc("POST /xmpp/foederation", s.xmppFoederation)
	m.HandleFunc("POST /xmpp/vergroessern", s.xmppVergroessern)
	m.HandleFunc("POST /lernen", s.lernenAuftragStarten)
	m.HandleFunc("POST /lernen/konto", s.lernenKontoAktion)
	m.HandleFunc("POST /lernen/stapel", s.lernenStapelAktion)
	m.HandleFunc("GET /abkuerzungen", s.abkuerzungSeite)
	m.HandleFunc("POST /abkuerzungen", s.abkuerzungAktion)
	m.HandleFunc("POST /impressum", s.impressumSetzen)
	m.HandleFunc("POST /erscheinungsbild", s.erscheinungsbildSetzen)
	m.HandleFunc("POST /sicherung/erstellen", s.sicherungErstellen)
	m.HandleFunc("POST /sicherung/erinnerung", s.sicherungErinnerung)
	m.HandleFunc("POST /sicherung/auswahl", s.sicherungAuswahl)
	m.HandleFunc("POST /sicherung/herunterladen", s.sicherungHerunterladen)
	m.HandleFunc("POST /sicherung/voll", s.sicherungVoll)
	m.HandleFunc("POST /sicherung/umzug-ende", s.sicherungUmzugEnde)
	m.HandleFunc("GET /geraete/neu", s.vpnNeuForm)
	m.HandleFunc("POST /geraete/neu", s.vpnNeu)
	m.HandleFunc("GET /geraete/{id}", s.vpnGeraet)
	m.HandleFunc("GET /geraete/{id}/konfig", s.vpnGeraetKonfig)
	m.HandleFunc("POST /geraete/{id}", s.vpnGeraetAktion)
	m.HandleFunc("POST /freigeben", s.vpnFreigeben)
	m.HandleFunc("POST /verkehr", s.vpnAusgangSchwelle)
	m.HandleFunc("GET /dns", s.vpnDNS)
	m.HandleFunc("POST /dns", s.vpnDNSAktion)
	m.HandleFunc("GET /anleitungen", s.vpnAnleitungen)
	m.HandleFunc("GET /mixer", s.vpnAnbieter)
	m.HandleFunc("POST /mixer", s.vpnAnbieterAktion)
	// Frühere Adresse der Seite (bis v1.9 „VPN-Anbieter“); 308 erhält bei
	// einem Formular aus einem noch offenen alten Tab die Methode.
	m.HandleFunc("/anbieter", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/mixer", http.StatusPermanentRedirect)
	})
	m.HandleFunc("GET /qr.js", s.skript("qr.js"))
	m.HandleFunc("GET /vpn.js", s.skript("vpn.js"))
	m.HandleFunc("POST /domains", s.mailDomainNeu)
	m.HandleFunc("POST /port25", s.mailPort25)
	m.HandleFunc("POST /pruefung", s.mailPruefungBeenden)
	m.HandleFunc("GET /domains/{id}", s.mailDomain)
	m.HandleFunc("POST /domains/{id}", s.mailDomainAktion)
	m.HandleFunc("POST /postfaecher/neu", s.mailPostfachNeu)
	m.HandleFunc("GET /postfaecher/{id}", s.mailPostfach)
	m.HandleFunc("POST /postfaecher/{id}", s.mailPostfachAktion)
	m.HandleFunc("POST /testbloecke/neu", s.mailTestblockNeu)
	m.HandleFunc("GET /testbloecke/{id}", s.mailTestblock)
	m.HandleFunc("POST /testbloecke/{id}", s.mailTestblockAktion)
	m.HandleFunc("GET /neu", s.torNeuForm)
	m.HandleFunc("POST /freigaben/neu", s.torNeu)
	m.HandleFunc("POST /freigaben/{id}/teil", s.torTeil)
	m.HandleFunc("POST /freigaben/{id}/fertig", s.torFertig)
	m.HandleFunc("POST /freigaben/{id}/beenden", s.torBeenden)
	m.HandleFunc("GET /tordateien.js", s.skriptFuer(DienstTorDateien, "tordateien.js"))
	m.HandleFunc("GET /age.js", s.torAgeJS)
	m.HandleFunc("GET /age-lizenzen.txt", s.torAgeJS)
	m.HandleFunc("GET /woerter.txt", s.torWoerter)
	m.HandleFunc("GET /gps", s.gpsKomponenteSeite)
	m.HandleFunc("POST /gps", s.gpsKomponenteAuftrag)
	m.HandleFunc("GET /geraeteliste", s.gpsGeraete)
	m.HandleFunc("POST /geraeteliste/neu", s.gpsNeu)
	m.HandleFunc("POST /geraeteliste/{id}", s.gpsAktion)
	m.HandleFunc("POST /links/neu", s.gpsFreigeben)
	m.HandleFunc("POST /links/beenden", s.gpsBeenden)
	m.HandleFunc("GET /stand", s.gpsStand)
	m.HandleFunc("GET /verlauf/{id}", s.gpsVerlauf)
	m.HandleFunc("GET /kachel/{z}/{x}/{y}", s.gpsKachel)
	m.HandleFunc("GET /api/v1/metriken", s.apiMetriken)
	m.HandleFunc("GET /api/v1/jobs", s.apiJobs)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, apiFehler{"NICHT_GEFUNDEN", "Unbekannte Schnittstelle"})
			return
		}
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
	})
	s.mux = m
}

func (s *Server) stil(w http.ResponseWriter, r *http.Request) {
	b, _ := webFS.ReadFile("web/stil.css")
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write(b)
}

// stufenPfad ist die Seite, auf die eine Sitzung ihrer Stufe nach gehört.
func stufenPfad(ss *Sitzung) string {
	switch ss.Stufe {
	case StufeFaktor:
		return "/anmelden/faktor"
	case StufePasswort:
		return "/einrichtung/passwort"
	case StufeTOTP:
		return "/einrichtung/faktor"
	}
	if len(ss.CodesZeigen) > 0 {
		return "/einrichtung/codes"
	}
	return "/"
}

// need verlangt eine Sitzung in einer der Stufen; sonst Weiterleitung.
func (s *Server) need(w http.ResponseWriter, r *http.Request, stufen ...Stufe) (*Sitzung, *konto.Credential, bool) {
	ss, cred := s.sitzung(r)
	if ss == nil {
		if r.Method == http.MethodPost {
			s.clearCookie(w)
		}
		redirect(w, r, "/anmelden")
		return nil, nil, false
	}
	for _, st := range stufen {
		if ss.Stufe == st {
			return ss, cred, true
		}
	}
	redirect(w, r, stufenPfad(ss))
	return nil, nil, false
}

// needPost verlangt zusätzlich ein gültiges CSRF-Token und liest das Formular.
func (s *Server) needPost(w http.ResponseWriter, r *http.Request, felder []string, stufen ...Stufe) (*Sitzung, *konto.Credential, map[string]string, bool) {
	ss, cred, ok := s.need(w, r, stufen...)
	if !ok {
		return nil, nil, nil, false
	}
	f, err := form(r, append(felder, "csrf")...)
	if err != nil {
		s.fehler(w, r, http.StatusBadRequest, err.Error())
		return nil, nil, nil, false
	}
	if !checkCSRF(ss, f) {
		s.fehler(w, r, http.StatusForbidden, "Das Formular ist abgelaufen. Bitte die Seite neu laden.")
		return nil, nil, nil, false
	}
	return ss, cred, f, true
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.need(w, r, StufeVoll)
	if !ok {
		return
	}
	if len(ss.CodesZeigen) > 0 {
		redirect(w, r, "/einrichtung/codes")
		return
	}
	if s.cfg.Dienst == "vpn" {
		s.vpnStart(w, r, ss)
		return
	}
	if s.cfg.Dienst == "mail" {
		s.mailStart(w, r, ss)
		return
	}
	if s.cfg.Dienst == DienstTorDateien {
		s.torStart(w, r, ss)
		return
	}
	if s.cfg.Dienst == DienstGPS {
		s.gpsStart(w, r, ss)
		return
	}
	s.render(w, http.StatusOK, "uebersicht", "Übersicht", ss, "", s.uebersicht(r.Context()))
}

// --- Anmeldung -----------------------------------------------------------

func (s *Server) csrfCookieName() string { return s.cookie + csrfCookieExtra }

func (s *Server) anmeldenForm(w http.ResponseWriter, r *http.Request) {
	if ss, _ := s.sitzung(r); ss != nil {
		redirect(w, r, stufenPfad(ss))
		return
	}
	s.zeigeAnmeldung(w, http.StatusOK, "", "")
}

// zeigeAnmeldung setzt ein frisches Double-Submit-Token für das
// Anmeldeformular: Vor der Anmeldung gibt es keine Sitzung, deren Token das
// Formular tragen könnte, und ohne Sitzung soll kein Serverzustand entstehen.
func (s *Server) zeigeAnmeldung(w http.ResponseWriter, status int, benutzer, fehler string) {
	tok := randToken(csrfBytes)
	http.SetCookie(w, &http.Cookie{Name: s.csrfCookieName(), Value: tok, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
	s.render(w, status, "anmelden", "Anmelden", nil, fehler, struct{ CSRF, Benutzer string }{tok, benutzer})
}

// versuch prüft das Kontingent für einen Passwort- oder Faktorversuch.
func (s *Server) versuch(w http.ResponseWriter, r *http.Request) (schutz.Entscheidung, string) {
	d := s.lim.Allow(clientIP(r), Benutzer)
	if d.OK {
		return d, ""
	}
	w.Header().Set("Retry-After", fmt.Sprint(int(d.RetryAfter.Seconds()+0.999)))
	msg := "Zu viele Versuche. Bitte in " + retryText(d.RetryAfter) + " erneut versuchen."
	if d.Grund == schutz.GrundDienst && d.Klasse == schutz.Oeffentlich {
		msg += " Gerade versuchen sich viele Adressen anzumelden; über den eigenen VPN-Tunnel ist die Anmeldung weiter möglich."
	}
	return d, msg
}

// pruefePasswort prüft pw unter der Argon2-Sperre.
func (s *Server) pruefePasswort(ctx context.Context, pw, verifier string) (bool, error) {
	var ok bool
	var verr error
	err := s.gate.do(ctx, func() { ok, verr = konto.Verify(pw, verifier) })
	if err != nil {
		return false, err
	}
	return ok, verr
}

const besetztText = "Der Server prüft gerade ein anderes Passwort. Bitte in einigen Sekunden erneut versuchen."

func (s *Server) anmelden(w http.ResponseWriter, r *http.Request) {
	f, err := form(r, "csrf", "benutzer", "passwort")
	if err != nil {
		s.fehler(w, r, http.StatusBadRequest, err.Error())
		return
	}
	c, cerr := r.Cookie(s.csrfCookieName())
	if cerr != nil || c.Value == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(f["csrf"])) != 1 {
		s.zeigeAnmeldung(w, http.StatusForbidden, "", "Das Formular ist abgelaufen. Bitte erneut anmelden.")
		return
	}
	// Der Benutzername ist immer hausmeister; das Formular zeigt ihn nicht an
	// und schickt ihn nur für Passwortmanager mit. Fehlt er, gilt hausmeister.
	benutzer := strings.ToLower(strings.TrimSpace(f["benutzer"]))
	if benutzer == "" {
		benutzer = Benutzer
	}
	if len(benutzer) > 64 {
		benutzer = ""
	}
	d, msg := s.versuch(w, r)
	if !d.OK {
		s.zeigeAnmeldung(w, http.StatusTooManyRequests, benutzer, msg)
		return
	}
	cred, err := s.cfg.Store.Get(r.Context(), Benutzer)
	if err != nil && !errors.Is(err, konto.ErrNotFound) {
		s.dbFehler()
		s.zeigeAnmeldung(w, http.StatusServiceUnavailable, benutzer, "Die Anmeldedaten sind gerade nicht lesbar. Bitte später erneut versuchen.")
		return
	}
	verifier := s.dummy
	if cred != nil && benutzer == Benutzer {
		verifier = cred.PasswordHash
	}
	ok, err := s.pruefePasswort(r.Context(), f["passwort"], verifier)
	if errors.Is(err, errBusy) {
		s.zeigeAnmeldung(w, http.StatusServiceUnavailable, benutzer, besetztText)
		return
	}
	if err != nil || !ok || cred == nil || benutzer != Benutzer {
		s.lim.Result(d.Klasse, Benutzer, false)
		s.zeigeAnmeldung(w, http.StatusUnauthorized, benutzer, "Das Passwort ist falsch.")
		return
	}
	st := StufeFaktor
	switch {
	case cred.MustChange:
		st = StufePasswort
	case !cred.HasTOTP():
		st = StufeTOTP
	}
	tok, ss := s.sz.neu(cred.ID, cred.Version, st)
	if st == StufeTOTP || st == StufePasswort {
		// Das Passwort ist eben bewiesen; die Einrichtung folgt unmittelbar.
		ss.FrischBis = s.cfg.Now().Add(FrischDauer)
	}
	s.setCookie(w, tok)
	http.SetCookie(w, &http.Cookie{Name: s.csrfCookieName(), Value: "", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	redirect(w, r, stufenPfad(ss))
}

func (s *Server) faktorForm(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.need(w, r, StufeFaktor)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "faktor", "Zweiter Faktor", ss, "", nil)
}

// pruefeFaktor prüft einen TOTP- oder Wiederherstellungscode und sperrt ihn
// atomar gegen Wiederverwendung. Es liefert eine verständliche Fehlermeldung.
func (s *Server) pruefeFaktor(ctx context.Context, cred *konto.Credential, code string) (ok bool, wiederherstellung bool, msg string) {
	if konto.LooksLikeCode(code) {
		used, err := s.cfg.Store.ConsumeCode(ctx, cred.ID, cred.Version, code)
		if err != nil {
			s.dbFehler()
			return false, true, "Der Code konnte gerade nicht geprüft werden. Bitte erneut versuchen."
		}
		if !used {
			return false, true, "Dieser Wiederherstellungscode ist ungültig oder wurde schon verwendet."
		}
		return true, true, ""
	}
	seed, err := s.cfg.SealKey.Open(cred.TOTPSealed, s.sealAD(cred.ID))
	if err != nil {
		s.dbFehler()
		return false, false, "Der zweite Faktor ist gerade nicht prüfbar. Ein Wiederherstellungscode funktioniert weiter."
	}
	res := seed.CheckCode(code, s.cfg.Now())
	if !res.OK {
		if res.SkewSteps != 0 {
			return false, false, skewText(res.SkewSteps)
		}
		return false, false, "Der Code ist falsch oder abgelaufen."
	}
	accepted, err := s.cfg.Store.AcceptStep(ctx, cred.ID, cred.Version, res.Step)
	if err != nil {
		s.dbFehler()
		return false, false, "Der Code konnte gerade nicht geprüft werden. Bitte erneut versuchen."
	}
	if !accepted {
		return false, false, "Dieser Code wurde schon verwendet. Bitte auf den nächsten Code der App warten (höchstens 30 Sekunden)."
	}
	return true, false, ""
}

// skewText erklärt eine erkannte Uhrabweichung des Geräts (SPEC.md 7.3).
func skewText(steps int64) string {
	sec := steps * konto.Period
	dir := "vor"
	if sec < 0 {
		dir, sec = "nach", -sec
	}
	return fmt.Sprintf("Der Code passt zu einer Uhrzeit, die etwa %d Sekunden von der Serverzeit abweicht: Die Uhr deines Geräts geht vermutlich %s. Stelle die automatische Uhrzeit am Gerät ein und versuche es erneut. Die Serverzeit ist über NTS gesichert.", sec, dir)
}

func (s *Server) sealAD(credID int64) string {
	return fmt.Sprintf("fw-totp|%s|%d", s.cfg.Dienst, credID)
}

func (s *Server) faktor(w http.ResponseWriter, r *http.Request) {
	ss, cred, f, ok := s.needPost(w, r, []string{"code"}, StufeFaktor)
	if !ok {
		return
	}
	d, msg := s.versuch(w, r)
	if !d.OK {
		s.render(w, http.StatusTooManyRequests, "faktor", "Zweiter Faktor", ss, msg, nil)
		return
	}
	good, wh, msg := s.pruefeFaktor(r.Context(), cred, f["code"])
	if !good {
		s.lim.Result(d.Klasse, Benutzer, false)
		s.render(w, http.StatusUnauthorized, "faktor", "Zweiter Faktor", ss, msg, nil)
		return
	}
	s.lim.Result(d.Klasse, Benutzer, true)
	tok, ns := s.sz.wechsel(ss, cred.Version, StufeVoll)
	ns.FrischBis = s.cfg.Now().Add(FrischDauer)
	if wh {
		n, _ := s.cfg.Store.RemainingCodes(r.Context(), cred.ID)
		ns.Hinweis = fmt.Sprintf("Angemeldet mit einem Wiederherstellungscode; noch %d unverbraucht. Hast du die App verloren, ersetze oder entferne den Faktor unter „Konto und Sicherheit“.", n)
	}
	s.setCookie(w, tok)
	redirect(w, r, stufenPfad(ns))
}

func (s *Server) abmelden(w http.ResponseWriter, r *http.Request) {
	ss, _ := s.sitzung(r)
	f, err := form(r, "csrf")
	if ss != nil && err == nil && checkCSRF(ss, f) {
		s.sz.loesche(ss)
	} else if ss != nil {
		s.fehler(w, r, http.StatusForbidden, "Das Formular ist abgelaufen. Bitte die Seite neu laden.")
		return
	}
	s.clearCookie(w)
	redirect(w, r, "/anmelden")
}

// --- Erstwechsel und Faktoreinrichtung -----------------------------------

func (s *Server) erstwechselForm(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.need(w, r, StufePasswort)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "passwort", "Neues Passwort", ss, "", nil)
}

// neuesPasswort prüft Regeln, Wiederholung und Unterschied zum bisherigen
// und liefert den neuen Prüfwert.
func (s *Server) neuesPasswort(ctx context.Context, cred *konto.Credential, neu, neu2 string) (string, string) {
	if err := konto.CheckPolicy(neu); err != nil {
		return "", err.Error()
	}
	if neu != neu2 {
		return "", konto.ErrUngleich.Error()
	}
	var same bool
	var hash string
	var herr error
	err := s.gate.do(ctx, func() {
		same, _ = konto.Verify(neu, cred.PasswordHash)
		if !same {
			// Erst den Speicher der Prüfung freigeben: Zweimal 64 MiB sprengen
			// die Speichergrenze des Dienstes, und der Kernel beendete ihn.
			debug.FreeOSMemory()
			hash, herr = konto.Hash(neu, s.cfg.Argon2)
		}
	})
	switch {
	case errors.Is(err, errBusy):
		return "", besetztText
	case err != nil || herr != nil:
		return "", "Das Passwort konnte nicht gespeichert werden."
	case same:
		return "", konto.ErrGleich.Error()
	}
	return hash, ""
}

func (s *Server) erstwechsel(w http.ResponseWriter, r *http.Request) {
	ss, cred, f, ok := s.needPost(w, r, []string{"neu", "neu2", "benutzer"}, StufePasswort)
	if !ok {
		return
	}
	// Kein Rateversuch: Die Sitzung hat das Passwort eben bewiesen. Den Aufwand
	// begrenzt die Argon2-Sperre.
	hash, msg := s.neuesPasswort(r.Context(), cred, f["neu"], f["neu2"])
	if msg != "" {
		s.render(w, http.StatusBadRequest, "passwort", "Neues Passwort", ss, msg, nil)
		return
	}
	v, err := s.cfg.Store.SetPassword(r.Context(), cred.ID, cred.Version, hash)
	if err != nil {
		s.render(w, http.StatusConflict, "passwort", "Neues Passwort", ss, "Der Zugang wurde inzwischen geändert. Bitte erneut anmelden.", nil)
		return
	}
	next := StufeTOTP
	if cred.HasTOTP() {
		next = StufeVoll
	}
	tok, ns := s.sz.wechsel(ss, v, next)
	ns.FrischBis = ss.FrischBis
	ns.Hinweis = "Passwort gespeichert."
	s.setCookie(w, tok)
	redirect(w, r, stufenPfad(ns))
}

// totpSitzung erlaubt die Einrichtung in Stufe TOTP und das Ersetzen in Stufe
// voll (nur mit frischer Bestätigung).
func (s *Server) totpSitzung(w http.ResponseWriter, r *http.Request, post bool) (*Sitzung, *konto.Credential, map[string]string, bool) {
	var ss *Sitzung
	var cred *konto.Credential
	var f map[string]string
	var ok bool
	if post {
		ss, cred, f, ok = s.needPost(w, r, []string{"code"}, StufeTOTP, StufeVoll)
	} else {
		ss, cred, ok = s.need(w, r, StufeTOTP, StufeVoll)
	}
	if !ok {
		return nil, nil, nil, false
	}
	if ss.Stufe == StufeVoll && (!ss.Ersetzen || ss.NeuerSeed == "") {
		redirect(w, r, "/konto")
		return nil, nil, nil, false
	}
	// Die frische Bestätigung gilt beim Start des Ersetzens; für Scannen und
	// Bestätigen des neuen Geheimnisses bleiben danach höchstens zehn Minuten.
	if ss.Stufe == StufeVoll && s.cfg.Now().Sub(ss.SeedSeit) > ersetzenFrist {
		ss.NeuerSeed, ss.Ersetzen = "", false
		ss.Hinweis = "Das Ersetzen des Faktors ist abgelaufen. Bitte erneut bestätigen und neu beginnen."
		s.zurBestaetigung(w, r, ss)
		return nil, nil, nil, false
	}
	if ss.NeuerSeed == "" {
		seed, err := konto.NewSeed()
		if err != nil {
			s.fehler(w, r, http.StatusInternalServerError, "Kein Zufall verfügbar.")
			return nil, nil, nil, false
		}
		ss.NeuerSeed = seed
	}
	return ss, cred, f, true
}

const ersetzenFrist = 10 * time.Minute

func (s *Server) issuer() string { return "FamilienWölkchen " + s.cfg.Dienst }

func (s *Server) totpDaten(ss *Sitzung) any {
	return struct {
		Geheimnis, Konto string
		Ersetzen         bool
	}{ss.NeuerSeed.Grouped(), s.issuer() + " (" + Benutzer + "@" + s.host + ")", ss.Ersetzen}
}

func (s *Server) totpForm(w http.ResponseWriter, r *http.Request) {
	ss, _, _, ok := s.totpSitzung(w, r, false)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "totp", "Zweiter Faktor", ss, "", s.totpDaten(ss))
}

func (s *Server) totpQR(w http.ResponseWriter, r *http.Request) {
	ss, _, _, ok := s.totpSitzung(w, r, false)
	if !ok {
		return
	}
	png, err := ss.NeuerSeed.QRPNG(s.issuer(), Benutzer+"@"+s.host)
	if err != nil {
		http.Error(w, "QR-Code nicht erzeugbar", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

func (s *Server) totpAktivieren(w http.ResponseWriter, r *http.Request) {
	ss, cred, f, ok := s.totpSitzung(w, r, true)
	if !ok {
		return
	}
	// Die Bestätigung des eigenen neuen Geheimnisses ist kein Rateversuch gegen
	// einen bestehenden Faktor; sie zählt nicht zum Anmeldekontingent.
	res := ss.NeuerSeed.CheckCode(f["code"], s.cfg.Now())
	if !res.OK {
		msg := "Der Code passt nicht. Prüfe, ob die App das richtige Konto zeigt, und gib den aktuellen Code ein."
		if res.SkewSteps != 0 {
			msg = skewText(res.SkewSteps)
		}
		s.render(w, http.StatusUnauthorized, "totp", "Zweiter Faktor", ss, msg, s.totpDaten(ss))
		return
	}
	codes, err := konto.NewCodes()
	if err != nil {
		s.fehler(w, r, http.StatusInternalServerError, "Kein Zufall verfügbar.")
		return
	}
	vers := make([]string, len(codes))
	for i, c := range codes {
		vers[i] = konto.CodeVerifier(c)
	}
	sealed, err := s.cfg.SealKey.Seal(ss.NeuerSeed, s.sealAD(cred.ID))
	if err != nil {
		s.fehler(w, r, http.StatusInternalServerError, "Der Faktor konnte nicht geschützt werden.")
		return
	}
	v, err := s.cfg.Store.ActivateTOTP(r.Context(), cred.ID, cred.Version, sealed, res.Step, vers)
	if err != nil {
		if !errors.Is(err, konto.ErrChanged) {
			s.dbFehler()
		}
		s.fehler(w, r, http.StatusConflict, "Der Zugang wurde inzwischen geändert. Bitte erneut anmelden.")
		return
	}
	frisch := ss.FrischBis
	tok, ns := s.sz.wechsel(ss, v, StufeVoll)
	ns.FrischBis = frisch
	ns.CodesZeigen = codes
	s.setCookie(w, tok)
	redirect(w, r, "/einrichtung/codes")
}

func (s *Server) codesZeigen(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.need(w, r, StufeVoll)
	if !ok {
		return
	}
	if len(ss.CodesZeigen) == 0 {
		redirect(w, r, "/")
		return
	}
	codes := ss.CodesZeigen
	ss.CodesZeigen = nil // nur einmal anzeigen (SPEC.md 7.3)
	s.render(w, http.StatusOK, "codes", "Wiederherstellungscodes", ss, "", struct{ Codes []string }{codes})
}

// --- Konto ---------------------------------------------------------------

func (s *Server) frisch(ss *Sitzung) bool { return s.cfg.Now().Before(ss.FrischBis) }

func (s *Server) kontoDaten(ctx context.Context, ss *Sitzung, cred *konto.Credential) any {
	n, err := s.cfg.Store.RemainingCodes(ctx, cred.ID)
	if err != nil {
		s.dbFehler()
	}
	return struct {
		Codes     int
		Frisch    bool
		FrischBis string
	}{n, s.frisch(ss), ss.FrischBis.In(berlin).Format("15:04")}
}

func (s *Server) kontoSeite(w http.ResponseWriter, r *http.Request) {
	ss, cred, ok := s.need(w, r, StufeVoll)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "konto", "Konto und Sicherheit", ss, "", s.kontoDaten(r.Context(), ss, cred))
}

func (s *Server) passwortAendern(w http.ResponseWriter, r *http.Request) {
	ss, cred, f, ok := s.needPost(w, r, []string{"aktuell", "neu", "neu2", "benutzer"}, StufeVoll)
	if !ok {
		return
	}
	zeige := func(status int, msg string) {
		s.render(w, status, "konto", "Konto und Sicherheit", ss, msg, s.kontoDaten(r.Context(), ss, cred))
	}
	d, msg := s.versuch(w, r)
	if !d.OK {
		zeige(http.StatusTooManyRequests, msg)
		return
	}
	good, err := s.pruefePasswort(r.Context(), f["aktuell"], cred.PasswordHash)
	if errors.Is(err, errBusy) {
		zeige(http.StatusServiceUnavailable, besetztText)
		return
	}
	if err != nil || !good {
		s.lim.Result(d.Klasse, Benutzer, false)
		zeige(http.StatusUnauthorized, "Das aktuelle Passwort ist falsch.")
		return
	}
	hash, msg := s.neuesPasswort(r.Context(), cred, f["neu"], f["neu2"])
	if msg != "" {
		zeige(http.StatusBadRequest, msg)
		return
	}
	v, err := s.cfg.Store.SetPassword(r.Context(), cred.ID, cred.Version, hash)
	if err != nil {
		zeige(http.StatusConflict, "Der Zugang wurde inzwischen geändert. Bitte erneut anmelden.")
		return
	}
	s.lim.Result(d.Klasse, Benutzer, true)
	tok, ns := s.sz.wechsel(ss, v, StufeVoll)
	ns.Hinweis = "Passwort geändert. Alle anderen Sitzungen dieses Zugangs sind beendet."
	s.setCookie(w, tok)
	redirect(w, r, "/konto")
}

// sensibel verlangt eine höchstens fünf Minuten alte Bestätigung (SPEC.md 7.4).
func (s *Server) sensibel(w http.ResponseWriter, r *http.Request) (*Sitzung, *konto.Credential, bool) {
	ss, cred, _, ok := s.needPost(w, r, nil, StufeVoll)
	if !ok {
		return nil, nil, false
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Aktion erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return nil, nil, false
	}
	return ss, cred, true
}

func (s *Server) codesNeu(w http.ResponseWriter, r *http.Request) {
	ss, cred, ok := s.sensibel(w, r)
	if !ok {
		return
	}
	codes, err := konto.NewCodes()
	if err != nil {
		s.fehler(w, r, http.StatusInternalServerError, "Kein Zufall verfügbar.")
		return
	}
	vers := make([]string, len(codes))
	for i, c := range codes {
		vers[i] = konto.CodeVerifier(c)
	}
	if err := s.cfg.Store.ReplaceCodes(r.Context(), cred.ID, cred.Version, vers); err != nil {
		s.fehler(w, r, http.StatusConflict, "Der Zugang wurde inzwischen geändert. Bitte erneut anmelden.")
		return
	}
	ss.CodesZeigen = codes
	redirect(w, r, "/einrichtung/codes")
}

func (s *Server) faktorErsetzen(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.sensibel(w, r)
	if !ok {
		return
	}
	seed, err := konto.NewSeed()
	if err != nil {
		s.fehler(w, r, http.StatusInternalServerError, "Kein Zufall verfügbar.")
		return
	}
	ss.NeuerSeed, ss.Ersetzen, ss.SeedSeit = seed, true, s.cfg.Now()
	redirect(w, r, "/einrichtung/faktor")
}

func (s *Server) faktorEntfernen(w http.ResponseWriter, r *http.Request) {
	ss, cred, ok := s.sensibel(w, r)
	if !ok {
		return
	}
	v, err := s.cfg.Store.RemoveTOTP(r.Context(), cred.ID, cred.Version)
	if err != nil {
		s.fehler(w, r, http.StatusConflict, "Der Zugang wurde inzwischen geändert. Bitte erneut anmelden.")
		return
	}
	frisch := ss.FrischBis
	tok, ns := s.sz.wechsel(ss, v, StufeTOTP)
	ns.FrischBis = frisch
	ns.Hinweis = "Der bisherige Faktor und alle Wiederherstellungscodes sind entfernt. Richte jetzt einen neuen Faktor ein."
	s.setCookie(w, tok)
	redirect(w, r, "/einrichtung/faktor")
}

func (s *Server) bestaetigenForm(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.need(w, r, StufeVoll)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "bestaetigen", "Bestätigen", ss, "", nil)
}

func (s *Server) bestaetigen(w http.ResponseWriter, r *http.Request) {
	ss, cred, f, ok := s.needPost(w, r, []string{"passwort", "code", "benutzer"}, StufeVoll)
	if !ok {
		return
	}
	d, msg := s.versuch(w, r)
	if !d.OK {
		s.render(w, http.StatusTooManyRequests, "bestaetigen", "Bestätigen", ss, msg, nil)
		return
	}
	good, err := s.pruefePasswort(r.Context(), f["passwort"], cred.PasswordHash)
	if errors.Is(err, errBusy) {
		s.render(w, http.StatusServiceUnavailable, "bestaetigen", "Bestätigen", ss, besetztText, nil)
		return
	}
	if err != nil || !good {
		s.lim.Result(d.Klasse, Benutzer, false)
		s.render(w, http.StatusUnauthorized, "bestaetigen", "Bestätigen", ss, "Passwort oder Code ist falsch.", nil)
		return
	}
	good, _, msg = s.pruefeFaktor(r.Context(), cred, f["code"])
	if !good {
		s.lim.Result(d.Klasse, Benutzer, false)
		s.render(w, http.StatusUnauthorized, "bestaetigen", "Bestätigen", ss, msg, nil)
		return
	}
	s.lim.Result(d.Klasse, Benutzer, true)
	tok, ns := s.sz.wechsel(ss, cred.Version, StufeVoll)
	ns.FrischBis = s.cfg.Now().Add(FrischDauer)
	ziel := ns.Zurueck
	ns.Zurueck = ""
	if ziel == "" {
		ziel = "/konto"
		ns.Hinweis = "Bestätigt. Sensible Änderungen sind jetzt fünf Minuten lang möglich."
	} else {
		ns.Hinweis = "Bestätigt. Sensible Änderungen sind jetzt fünf Minuten lang möglich; löse die Aktion jetzt erneut aus."
	}
	s.setCookie(w, tok)
	redirect(w, r, ziel)
}

// zurBestaetigung leitet zur Passwortbestätigung und merkt sich die Seite, von
// der die Aktion kam, damit die Bestätigung dorthin zurückführt statt nach
// „Konto und Sicherheit“. Die Aktion selbst wird nicht wiederholt.
func (s *Server) zurBestaetigung(w http.ResponseWriter, r *http.Request, ss *Sitzung) {
	ss.Zurueck = s.seiteFuer(r.URL.Path)
	redirect(w, r, "/bestaetigen")
}

// seiteFuer liefert die nächste aufrufbare Seite zu einem Aktionspfad: den
// Pfad selbst, wenn es ihn als Seite gibt, sonst den nächsthöheren (etwa
// /sicherung/erstellen → /sicherung, /tor → /). Nur eigene Routen, nie die
// Bestätigung selbst.
func (s *Server) seiteFuer(p string) string {
	for strings.HasPrefix(p, "/") && len(p) <= 200 {
		if p != "/bestaetigen" && !strings.HasPrefix(p, "//") && !strings.ContainsAny(p, "\\?#") {
			req := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: p}}
			if _, muster := s.mux.Handler(req); strings.HasPrefix(muster, "GET ") && !strings.HasSuffix(muster, ".js") && !strings.HasSuffix(muster, ".png") && !strings.HasPrefix(muster, "GET /api/") {
				return p
			}
		}
		if p == "/" {
			break
		}
		i := strings.LastIndex(strings.TrimSuffix(p, "/"), "/")
		p = p[:i+1]
		if len(p) > 1 {
			p = strings.TrimSuffix(p, "/")
		}
	}
	return ""
}

// --- Schnittstelle /api/v1 (lesend) ---------------------------------------

func (s *Server) apiSitzung(w http.ResponseWriter, r *http.Request) {
	ss, _ := s.sitzung(r)
	if ss == nil {
		writeJSON(w, http.StatusOK, map[string]any{"angemeldet": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"angemeldet": ss.Stufe == StufeVoll, "stufe": ss.Stufe.String(), "dienst": s.cfg.Dienst,
		"ablauf_inaktiv": ss.Zuletzt.Add(IdleVoll).UTC().Format(time.RFC3339),
		"ablauf_absolut": ss.Erstellt.Add(AbsolutMax).UTC().Format(time.RFC3339),
	})
}

func (s *Server) apiVoll(w http.ResponseWriter, r *http.Request) bool {
	ss, _ := s.sitzung(r)
	if ss == nil || ss.Stufe != StufeVoll {
		writeJSON(w, http.StatusUnauthorized, apiFehler{"NICHT_ANGEMELDET", "Anmeldung erforderlich"})
		return false
	}
	if s.cfg.Dienst != "admin" {
		writeJSON(w, http.StatusNotFound, apiFehler{"NICHT_GEFUNDEN", "Unbekannte Schnittstelle"})
		return false
	}
	return true
}

func (s *Server) apiStatus(w http.ResponseWriter, r *http.Request) {
	if !s.apiVoll(w, r) {
		return
	}
	u := s.uebersicht(r.Context())
	if u.BrokerFehler {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"BROKER_NICHT_ERREICHBAR", "Der Systembroker ist nicht erreichbar"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dienste": u.roheDienste, "installation": map[string]string{"phase": u.rohePhase, "version": u.Version}})
}

func (s *Server) apiEreignisse(w http.ResponseWriter, r *http.Request) {
	if !s.apiVoll(w, r) {
		return
	}
	u := s.uebersicht(r.Context())
	if u.BrokerFehler {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"BROKER_NICHT_ERREICHBAR", "Der Systembroker ist nicht erreichbar"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ereignisse": u.roheEreignisse})
}
