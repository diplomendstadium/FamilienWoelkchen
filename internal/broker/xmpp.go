package broker

// XMPP im Broker (SPEC.md 3.3.1, 10.7): Konten, Blöcke und PIN für den
// Adminbereich, die zwei Operationen der öffentlichen Seite (fw-xmpppin) und
// die Aufträge Prüfen, Wählen, Abwählen, Föderation und Vergrößern.
//
// Konten legt der Broker über Prosodys Admin-Socket an (Gruppe prosody);
// Prosodys Datenbank liest und schreibt er nie selbst, sondern über einen
// kurzen Prozess als Konto prosody („familienwoelkchen xmpp-daten“).
// Eingabefehler gehen als Daten {fehler} zurück, damit der Adminbereich und
// die öffentliche Seite sie anzeigen können.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Schlüssel der Einstellungen bis zum Start eines Auftrags.
const (
	SchluesselXMPPVergroessern = "xmpp.vergroessern_um"
	SchluesselXMPPFoederation  = "xmpp.foederation_soll"
)

// XMPPVergroessernMax ist die größte Vergrößerung je Auftrag.
const XMPPVergroessernMax = 20 * bedarf.GB

// Im Test ersetzbar.
var (
	XMPPWahlPfad          = xmpp.WahlPfad
	XMPPPruefungPfad      = xmpp.PruefungPfad
	XMPPEinstellungenPfad = xmpp.EinstellungenPfad
	XMPPRegisterPfad      = xmpp.RegisterPfad
	XMPPBelegung          = func() (volume.Belegung, error) { return volume.LeseBelegung(xmpp.VolumeImage) }
	// XMPPGenutzt ist der belegte Platz im eingehängten Dateisystem.
	XMPPGenutzt = func() (int64, error) { return xmpp.Genutzt(xmpp.Mount) }
	// XMPPDaten führt „familienwoelkchen xmpp-daten ARGS“ als Konto prosody
	// aus (Prosodys Datenbank und Uploads).
	XMPPDaten = func(ctx context.Context, args ...string) ([]byte, error) {
		a := []string{"--quiet", "--wait", "--pipe", "--collect", "--uid=" + xmpp.ProsodyKonto, "--gid=" + xmpp.ProsodyKonto,
			"-p", "NoNewPrivileges=yes", "-p", "CapabilityBoundingSet=", "-p", "ProtectSystem=strict", "-p", "ProtectHome=yes",
			"-p", "PrivateTmp=yes", "-p", "PrivateDevices=yes", "-p", "PrivateNetwork=yes", "-p", "RestrictAddressFamilies=AF_UNIX",
			"-p", "MemoryMax=96M", "-p", "RuntimeMaxSec=120", "-p", "ReadWritePaths=" + xmpp.DatenDir,
			"/usr/local/sbin/familienwoelkchen", "xmpp-daten"}
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemd-run", Args: append(a, args...), Timeout: 150 * time.Second, MaxOutput: 4 << 20})
		if err != nil {
			return nil, err
		}
		if r.ExitCode != 0 {
			return nil, errors.New("xmpp-daten " + args[0] + ": " + sysx.Short(r.Stderr))
		}
		return r.Stdout, nil
	}
)

var (
	xmppMu     sync.Mutex
	xmppDienst *xmpp.Dienst
	xmppDomain string
	xmppDatei  os.FileInfo
)

// xmppDienstHolen öffnet Register und Dienst einmal je Broker-Lauf und neu,
// wenn die Abwahl das Register gelöscht hat.
func xmppDienstHolen() (*xmpp.Dienst, error) {
	xmppMu.Lock()
	defer xmppMu.Unlock()
	d := domain()
	if !xmpp.GueltigeDomain(d) {
		return nil, errors.New("Hauptdomain unbekannt")
	}
	if xmppDienst != nil && xmppDomain == d {
		if fi, err := os.Stat(XMPPRegisterPfad); err == nil && os.SameFile(fi, xmppDatei) {
			return xmppDienst, nil
		}
	}
	// Erst schließen, dann neu öffnen: SQLite löscht beim Schließen der letzten
	// Verbindung das Journal nach seinem Namen. Umgekehrt träfe es das Journal
	// der neuen Datei.
	if xmppDienst != nil {
		xmppDienst.Reg.Close()
		xmppDienst = nil
	}
	reg, err := xmpp.OeffneRegister(XMPPRegisterPfad)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(XMPPRegisterPfad)
	if err != nil {
		reg.Close()
		return nil, err
	}
	xmppDatei = fi
	xmppDienst = xmpp.NeuerDienst(d, reg, XMPPDaten)
	xmppDienst.Ereignis = func(ctx context.Context, code string, _ map[string]string) {
		if s, err := events(); err == nil {
			s.Record(ctx, code, "xmpp")
		}
	}
	xmppDomain = d
	return xmppDienst, nil
}

