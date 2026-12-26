package preflight

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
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

// NextcloudVolume ist die vorab belegte Volumedatei (internal/nextcloud).
var NextcloudVolume = "/var/lib/familienwoelkchen-nextcloud/daten.img"

// Der Plattenplan (SPEC.md 19.1, 20.1) steht in internal/bedarf: feste
// Posten plus das Volume jeder gewählten Komponente. Die Vorprüfung verlangt
// bei der Erstinstallation den Plan der Wahl mit der Nextcloud-Mindestgröße,
// bei einer bestehenden Installation den Rest plus die noch fehlenden Volumes.

// PlattenBedarf ist der Platz, den die Vorprüfung verlangt, und ob die
// Installation schon besteht (Nextcloud-Volume vorhanden).
func PlattenBedarf(in Inputs) (need uint64, besteht bool) {
	fi, err := os.Stat(NextcloudVolume)
	ncDa := err == nil && fi.Mode().IsRegular()
	if !ncDa && !in.Installed {
		return bedarf.Erstinstallation(in.Wahl, bedarf.NextcloudPlan(in.Nextcloud)), false
	}
	// Bestehende Installation: Die Programme sind installiert; frei bleiben
	// muss der Rest des Plans neben den fehlenden Speicherbereichen – bei
	// einer nachträglichen Wahl von Nextcloud auch ihr Programmcode.
	fehlend := bedarf.VolumesKlein(in.Wahl, in.VolumesVorhanden)
	if in.Nextcloud && !ncDa {
		fehlend += bedarf.NextcloudNachtraeglich()
	}
	need = bedarf.Rest()
	if fehlend > 0 {
		need += fehlend + bedarf.Spielraum
	}
	return need, true
}

// plattenMindest ist der Platz, ohne den die Vorprüfung ablehnt. Kommen auf
// einem bestehenden Server keine Speicherbereiche hinzu (Update, Reparatur,
// Abwahl, Rücknahme), genügt die harte Untergrenze: Der Plan hält Platz für
// Wachstum frei, den der Lauf selbst nicht braucht. Bis v2.7 galt der ganze
// Plan; ein Update begann dann mit 6 GiB, hielt Dienste an, und neuer wie
// alter Installer lehnten ab.
func plattenMindest(in Inputs) uint64 {
	need, besteht := PlattenBedarf(in)
	switch {
	case besteht && need == bedarf.Rest():
		return bedarf.HarteUntergrenze
	case besteht && in.PlanUnterschreiten:
		// Ausdrücklich bestätigte Unterschreitung (Adminbereich, SPEC.md
		// 3.3.1): Die Sicherheitsreserve bleibt unangetastet.
		return min(need, bedarf.VolumesKlein(in.Wahl, in.VolumesVorhanden)+bedarf.HarteUntergrenze)
	}
	return need
}

const inodesMin = 500_000

// MemTotal liefert MemTotal aus /proc/meminfo in Bytes.
func MemTotal() (uint64, error) { return memTotal() }

