// Package bedarf ist die einzige Quelle für den Platten- und
// Arbeitsspeicherbedarf von FamilienWölkchen (SPEC.md 19.1, 20.1): fester
// Plattenplan, Volume und RAM-Planwert jeder Komponente. Vorprüfung,
// Installer, Update, Adminbereich und die Tabellen in README und SPEC leiten
// ihre Zahlen hieraus ab; der Simulationstest prüft alle Kombinationen.
//
// Das Paket hat keine Abhängigkeiten im Projekt, damit jedes andere Paket es
// verwenden kann.
package bedarf

import (
	"fmt"
	"slices"
	"strings"
)

// Einheiten.
const (
	MiB = uint64(1) << 20
	GiB = uint64(1) << 30
	GB  = uint64(1_000_000_000)
)

// Posten ist ein fester Posten des Plattenplans.
type Posten struct {
	Name  string
	Bytes uint64
	// Einmalig: nach der Erstinstallation schon belegt (Programme), muss
	// danach also nicht mehr frei bleiben.
	Einmalig bool
}

// Fest sind die Posten, die jede Installation braucht, unabhängig von der
// Wahl der Komponenten. Die Begründung der Werte steht in
// docs/s1/plattenplan.md.
var Fest = []Posten{
	{Name: "Programme, Pakete und Komponenten", Bytes: 3 * GiB, Einmalig: true},
	{Name: "Freigabeartefakte alt/neu, Updatepakete und Wartungscheckpoint", Bytes: 3 * GiB},
	{Name: "Datenbanken, Ereignisse, Filterlisten und Warteschlange", Bytes: 3 * GiB / 2},
	{Name: "Sammelpostfach (Kontingent 1 GB)", Bytes: Sammelpostfach},
	{Name: "Sicherheitsreserve des Festplattenschutzes", Bytes: Sicherheitsreserve},
}

// Sammelpostfach ist das Standardkontingent des Sammelpostfachs.
const Sammelpostfach = GB

// Sicherheitsreserve: Unter ihr sperrt der Festplattenschutz Schreibzugriffe
// (SPEC.md 19.2, Stufe D1). Sie wird nie verkleinert.
const Sicherheitsreserve = 4 * GiB

// Spielraum ist der zusätzliche freie Platz, den das Anlegen eines Volumes
// übrig lässt (Wachstum während der restlichen Einrichtung, Ereignisse).
const Spielraum = 512 * MiB

// HarteUntergrenze ist der freie Platz, den ein Volume auch nach einer
// ausdrücklich bestätigten Unterschreitung des Plans übrig lassen muss
// (SPEC.md 3.3.1): Darunter griffe der Festplattenschutz sofort.
const HarteUntergrenze = Sicherheitsreserve + Spielraum

// Volumes der kleinen Komponenten (Entscheidung v2.1): 500 MB, im
// Adminbereich in Schritten von 0,5 GB vergrößerbar.
const (
	VolumeKlein   = 500 * 1_000_000
	VolumeSchritt = 500 * 1_000_000
	NextcloudMin  = 5 * GB
	// NextcloudCode ist der Programmcode von Nextcloud mit Notizen
	// (entpackt etwa 0,8 GB). Er gehört zum Posten „Programme“; bei einer
	// nachträglichen Wahl im Betrieb muss er zusätzlich Platz haben.
	NextcloudCode = GiB
)

// NextcloudPlan ist das Nextcloud-Volume im Plan der Erstinstallation:
// die Mindestgröße, wenn Nextcloud gewählt ist, sonst 0.
func NextcloudPlan(gewaehlt bool) uint64 {
	if gewaehlt {
		return NextcloudMin
	}
	return 0
}

// NextcloudNachtraeglich ist der Platz, den eine nachträgliche Wahl von
// Nextcloud über den Rest des Plans hinaus braucht: Mindestvolume und Code.
func NextcloudNachtraeglich() uint64 { return NextcloudMin + NextcloudCode }

