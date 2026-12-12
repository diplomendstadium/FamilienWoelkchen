package ereignis

// Ereigniscodes der Lernspiele (SPEC.md 10.5).

var katalogLernen = map[string]Def{
	"LERNEN_DNS": {
		Schwere: Warnung, Komponenten: []string{"lernen"},
		Titel:      "Lernspiele warten auf den DNS-Eintrag",
		Erklaerung: "Die Lernspiele sind gewählt, aber der Name lernen. der Hauptdomain zeigt noch nicht auf diesen Server. Bis dahin sind 1x1-Trainer und Erdkundig nicht erreichbar; alle anderen Dienste laufen normal.",
		Abhilfe:    "Im Adminbereich unter „Lernspiele“ steht der passende DNS-Eintrag. Nach dem Eintragen beim Domainanbieter dort „Jetzt prüfen“ wählen; sonst prüft FamilienWölkchen täglich selbst. Wer die Lernspiele nicht braucht, wählt sie dort ab.",
	},
	"LERNEN_FEHLER": {
		Schwere: Problem, Komponenten: []string{"lernen"},
		Titel:      "Lernspiele nicht eingerichtet",
		Erklaerung: "Ein Auftrag der Lernspiele (Prüfen, Wählen oder Abwählen) ist gescheitert. Die bisherige Einstellung des HTTPS-Frontends gilt weiter.",
		Abhilfe:    "Im Adminbereich unter „Lernspiele“ den Auftrag erneut starten. Bleibt der Fehler, im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"LERNEN_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"lernen"},
		Titel:      "Lernspiele abgewählt",
		Erklaerung: "Die Lernspiele wurden im Adminbereich abgewählt. Alle Konten, Spielstände und Einladungscodes wurden gelöscht und der Dienst gestoppt.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Wieder wählen beginnt ohne Konten; Spielstände ohne Konto in den Browsern bleiben davon unberührt.",
	},
	"LERNEN_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"lernen"},
		Titel:      "Lernspiele gewählt",
		Erklaerung: "Die Lernspiele wurden im Adminbereich gewählt.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Zeigt lernen. noch nicht auf diesen Server, nennt der Adminbereich den fehlenden DNS-Eintrag.",
	},
}

func init() {
	for k, v := range katalogLernen {
		Katalog[k] = v
	}
	Komponenten["lernen"] = "Lernspiele"
	DienstParams["lernen"] = "Lernspiele"
	JobArten["lernen-pruefen"] = "Lernspiele prüfen"
	JobArten["lernen-anwahl"] = "Lernspiele wählen"
	JobArten["lernen-abwahl"] = "Lernspiele abwählen"
}
