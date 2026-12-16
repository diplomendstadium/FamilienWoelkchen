package ereignis

// Ereigniscodes der Tor-Freigaben (SPEC.md 10.6). Komponente „tordateien“
// ist die Verwaltung unter tor. und die Komponente als Ganzes.

var katalogTorDateien = map[string]Def{
	"TORDATEIEN_DNS": {
		Schwere: Warnung, Komponenten: []string{"tordateien"},
		Titel:      "Tor-Freigaben warten auf den DNS-Eintrag",
		Erklaerung: "Die Tor-Freigaben sind gewählt, aber der Name tor. der Hauptdomain zeigt noch nicht auf diesen Server. Bis dahin ist ihre Verwaltung nicht erreichbar; bestehende Freigaben bleiben über Tor erreichbar.",
		Abhilfe:    "Im Adminbereich unter „Tor-Freigaben“ steht der passende DNS-Eintrag. Nach dem Eintragen beim Domainanbieter dort „Jetzt prüfen“ wählen; sonst prüft FamilienWölkchen täglich selbst.",
	},
	"TORDATEIEN_FEHLER": {
		Schwere: Problem, Komponenten: []string{"tordateien"},
		Titel:      "Tor-Freigaben nicht eingerichtet",
		Erklaerung: "Ein Auftrag der Tor-Freigaben (Prüfen, Wählen, Abwählen oder Speicher vergrößern) ist gescheitert. Die bisherige Einstellung gilt weiter.",
		Abhilfe:    "Im Adminbereich unter „Tor-Freigaben“ den Auftrag erneut starten. Bleibt der Fehler, im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"TORDATEIEN_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"tordateien"},
		Titel:      "Tor-Freigaben gewählt",
		Erklaerung: "Die Tor-Freigaben wurden gewählt. Der Zugang unter tor. hat noch kein Passwort.",
		Abhilfe:    "Im Terminal einmal „sudo familienwoelkchen account-reset tor“ ausführen; das zeigt das erste Passwort. Danach unter tor. anmelden und TOTP einrichten.",
	},
	"TORDATEIEN_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"tordateien"},
		Titel:      "Tor-Freigaben abgewählt",
		Erklaerung: "Die Tor-Freigaben wurden im Adminbereich abgewählt. Alle Freigaben, Dateien, Onion-Adressen und der Zugang unter tor. wurden gelöscht.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
	"TORDATEIEN_UPDATE_AUS": {
		Schwere: Hinweis, Komponenten: []string{"tordateien"},
		Titel:      "Tor-Freigaben beim Update nicht eingeschaltet",
		Erklaerung: "Das Update bringt die neue Komponente Tor-Freigaben. Sie wurde nicht eingeschaltet, weil eine Voraussetzung fehlte (DNS-Eintrag für tor., Arbeitsspeicher oder Platz); der Grund steht im Adminbereich.",
		Abhilfe:    "Wer die Tor-Freigaben nutzen will, schafft die Voraussetzung und wählt sie im Adminbereich unter „Tor-Freigaben“.",
	},
}

func init() {
	for k, v := range katalogTorDateien {
		Katalog[k] = v
	}
	Komponenten["tordateien"] = "Tor-Freigaben"
	DienstParams["tordateien"] = "Tor-Freigaben (Ablage)"
	DienstParams["verwaltung-tordateien"] = "Verwaltung der Tor-Freigaben"
	JobArten["tordateien-pruefen"] = "Tor-Freigaben prüfen"
	JobArten["tordateien-anwahl"] = "Tor-Freigaben wählen"
	JobArten["tordateien-abwahl"] = "Tor-Freigaben abwählen"
	JobArten["tordateien-vergroessern"] = "Speicher der Tor-Freigaben vergrößern"
}