// Komponente ist eine wählbare Komponente mit ihrem Bedarf
// (Komponentenregister, SPEC.md 3.3.1).
type Komponente struct {
	// ID ist der Name in --komponenten.
	ID string
	// Name und Zweck für Rückfragen und Tabellen.
	Name, Zweck string
	// Host ist der zusätzliche DNS-Name (leer: keiner), Weitere sind
	// weitere Namen unterhalb der Hauptdomain.
	Host    string
	Weitere []string
	// Volume ist die Größe des eigenen, vorab belegten Datenvolumes bei der
	// Anlage (0: keines). Nextcloud hat 0: Ihre Größe wählt der Betreiber
	// (mindestens NextcloudMin), der Plan rechnet sie getrennt.
	Volume uint64
	// Daten sind feste Daten außerhalb eines Volumes, die nach der Wahl
	// geladen werden (GPS: die Karte); der Plan rechnet sie wie ein Volume.
	Daten uint64
	// Sonst ist der übrige Plattenbedarf (Programme, Listen) für die Anzeige;
	// er gehört zum Posten „Programme, Pakete und Komponenten“.
	Sonst string
	// RAMKlein und RAMStandard sind der geplante Arbeitsspeicher in MiB im
	// 2-GB- und im Standardprofil, einschließlich kurzer Spitzen.
	RAMKlein, RAMStandard int
}

// Komponenten sind die wählbaren Komponenten in der Reihenfolge der Rückfrage.
var Komponenten = []Komponente{
	{ID: "nextcloud", Name: "Nextcloud mit Notizen", Zweck: "Dateien, Fotos, Kalender, Kontakte und Notizen der Familie", Host: "cloud",
		Sonst: "eigener Speicherbereich, mindestens 5 GB (Größe wählbar, später vergrößerbar)", RAMKlein: 496, RAMStandard: 576},
	{ID: "etherpad", Name: "Etherpad", Zweck: "gemeinsame Textseiten ohne Anmeldung", Host: "pad",
		Volume: VolumeKlein, RAMKlein: 300, RAMStandard: 380},
	{ID: "lernspiele", Name: "Lernspiele", Zweck: "1x1-Trainer und Erdkundig mit Konten für Kinder", Host: "lernen",
		Sonst: "unter 50 MB", RAMKlein: 64, RAMStandard: 64},
	{ID: "dnsfilter", Name: "DNS-Filterlisten", Zweck: "Sperrlisten gegen Werbung, Schadseiten und Erwachseneninhalte für VPN-Geräte",
		Sonst: "etwa 100 MB für die Listen", RAMKlein: 200, RAMStandard: 200},
	{ID: "tor", Name: "Tor-Modus", Zweck: "einzelne VPN-Geräte über das Tor-Netz",
		Sonst: "etwa 50 MB", RAMKlein: 64, RAMStandard: 64},
	{ID: "torfreigaben", Name: "Tor-Freigaben", Zweck: "einzelne Dateien verschlüsselt über eine eigene Onion-Adresse weitergeben", Host: "tor",
		Volume: VolumeKlein, RAMKlein: 160, RAMStandard: 160},
	{ID: "xmpp", Name: "XMPP", Zweck: "eigener Chatserver (name@xmpp.domain) mit Gruppenchats und Bildern", Host: "xmpp", Weitere: []string{"gruppen.xmpp"},
		Volume: VolumeKlein, RAMKlein: 128, RAMStandard: 160},
	{ID: "gps", Name: "GPS", Zweck: "Standorte der eigenen Handys auf einer Karte, mit Freigabelinks (App OwnTracks)", Host: "gps",
		Daten: 1_500 * 1_000_000, Sonst: "1,5 GB für die Karte von Deutschland", RAMKlein: 96, RAMStandard: 96},
}

// RAM-Schwellen auf MemTotal. Ein 4-GB-Server meldet etwa 3,8 GiB, ein
// 2-GB-Server etwa 1,9 GiB (Kernel und Firmware belegen den Rest).
const (
	RAMStandardMin = 3584 * MiB // 3,5 GiB: Standardprofil
	RAMKleinMin    = 1792 * MiB // 1,75 GiB: 2-GB-Profil
)

// KleinesProfil meldet, ob MemTotal zum 2-GB-Profil gehört.
func KleinesProfil(memTotal uint64) bool { return memTotal < RAMStandardMin }

