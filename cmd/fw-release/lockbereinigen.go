package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Pakete, die overrides.yaml mit „'-'“ entfernt (die ungenutzten
// Datenbanktreiber), streicht pnpm nur als direkte Abhängigkeiten. Aus einer
// bestehenden pnpm-lock.yaml übernimmt es sie weiter als aufgelöste optionale
// Peers von ueberdb2 und installiert sie samt ihren Abhängigkeiten. Eine
// vollständige Neuauflösung würde dagegen Hunderte andere Versionen
// verschieben. lockBereinigen entfernt die Pakete deshalb gezielt aus der
// Lockfile: aus den Peer-Zusätzen der Schlüssel und Versionen, aus den
// Abhängigkeitslisten der Snapshots und danach alle Einträge, die von keinem
// Workspace-Paket mehr erreichbar sind. Andere Versionen ändern sich nicht.

// entfernteOverrides liefert die Pakete, die overrides.yaml ohne Bereich mit
// „'-'“ entfernt.
func entfernteOverrides(eigene []byte) map[string]bool {
	weg := map[string]bool{}
	for _, z := range strings.Split(string(eigene), "\n") {
		m := overrideZeile.FindStringSubmatch(z)
		if m == nil || m[1] != m[4] || m[3] != "" || m[5] != "-" {
			continue
		}
		weg[m[2]] = true
	}
	return weg
}

// lockEintrag ist ein Eintrag der Abschnitte packages: oder snapshots:.
type lockEintrag struct {
	schluessel string
	zeilen     []string // erste Zeile ist die Schlüsselzeile
}

// peerName liefert den Paketnamen einer Peer-Gruppe „name@version…“.
func peerName(gruppe string) string {
	if strings.HasPrefix(gruppe, "@") {
		if i := strings.Index(gruppe[1:], "@"); i >= 0 {
			return gruppe[:i+1]
		}
		return gruppe
	}
	if i := strings.Index(gruppe, "@"); i >= 0 {
		return gruppe[:i]
	}
	return gruppe
}

// peersStreichen entfernt aus s alle Klammergruppen „(name@…)“ der obersten
// Ebene und darunter, deren Paket in weg steht, und meldet die gestrichenen
// Namen.
func peersStreichen(s string, weg map[string]bool) (string, []string, error) {
	var b strings.Builder
	var gestrichen []string
	for i := 0; i < len(s); {
		if s[i] != '(' {
			b.WriteByte(s[i])
			i++
			continue
		}
		tiefe, j := 0, i
		for ; j < len(s); j++ {
			if s[j] == '(' {
				tiefe++
			} else if s[j] == ')' {
				tiefe--
				if tiefe == 0 {
					break
				}
			}
		}
		if j == len(s) {
			return "", nil, fmt.Errorf("pnpm-lock.yaml: Klammern in %q unausgeglichen", s)
		}
		gruppe := s[i+1 : j]
		if n := peerName(gruppe); weg[n] {
			gestrichen = append(gestrichen, n)
		} else {
			innen, g, err := peersStreichen(gruppe, weg)
			if err != nil {
				return "", nil, err
			}
			gestrichen = append(gestrichen, g...)
			b.WriteString("(" + innen + ")")
		}
		i = j + 1
	}
	return b.String(), gestrichen, nil
}

// basisSchluessel streicht den Peer-Zusatz: „a@1(b@2)“ → „a@1“.
func basisSchluessel(k string) string {
	if i := strings.Index(k, "("); i > 0 {
		return k[:i]
	}
	return k
}

// zielSchluessel bildet aus Name und Versionsangabe einer Abhängigkeit den
// Snapshot-Schlüssel; Aliase („npm:“-Abhängigkeiten) tragen den echten Namen
// schon in der Version.
func zielSchluessel(name, version string) string {
	if strings.Contains(basisSchluessel(version)[1:], "@") {
		return version
	}
	return name + "@" + version
}

func entquoten(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1]
	}
	return s
}

