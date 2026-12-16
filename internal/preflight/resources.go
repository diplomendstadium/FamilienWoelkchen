package preflight

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const bRessourcen = "Ressourcen"

// Profil ist das gemessene Ressourcenprofil (SPEC.md 20.1).
type Profil string

const (
	// ProfilStandard: vollständiges Profil ab ungefähr 4 GB RAM.
	ProfilStandard Profil = "standard-4gb"
	// ProfilKlein: gemessene 2-GB-Auswahl mit kleineren Einstellungen.
	ProfilKlein Profil = "reduziert-2gb"
)

// RAM-Schwellen auf MemTotal. Ein 4-GB-Server meldet etwa 3,8 GiB, ein
// 2-GB-Server etwa 1,9 GiB (Kernel und Firmware belegen den Rest).
const (
	ramStandardMin = 3584 << 20 // 3,5 GiB
	ramKleinMin    = 1792 << 20 // 1,75 GiB
)

// Plattenplan (SPEC.md 19.1, 20.1): Arbeitsbudget für die Erstinstallation.
// Die Werte stehen in docs/s1/plattenplan.md und sind dort begründet.
var plattenplan = []struct {
	Name  string
	Bytes uint64
}{
	{"Nextcloud-Volume (mindestens 5 GB, Größe bei der Installation gewählt)", 5_000_000_000},
	{"Sammelpostfach (Kontingent 1 GB)", 1_000_000_000},
	{"Etherpad-Daten", 1 << 30},
	{"Programme, Pakete und Komponenten", 3 << 30},
	{"Freigabeartefakte alt/neu, Updatepakete und Wartungscheckpoint", 3 << 30},
	{"Datenbanken, Ereignisse, Filterlisten und Warteschlange", 3 << 29},
	{"Sicherheitsreserve des Festplattenschutzes", 4 << 30},
}

// Posten des Plattenplans, die nach der Einrichtung von Nextcloud schon
// belegt sind: das vorab belegte Nextcloud-Volume und die Programme.
const (
	postenNextcloud = "Nextcloud-Volume (mindestens 5 GB, Größe bei der Installation gewählt)"
	postenProgramme = "Programme, Pakete und Komponenten"
)

// NextcloudVolume ist die vorab belegte Volumedatei (internal/nextcloud).
var NextcloudVolume = "/var/lib/familienwoelkchen-nextcloud/daten.img"

// Betriebsspielraum ist der zusätzliche freie Platz nach dem Anlegen des
// Nextcloud-Volumes für Wachstum während der restlichen Einrichtung.
const Betriebsspielraum = 512 << 20

// PlanRest ist der Platzbedarf aller Posten außer Nextcloud-Volume und
// Programmen: Er muss nach der Einrichtung von Nextcloud frei bleiben.
func PlanRest() uint64 {
	var s uint64
	for _, x := range plattenplan {
		if x.Name != postenNextcloud && x.Name != postenProgramme {
			s += x.Bytes
		}
	}
	return s
}

// FreiNachNextcloud ist der freie Platz, den das Nextcloud-Volume bei seiner
// Anlage mindestens übrig lässt: Die übrigen Bereiche behalten ihren Plan.
func FreiNachNextcloud() uint64 { return PlanRest() + Betriebsspielraum }

// RestBeiInstallation ist der Mindestrest, der vor der Einrichtung neben dem
// gewählten Nextcloud-Volume frei bleiben muss: alle Posten außer Nextcloud
// einschließlich der noch zu installierenden Programme.
func RestBeiInstallation() uint64 { return FreiNachNextcloud() + postenBytes(postenProgramme) }

func postenBytes(name string) uint64 {
	for _, x := range plattenplan {
		if x.Name == name {
			return x.Bytes
		}
	}
	return 0
}

// PlattenplanSumme ist der mindestens freie Platz für die Erstinstallation.
func PlattenplanSumme() uint64 {
	var s uint64
	for _, x := range plattenplan {
		s += x.Bytes
	}
	return s
}

const inodesMin = 500_000

// MemTotal liefert MemTotal aus /proc/meminfo in Bytes.
func MemTotal() (uint64, error) { return memTotal() }

// ProfilFuer ordnet MemTotal einem Profil zu (unter 1,75 GiB ebenfalls das
// kleine Profil; die Vorprüfung lehnt solche Server ab).
func ProfilFuer(mem uint64) Profil {
	if mem >= ramStandardMin {
		return ProfilStandard
	}
	return ProfilKlein
}

func memTotal() (uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb << 10, err
		}
	}
	return 0, fmt.Errorf("MemTotal fehlt")
}

func gib(b uint64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }

