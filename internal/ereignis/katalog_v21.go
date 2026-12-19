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
	"PLATTENPLAN_UNTERSCHRITTEN": {
		Schwere: Warnung, NurRoot: true, Komponenten: []string{"system"}, Art: "platte",
		Params: map[string]string{"etherpad": "Etherpad", "torfreigaben": "Tor-Freigaben", "xmpp": "XMPP", "nextcloud": "Nextcloud"},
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