// xmppAbsichtlichGestoppt: Bei abgewähltem XMPP sind Prosody und die Seite
// absichtlich gestoppt.
func xmppAbsichtlichGestoppt(u string) bool {
	return (u == xmpp.Unit || u == xmpp.PinUnit) && !xmpp.LiesWahl(XMPPWahlPfad)
}

// xmppVergroesserbar ist die größte erlaubte Vergrößerung in Bytes
// (Schritte von 0,5 GB).
func xmppVergroesserbar() uint64 {
	frei, err := TorDateienPlatteFrei()
	if err != nil {
		return 0
	}
	return bedarf.Vergroesserbar(frei, XMPPVergroessernMax)
}

// xmppAntwort wandelt Fehler der Fachlogik in anzeigbare Daten; andere
// Fehler bleiben Fehler (allgemeine Meldung).
func xmppAntwort(out map[string]any, err error) (any, error) {
	if err == nil {
		return out, nil
	}
	var e *xmpp.Eingabefehler
	var f *xmpp.Fehler
	switch {
	case errors.As(err, &e):
		return map[string]any{"fehler": e.Meldung}, nil
	case errors.As(err, &f):
		return map[string]any{"fehler": f.Meldung, "code": f.Code}, nil
	case errors.Is(err, xmpp.ErrZuVieleKonten), errors.Is(err, xmpp.ErrKontoVorhanden), errors.Is(err, xmpp.ErrKeinKonto):
		return map[string]any{"fehler": err.Error()}, nil
	}
	return nil, err
}

// xmppNurGewaehlt verlangt gewähltes und aktives XMPP.
func xmppNurGewaehlt() (*xmpp.Dienst, error) {
	if !xmpp.LiesWahl(XMPPWahlPfad) {
		return nil, &xmpp.Eingabefehler{Meldung: "XMPP ist nicht gewählt."}
	}
	return xmppDienstHolen()
}