// RAMPasst prüft eine Wahl gegen den Arbeitsspeicher (MemTotal in Bytes):
// Grundbedarf, Komponenten und Reserve müssen hineinpassen.
func RAMPasst(wahl map[string]bool, memTotal uint64) (bedarf, verfuegbar int, ok bool) {
	bedarf = RAMBedarf(wahl, KleinesProfil(memTotal)) + RAMReserve
	verfuegbar = int(memTotal / MiB)
	return bedarf, verfuegbar, bedarf <= verfuegbar
}

// GroessteWahl ist die Wahl mit möglichst vielen Komponenten, die in
// memTotal passt: Komponenten in der Reihenfolge des Registers, jede, die
// noch hineinpasst. Die Vorprüfung beschreibt damit, was ein kleiner Server
// tragen kann (statt einer festen Zusage).
func GroessteWahl(memTotal uint64) map[string]bool {
	wahl := map[string]bool{}
	for _, k := range Komponenten {
		wahl[k.ID] = true
		if _, _, ok := RAMPasst(wahl, memTotal); !ok {
			wahl[k.ID] = false
		}
	}
	return wahl
}

// Namen ist die Liste der Namen einer Wahl („Etherpad, XMPP“; leer: „keine“).
func Namen(wahl map[string]bool) string {
	var n []string
	for _, k := range Komponenten {
		if wahl[k.ID] {
			n = append(n, k.Name)
		}
	}
	if len(n) == 0 {
		return "keine"
	}
	return strings.Join(n, ", ")
}

// Grundbedarf der Pflichtbestandteile (System, Mail, WireGuard, Verwaltung)
// unter Last und die Reserve, die immer frei bleiben soll, in MiB (gemessen
// in S9 und im Labor jeder Version, SPEC.md 20.1). Bis v2.0 war Nextcloud
// Pflicht und im Grundbedarf enthalten (840/920 MiB); seit v2.1 steht sie
// mit 496/576 MiB im Register (PHP-FPM mit Caddy-Anteil 384 MiB, MariaDB und
// Valkey 192 MiB; im 2-GB-Profil kleinerer Pufferpool und weniger Worker).
const (
	RAMBasisKlein    = 344
	RAMBasisStandard = 344
	RAMReserve       = 256
)

// Nach liefert eine Komponente nach ID.
func Nach(id string) (Komponente, bool) {
	i := slices.IndexFunc(Komponenten, func(k Komponente) bool { return k.ID == id })
	if i < 0 {
		return Komponente{}, false
	}
	return Komponenten[i], true
}

// RAM ist der Planwert im Profil (klein: 2-GB-Profil).
func (k Komponente) RAM(klein bool) int {
	if klein {
		return k.RAMKlein
	}
	return k.RAMStandard
}

// Platz ist der Plattenbedarf, den die Wahl neben den festen Posten belegt.
func (k Komponente) Platz() uint64 { return k.Volume + k.Daten }

// PlatzText beschreibt den Plattenbedarf für Rückfragen und Tabellen.
func (k Komponente) PlatzText() string {
	if k.Volume > 0 {
		return GBText(k.Volume) + " eigener Speicherbereich (später vergrößerbar)"
	}
	return k.Sonst
}

// RAMBedarf ist der geplante Bedarf in MiB für eine Wahl.
func RAMBedarf(wahl map[string]bool, klein bool) int {
	n := RAMBasisStandard
	if klein {
		n = RAMBasisKlein
	}
	for _, k := range Komponenten {
		if wahl[k.ID] {
			n += k.RAM(klein)
		}
	}
	return n
}

// FestSumme ist die Summe der festen Posten.
func FestSumme() uint64 {
	var s uint64
	for _, p := range Fest {
		s += p.Bytes
	}
	return s
}

// Rest ist der Platz, der im Betrieb neben allen Volumes frei bleiben muss:
// alle festen Posten außer den einmaligen (Programme sind installiert).
func Rest() uint64 {
	var s uint64
	for _, p := range Fest {
		if !p.Einmalig {
			s += p.Bytes
		}
	}
	return s
}

// BleibtFrei ist der Platz, den das Anlegen oder Vergrößern eines Volumes im
// Betrieb übrig lässt: Rest und Spielraum.
func BleibtFrei() uint64 { return Rest() + Spielraum }