// eintraegeLesen zerlegt einen Abschnitt in seine Einträge.
func eintraegeLesen(zeilen []string) ([]lockEintrag, error) {
	var out []lockEintrag
	for _, z := range zeilen {
		switch {
		case z == "":
		case strings.HasPrefix(z, "  ") && !strings.HasPrefix(z, "   "):
			k := strings.TrimPrefix(z, "  ")
			k = strings.TrimSuffix(k, " {}")
			if !strings.HasSuffix(k, ":") {
				return nil, fmt.Errorf("pnpm-lock.yaml: unerwartete Zeile %q", z)
			}
			out = append(out, lockEintrag{schluessel: entquoten(strings.TrimSuffix(k, ":")), zeilen: []string{z}})
		case strings.HasPrefix(z, "    ") && len(out) > 0:
			out[len(out)-1].zeilen = append(out[len(out)-1].zeilen, z)
		default:
			return nil, fmt.Errorf("pnpm-lock.yaml: unerwartete Zeile %q", z)
		}
	}
	return out, nil
}

func eintraegeSchreiben(es []lockEintrag) []string {
	var out []string
	for _, e := range es {
		out = append(out, "")
		out = append(out, e.zeilen...)
	}
	return append(out, "")
}

// abhaengigkeiten liefert die Snapshot-Schlüssel der Abhängigkeiten eines
// Snapshots (dependencies und optionalDependencies).
func abhaengigkeiten(e lockEintrag) []string {
	var out []string
	abschnitt := ""
	for _, z := range e.zeilen[1:] {
		if strings.HasPrefix(z, "    ") && !strings.HasPrefix(z, "     ") {
			abschnitt = strings.TrimSuffix(strings.TrimSpace(z), ":")
			continue
		}
		if abschnitt != "dependencies" && abschnitt != "optionalDependencies" {
			continue
		}
		n, v, ok := strings.Cut(strings.TrimSpace(z), ": ")
		if !ok {
			continue
		}
		n, v = entquoten(n), entquoten(v)
		if strings.HasPrefix(v, "link:") {
			continue
		}
		out = append(out, zielSchluessel(n, v))
	}
	return out
}

// optionalePeers liefert je Paket (packages:) die als optional markierten Peers.
func optionalePeers(es []lockEintrag) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, e := range es {
		abschnitt, peer := "", ""
		for _, z := range e.zeilen[1:] {
			t := strings.TrimSpace(z)
			switch {
			case strings.HasPrefix(z, "    ") && !strings.HasPrefix(z, "     "):
				abschnitt = strings.TrimSuffix(t, ":")
			case abschnitt == "peerDependenciesMeta" && strings.HasPrefix(z, "      ") && !strings.HasPrefix(z, "       "):
				peer = entquoten(strings.TrimSuffix(t, ":"))
			case abschnitt == "peerDependenciesMeta" && t == "optional: true":
				if out[e.schluessel] == nil {
					out[e.schluessel] = map[string]bool{}
				}
				out[e.schluessel][peer] = true
			}
		}
	}
	return out
}

