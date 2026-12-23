package ereignis

import "strconv"

// Ereigniscodes der Komponente XMPP (SPEC.md 10.7). Komponente „xmpp“ ist
// Prosody und der PIN-Dienst.

var katalogXMPP = map[string]Def{
	"XMPP_DNS": {
		Schwere: Warnung, Komponenten: []string{"xmpp"},
		Titel:      "XMPP wartet auf die DNS-Einträge",
		Erklaerung: "XMPP ist gewählt, aber xmpp. oder gruppen.xmpp. der Hauptdomain zeigt noch nicht auf diesen Server. Bis dahin können sich Apps nicht verbinden.",
		Abhilfe:    "Im Adminbereich unter „XMPP“ stehen die passenden DNS-Einträge. Nach dem Eintragen beim Domainanbieter dort „Jetzt prüfen“ wählen; sonst prüft FamilienWölkchen täglich selbst.",
	},
	"XMPP_FEHLER": {
		Schwere: Problem, Komponenten: []string{"xmpp"},
		Titel:      "XMPP nicht eingerichtet",
		Erklaerung: "Ein Auftrag von XMPP (Prüfen, Wählen, Abwählen, Föderation umstellen oder Speicher vergrößern) ist gescheitert. Die bisherige Einstellung gilt weiter.",
		Abhilfe:    "Im Adminbereich unter „XMPP“ den Auftrag erneut starten. Bleibt der Fehler, im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"XMPP_GEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"xmpp"},
		Titel:      "XMPP gewählt",
		Erklaerung: "Der XMPP-Server wurde eingerichtet. Konten legst du im Adminbereich unter „XMPP“ an.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
	"XMPP_ABGEWAEHLT": {
		Schwere: Warnung, Komponenten: []string{"xmpp"},
		Titel:      "XMPP abgewählt",
		Erklaerung: "XMPP wurde im Adminbereich abgewählt. Alle Konten, Kontaktlisten, Nachrichten und Uploads wurden gelöscht.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst.",
	},
	"XMPP_UPDATE_AUS": {
		Schwere: Hinweis, Komponenten: []string{"xmpp"},
		Titel:      "XMPP beim Update nicht eingeschaltet",
		Erklaerung: "Das Update bringt die neue Komponente XMPP. Sie wurde nicht eingeschaltet, weil eine Voraussetzung fehlte (DNS-Einträge für xmpp. und gruppen.xmpp., Arbeitsspeicher oder Platz); der Grund steht im Adminbereich.",
		Abhilfe:    "Wer XMPP nutzen will, schafft die Voraussetzung und wählt es im Adminbereich unter „XMPP“.",
	},
	"XMPP_PIN_GESPERRT": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"xmpp"},
		Titel:      "PIN der XMPP-Seite nach 100 Fehlversuchen gesperrt",
		Erklaerung: "Auf der öffentlichen Seite xmpp. wurde die PIN 100-mal falsch eingegeben. Die PIN ist deshalb deaktiviert; neue Konten über die Seite sind erst mit einer neuen PIN möglich. Bestehende Konten sind nicht betroffen.",
		Abhilfe:    "Im Adminbereich unter „XMPP“ eine neue PIN setzen, wenn weitere Konten über die Seite entstehen sollen, und sie nur gezielt weitergeben.",
		Art:        "sicherheit",
	},
	"XMPP_PIN_KONTEN": {
		Schwere: Hinweis, NurRoot: true, Komponenten: []string{"xmpp"},
		Titel:      "Neue XMPP-Konten über die PIN-Seite",
		Erklaerung: "Über die öffentliche Seite xmpp. wurden mit der PIN neue Konten angelegt (Zahl siehe oben, Sammelmeldung je Tag). So fällt eine weitergegebene PIN schnell auf.",
		Abhilfe:    "Im Adminbereich unter „XMPP“ die Kontenliste ansehen. Unbekannte Konten dort löschen und die PIN schließen oder neu setzen.",
		Art:        "sicherheit",
	},
	"XMPP_KONTEN_INAKTIV": {
		Schwere: Warnung, Komponenten: []string{"xmpp"},
		Titel:      "XMPP-Konten werden wegen Inaktivität gelöscht",
		Erklaerung: "Konten, die sich seit sechs Monaten weder an- noch abgemeldet haben, löscht FamilienWölkchen frühestens 14 Tage nach dieser Meldung mit Kontaktliste, wartenden Nachrichten und Uploads (Zahl siehe oben). Konten, die bis dahin wieder online sind, bleiben. XMPP ist in keiner Sicherung enthalten; gelöscht ist endgültig.",
		Abhilfe:    "Im Adminbereich unter „XMPP“ steht bei jedem Konto, wann es gelöscht wird. Ein Konto, das bleiben soll, dort auf „nicht automatisch löschen“ stellen.",
	},
	"XMPP_KONTEN_GELOESCHT": {
		Schwere: Hinweis, Komponenten: []string{"xmpp"},
		Titel:      "Inaktive XMPP-Konten gelöscht",
		Erklaerung: "Konten, die sich seit sechs Monaten weder an- noch abgemeldet hatten und vorher angekündigt waren, wurden mit Kontaktliste, wartenden Nachrichten und Uploads gelöscht (Zahl siehe oben). Ihre Namen bleiben ein Jahr gesperrt.",
		Abhilfe:    "Nichts zu tun. Wer ein gelöschtes Konto wieder braucht, bekommt im Adminbereich ein neues mit anderem Namen.",
	},
}

func init() {
	DiagnoseDienste["xmpp"] = "XMPP-Server (Prosody)"
	pinKonten := katalogXMPP["XMPP_PIN_KONTEN"]
	pinKonten.Params = map[string]string{}
	for n := 1; n <= 100; n++ {
		t := strconv.Itoa(n) + " neue Konten"
		if n == 1 {
			t = "1 neues Konto"
		}
		pinKonten.Params[strconv.Itoa(n)] = t
	}
	pinKonten.Params["mehr"] = "mehr als 100 neue Konten"
	katalogXMPP["XMPP_PIN_KONTEN"] = pinKonten
	for _, c := range []string{"XMPP_KONTEN_INAKTIV", "XMPP_KONTEN_GELOESCHT"} {
		def := katalogXMPP[c]
		def.Params = map[string]string{"mehr": "mehr als 100 Konten"}
		for n := 1; n <= 100; n++ {
			t := strconv.Itoa(n) + " Konten"
			if n == 1 {
				t = "1 Konto"
			}
			def.Params[strconv.Itoa(n)] = t
		}
		katalogXMPP[c] = def
	}
	for k, v := range katalogXMPP {
		Katalog[k] = v
	}
	Komponenten["xmpp"] = "XMPP"
	DienstParams["xmpp"] = "XMPP-Server (Prosody)"
	DienstParams["xmpp-pin"] = "Öffentliche Seite des XMPP-Servers"
	JobArten["xmpp-pruefen"] = "XMPP prüfen"
	JobArten["xmpp-anwahl"] = "XMPP wählen"
	JobArten["xmpp-abwahl"] = "XMPP abwählen"
	JobArten["xmpp-einstellungen"] = "XMPP-Föderation umstellen"
	JobArten["xmpp-vergroessern"] = "Speicher von XMPP vergrößern"
}