// ProfilFuer ordnet MemTotal einem Profil zu (unter 1,75 GiB ebenfalls das
// kleine Profil; die Vorprüfung lehnt solche Server ab).
func ProfilFuer(mem uint64) Profil {
	if bedarf.KleinesProfil(mem) {
		return ProfilKlein
	}
	return ProfilStandard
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

// ramText beschreibt, was der Arbeitsspeicher trägt. Der Satz folgt aus
// derselben Regel, mit der Installer und Adminbereich die Wahl prüfen
// (internal/bedarf.RAMPasst), statt eine feste Zusage zu machen.
func ramText(mem uint64) string {
	profil := "Standardprofil"
	if bedarf.KleinesProfil(mem) {
		profil = "2-GB-Profil mit kleineren Einstellungen"
	}
	alle := map[string]bool{}
	for _, k := range bedarf.Komponenten {
		alle[k.ID] = true
	}
	b, v, ok := bedarf.RAMPasst(alle, mem)
	if ok {
		return fmt.Sprintf("%s nutzbar: %s, alle Komponenten wählbar (Plan mit Reserve %d MiB von %d MiB)", gib(mem), profil, b, v)
	}
	g := bedarf.GroessteWahl(mem)
	gb, _, _ := bedarf.RAMPasst(g, mem)
	return fmt.Sprintf("%s nutzbar: %s; alle Komponenten zusammen bräuchten mit Reserve %d MiB (vorhanden %d MiB). "+
		"Wählbar ist etwa: %s (%d MiB); der Installer prüft die Wahl", gib(mem), profil, b, v, bedarf.Namen(g), gb)
}

func (p *runner) checkResources() {
	mem, err := memTotal()
	switch {
	case err != nil:
		p.fail(Result{Code: "PF_RES_RAM", Bereich: bRessourcen, Voraussetzung: "Arbeitsspeicher",
			Beobachtet: "MemTotal nicht lesbar", Soll: "lesbares /proc/meminfo"})
	case mem >= bedarf.RAMKleinMin:
		p.facts.Profil = ProfilFuer(mem)
		p.ok(bRessourcen, "Arbeitsspeicher", ramText(mem))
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
	p.platzBewerten(dir, free)
	p.inodesBewerten(st.Ffree)
	p.checkBudget(dir)
}

func (p *runner) platzBewerten(dir string, free uint64) {
	need, besteht := PlattenBedarf(p.in)
	mindest := plattenMindest(p.in)
	switch {
	case free >= need && besteht:
		p.ok(bRessourcen, "Speicherplatz", fmt.Sprintf("%s frei, der Plattenplan verlangt %s neben den bestehenden Speicherbereichen", gib(free), gib(need)))
	case free >= need:
		p.ok(bRessourcen, "Speicherplatz", fmt.Sprintf("%s frei, Plan der Auswahl benötigt %s%s", gib(free), gib(need), map[bool]string{true: " (Nextcloud mit 5 GB)"}[p.in.Nextcloud]))
	case besteht && (free >= mindest || p.in.Ruecknahme):
		// Bei einer Rücknahme sind Dienste schon angehalten: Ablehnen hieße,
		// den Server auf halbem Weg stehen zu lassen.
		soll := "für diesen Lauf genug; die Sicherheitsreserve von 4 GiB bleibt frei"
		if p.in.PlanUnterschreiten {
			soll = "Unterschreitung im Adminbereich bestätigt; die Sicherheitsreserve von 4 GiB bleibt frei"
		}
		p.warn(Result{Code: "PF_RES_PLATTENPLAN", Bereich: bRessourcen, Voraussetzung: "Speicherplatz",
			Beobachtet: fmt.Sprintf("%s frei, der Plattenplan verlangt %s", gib(free), gib(need)),
			Soll:       soll,
			Abhilfe:    []string{"Die Festplatte beim Anbieter vergrößern, damit Updates, Postfächer und Datenbanken auf Dauer Platz haben."}})
	default:
		ab := []string{
			"Einen Server mit mindestens 25 GB Festplatte wählen (empfohlen 40 GB) oder die Festplatte beim Anbieter vergrößern.",
		}
		if besteht {
			ab = []string{"Platz schaffen: die Festplatte beim Anbieter vergrößern, große Postfächer leeren oder im Adminbereich eine nicht genutzte Komponente abwählen (dabei werden ihre Daten gelöscht)."}
		}
		if !besteht {
			ab = append(ab, "Der Plan der gewählten Komponenten setzt sich zusammen aus:")
			for _, x := range bedarf.PlanZeilen(p.in.Wahl, bedarf.NextcloudPlan(p.in.Nextcloud)) {
				ab = append(ab, fmt.Sprintf("   %s: %s", x.Name, gib(x.Bytes)))
			}
		} else if mindest != bedarf.HarteUntergrenze {
			ab = append(ab, "Neben den bestehenden Speicherbereichen müssen Freigabeartefakte, Datenbanken, Sammelpostfach und die Sicherheitsreserve Platz haben"+
				", dazu die Speicherbereiche neu gewählter Komponenten.")
		}
		ab = append(ab, "Die Reserve von 4 GiB schützt vor einer vollen Platte und wird nicht verkleinert.")
		p.fail(Result{Code: "PF_RES_PLATTE", Bereich: bRessourcen, Voraussetzung: "Speicherplatz",
			Beobachtet: fmt.Sprintf("%s frei auf dem Dateisystem von %s", gib(free), dir),
			Soll:       fmt.Sprintf("mindestens %s frei", gib(mindest)),
			Abhilfe:    ab})
	}
}

func (p *runner) inodesBewerten(frei uint64) {
	if frei >= inodesMin {
		p.ok(bRessourcen, "Inodes", fmt.Sprintf("%d frei", frei))
	} else {
		p.fail(Result{Code: "PF_RES_INODES", Bereich: bRessourcen, Voraussetzung: "Inodes",
			Beobachtet: fmt.Sprintf("%d freie Inodes", frei), Soll: fmt.Sprintf("mindestens %d freie Inodes", inodesMin),
			Abhilfe: []string{"Einen frischen Server verwenden; ein Dateisystem mit zu wenigen Inodes lässt sich nicht nachträglich erweitern."}})
	}
}

// checkBudget belegt eine private Prüfdatei vorab und prüft die belegten
// Blöcke (hartes Budget, SPEC.md 19.1, Messung S0 E-C6).
func (p *runner) checkBudget(dir string) {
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