// NeuesVolume ist der freie Platz, den das Anlegen oder Vergrößern eines
// Volumes um groesse im Betrieb voraussetzt.
func NeuesVolume(groesse uint64) uint64 { return groesse + BleibtFrei() }

// MailReserve bleibt beim Prüfen der Postfachkontingente frei: der Rest ohne
// das Sammelpostfach, das als Zusage mitzählt.
func MailReserve() uint64 { return Rest() - Sammelpostfach }

// VolumesKlein ist die Summe der kleinen Volumes und festen Daten einer Wahl,
// die noch nicht bestehen (vorhanden meldet je ID, ob es schon angelegt ist; nil:
// keines).
func VolumesKlein(wahl, vorhanden map[string]bool) uint64 {
	var s uint64
	for _, k := range Komponenten {
		if wahl[k.ID] && !vorhanden[k.ID] {
			s += k.Platz()
		}
	}
	return s
}

// Erstinstallation ist der freie Platz, den eine frische Installation mit
// dieser Wahl und Nextcloud-Größe nc (0: ohne Nextcloud) braucht.
func Erstinstallation(wahl map[string]bool, nc uint64) uint64 {
	return FestSumme() + VolumesKlein(wahl, nil) + nc + Spielraum
}

// NebenNextcloud ist der Platz, der neben einem noch anzulegenden
// Nextcloud-Volume frei bleiben muss: alle übrigen Posten einschließlich der
// noch fehlenden kleinen Volumes und – vor der Installation der Programme –
// des Programmpostens.
func NebenNextcloud(wahl, vorhanden map[string]bool, programmeInstalliert bool) uint64 {
	n := Rest() + Spielraum + VolumesKlein(wahl, vorhanden)
	if !programmeInstalliert {
		n += programme()
	}
	return n
}

func programme() uint64 {
	var s uint64
	for _, p := range Fest {
		if p.Einmalig {
			s += p.Bytes
		}
	}
	return s
}

// PlanZeilen ist der Plattenplan einer Wahl zum Anzeigen (Vorprüfung, Doku):
// feste Posten, die Volumes der gewählten Komponenten und Nextcloud mit nc.
func PlanZeilen(wahl map[string]bool, nc uint64) []Posten {
	var l []Posten
	if nc > 0 {
		l = append(l, Posten{Name: "Nextcloud-Volume (mindestens 5 GB, Größe bei der Installation gewählt)", Bytes: nc})
	}
	for _, k := range Komponenten {
		if wahl[k.ID] && k.Volume > 0 {
			l = append(l, Posten{Name: "Speicherbereich " + k.Name, Bytes: k.Volume})
		}
		if wahl[k.ID] && k.Daten > 0 {
			l = append(l, Posten{Name: "Daten " + k.Name, Bytes: k.Daten})
		}
	}
	l = append(l, Fest...)
	l = append(l, Posten{Name: "Spielraum während der Einrichtung", Bytes: Spielraum})
	return l
}

// GBText formatiert Bytes als GB mit einer Nachkommastelle (deutsch).
func GBText(b uint64) string {
	return strings.Replace(fmt.Sprintf("%.1f GB", float64(b)/float64(GB)), ".", ",", 1)
}

// Platzlage beschreibt, ob ein neues Volume in den Plan passt (SPEC.md
// 3.3.1): Plan ist der freie Platz, den der Plattenplan verlangt, Hart die
// Untergrenze, die auch eine bestätigte Unterschreitung einhält.
type Platzlage struct {
	Volume, Frei, Plan, Hart uint64
}

// LageFuerVolume bewertet ein neues Volume von groesse Bytes bei frei Bytes.
func LageFuerVolume(frei, groesse uint64) Platzlage {
	return Platzlage{Volume: groesse, Frei: frei, Plan: NeuesVolume(groesse), Hart: groesse + HarteUntergrenze}
}

// PlanOK: Das Volume passt in den Plattenplan.
func (l Platzlage) PlanOK() bool { return l.Frei >= l.Plan }

// HartOK: Das Volume passt wenigstens über die harte Untergrenze.
func (l Platzlage) HartOK() bool { return l.Frei >= l.Hart }

