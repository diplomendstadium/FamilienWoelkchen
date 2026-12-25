package ereignis

// Ereigniscodes von v2.1: Komponenten trotz zu wenig Platz für den
// Plattenplan (SPEC.md 3.3.1, 19.1).

var katalogV21 = map[string]Def{
	"NEXTCLOUD_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"nextcloud"},
		Titel:      "Nextcloud gewählt",
		Erklaerung: "Nextcloud wurde im Adminbereich gewählt und ist unter cloud. erreichbar. Sie beginnt ohne Dateien und Konten.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Den ersten Zugang „hausmeister“ setzt auf dem Server: sudo familienwoelkchen account-reset nextcloud-hausmeister",
	},
	"NEXTCLOUD_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"nextcloud"},
		Titel:      "Nextcloud abgewählt",
		Erklaerung: "Nextcloud wurde im Adminbereich abgewählt. Alle Dateien, Konten, Kalender, Kontakte und Notizen wurden gelöscht, ebenso Datenbank und Speicherbereich; cloud. wird nicht mehr ausgeliefert.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Ein Vollbackup von vorher enthält Nextcloud weiterhin.",
	},
	// Befund F-05: maild meldet jeden neu erzeugten Postfachzugang selbst.
	"MAIL_ZUGANG_NEU": {
		Schwere: Warnung, Sicherheit: true, Komponenten: []string{"mail"}, Art: "sicherheit",
		Params: map[string]string{"1": "1. neuer Zugang in 24 Stunden", "2": "2. neuer Zugang in 24 Stunden", "3": "3. neuer Zugang in 24 Stunden",
			"4": "4. neuer Zugang in 24 Stunden", "5": "5. neuer Zugang in 24 Stunden (Grenze erreicht)"},
		Titel: "Zugangsdaten eines Postfachs neu erzeugt",
		Erklaerung: "In der Mailverwaltung wurden die Zugangsdaten eines bestehenden Postfachs neu erzeugt. Wer sie hat, kann alle Mails dieses Postfachs lesen; das bisherige Passwort gilt nicht mehr. " +
			"Der Mailserver meldet jeden neuen Zugang selbst und erzeugt höchstens fünf in 24 Stunden; die Mailverwaltung kann das weder umgehen noch unterdrücken.",
		Abhilfe: "Nichts zu tun, wenn du das selbst warst. Wenn nicht: sofort das Passwort des Kontos mail ändern (Notfall: sudo familienwoelkchen account-reset mail), " +
			"dann in der Mailverwaltung die Zugangsdaten der betroffenen Postfächer erneut erzeugen und den Nutzern geben.",
	},
	"MAIL_ZUGANG_GRENZE": {
		Schwere: Problem, Sicherheit: true, Komponenten: []string{"mail"}, Art: "sicherheit",
		Titel:      "Grenze für neue Postfachzugänge erreicht",
		Erklaerung: "In 24 Stunden wurden fünf Zugänge bestehender Postfächer neu erzeugt, und ein weiterer wurde verlangt. Der Mailserver hat ihn abgelehnt. So viele neue Zugänge sind ungewöhnlich und können bedeuten, dass jemand anderes die Mailverwaltung bedient.",
		Abhilfe:    "Wenn du das nicht selbst warst: sofort das Passwort des Kontos mail ändern (Notfall: sudo familienwoelkchen account-reset mail) und die Zugangsdaten der betroffenen Postfächer erneut erzeugen, sobald die Grenze es zulässt.",
	},
	// Audit v2.3, H-1: Nur der Root-Befehl ändert den Schlüssel und meldet es.
	"SICHERUNG_SCHLUESSEL_GEAENDERT": {
		Schwere: Warnung, NurRoot: true, Sicherheit: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Sicherungsschlüssel geändert",
		Erklaerung: "Im Terminal wurde ein neuer Schlüssel für Sicherungen hinterlegt. Neue Sicherungen sind nur mit dem zugehörigen privaten Schlüssel lesbar; ältere brauchen weiter den bisherigen.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Wenn nicht: Jemand hat root-Zugriff auf den Server. SSH-Zugänge prüfen und den Schlüssel neu setzen: sudo familienwoelkchen sicherungsschluessel neu",
	},
	"PLATTENPLAN_UNTERSCHRITTEN": {
		Schwere: Warnung, NurRoot: true, Komponenten: []string{"system"}, Art: "platte",
		Params: map[string]string{"etherpad": "Etherpad", "torfreigaben": "Tor-Freigaben", "xmpp": "XMPP", "gps": "GPS", "nextcloud": "Nextcloud"},
		Titel:  "Plattenplan unterschritten",
		Erklaerung: "Eine Komponente wurde nach ausdrücklicher Warnung gewählt, obwohl ihr Speicherbereich den Plattenplan unterschreitet. " +
			"Updates und Wartungscheckpoints können scheitern, der Festplattenschutz greift früher, und die Mailverwaltung lehnt neue Postfächer und größere Kontingente ab. " +
			"Die Sicherheitsreserve von 4 GiB ist unangetastet.",
		Abhilfe: "Die Festplatte beim Serveranbieter vergrößern oder eine Komponente abwählen. Sobald wieder genug Platz frei ist, gilt das Ereignis von selbst als behoben.",
	},
}

func init() {
	for k, v := range katalogV21 {
		Katalog[k] = v
	}
	JobArten["etherpad-vergroessern"] = "Speicher von Etherpad vergrößern"
	JobArten["nextcloud-anwahl"] = "Nextcloud wählen"
	JobArten["nextcloud-abwahl"] = "Nextcloud abwählen"
}
