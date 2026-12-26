package main

// XMPP (SPEC.md 10.7): der Hilfsprozess für Prosodys Daten (Konto prosody),
// die öffentliche Seite (Konto fw-xmpppin), der Zertifikatsabgleich (root)
// und die Aufträge des Jobausführers.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"os/user"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u2"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/wartungsplan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

const xmppDatenAufruf = "Aufruf: xmpp-daten uebersicht|aufraeumen|uploads-loeschen|kontakte|schnappschuss|schnappschuss-weg DOMAIN …"

// xmppDatenCmd sind die Arbeiten an Prosodys Datenbank, die der Broker oder
// der Jobausführer über systemd-run als Konto prosody startet:
//
//	uebersicht DOMAIN                 Zahlen als JSON (keine Inhalte)
//	aufraeumen DOMAIN                 alte Offline-Nachrichten und Zähler löschen
//	uploads-loeschen DOMAIN NAME      Uploads eines Kontos löschen
//	kontakte DOMAIN GRUPPE NAME…      Konten eines Blocks gegenseitig eintragen
//	schnappschuss DOMAIN mit|ohne     Kopie für eine Sicherung, mit oder ohne Uploads
//	schnappschuss-weg DOMAIN          sie wieder löschen
func xmppDatenCmd(args []string, stdout, stderr io.Writer) int {
	if u, err := user.Current(); err != nil || u.Username != xmpp.ProsodyKonto {
		fmt.Fprintln(stderr, "Nur als prosody (über den Broker).")
		return 2
	}
	if len(args) < 2 || !xmpp.GueltigeDomain(args[1]) {
		fmt.Fprintln(stderr, xmppDatenAufruf)
		return 2
	}
	dom := args[1]
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	if args[0] == "schnappschuss-weg" && len(args) == 2 {
		if err := xmpp.SchnappschussEntfernen(xmpp.DatenDir); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	db, err := xmpp.OeffneProsodyDB(xmpp.ProsodyDBPfad)
	if err != nil {
		fmt.Fprintln(stderr, "Prosodys Datenbank:", err)
		return 1
	}
	defer db.Close()
	switch {
	case args[0] == "uebersicht" && len(args) == 2:
		loc, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			loc = time.Local
		}
		u, err := xmpp.LeseUebersicht(ctx, db, dom, loc)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		json.NewEncoder(stdout).Encode(u)
	case args[0] == "aufraeumen" && len(args) == 2:
		n, err := xmpp.Aufraeumen(ctx, db, dom, time.Now())
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		json.NewEncoder(stdout).Encode(map[string]int64{"offline": n})
	case args[0] == "uploads-loeschen" && len(args) == 3:
		n, err := xmpp.UploadsLoeschen(ctx, db, xmpp.DatenDir, dom, args[2])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		json.NewEncoder(stdout).Encode(map[string]int{"geloescht": n})
	case args[0] == "kontakte" && len(args) >= 5 && len(args) <= 3+xmpp.BlockMax:
		if _, err := xmpp.BlockNamePruefen(args[2]); err != nil {
			fmt.Fprintln(stderr, "Blockname ungültig")
			return 2
		}
		if err := xmpp.KontakteSetzen(ctx, db, dom, args[2], args[3:]); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case args[0] == "schnappschuss" && len(args) == 3 && (args[2] == "mit" || args[2] == "ohne"):
		if err := xmpp.SchnappschussAnlegen(ctx, db, xmpp.DatenDir, dom, args[2] == "mit"); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	default:
		fmt.Fprintln(stderr, xmppDatenAufruf)
		return 2
	}
	return 0
}

