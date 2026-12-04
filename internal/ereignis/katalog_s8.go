package ereignis

// Mailserver (S8, SPEC.md 15, 16.4).

var katalogS8 = map[string]Def{
	"MAIL_ALIASGRENZE": {
		Schwere: Warnung, Komponenten: []string{"mail"}, Art: "grenzen",
		Titel:      "Aliasgrenze erreicht",
		Erklaerung: "Für eine Domain sind heute schon 20 neue Aliase entstanden oder es gibt 1.000 Aliase. Mails an noch unbekannte Adressen werden vorübergehend abgelehnt (Absender versuchen es später erneut), und das Sammelpostfach kann nicht von neuen Adressen senden. Bestehende Aliase arbeiten weiter.",
		Abhilfe:    "Meist genügt Abwarten bis morgen. Häufen sich Mails an erfundene Adressen, in der Mailoberfläche das Catchall der Domain abschalten; nie benutzte Aliase lassen sich dort löschen.",
	},
	"MAIL_VERSANDGRENZE": {
		Schwere: Warnung, Komponenten: []string{"mail"}, Art: "grenzen",
		Titel:      "Versandgrenze eines Postfachs erreicht",
		Erklaerung: "Ein Postfach hat heute so viele Mails gesendet, wie seine Versandgrenze erlaubt. Weitere Mails nimmt der Server erst morgen an; das Mailprogramm meldet einen vorübergehenden Fehler.",
		Abhilfe:    "Wenn das erwartet war, in der Mailoberfläche die Versandgrenze des Postfachs erhöhen. Wenn nicht, die Zugangsdaten des Postfachs neu erzeugen: Vielleicht sendet jemand anderes damit.",
	},
	"MAIL_KONTINGENT": {
		Schwere: Warnung, Komponenten: []string{"mail"}, Art: "grenzen",
		Titel:      "Postfach zu mehr als 90 Prozent belegt",
		Erklaerung: "Ein Postfach ist fast voll. Ist es ganz voll, lehnt der Server neue Mails dafür ab; beim Sammelpostfach kommen dann auch keine Benachrichtigungen mehr an.",
		Abhilfe:    "Alte Mails im Mailprogramm löschen und den Papierkorb leeren oder in der Mailoberfläche das Kontingent des Postfachs erhöhen.",
	},
	"MAIL_WARTESCHLANGE": {
		Schwere: Problem, Komponenten: []string{"mail"}, Art: "dienste",
		Titel:      "Mailwarteschlange voll",
		Erklaerung: "Die Warteschlange für ausgehende und noch nicht zugestellte Mails hat ihr Budget von 512 MiB erreicht. Neue Mails werden vorübergehend abgelehnt, statt sie ungesehen anzunehmen und später zu verlieren.",
		Abhilfe:    "Meist sind Gegenstellen gestört und Mails warten auf erneute Zustellung; sie verfallen nach spätestens 48 Stunden. Mit „sudo familienwoelkchen diagnose mail“ die laufende Ausgabe ansehen.",
	},
}

func init() {
	DiagnoseDienste["mail"] = "Mailserver (Postfix, Dovecot)"
	for k, v := range katalogS8 {
		Katalog[k] = v
	}
}
