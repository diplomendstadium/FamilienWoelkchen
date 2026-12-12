package ereignis

// Ereigniscodes der Domain-Abkürzungen (SPEC.md 6.2).

var katalogAbkuerzung = map[string]Def{
	"ABKUERZUNG_DNS": {
		Schwere: Warnung, Komponenten: []string{"system"}, Art: "zertifikat",
		Titel:      "Domain-Abkürzung zeigt nicht mehr auf diesen Server",
		Erklaerung: "Mindestens eine eingerichtete Domain-Abkürzung hat bei der täglichen Prüfung nicht mehr auf diesen Server gezeigt. Ihre Weiterleitung wurde abgeschaltet; alle anderen Dienste laufen weiter.",
		Abhilfe:    "Im Adminbereich unter „Domain-Abkürzung“ stehen die betroffenen Namen und der passende DNS-Eintrag. Nach der Korrektur beim Domainanbieter dort „Jetzt prüfen“ wählen oder die Abkürzung entfernen.",
	},
	"ABKUERZUNG_FEHLER": {
		Schwere: Problem, Komponenten: []string{"system"}, Art: "zertifikat",
		Titel:      "Domain-Abkürzungen nicht eingerichtet",
		Erklaerung: "Die Weiterleitungen der Domain-Abkürzungen konnten nicht in das HTTPS-Frontend übernommen werden. Die bisherige Einstellung gilt weiter.",
		Abhilfe:    "Im Adminbereich unter „Domain-Abkürzung“ erneut „Jetzt prüfen“ wählen. Bleibt der Fehler, im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
}

func init() {
	for k, v := range katalogAbkuerzung {
		Katalog[k] = v
	}
	JobArten["abkuerzungen"] = "Domain-Abkürzungen prüfen"
}
