package ereignis

// Ereigniscodes des Tor-Modus (S7, SPEC.md 3.3.1, 13.2, 14, 16).

var katalogS7 = map[string]Def{
	"TOR_ABGEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"tor"},
		Titel:      "Tor-Modus abgewählt",
		Erklaerung: "Im Adminbereich wurde der Tor-Modus abgewählt. Tor ist gestoppt; Geräte im Tor-Modus bleiben gesperrt, bis sie auf normal umgestellt werden oder der Tor-Modus wieder gewählt ist. Sie fallen nie still auf direkten Verkehr zurück.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Wieder wählen lässt sich der Tor-Modus auf der Übersicht des Adminbereichs.",
	},
	"DNS_TOR_AUSFALL": {
		Schwere: Warnung, Komponenten: []string{"dns"}, Art: "dienste",
		Params:     map[string]string{"tor": "Tor-Pfad"},
		Titel:      "Tor-Pfad seit über einer Stunde nicht nutzbar",
		Erklaerung: "Über Tor ließ sich seit mehr als einer Stunde kein Name auflösen. Geräte im Tor-Modus erreichen in dieser Zeit nichts; normale Geräte sind nicht betroffen. Tor-Geräte weichen nie auf direkten Verkehr aus.",
		Abhilfe:    "Meist eine Störung beim Aufbau der Tor-Verbindungen, die sich von selbst erledigt. Bleibt sie, mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und „sudo systemctl restart familienwoelkchen-tor“ ausführen. Prüfen, ob die Serveruhr stimmt.",
	},
}

func init() {
	for k, v := range katalogS7 {
		Katalog[k] = v
	}
	Komponenten["tor"] = "Tor-Modus"
	DienstParams["tor"] = "Tor-Client"
	DiagnoseDienste["tor"] = "Tor (Tor-Modus und Onion-Dienste der Tor-Freigaben)"
}