// lockBereinigen entfernt die Pakete aus weg aus der Lockfile (siehe oben) und
// liefert die neue Lockfile mit der Zahl der entfallenen Paketversionen.
func lockBereinigen(lock []byte, weg map[string]bool) ([]byte, int, error) {
	if len(weg) == 0 {
		return lock, 0, nil
	}
	alle := strings.Split(string(lock), "\n")
	// pnpm schreibt seit Version 11 vor der eigentlichen Lockfile ein eigenes
	// YAML-Dokument (pnpm selbst); bearbeitet wird nur das letzte.
	anfang := 0
	for i, z := range alle {
		if z == "---" {
			anfang = i + 1
		}
	}
	kopf, zeilen := alle[:anfang], alle[anfang:]
	abschnitte := map[string][2]int{}
	var reihenfolge []string
	for i, z := range zeilen {
		if z != "" && !strings.HasPrefix(z, " ") {
			name := strings.TrimSuffix(z, ":")
			if len(reihenfolge) > 0 {
				v := abschnitte[reihenfolge[len(reihenfolge)-1]]
				abschnitte[reihenfolge[len(reihenfolge)-1]] = [2]int{v[0], i}
			}
			abschnitte[name] = [2]int{i + 1, len(zeilen)}
			reihenfolge = append(reihenfolge, name)
		}
	}
	for _, n := range []string{"importers", "packages", "snapshots"} {
		if _, ok := abschnitte[n]; !ok {
			return nil, 0, fmt.Errorf("pnpm-lock.yaml: Abschnitt %s: fehlt", n)
		}
	}
	teil := func(n string) []string { v := abschnitte[n]; return zeilen[v[0]:v[1]] }

	pakete, err := eintraegeLesen(teil("packages"))
	if err != nil {
		return nil, 0, err
	}
	snapshots, err := eintraegeLesen(teil("snapshots"))
	if err != nil {
		return nil, 0, err
	}
	optional := optionalePeers(pakete)

	// Workspace-Pakete: Peer-Zusätze streichen, Wurzeln der Erreichbarkeit sammeln.
	importers := append([]string{}, teil("importers")...)
	var wurzeln []string
	name := ""
	for i, z := range importers {
		neu, _, err := peersStreichen(z, weg)
		if err != nil {
			return nil, 0, err
		}
		importers[i] = neu
		t := strings.TrimSpace(neu)
		switch {
		case strings.HasPrefix(neu, "      ") && !strings.HasPrefix(neu, "       "):
			name = entquoten(strings.TrimSuffix(t, ":"))
		case strings.HasPrefix(neu, "        version: "):
			v := entquoten(strings.TrimPrefix(t, "version: "))
			if !strings.HasPrefix(v, "link:") {
				if weg[name] {
					return nil, 0, fmt.Errorf("pnpm-lock.yaml: Workspace-Paket hängt noch direkt von %s ab (Override „'-'“ greift nicht)", name)
				}
				wurzeln = append(wurzeln, zielSchluessel(name, v))
			}
		}
	}

	// Snapshots: Zusätze streichen (nur optionale Peers), Abhängigkeiten auf
	// entfernte Pakete weglassen.
	index := map[string]int{}
	var neueSnapshots []lockEintrag
	for _, e := range snapshots {
		k, gestrichen, err := peersStreichen(e.schluessel, weg)
		if err != nil {
			return nil, 0, err
		}
		// Nur Gruppen der obersten Ebene sind Peers dieses Pakets; tiefere
		// gehören zu Peers von Peers und werden an deren Snapshot geprüft.
		for _, g := range gestrichen {
			if enthaeltPeerGruppe(e.schluessel, g) && !optional[basisSchluessel(k)][g] {
				return nil, 0, fmt.Errorf("pnpm-lock.yaml: %s ist kein optionaler Peer von %s", g, basisSchluessel(k))
			}
		}
		z := []string{strings.Replace(e.zeilen[0], e.schluessel, k, 1)}
		abschnitt := ""
		for _, l := range e.zeilen[1:] {
			if strings.HasPrefix(l, "    ") && !strings.HasPrefix(l, "     ") {
				abschnitt = strings.TrimSuffix(strings.TrimSpace(l), ":")
				z = append(z, l)
				continue
			}
			t := strings.TrimSpace(l)
			switch abschnitt {
			case "dependencies", "optionalDependencies":
				if n, _, ok := strings.Cut(t, ": "); ok && weg[entquoten(n)] {
					continue
				}
			case "transitivePeerDependencies":
				if weg[entquoten(strings.TrimPrefix(t, "- "))] {
					continue
				}
			}
			neu, _, err := peersStreichen(l, weg)
			if err != nil {
				return nil, 0, err
			}
			z = append(z, neu)
		}
		z = abschnitteOhneInhalt(z)
		if len(z) == 1 && !strings.HasSuffix(z[0], " {}") {
			z[0] += " {}"
		}
		ne := lockEintrag{schluessel: k, zeilen: z}
		if j, ok := index[k]; ok {
			if strings.Join(neueSnapshots[j].zeilen[1:], "\n") != strings.Join(z[1:], "\n") {
				return nil, 0, fmt.Errorf("pnpm-lock.yaml: Snapshots für %s widersprechen sich nach dem Entfernen", k)
			}
			continue
		}
		index[k] = len(neueSnapshots)
		neueSnapshots = append(neueSnapshots, ne)
	}

	// Erreichbarkeit von den Workspace-Paketen aus.
	erreicht := map[string]bool{}
	stapel := wurzeln
	for len(stapel) > 0 {
		k := stapel[len(stapel)-1]
		stapel = stapel[:len(stapel)-1]
		if erreicht[k] {
			continue
		}
		j, ok := index[k]
		if !ok {
			return nil, 0, fmt.Errorf("pnpm-lock.yaml: Snapshot %s fehlt", k)
		}
		erreicht[k] = true
		stapel = append(stapel, abhaengigkeiten(neueSnapshots[j])...)
	}
	basis := map[string]bool{}
	var behalten []lockEintrag
	for _, e := range neueSnapshots {
		if erreicht[e.schluessel] {
			behalten = append(behalten, e)
			basis[basisSchluessel(e.schluessel)] = true
		}
	}
	var paketeNeu []lockEintrag
	var entfallen []string
	for _, e := range pakete {
		if basis[e.schluessel] {
			paketeNeu = append(paketeNeu, e)
		} else {
			entfallen = append(entfallen, e.schluessel)
		}
	}
	for n := range weg {
		for b := range basis {
			if peerName(b) == n {
				return nil, 0, fmt.Errorf("pnpm-lock.yaml: %s ist nach dem Entfernen noch erreichbar", b)
			}
		}
	}
	sort.Strings(entfallen)

	var out []string
	out = append(out, kopf...)
	for _, n := range reihenfolge {
		v := abschnitte[n]
		out = append(out, zeilen[v[0]-1])
		switch n {
		case "importers":
			out = append(out, importers...)
		case "packages":
			out = append(out, eintraegeSchreiben(paketeNeu)...)
		case "snapshots":
			out = append(out, eintraegeSchreiben(behalten)...)
		default:
			out = append(out, zeilen[v[0]:v[1]]...)
		}
	}
	text := strings.Join(out, "\n")
	text = strings.TrimRight(text, "\n") + "\n"
	return []byte(text), len(entfallen), nil
}