// Fehlt ist der Platz, der zum Plan fehlt.
func (l Platzlage) Fehlt() uint64 {
	if l.Frei >= l.Plan {
		return 0
	}
	return l.Plan - l.Frei
}

// Folgen erklären, was eine Unterschreitung des Plattenplans bedeutet (für
// die Warnung im Adminbereich).
func Folgen() []string {
	return []string{
		"Updates und Wartungscheckpoints brauchen zusammen bis zu " + GiBText(postenNach("Freigabeartefakte")) + "; sie können scheitern, solange der Platz fehlt. Sicherheitsupdates kommen dann verspätet.",
		"Der Festplattenschutz greift früher: Sinkt der freie Platz unter " + GiBText(Sicherheitsreserve) + ", sperrt er Schreibzugriffe – Uploads in Nextcloud, neue Mails, Pads und Chats warten dann.",
		"Neue Postfächer und größere Kontingente lehnt die Mailverwaltung ab, solange der Plan nicht erfüllt ist.",
		"Datenbanken, Ereignisprotokoll, Filterlisten und Mailwarteschlange haben weniger Luft für Spitzen.",
		"Der Adminbereich zeigt „Plattenplan unterschritten“, bis wieder genug Platz frei ist. Abhilfe: die Festplatte beim Serveranbieter vergrößern oder eine Komponente abwählen.",
	}
}

func postenNach(anfang string) uint64 {
	for _, p := range Fest {
		if strings.HasPrefix(p.Name, anfang) {
			return p.Bytes
		}
	}
	return 0
}

// GiBText formatiert Bytes als GiB mit einer Nachkommastelle (deutsch).
func GiBText(b uint64) string {
	return strings.Replace(fmt.Sprintf("%.1f GiB", float64(b)/float64(GiB)), ".", ",", 1)
}

// Vergroesserbar ist die größte Vergrößerung eines kleinen Volumes bei frei
// Bytes freiem Platz: ganze Schritte von 0,5 GB, danach bleiben Rest und
// Spielraum frei, höchstens obergrenze.
func Vergroesserbar(frei, obergrenze uint64) uint64 {
	if frei <= BleibtFrei() {
		return 0
	}
	n := (frei - BleibtFrei()) / VolumeSchritt * VolumeSchritt
	return min(n, obergrenze/VolumeSchritt*VolumeSchritt)
}

// SchrittePruefen prüft eine gewählte Vergrößerung um Bytes gegen das
// Raster und die Obergrenze max; leer heißt: zulässig.
func SchrittePruefen(um, max uint64) string {
	switch {
	case max < VolumeSchritt:
		return "Zu wenig freier Platz auf dem Server; erst die Festplatte beim Anbieter vergrößern."
	case um < VolumeSchritt || um%VolumeSchritt != 0 || um > max:
		return "Möglich sind 0,5 bis " + GBZahl(max) + " GB in Schritten von 0,5 GB."
	}
	return ""
}

// GBLesen liest eine Eingabe in GB mit höchstens einer Nachkommastelle
// („1,5“ oder „1.5“) und liefert Bytes.
func GBLesen(s string) (uint64, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.ToLower(s)), "gb"))
	s = strings.Replace(s, ",", ".", 1)
	ganz, zehntel, punkt := strings.Cut(s, ".")
	if ganz == "" {
		ganz = "0"
	}
	if len(ganz) > 4 || (punkt && len(zehntel) != 1) {
		return 0, false
	}
	var n uint64
	for _, c := range ganz + zehntel {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	if !punkt {
		n *= 10
	}
	return n * (GB / 10), true
}

// GBZahl formatiert Bytes als GB-Zahl mit Komma und höchstens einer
// Nachkommastelle („2,5“, „3“) für Meldungen.
func GBZahl(b uint64) string {
	z := b / (GB / 10)
	if z%10 == 0 {
		return fmt.Sprint(z / 10)
	}
	return fmt.Sprintf("%d,%d", z/10, z%10)
}

// GBAttribut formatiert Bytes als GB-Zahl mit Punkt für HTML-Attribute.
func GBAttribut(b uint64) string { return strings.Replace(GBZahl(b), ",", ".", 1) }
