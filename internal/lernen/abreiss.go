package lernen

import (
	"fmt"
	"strings"
	"time"
)

// Abreissliste ist die Textdatei mit den Codes eines Stapels zum Ausdrucken
// und Zerschneiden (SPEC.md 10.5): je Code ein Abschnitt mit Adresse, Code,
// Ablaufdatum, Kontaktadresse und kurzer Anleitung, getrennt durch eine
// Schnittlinie. Die Bezeichnung des Stapels steht nur im Kopf, nicht auf
// den einzelnen Zetteln.
func Abreissliste(domain, bezeichnung string, gueltigBis time.Time, codes []string) string {
	var b strings.Builder
	bis := gueltigBis.In(Berlin).Format("02.01.2006")
	fmt.Fprintf(&b, "Einladungscodes der Lernspiele – Stapel „%s“\n%d Codes, gültig bis %s, jeder Code nur einmal.\n\n", bezeichnung, len(codes), bis)
	linie := strings.Repeat("- ", 18) + "✂ " + strings.Repeat("- ", 18)
	for _, c := range codes {
		b.WriteString(linie + "\n\n")
		fmt.Fprintf(&b, "Lernspiele: 1x1-Trainer und Erdkundig\n")
		fmt.Fprintf(&b, "Adresse:          https://%s/\n", Host(domain))
		fmt.Fprintf(&b, "Einladungscode:   %s\n", c)
		fmt.Fprintf(&b, "Gültig bis:       %s (nur einmal verwendbar)\n\n", bis)
		b.WriteString("So geht es: Adresse öffnen, ein Spiel wählen und „Konto anlegen“\n")
		b.WriteString("antippen. Einen Benutzernamen ausdenken (bitte nicht den echten\n")
		b.WriteString("Namen), ein Passwort mit mindestens 6 Zeichen wählen und den Code\n")
		b.WriteString("eingeben. Das Konto gilt für beide Spiele.\n")
		fmt.Fprintf(&b, "Fragen und Hilfe: %s@%s oder %s@%s\n\n", AliasEinmaleins, domain, AliasErdkundig, domain)
	}
	b.WriteString(linie + "\n")
	return b.String()
}