// xmppPinDienstCmd startet die öffentliche Seite unter xmpp. am Socket von
// systemd. Sie spricht nur mit dem Broker.
func xmppPinDienstCmd(stderr io.Writer) int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(stderr, "Die XMPP-Seite läuft nie als root.")
		return 2
	}
	var k struct {
		Domain string `json:"domain"`
	}
	b, err := os.ReadFile(xmpp.WahlDir + "/dienst.json")
	if err == nil {
		err = strictjson.Decode(b, 1024, &k)
	}
	if err != nil || !xmpp.GueltigeDomain(k.Domain) {
		fmt.Fprintln(stderr, "Konfiguration der XMPP-Seite fehlt oder ist ungültig.")
		return 1
	}
	ln, err := verwaltung.SystemdListener()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	aufruf := func(ctx context.Context, op string, args, aus any) error {
		r, err := broker.Call(ctx, op, args)
		if err != nil {
			return err
		}
		if !r.OK {
			return errors.New(r.Meldung)
		}
		b, err := json.Marshal(r.Daten)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, aus)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := xmpp.NeuerPinDienst(k.Domain, aufruf).Bedienen(ctx, ln); err != nil {
		fmt.Fprintln(stderr, "XMPP-Seite beendet:", err)
		return 1
	}
	return 0
}

// xmppZertifikatCmd übernimmt Caddys Zertifikate für Prosody (Timer, root).
func xmppZertifikatCmd(stdout, stderr io.Writer) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(stderr, "nur als root")
		return 2
	}
	if !xmpp.LiesWahl(xmpp.WahlPfad) {
		return 0
	}
	st, err := install.LoadState()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		fmt.Fprintln(stderr, "Installationszustand fehlt")
		return 1
	}
	return xmppZertAbgleichen(context.Background(), st.Inputs.Domain, stdout, stderr)
}

// xmppZertAbgleichen führt den Abgleich mit Wiederholung aus und liefert den
// Exitcode: 0 auch, solange Caddy noch kein Zertifikat ausgestellt hat.
func xmppZertAbgleichen(ctx context.Context, domain string, stdout, stderr io.Writer) int {
	for versuch := 1; ; versuch++ {
		neu, err := xmppZertAbgleich(ctx, domain)
		if neu {
			fmt.Fprintln(stdout, "Neue Zertifikate für", xmpp.Host(domain), "übernommen.")
		}
		switch {
		case err == nil:
			return 0
		case errors.Is(err, mail.ErrNochKeinZertifikat):
			// Kein Fehlerzustand: Caddy stellt noch aus; der nächste Lauf
			// übernimmt das Zertifikat. Ob die Namen Zertifikate haben, zeigt
			// der Selbsttest.
			fmt.Fprintln(stdout, "Hinweis:", err.Error()+"; der nächste stündliche Abgleich versucht es wieder.")
			return 0
		case versuch >= xmppZertVersuche:
			fmt.Fprintln(stderr, err)
			return 1
		}
		time.Sleep(xmppZertPause)
	}
}

// Zertifikatsabgleich, im Test ersetzbar. Ein Fehler wird nach einer Pause
// wiederholt, weil Caddy oder Prosody während eines Updates kurz nicht
// bereitstehen können; 4 Versuche mit 20 s Pause bleiben unter der
// Startfrist der Unit (120 s).
var (
	xmppZertAbgleich = func(ctx context.Context, domain string) (bool, error) {
		return install.XMPPZertifikat(ctx, domain, true)
	}
	xmppZertVersuche = 4
	xmppZertPause    = 20 * time.Second
)

// xmppPakete sind die Pakete, nach deren Update Prosody neu starten muss.
var xmppPakete = []string{"prosody", "lua5.4", "liblua5.4-0", "lua-dbi-sqlite3", "lua-dbi-common", "lua-sec", "lua-socket", "lua-expat", "lua-filesystem", "lua-unbound"}

// xmppNeustart ist im Test ersetzbar.
var xmppNeustart = func(ctx context.Context) error {
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"try-restart", xmpp.Unit}, Timeout: 2 * time.Minute})
	return err
}

// xmppNachPaketen startet Prosody nach einem Paketupdate neu, wenn eines
// seiner Pakete dabei war und XMPP gewählt ist.
func xmppNachPaketen(ctx context.Context, ps []u2.Paket) {
	if !xmppGewaehlt() {
		return
	}
	for _, p := range ps {
		if slices.Contains(xmppPakete, p.Name) {
			xmppNeustart(ctx)
			return
		}
	}
}

