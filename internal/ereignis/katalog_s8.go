package ereignis

// Mailserver (S8, SPEC.md 15, 16.4).

// ReputationParams sind die Sperrlisten der Reputationsprüfung
// (internal/reputation.Quellen; ein Test hält beide gleich).
var ReputationParams = map[string]string{
	"Barracuda": "Barracuda", "SpamCop": "SpamCop", "PSBL": "PSBL", "UCEPROTECT Stufe 1": "UCEPROTECT Stufe 1",
}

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
		Erklaerung: "Ein Postfach hat heute so viele Mails gesendet, wie eine seiner Versandgrenzen erlaubt: nach außen die eingestellte Grenze, innerhalb des Servers dreimal so viele. Weitere Mails dieser Art nimmt der Server erst morgen an; das Mailprogramm meldet einen vorübergehenden Fehler.",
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
	// Reputationsprüfung (SPEC.md 16.3): Parameter ist der Name der Liste.
	"REPUTATION_GELISTET": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: ReputationParams, Art: "reputation",
		Titel:      "Server-IP auf einer Sperrliste",
		Erklaerung: "Die tägliche Reputationsprüfung hat die öffentliche IPv4-Adresse des Servers auf einer Sperrliste für Mail gefunden. Empfänger, die diese Liste nutzen, lehnen Mails des Servers ab. Oft stammt der Eintrag vom Vornutzer der Adresse.",
		Abhilfe:    "In der Übersicht des Adminbereichs steht je Liste der Link zur Austragung. Den Antrag dort stellen; danach verschwindet die Meldung mit der nächsten täglichen Prüfung.",
	},
	"REPUTATION_PRUEFUNG_FEHLER": {
		Schwere: Hinweis, Komponenten: []string{"system"},
		Titel:      "Reputationsprüfung ohne Antwort",
		Erklaerung: "Keine der geprüften Sperrlisten hat die Abfrage beantwortet, oder der lokale Resolver war gestört. Das ist keine Entwarnung.",
		Abhilfe:    "Den DNS-Resolver mit dem Selbsttest prüfen. Der nächste tägliche Lauf versucht es erneut.",
	},
	// Testadressen-Blöcke (SPEC.md 15.7): ohne Adressen, ohne Mail.
	"MAIL_TESTBLOCK_ANGELEGT": {
		Schwere: Hinweis, Komponenten: []string{"mail"},
		Titel:      "Testadressen-Block angelegt",
		Erklaerung: "In der Mailoberfläche wurde ein Block mit Testadressen und eigenen Postfächern angelegt. Er läuft am gewählten Datum ab; danach werden seine Postfächer mit allen Mails gelöscht.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Sonst den Block in der Mailoberfläche sofort löschen und das Passwort des Adminbereichs ändern.",
	},
	"MAIL_TESTBLOCK_ABGELAUFEN": {
		Schwere: Hinweis, Komponenten: []string{"mail"},
		Titel:      "Testadressen-Block abgelaufen",
		Erklaerung: "Ein Block mit Testadressen hat sein Ablaufdatum überschritten. Seine Postfächer, Mails, Zugangsdaten und Zähler sind gelöscht; die Adressen bleiben als gesperrte Aliase, damit Mails an sie nicht im Sammelpostfach landen.",
		Abhilfe:    "Nichts zu tun. Werden die Adressen nicht mehr gebraucht, lassen sich die gesperrten Aliase auf der Seite des Blocks endgültig entfernen.",
	},
	"MAIL_TESTBLOCK_GELOESCHT": {
		Schwere: Hinweis, Komponenten: []string{"mail"},
		Titel:      "Testadressen-Block gelöscht",
		Erklaerung: "Ein Block mit Testadressen wurde vor seinem Ablaufdatum gelöscht. Postfächer, Mails, Zugangsdaten und Zähler sind entfernt; die Adressen bleiben als gesperrte Aliase.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
}

func init() {
	DiagnoseDienste["mail"] = "Mailserver (Postfix, Dovecot)"
	DienstParams["postfix"] = "Mailannahme und -versand (Postfix)"
	DienstParams["dovecot"] = "Postfächer (Dovecot)"
	DienstParams["maild"] = "Maildienst (Domains, Aliase, Milter)"
	for k, v := range katalogS8 {
		Katalog[k] = v
	}
}