func (p *runner) checkResources() {
	mem, err := memTotal()
	switch {
	case err != nil:
		p.fail(Result{Code: "PF_RES_RAM", Bereich: bRessourcen, Voraussetzung: "Arbeitsspeicher",
			Beobachtet: "MemTotal nicht lesbar", Soll: "lesbares /proc/meminfo"})
	case mem >= ramStandardMin:
		p.facts.Profil = ProfilStandard
		p.ok(bRessourcen, "Arbeitsspeicher", gib(mem)+" nutzbar: vollständiges Standardprofil (4 GB)")
	case mem >= ramKleinMin:
		p.facts.Profil = ProfilKlein
		p.ok(bRessourcen, "Arbeitsspeicher", gib(mem)+" nutzbar: gemessene 2-GB-Auswahl mit allen Komponenten und kleineren Einstellungen")
	default:
		p.fail(Result{Code: "PF_RES_RAM", Bereich: bRessourcen, Voraussetzung: "Arbeitsspeicher",
			Beobachtet: gib(mem) + " nutzbar (MemTotal)",
			Soll:       "mindestens ein Server mit 2 GB RAM (MemTotal ab 1,75 GiB); empfohlen 4 GB",
			Abhilfe: []string{
				"Beim Anbieter einen Servertyp mit 4 GB RAM wählen (empfohlen) oder mindestens 2 GB.",
				"Abwählen einzelner Komponenten reicht unter 2 GB nicht aus, weil Nextcloud, Mailserver und VPN Pflicht sind.",
			}})
	}
	p.checkDisk("/var/lib")
}

// checkDisk prüft freien Platz, Inodes und ein funktionierendes hartes Budget
// (vorab belegter Platz per fallocate) auf dem Dateisystem von dir.
func (p *runner) checkDisk(dir string) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		p.fail(Result{Code: "PF_RES_PLATTE", Bereich: bRessourcen, Voraussetzung: "Speicherplatz",
			Beobachtet: "Dateisystem von " + dir + " nicht lesbar", Soll: "lesbares Dateisystem"})
		return
	}
	free := st.Bavail * uint64(st.Bsize)
	need := PlattenplanSumme()
	volume := false
	if fi, err := os.Stat(NextcloudVolume); err == nil && fi.Mode().IsRegular() {
		// Wiederholung oder Update: Nextcloud-Volume und Programme belegen
		// ihren Posten bereits; frei bleiben müssen die übrigen Posten.
		need, volume = PlanRest(), true
	}
	if free >= need {
		if volume {
			p.ok(bRessourcen, "Speicherplatz", fmt.Sprintf("%s frei, übrige Bereiche benötigen %s (Nextcloud-Volume besteht)", gib(free), gib(need)))
		} else {
			p.ok(bRessourcen, "Speicherplatz", fmt.Sprintf("%s frei, Plan benötigt %s", gib(free), gib(need)))
		}
	} else {
		ab := []string{
			"Einen Server mit mindestens 25 GB Festplatte wählen (empfohlen 40 GB) oder die Festplatte beim Anbieter vergrößern.",
			"Der Plan setzt sich zusammen aus:",
		}
		for _, x := range plattenplan {
			ab = append(ab, fmt.Sprintf("   %s: %s", x.Name, gib(x.Bytes)))
		}
		ab = append(ab, "Die Reserve von 4 GiB schützt vor einer vollen Platte und wird nicht verkleinert.")
		p.fail(Result{Code: "PF_RES_PLATTE", Bereich: bRessourcen, Voraussetzung: "Speicherplatz",
			Beobachtet: fmt.Sprintf("%s frei auf dem Dateisystem von %s", gib(free), dir),
			Soll:       fmt.Sprintf("mindestens %s frei für den vollständigen Plattenplan", gib(need)),
			Abhilfe:    ab})
	}
	if st.Ffree >= inodesMin {
		p.ok(bRessourcen, "Inodes", fmt.Sprintf("%d frei", st.Ffree))
	} else {
		p.fail(Result{Code: "PF_RES_INODES", Bereich: bRessourcen, Voraussetzung: "Inodes",
			Beobachtet: fmt.Sprintf("%d freie Inodes", st.Ffree), Soll: fmt.Sprintf("mindestens %d freie Inodes", inodesMin),
			Abhilfe: []string{"Einen frischen Server verwenden; ein Dateisystem mit zu wenigen Inodes lässt sich nicht nachträglich erweitern."}})
	}
	// Hartes Budget: eine private Prüfdatei vorab belegen und die belegten
	// Blöcke prüfen (SPEC.md 19.1, Messung S0 E-C6).
	f, err := os.CreateTemp(dir, ".familienwoelkchen-budgettest-*")
	if err != nil {
		p.fail(Result{Code: "PF_RES_BUDGET", Bereich: bRessourcen, Voraussetzung: "Hartes Speicherbudget",
			Beobachtet: "keine Prüfdatei anlegbar", Soll: "schreibbares " + dir})
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	const size = 64 << 20
	err = unix.Fallocate(int(f.Fd()), 0, 0, size)
	var fst unix.Stat_t
	if err == nil {
		err = unix.Fstat(int(f.Fd()), &fst)
	}
	if err == nil && fst.Blocks*512 >= size {
		p.ok(bRessourcen, "Hartes Speicherbudget", "vorab belegter Platz wird vom Dateisystem garantiert (fallocate)")
		return
	}
	p.fail(Result{Code: "PF_RES_BUDGET", Bereich: bRessourcen, Voraussetzung: "Hartes Speicherbudget",
		Beobachtet: "das Dateisystem garantiert vorab belegten Platz nicht (fallocate)",
		Soll:       "ext4 oder xfs mit fallocate-Unterstützung (Debian-Standard)",
		Abhilfe:    []string{"Ein Standardabbild mit ext4-Wurzeldateisystem verwenden."}})
}
