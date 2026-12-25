package ereignis

// Ereigniscodes von GPS (SPEC.md 10.8). Komponente „gps“ ist die Verwaltung
// unter gps. und die Komponente als Ganzes. Standorte stehen nie darin.

var katalogGPS = map[string]Def{
	"GPS_DNS": {
		Schwere: Warnung, Komponenten: []string{"gps"},
		Titel:      "GPS wartet auf den DNS-Eintrag",
		Erklaerung: "GPS ist gewählt, aber der Name gps. der Hauptdomain zeigt noch nicht auf diesen Server. Bis dahin können Handys keinen Standort senden.",
		Abhilfe:    "Im Adminbereich unter „GPS“ steht der passende DNS-Eintrag. Nach dem Eintragen beim Domainanbieter dort „Jetzt prüfen“ wählen; sonst prüft FamilienWölkchen täglich selbst.",
	},
	"GPS_FEHLER": {
		Schwere: Problem, Komponenten: []string{"gps"},
		Titel:      "GPS nicht eingerichtet",
		Erklaerung: "Ein Auftrag von GPS (Prüfen, Wählen oder Abwählen) ist gescheitert. Die bisherige Einstellung gilt weiter.",
		Abhilfe:    "Im Adminbereich unter „GPS“ den Auftrag erneut starten. Bleibt der Fehler, im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"GPS_KARTE": {
		Schwere: Warnung, Komponenten: []string{"gps"},
		Titel:      "Karte für GPS nicht geladen",
		Erklaerung: "Die Karte von Deutschland konnte nicht geladen werden, oder ihr Prüfwert stimmte nicht. GPS nimmt weiter Standorte an und zeigt statt der Karte Links zu OpenStreetMap.",
		Abhilfe:    "Meist genügt Abwarten: Der Server versucht es stündlich erneut. Sonst den freien Platz prüfen und im Adminbereich unter „GPS“ „Karte jetzt laden“ wählen.",
	},
	"GPS_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"gps"},
		Titel:      "GPS gewählt",
		Erklaerung: "GPS wurde gewählt. Der Zugang unter gps. hat noch kein Passwort.",
		Abhilfe:    "Im Terminal einmal „sudo familienwoelkchen account-reset gps“ ausführen; das zeigt das erste Passwort. Danach unter gps. anmelden und TOTP einrichten.",
	},
	"GPS_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"gps"},
		Titel:      "GPS abgewählt",
		Erklaerung: "GPS wurde im Adminbereich abgewählt. Alle Geräte, Standorte, Freigabelinks, die Karte und der Zugang unter gps. wurden gelöscht.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
	"GPS_UPDATE_AUS": {
		Schwere: Hinweis, Komponenten: []string{"gps"},
		Titel:      "GPS beim Update nicht eingeschaltet",
		Erklaerung: "Das Update bringt die neue Komponente GPS. Sie wurde nicht eingeschaltet, weil eine Voraussetzung fehlte (DNS-Eintrag für gps., Arbeitsspeicher oder Platz); der Grund steht im Adminbereich.",
		Abhilfe:    "Wer GPS nutzen will, schafft die Voraussetzung und wählt es im Adminbereich unter „GPS“.",
	},
}

func init() {
	for k, v := range katalogGPS {
		Katalog[k] = v
	}
	Komponenten["gps"] = "GPS"
	DienstParams["gps"] = "GPS (Ortungsdienst)"
	DienstParams["verwaltung-gps"] = "Verwaltung von GPS"
	JobArten["gps-pruefen"] = "GPS prüfen"
	JobArten["gps-anwahl"] = "GPS wählen"
	JobArten["gps-abwahl"] = "GPS abwählen"
	JobArten["gps-karte"] = "Karte für GPS laden"
}