func xmppJob(ctx context.Context, art, schluessel, wert string) (any, error) {
	js, err := jobs()
	if err != nil {
		return nil, err
	}
	var id int64
	if schluessel != "" {
		id, err = js.AnlegenMit(ctx, art, herkunft[callerFrom(ctx)], schluessel, wert)
	} else {
		id, err = js.Anlegen(ctx, art, herkunft[callerFrom(ctx)])
	}
	if errors.Is(err, job.ErrBelegt) {
		return map[string]any{"fehler": "Ein anderer Auftrag läuft gerade; bitte danach erneut versuchen."}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := StarteJobs(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"id": id}, nil
}

func init() {
	FixedUnits = append(FixedUnits, xmpp.Unit, xmpp.PinUnit)
	unitParam[xmpp.Unit] = "xmpp"
	unitParam[xmpp.PinUnit] = "xmpp-pin"
	for _, art := range []string{"xmpp-pruefen", "xmpp-anwahl", "xmpp-abwahl"} {
		adminJobs[art] = true
	}
	admin := []string{"root", "fw-admin"}
	seite := []string{"root", "fw-xmpppin"}

	operations["xmpp.status"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			is := leseInstallStand().Eingaben
			v6 := ""
			if is.UseIPv6 {
				v6 = is.IPv6
			}
			gewaehlt := xmpp.LiesWahl(XMPPWahlPfad)
			out := map[string]any{
				"gewaehlt": gewaehlt, "domain": is.Domain,
				"pruefung":      xmpp.LiesPruefung(XMPPPruefungPfad),
				"einstellungen": xmpp.LiesEinstellungen(XMPPEinstellungenPfad),
				"prosody":       UnitZustand(ctx, xmpp.Unit),
				"seite":         UnitZustand(ctx, xmpp.PinUnit),
				"ipv4":          is.IPv4, "ipv6": v6,
				"vergroesserbar": xmppVergroesserbar(),
				"grenzen": map[string]any{"konten": xmpp.MaxKonten, "block": xmpp.BlockMax, "datei": xmpp.DateiMax, "tag": xmpp.TagMax,
					"upload_tage": xmpp.UploadTage, "offline_tage": xmpp.OfflineTage, "pin_min": xmpp.PINMin, "pin_tage_max": xmpp.PINTageMax,
					"pin_tage": xmpp.PINTageStd, "pin_konten": xmpp.PINKontenStd, "pin_konten_max": xmpp.PINKontenMax},
			}
			var belegung int64
			if b, err := XMPPBelegung(); err == nil {
				out["groesse"] = b.Groesse
			}
			if n, err := XMPPGenutzt(); err == nil {
				out["genutzt"], belegung = n, n
			}
			if gewaehlt {
				if d, err := xmppDienstHolen(); err == nil {
					if a, err := d.Ansehen(ctx, belegung); err == nil {
						out["ansicht"] = a
					} else {
						out["ansicht_fehler"] = "Kontenregister nicht lesbar"
					}
				}
			}
			for _, art := range []string{"xmpp-pruefen", "xmpp-anwahl", "xmpp-abwahl", "xmpp-einstellungen", "xmpp-vergroessern"} {
				if a := letzterAuftrag(ctx, art); a != nil {
					out[art] = a
				}
			}
			return out, nil
		}}

	operations["xmpp.konto.anlegen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name string `json:"name"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			z, err := d.KontoAnlegen(ctx, a.Name)
			return xmppAntwort(map[string]any{"zugang": z}, err)
		}}
	operations["xmpp.konto.passwort"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name string `json:"name"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			z, err := d.PasswortNeu(ctx, a.Name)
			return xmppAntwort(map[string]any{"zugang": z}, err)
		}}
	operations["xmpp.konto.loeschen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name string `json:"name"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"geloescht": a.Name}, d.KontoEntfernen(ctx, a.Name))
		}}
	operations["xmpp.konto.behalten"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name     string `json:"name"`
				Behalten bool   `json:"behalten"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"behalten": a.Behalten}, d.KontoBehalten(ctx, a.Name, a.Behalten))
		}}
	operations["xmpp.block.anlegen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Name   string `json:"name"`
				Anzahl int    `json:"anzahl"`
				Ablauf string `json:"ablauf"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			b, z, err := d.BlockAnlegen(ctx, a.Name, a.Anzahl, a.Ablauf)
			return xmppAntwort(map[string]any{"block": b, "zugaenge": z}, err)
		}}
	operations["xmpp.block.verlaengern"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID     int64  `json:"id"`
				Ablauf string `json:"ablauf"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"id": a.ID}, d.BlockVerlaengern(ctx, a.ID, a.Ablauf))
		}}
	operations["xmpp.block.zugaenge"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			b, z, err := d.BlockZugaengeNeu(ctx, id)
			return xmppAntwort(map[string]any{"block": b, "zugaenge": z}, err)
		}}
	operations["xmpp.block.loeschen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := decodeID(raw)
			if err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"id": id}, d.BlockLoeschen(ctx, id))
		}}
	operations["xmpp.pin.setzen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				PIN    string `json:"pin"`
				Tage   int    `json:"tage"`
				Konten int    `json:"konten"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"gesetzt": true}, d.PINSetzen(ctx, a.PIN, a.Tage, a.Konten))
		}}
	operations["xmpp.pin.schliessen"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			d, err := xmppNurGewaehlt()
			if err != nil {
				return xmppAntwort(nil, err)
			}
			return xmppAntwort(map[string]any{"geschlossen": true}, d.PINSchliessen(ctx))
		}}
	operations["xmpp.foederation"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				An bool `json:"an"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !xmpp.LiesWahl(XMPPWahlPfad) {
				return map[string]any{"fehler": "XMPP ist nicht gewählt."}, nil
			}
			return xmppJob(ctx, "xmpp-einstellungen", SchluesselXMPPFoederation, strconv.FormatBool(a.An))
		}}
	operations["xmpp.vergroessern"] = operation{allowed: admin,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Um uint64 `json:"um"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !xmpp.LiesWahl(XMPPWahlPfad) {
				return map[string]any{"fehler": "XMPP ist nicht gewählt."}, nil
			}
			if _, err := XMPPBelegung(); err != nil {
				return map[string]any{"fehler": "Der Speicher von XMPP besteht noch nicht."}, nil
			}
			if f := bedarf.SchrittePruefen(a.Um, xmppVergroesserbar()); f != "" {
				return map[string]any{"fehler": f}, nil
			}
			return xmppJob(ctx, "xmpp-vergroessern", SchluesselXMPPVergroessern, strconv.FormatUint(a.Um, 10))
		}}

	// Öffentliche Seite: Zustand der PIN und Konto mit PIN.
	operations["xmpp.pin.status"] = operation{allowed: seite,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			s := xmpp.PINStatus{Foederation: xmpp.LiesEinstellungen(XMPPEinstellungenPfad).Foederation}
			if !xmpp.LiesWahl(XMPPWahlPfad) {
				return s, nil
			}
			d, err := xmppDienstHolen()
			if err != nil {
				return s, nil
			}
			if p, _, ok, err := d.Reg.PINLesen(ctx); err == nil && ok {
				s.Offen = p.Offen(d.Jetzt().Unix())
			}
			return s, nil
		}}
	operations["xmpp.pin.konto"] = operation{allowed: seite,
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				PIN      string `json:"pin"`
				Name     string `json:"name"`
				Passwort string `json:"passwort"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if !xmpp.LiesWahl(XMPPWahlPfad) {
				return xmpp.PINAntwort{Code: xmpp.CodeGeschlossen, Fehler: "Hier können gerade keine Konten angelegt werden."}, nil
			}
			d, err := xmppDienstHolen()
			if err != nil {
				return nil, err
			}
			z, err := d.PINKonto(ctx, a.PIN, a.Name, a.Passwort)
			if err != nil {
				var f *xmpp.Fehler
				if errors.As(err, &f) {
					return xmpp.PINAntwort{Code: f.Code, Fehler: f.Meldung}, nil
				}
				return nil, err
			}
			return xmpp.PINAntwort{Zugang: &z}, nil
		}}
}