// --- Aufträge (Jobausführer, root) -----------------------------------------

const keyXMPPTag = "xmpp.tag"

// xmppTagMinute: tägliche Arbeiten ab 04:30 Uhr Berliner Zeit.
const xmppTagMinute = 4*60 + 30

// Im Test ersetzbar.
var (
	xmppInstallation  = install.LoadState
	xmppAnwenden      = install.XMPPAnwenden
	xmppZertifikat    = install.XMPPZertifikatPruefen
	xmppAnwaehlen     = install.XMPPAnwaehlen
	xmppAbwaehlen     = install.XMPPAbwaehlen
	xmppEinstellungen = install.XMPPEinstellungenAnwenden
	xmppGewaehlt      = xmpp.Gewaehlt
	xmppVorher        = func() xmpp.Pruefung { return xmpp.LiesPruefung(xmpp.PruefungPfad) }
	xmppCacheLeeren   = func(ctx context.Context, domain string) error {
		for _, h := range xmpp.Namen(domain) {
			if err := brokerOp(ctx, "dns.cache_leeren", map[string]string{"domain": h}); err != nil {
				return err
			}
		}
		return nil
	}
	xmppVergroessern = func(ctx context.Context, um uint64) error { return install.XMPPDaten.Vergroessern(ctx, um) }
	// xmppTaeglich räumt auf, warnt vor und löscht inaktive Konten und
	// liefert neue PIN-Konten je Tag.
	xmppTaeglich = func(ctx context.Context, domain string) (xmpp.TagesErgebnis, error) {
		reg, err := xmpp.OeffneRegister(xmpp.RegisterPfad)
		if err != nil {
			return xmpp.TagesErgebnis{}, err
		}
		defer reg.Close()
		d := xmpp.NeuerDienst(domain, reg, broker.XMPPDaten)
		n, _ := broker.XMPPGenutzt()
		return d.Taeglich(ctx, n)
	}
)

// xmppWahl ist die Wahl der übrigen Komponenten (RAM-Prüfung beim Wählen).
func xmppWahl(st *install.State) map[string]bool {
	return aktuelleWahl(st)
}

// xmppEreignisse hält XMPP_DNS und XMPP_UPDATE_AUS aktuell.
func xmppEreignisse(ctx context.Context, l *laufzeit, p xmpp.Pruefung) {
	gewaehlt := xmppGewaehlt()
	if gewaehlt && !p.Aktiv {
		l.ev.Record(ctx, "XMPP_DNS", "xmpp")
	} else {
		l.ev.Resolve(ctx, "XMPP_DNS", "xmpp")
	}
	if !gewaehlt && p.Grund != "" {
		l.ev.Record(ctx, "XMPP_UPDATE_AUS", "xmpp")
	} else {
		l.ev.Resolve(ctx, "XMPP_UPDATE_AUS", "xmpp")
	}
}

func xmppErgebnis(p xmpp.Pruefung) string {
	b, _ := json.Marshal(p)
	return string(b)
}

// xmppPINKontenMelden meldet je Tag die Zahl neuer Konten über die PIN
// (Sammelmeldung an den Betreiber).
func xmppPINKontenMelden(ctx context.Context, l *laufzeit, tage map[string]int) {
	for _, n := range tage {
		if n <= 0 {
			continue
		}
		p := "mehr"
		if n <= 100 {
			p = strconv.Itoa(n)
		}
		// Jede Tagesmeldung ist ein neues Ereignis, auch bei gleicher Zahl.
		l.ev.Resolve(ctx, "XMPP_PIN_KONTEN", "xmpp")
		l.ev.RecordParam(ctx, "XMPP_PIN_KONTEN", "xmpp", p)
	}
}

