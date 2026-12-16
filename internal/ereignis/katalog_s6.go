package ereignis

// Ereigniscodes von WireGuard-Adapter und DNS-Filter (S6, SPEC.md 12, 13, 16).

// DNSListen sind die Parameter von DNS_LISTE_FEHLER: die Standardlisten
// und zusammengefasst alle eigenen Listen (keine frei gewählten Texte).
var DNSListen = map[string]string{
	"L1": "Liste L1", "L2": "Liste L2", "L3": "Liste L3", "L4": "Liste L4",
	"L5": "Liste L5", "L6": "Liste L6", "L7": "Liste L7", "L8": "Liste L8", "eigene": "eine eigene Liste",
}

var katalogS6 = map[string]Def{
	"DNS_FILTER_ABGEWAEHLT": {
		Schwere: Hinweis, Komponenten: []string{"dns"},
		Titel:      "DNS-Sperrlisten abgewählt",
		Erklaerung: "Im Adminbereich wurden die Sperrlisten für alle VPN-Geräte abgewählt. DNS wird weiter verschlüsselt weitergeleitet, aber nicht mehr gefiltert.",
		Abhilfe:    "Nichts zu tun, wenn du das selbst warst. Wieder wählen lassen sich die Listen auf der Übersicht des Adminbereichs.",
	},
	"VPN_ABGLEICH_FEHLER": {
		Schwere: Problem, Komponenten: []string{"tunnel"}, Art: "dienste",
		Titel:      "VPN-Geräte nicht abgeglichen",
		Erklaerung: "Der WireGuard-Adapter konnte Geräte und Firewall nicht auf den gespeicherten Stand bringen. Widerrufene oder abgelaufene Geräte sind über die Firewall weiter gesperrt; neue oder verlängerte Geräte verbinden sich womöglich noch nicht.",
		Abhilfe:    "Der Abgleich wird alle 15 Sekunden wiederholt. Bleibt die Meldung offen, mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und „sudo familienwoelkchen install“ erneut ausführen.",
	},
	"VPN_ANBIETER_GETRENNT": {
		Schwere: Warnung, Komponenten: []string{"tunnel"}, Art: "dienste",
		Params: map[string]string{"1": "Verbindung 1", "2": "Verbindung 2", "3": "Verbindung 3", "4": "Verbindung 4", "5": "Verbindung 5",
			"6": "Verbindung 6", "7": "Verbindung 7", "8": "Verbindung 8", "9": "Verbindung 9", "10": "Verbindung 10"},
		Titel:      "Ausgangsverbindung des VPN-Ausgangs-Mixers seit über einer Stunde getrennt",
		Erklaerung: "Über die genannte Ausgangsverbindung des VPN-Ausgangs-Mixers gelang seit mehr als einer Stunde kein Handshake mit dem VPN-Anbieter. Ihre Geräte nutzen eine der übrigen Verbindungen; gibt es keine funktionierende, erreichen Geräte im Modus „über den Ausgangs-Mixer“ das Internet nicht, die Dienste des Servers aber weiter. Sie weichen nie auf direkten Verkehr aus.",
		Abhilfe:    "In der VPN-Verwaltung unter „VPN-Ausgangs-Mixer“ den Zustand der Verbindung ansehen. Oft ist das Gerätelimit beim Anbieter erreicht, der Schlüssel dort gelöscht oder der Anbieter-Server gewechselt; dann beim Anbieter eine neue WireGuard-Konfiguration erzeugen und die Verbindung damit ersetzen oder sie entfernen.",
	},
	"SERVER_VERKEHR_HOCHRECHNUNG": {
		Schwere: Hinweis, Komponenten: []string{"tunnel"}, Art: "verkehr",
		Titel:      "Ausgehender Verkehr: Hochrechnung über der Warnschwelle",
		Erklaerung: "Rechnet man den ausgehenden Verkehr des Servers seit Monatsbeginn bis zum Monatsende hoch, liegt er über der Warnschwelle, die in der VPN-Verwaltung eingestellt ist. Viele Hoster berechnen Verkehr über ihr Inklusivvolumen hinaus extra (bei Hetzner etwa jedes weitere angefangene TB).",
		Abhilfe:    "In der VPN-Verwaltung unter „Ausgehender Verkehr des Servers“ Monatswert und Hochrechnung ansehen und prüfen, welche Geräte gerade viel übertragen. Ist alles in Ordnung, kannst du die Schwelle dort anpassen.",
	},
	"SERVER_VERKEHR_SCHWELLE": {
		Schwere: Warnung, Komponenten: []string{"tunnel"}, Art: "verkehr",
		Titel:      "Ausgehender Verkehr über der Warnschwelle",
		Erklaerung: "Der Server hat in diesem Kalendermonat mehr Daten gesendet, als die Warnschwelle in der VPN-Verwaltung vorsieht. Viele Hoster berechnen Verkehr über ihr Inklusivvolumen hinaus extra (bei Hetzner etwa jedes weitere angefangene TB). Die Zählung des Servers weicht etwas von der des Hosters ab.",
		Abhilfe:    "In der VPN-Verwaltung unter „Ausgehender Verkehr des Servers“ Monatswert und Hochrechnung ansehen und in der Geräteliste prüfen, welche Geräte viel übertragen. Den genauen Stand zeigt die Verwaltungsoberfläche deines Hosters.",
	},
	"DNS_RESOLVER_AUSFALL": {
		Schwere: Warnung, Komponenten: []string{"dns"}, Art: "dienste",
		Params:     map[string]string{"rang1": "Resolver Rang 1", "rang2": "Resolver Rang 2", "rang3": "Resolver Rang 3"},
		Titel:      "DNS-Resolver seit über einer Stunde nicht erreichbar",
		Erklaerung: "Der genannte verschlüsselte Resolver (DoH) antwortet seit mehr als einer Stunde nicht. Solange ein anderer Rang antwortet, funktioniert DNS im Tunnel weiter.",
		Abhilfe:    "Meist eine Störung beim Anbieter, die sich von selbst erledigt. Bleibt sie, in der VPN-Verwaltung unter „DNS-Filter“ einen anderen Resolver wählen oder die Standardresolver wiederherstellen.",
	},
	"DNS_LISTE_FEHLER": {
		Schwere: Warnung, Komponenten: []string{"dns"}, Art: "dienste", Params: DNSListen,
		Titel:      "Filterliste seit zwei Tagen nicht aktualisiert",
		Erklaerung: "Die genannte Sperrliste ließ sich seit mehr als 48 Stunden nicht laden oder war nicht plausibel (leer, ungültig oder viel kleiner als zuvor). Der DNS-Filter nutzt weiter den letzten guten Stand.",
		Abhilfe:    "In der VPN-Verwaltung unter „DNS-Filter“ den Abruffehler ansehen. Ist die Quelle dauerhaft weg, die Liste abwählen oder ersetzen.",
	},
}

func init() {
	for k, v := range katalogS6 {
		Katalog[k] = v
	}
	Komponenten["tunnel"] = "VPN-Tunnel"
	Komponenten["dns"] = "DNS-Filter"
	DienstParams["tunnel"] = "VPN-Tunnel (WireGuard-Adapter)"
	DienstParams["dns"] = "DNS-Filter"
}