// enthaeltPeerGruppe meldet, ob der Schlüssel eine Peer-Gruppe des Pakets n
// auf oberster Ebene trägt.
func enthaeltPeerGruppe(schluessel, n string) bool {
	tiefe := 0
	for i := 0; i < len(schluessel); i++ {
		switch schluessel[i] {
		case '(':
			if tiefe == 0 && peerName(schluessel[i+1:]) == n {
				return true
			}
			tiefe++
		case ')':
			tiefe--
		}
	}
	return false
}

// abschnitteOhneInhalt entfernt Unterabschnitte eines Eintrags, die nach dem
// Streichen leer sind (etwa optionalDependencies: ohne Zeilen darunter).
func abschnitteOhneInhalt(z []string) []string {
	out := []string{z[0]}
	for i := 1; i < len(z); i++ {
		l := z[i]
		if strings.HasPrefix(l, "    ") && !strings.HasPrefix(l, "     ") && strings.HasSuffix(l, ":") {
			if i+1 >= len(z) || !strings.HasPrefix(z[i+1], "      ") {
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

var errLockNichtBereinigt = errors.New("pnpm hat entfernte Pakete wieder in pnpm-lock.yaml aufgenommen")

// lockEnthaelt liefert die Paketversionen aus weg, die im Abschnitt packages:
// stehen.
func lockEnthaelt(lock []byte, weg map[string]bool) []string {
	var out []string
	in := false
	for _, z := range strings.Split(string(lock), "\n") {
		if z != "" && !strings.HasPrefix(z, " ") {
			in = z == "packages:"
			continue
		}
		if in && strings.HasPrefix(z, "  ") && !strings.HasPrefix(z, "   ") {
			k := entquoten(strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(z, "  "), " {}"), ":"))
			if weg[peerName(k)] {
				out = append(out, k)
			}
		}
	}
	return out
}