// xmppInaktivMelden meldet Vorwarnungen und Löschungen inaktiver Konten
// (Zahl als Parameter; die Namen stehen im Adminbereich). Steht kein
// angekündigtes Konto mehr aus, ist die Vorwarnung erledigt.
func xmppInaktivMelden(ctx context.Context, l *laufzeit, e xmpp.TagesErgebnis) {
	if e.Gewarnt == 0 && e.Angekuendigt == 0 {
		l.ev.Resolve(ctx, "XMPP_KONTEN_INAKTIV", "xmpp")
	}
	for _, m := range []struct {
		code string
		n    int
	}{{"XMPP_KONTEN_INAKTIV", e.Gewarnt}, {"XMPP_KONTEN_GELOESCHT", e.Geloescht}} {
		if m.n <= 0 {
			continue
		}
		p := "mehr"
		if m.n <= 100 {
			p = strconv.Itoa(m.n)
		}
		// Jede Meldung ist ein neues Ereignis, auch bei gleicher Zahl.
		l.ev.Resolve(ctx, m.code, "xmpp")
		l.ev.RecordParam(ctx, m.code, "xmpp", p)
	}
}

func xmppPruefenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := xmppInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "XMPP_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	xmppCacheLeeren(ctx, st.Inputs.Domain)
	p, err := xmppAnwenden(ctx, st, true)
	if err != nil {
		l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
		return job.Failed, "XMPP_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 1, 0)
	if p.Aktiv {
		p.Zertifikat = xmppZertifikat(ctx, st, 90*time.Second)
	}
	l.js.Fortschritt(ctx, j.ID, 2, 0)
	if xmppGewaehlt() {
		e, err := xmppTaeglich(ctx, st.Inputs.Domain)
		xmppPINKontenMelden(ctx, l, e.PINTage)
		xmppInaktivMelden(ctx, l, e)
		if err != nil {
			l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
			return job.Failed, "XMPP_FEHLER", xmppErgebnis(p)
		}
	}
	l.ev.Resolve(ctx, "XMPP_FEHLER", "xmpp")
	xmppEreignisse(ctx, l, p)
	return job.Succeeded, "", xmppErgebnis(p)
}

func xmppAnwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := xmppInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "XMPP_FEHLER", ""
	}
	xmppCacheLeeren(ctx, st.Inputs.Domain)
	trotz := planUnterschreiten(ctx, l, "xmpp-anwahl")
	p, err := xmppAnwaehlen(ctx, st, xmppWahl(st), trotz, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) })
	if err != nil {
		l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
		return job.Failed, "XMPP_FEHLER", ""
	}
	l.ev.Resolve(ctx, "XMPP_FEHLER", "xmpp")
	l.ev.Resolve(ctx, "XMPP_ABGEWAEHLT", "xmpp")
	l.ev.Record(ctx, "XMPP_GEWAEHLT", "xmpp")
	if trotz {
		planUnterschrittenMelden(ctx, l, "xmpp")
	}
	xmppEreignisse(ctx, l, p)
	return job.Succeeded, "", xmppErgebnis(p)
}

func xmppAbwahlAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	st, err := xmppInstallation()
	if err != nil || st == nil || st.Inputs.Domain == "" {
		return job.Failed, "XMPP_FEHLER", ""
	}
	if err := xmppAbwaehlen(ctx, st, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }); err != nil {
		l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
		return job.Failed, "XMPP_FEHLER", ""
	}
	for _, c := range []string{"XMPP_FEHLER", "XMPP_GEWAEHLT", "XMPP_DNS", "XMPP_UPDATE_AUS", "XMPP_PIN_GESPERRT", "XMPP_PIN_KONTEN",
		"XMPP_KONTEN_INAKTIV", "XMPP_KONTEN_GELOESCHT"} {
		l.ev.Resolve(ctx, c, "xmpp")
	}
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "xmpp")
	l.ev.ResolveParam(ctx, "DIENST_AUSGEFALLEN", "system", "xmpp-pin")
	l.ev.Record(ctx, "XMPP_ABGEWAEHLT", "xmpp")
	return job.Succeeded, "", ""
}

func xmppEinstellungenAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	soll := betriebdb.Einstellung(ctx, l.db, broker.SchluesselXMPPFoederation, "")
	// Die Wahl gilt genau einmal, auch wenn der Auftrag scheitert.
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselXMPPFoederation, "", time.Now())
	an, err := strconv.ParseBool(soll)
	st, serr := xmppInstallation()
	if err != nil || serr != nil || st == nil || !xmppGewaehlt() {
		return job.Failed, "XMPP_FEHLER", ""
	}
	if err := xmppEinstellungen(ctx, st, an, func(i int) { l.js.Fortschritt(ctx, j.ID, i, 0) }); err != nil {
		l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
		return job.Failed, "XMPP_FEHLER", ""
	}
	l.ev.Resolve(ctx, "XMPP_FEHLER", "xmpp")
	e, _ := json.Marshal(map[string]bool{"foederation": an})
	return job.Succeeded, "", string(e)
}

func xmppVergroessernAusfuehren(ctx context.Context, l *laufzeit, j job.Job) (string, string, string) {
	l.js.Fortschritt(ctx, j.ID, 0, 0)
	um, err := strconv.ParseUint(betriebdb.Einstellung(ctx, l.db, broker.SchluesselXMPPVergroessern, ""), 10, 64)
	betriebdb.SetzeEinstellung(context.Background(), l.db, broker.SchluesselXMPPVergroessern, "", time.Now())
	if err != nil || um == 0 || !xmppGewaehlt() {
		return job.Failed, "XMPP_FEHLER", ""
	}
	vorher, err := broker.XMPPBelegung()
	if err != nil {
		return job.Failed, "XMPP_FEHLER", ""
	}
	frei, err := broker.TorDateienPlatteFrei()
	if err != nil || frei < um+bedarf.BleibtFrei() {
		return job.Failed, "XMPP_FEHLER", ""
	}
	l.js.Fortschritt(ctx, j.ID, 1, 0)
	if err := xmppVergroessern(ctx, um); err != nil {
		l.ev.Record(ctx, "XMPP_FEHLER", "xmpp")
		return job.Failed, "XMPP_FEHLER", ""
	}
	// Prosodys Gesamtgrenze für Uploads folgt der neuen Größe.
	if st, err := xmppInstallation(); err == nil && st != nil {
		if neu, err := install.XMPPKonfigSchreiben(st.Inputs.Domain, st.Inputs.UseIPv6); err == nil && neu {
			install.XMPPNeuLaden(ctx)
		}
	}
	nachher := vorher.Groesse + um
	if b, err := broker.XMPPBelegung(); err == nil {
		nachher = b.Groesse
	}
	e, _ := json.Marshal(VergroesserungErgebnis{Vorher: vorher.Groesse, Nachher: nachher})
	return job.Succeeded, "", string(e)
}

// xmppPlanen startet einmal täglich ab 04:30 Uhr die Prüfung mit Aufräumen,
// Tagesstatistik und Sammelmeldung, solange XMPP gewählt ist; sonst hält es
// nur die Ereignisse aktuell.
func xmppPlanen(ctx context.Context, l *laufzeit, now time.Time, tag string) {
	if betriebdb.Einstellung(ctx, l.db, keyXMPPTag, "") == tag {
		return
	}
	b := now.In(wartungsplan.Berlin)
	if !xmppGewaehlt() {
		xmppEreignisse(ctx, l, xmppVorher())
		betriebdb.SetzeEinstellung(ctx, l.db, keyXMPPTag, tag, now)
		return
	}
	if b.Hour()*60+b.Minute() < xmppTagMinute {
		return
	}
	if _, err := l.js.Anlegen(ctx, "xmpp-pruefen", "zeitplan"); err == nil || errors.Is(err, job.ErrBelegt) {
		betriebdb.SetzeEinstellung(ctx, l.db, keyXMPPTag, tag, now)
	}
}
