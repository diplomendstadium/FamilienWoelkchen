package ereignis

// Ereigniscodes von Etherpad (S5, SPEC.md 11, 16, 19).

var katalogS5 = map[string]Def{
	"ETHERPAD_FEHLER": {
		Schwere: Problem, Komponenten: []string{"etherpad"}, Art: "dienste",
		Titel:      "Etherpad meldet einen Fehler",
		Erklaerung: "Etherpad hat einen schweren Fehler protokolliert. Pads können dadurch vorübergehend nicht erreichbar sein; Nextcloud, Mail und VPN sind nicht betroffen.",
		Abhilfe:    "Mit „sudo familienwoelkchen diagnose etherpad“ die laufende Ausgabe ansehen. Startet der Dienst nicht, „sudo familienwoelkchen install“ erneut ausführen.",
	},
	"ETHERPAD_VOLUME_NACHBELEGT": {
		Schwere: Warnung, Komponenten: []string{"etherpad"}, Art: "platte",
		Titel:      "Etherpad-Datenvolume war nicht mehr vollständig belegt",
		Erklaerung: "Ein Teil des vorab reservierten Platzes für Etherpad war wieder freigegeben worden, etwa durch ein fstrim. Die Reservierung wurde wiederhergestellt.",
		Abhilfe:    "Nichts zu tun, wenn die Meldung einmalig bleibt. Kein „fstrim -a“ auf dem Server ausführen.",
	},
	"ETHERPAD_VOLUME_FEHLER": {
		Schwere: Problem, Komponenten: []string{"etherpad"}, Art: "platte",
		Titel:      "Etherpad-Datenvolume nicht in Ordnung",
		Erklaerung: "Das Datenvolume von Etherpad ist nicht eingehängt oder seine Reservierung ließ sich nicht wiederherstellen. Die feste Speichergrenze für Pads ist dann nicht garantiert.",
		Abhilfe:    "Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen. Fehlt Platz auf der Festplatte, zuerst Platz schaffen; danach „sudo familienwoelkchen install“ erneut ausführen.",
	},
	"ETHERPAD_PADGRENZE": {
		Schwere: Warnung, Komponenten: []string{"etherpad"}, Art: "grenzen",
		Titel:      "Padgrenze erreicht",
		Erklaerung: "Es gibt so viele Pads wie erlaubt (1.000) oder das Etherpad-Volume ist fast voll. Neue Pads werden abgelehnt; bestehende Pads bleiben nutzbar.",
		Abhilfe:    "Abwarten, bis unbenutzte Pads nach ihrer Frist verschwinden, oder im Adminbereich unter „Etherpad“ missbräuchliche Pads löschen.",
	},
	"ETHERPAD_PAD_GESPERRT": {
		Schwere: Hinweis, Komponenten: []string{"etherpad"},
		Titel:      "Pad gesperrt",
		Erklaerung: "Im Adminbereich wurde ein Pad gesperrt. Es ist weder lesbar noch bearbeitbar, bis es entsperrt wird oder seine Frist abläuft.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
	"ETHERPAD_PAD_GELOESCHT": {
		Schwere: Hinweis, Komponenten: []string{"etherpad"},
		Titel:      "Pad endgültig gelöscht",
		Erklaerung: "Im Adminbereich wurde ein Pad mit allen Revisionen, Autorenbezügen und Zählern gelöscht.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Vorhandene Sicherungen enthalten das Pad weiterhin bis zu ihrem Ablauf.",
	},
	"ETHERPAD_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"etherpad"},
		Titel:      "Etherpad abgewählt",
		Erklaerung: "Etherpad wurde im Adminbereich abgewählt. Alle Pads wurden aus dem laufenden Bestand gelöscht und der Dienst gestoppt.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Reaktivieren beginnt mit leerem Padbestand.",
	},
	"ETHERPAD_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"etherpad"},
		Titel:      "Etherpad wieder gewählt",
		Erklaerung: "Etherpad wurde im Adminbereich wieder gewählt und ist unter pad. erreichbar. Der Padbestand beginnt leer.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
}

func init() {
	for k, v := range katalogS5 {
		Katalog[k] = v
	}
	Komponenten["etherpad"] = "Etherpad"
	DienstParams["etherpad"] = "Etherpad"
	DienstParams["etherpad-volume"] = "Etherpad-Datenvolume"
	DiagnoseDienste["etherpad"] = "Etherpad"
}
