package ereignis

// Ereigniscodes der Updates (U1, U2) und des Lückenabgleichs (SPEC.md 18).

// U1Ablehnung nennt den Grund einer abgelehnten Freigabe.
var U1Ablehnung = map[string]string{
	"signatur": "ungültige Herausgebersignatur", "manifest": "ungültiges Manifest", "buildart": "falsche Build-Art (Testbuild/Release)",
	"version": "keine höhere Version (Rückstufung oder Wiederholung)", "pfad": "kein Updatepfad von der installierten Version",
	"nutzlast": "Datei passt nicht zu Hash oder Größe", "anker": "Programm enthält einen anderen Schlüssel", "groesse": "Datei zu groß",
}

// UpdateGrund nennt den Grund einer zurückgestellten oder fehlgeschlagenen Aktualisierung.
var UpdateGrund = map[string]string{
	"platz": "nicht genug freier Platz", "netz": "Firewall oder SSH würden sich ändern (Bestätigung im Terminal nötig)",
	"job": "anderer Auftrag läuft", "checkpoint": "Wartungscheckpoint nicht möglich", "zurueckgenommen": "auf den vorherigen Stand zurückgenommen",
	"offen": "Rücknahme nicht vollständig möglich", "quelle": "Paket aus nicht erlaubter Quelle", "entfernung": "Paketentfernung nötig",
	"hauptversion": "Hauptversion außerhalb des Komponentenrahmens", "apt": "Paketverwaltung meldet einen Fehler",
	"dienst": "Dienst nach dem Update nicht funktionsfähig", "signatur": "Paketquelle nicht authentisch",
	"etherpad":    "Etherpad-Datenbank zu groß für den Checkpoint vor einem Hauptversionswechsel (höchstens 1 GB)",
	"vorpruefung": "Vorprüfung der neuen Version nicht bestanden",
	"zeit":        "Systemuhr noch nicht über NTS synchronisiert (etwa kurz nach einem Neustart)",
}

// NCGrund nennt Grund oder gescheiterten Schritt eines Nextcloud-Updates.
var NCGrund = map[string]string{
	"versionsliste": "Versionsliste von download.nextcloud.com nicht abrufbar", "appliste": "App-Liste von apps.nextcloud.com nicht abrufbar",
	"download": "Download des Nextcloud-Archivs abgebrochen", "signatur": "Signatur des Nextcloud-Archivs ungültig",
	"entpacken": "Nextcloud-Archiv nicht entpackbar", "app": "Notizen-App nicht authentisch", "rahmen": "Komponentenrahmen ohne Nextcloud-Quellen",
	"sicherung": "Sicherung vor dem Umschalten nicht möglich", "dienst": "PHP-Dienst ließ sich nicht steuern",
	"aktivieren": "Umschalten auf die neue Version nicht möglich", "upgrade": "Nextcloud-Upgrade (occ upgrade) meldet einen Fehler",
	"integritaet": "Integritätsprüfung der neuen Version meldet Abweichungen", "haertung": "Härtung nach dem Update nicht im Sollzustand",
	"status": "Nextcloud nach dem Update nicht betriebsbereit", "http": "Nextcloud antwortet nach dem Update nicht",
	"umschalten": "Umschalten auf die neue Version fehlgeschlagen", "offen": "Rücknahme nicht vollständig möglich",
	"platz": "nicht genug freier Platz", "hauptversion": "Hauptversion außerhalb des Komponentenrahmens",
	"checkpoint": "Wartungscheckpoint nicht möglich", "gesperrt": "diese Version wurde schon einmal zurückgenommen",
}

var katalogUpdates = map[string]Def{
	"NC_UPDATE_FEHLGESCHLAGEN": {
		Schwere: Problem, Komponenten: []string{"nextcloud"}, Params: NCGrund, Art: "update",
		Titel:      "Nextcloud-Update fehlgeschlagen",
		Erklaerung: "Das automatische Update von Nextcloud oder der Notizen-App ist gescheitert. Nach einem Fehler beim Umschalten wurden Programm, Datenbank und Einstellungen auf den vorherigen Stand zurückgesetzt; Nextcloud läuft mit der bisherigen Version weiter. Debian-Updates sind davon nicht betroffen.",
		Abhilfe:    "Im Adminbereich unter „Updates“ stehen Versionen und der gescheiterte Schritt. Eine zurückgenommene Version versucht der nächtliche Lauf nicht erneut; eine neuere Nextcloud-Version oder „Jetzt prüfen und installieren“ schon. Bei „Rücknahme nicht vollständig möglich“ im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"NC_UPDATE_ZURUECKGESTELLT": {
		Schwere: Warnung, Komponenten: []string{"nextcloud"}, Params: NCGrund, Art: "update",
		Titel:      "Nextcloud-Update zurückgestellt",
		Erklaerung: "Eine neuere Nextcloud- oder Notizen-Version wurde nicht installiert. Nextcloud läuft mit der bisherigen Version weiter.",
		Abhilfe:    "Den genannten Grund beheben. Eine schon einmal zurückgenommene Version installiert „Jetzt prüfen und installieren“ im Adminbereich unter „Updates“ oder „sudo familienwoelkchen update“ im Terminal.",
	},
	"U1_FREIGABE_GEFUNDEN": {
		Schwere: Hinweis, Komponenten: []string{"system"}, Art: "freigabe",
		Titel:      "Neue FamilienWölkchen-Freigabe gefunden",
		Erklaerung: "Eine neue, gültig signierte Freigabe wurde vollständig geprüft. Sie wird nach der eingestellten Wartezeit automatisch installiert.",
		Abhilfe:    "Termin und Versionshinweise stehen im Adminbereich unter „Updates“. Dort kannst du sie auch sofort installieren.",
	},
	"U1_FREIGABE_ABGELEHNT": {
		Schwere: Problem, Sicherheit: true, Komponenten: []string{"system"}, Params: U1Ablehnung, Art: "sicherheit",
		Titel:      "Angebotene Freigabe abgelehnt",
		Erklaerung: "Eine als FamilienWölkchen-Update angebotene Freigabe hat die Prüfung nicht bestanden und wurde nicht installiert. Die installierte Version läuft unverändert weiter.",
		Abhilfe:    "Nichts installieren, was nicht über den normalen Updateweg kommt. Hält der Fehler an, kann der Verteilweg manipuliert sein: Freigabelage beim Herausgeber über einen unabhängigen Weg prüfen.",
	},
	"U1_PRUEFUNG_FEHLGESCHLAGEN": {
		Schwere: Hinweis, Komponenten: []string{"system"}, Art: "update",
		Titel:      "Updateprüfung wiederholt fehlgeschlagen",
		Erklaerung: "Die Bezugsquelle der Freigaben war mehrmals nacheinander nicht erreichbar. Die installierte Version läuft unverändert weiter.",
		Abhilfe:    "Ausgehende HTTPS-Verbindungen zu github.com erlauben. Hält der Zustand an, die Freigabelage beim Herausgeber prüfen.",
	},
	"U1_ALTE_FREIGABE": {
		Schwere: Hinweis, Komponenten: []string{"system"},
		Titel:      "Neueste gefundene Freigabe ist älter als 180 Tage",
		Erklaerung: "Freigaben laufen nicht ab; eine lange Pause kann aber bedeuten, dass neuere Freigaben zurückgehalten werden.",
		Abhilfe:    "Die Freigabelage beim Herausgeber über einen unabhängigen Weg prüfen. Dieser Hinweis blockiert nichts.",
	},
	"U1_UPDATE_ZURUECKGESTELLT": {
		Schwere: Warnung, Komponenten: []string{"system"}, Params: UpdateGrund, Art: "update",
		Titel:      "FamilienWölkchen-Update zurückgestellt",
		Erklaerung: "Ein fälliges Update wurde nicht begonnen. Die installierte Version läuft unverändert weiter; der nächste Wartungslauf versucht es erneut.",
		Abhilfe:    "Den genannten Grund beheben. Für ein Update müssen gut 6,5 GB frei sein; „df -h /var/lib“ zeigt den Platz. Bei „Vorprüfung nicht bestanden“ nennt „sudo familienwoelkchen install --check“ die Ursache. Ändert ein Update Firewall oder SSH, im Terminal „sudo familienwoelkchen update --netz-bestaetigen“ ausführen und die SSH-Bestätigung aus einer zweiten Verbindung geben.",
	},
	"U1_UPDATE_FEHLGESCHLAGEN": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: UpdateGrund, Art: "update",
		Titel:      "FamilienWölkchen-Update fehlgeschlagen",
		Erklaerung: "Das Update ließ sich nicht vollständig anwenden. Wo möglich wurde auf den vorherigen Stand zurückgenommen.",
		Abhilfe:    "Im Adminbereich unter „Updates“ den Fehlercode ansehen. Bei „Rücknahme nicht vollständig möglich“ im Terminal „sudo familienwoelkchen install“ ausführen.",
	},
	"U2_UPDATE_ZURUECKGESTELLT": {
		Schwere: Warnung, Komponenten: []string{"system"}, Params: UpdateGrund, Art: "update",
		Titel:      "Debian-Updates zurückgestellt",
		Erklaerung: "Verfügbare Paketupdates wurden nicht installiert, weil die geplante Pakettransaktion gegen den Komponentenrahmen verstößt.",
		Abhilfe:    "Fremde Paketquellen aus /etc/apt entfernen; eine neue Hauptversion kommt erst mit einer neuen FamilienWölkchen-Freigabe.",
	},
	"U2_UPDATE_FEHLGESCHLAGEN": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: UpdateGrund, Art: "update",
		Titel:      "Debian-Updates fehlgeschlagen",
		Erklaerung: "Die Paketverwaltung konnte die Updates nicht authentifizieren oder nicht anwenden.",
		Abhilfe:    "Im Terminal „sudo apt-get update“ ausführen und die Meldung lesen; danach „sudo familienwoelkchen update“.",
	},
	"U2_UPDATES_UEBERFAELLIG": {
		Schwere: Problem, Komponenten: []string{"system"}, Art: "update",
		Titel:      "Seit mehr als drei Tagen keine Debian-Updates",
		Erklaerung: "Seit mehr als drei Tagen hat kein Wartungslauf die Debian-Updates erfolgreich geprüft und installiert. Sicherheitsupdates kommen nur über diesen Lauf.",
		Abhilfe:    "Im Adminbereich unter „Updates“ den letzten Lauf ansehen und „Jetzt prüfen und installieren“ wählen oder im Terminal „sudo familienwoelkchen update“ ausführen. Scheitert das, „sudo systemctl status familienwoelkchen-jobs.timer“ prüfen.",
	},
	"U2_NEUSTART": {
		Schwere: Hinweis, Komponenten: []string{"system"},
		Titel:      "Server nach Updates neu gestartet",
		Erklaerung: "Ein installiertes Update (etwa ein neuer Kernel) wurde erst mit einem Neustart wirksam. Der Server hat einmal kontrolliert neu gestartet.",
		Abhilfe:    "Keine Handlung nötig.",
	},
	"LUECKE_GEFUNDEN": {
		Schwere: Problem, Sicherheit: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Params:     map[string]string{"update": "per Update auf dem Server behebbar", "version": "neue Version von FamilienWölkchen nötig"},
		Titel:      "Bekannte Sicherheitslücke in einem Bestandteil",
		Erklaerung: "Der Lückenabgleich mit osv.dev hat für mindestens einen Bestandteil der installierten Freigabe eine bekannte Schwachstelle gefunden. Geprüft werden nur Bestandteile, die mit FamilienWölkchen selbst ausgeliefert werden (eigene Dienste und Etherpad); Debian, Nextcloud, Caddy und Node.js aktualisiert der Server nachts selbst. Funde in Programmteilen, die nachweislich nicht im Programm enthalten sind, lösen keine Meldung aus; andere Fehlalarme sind möglich.",
		Abhilfe:    "Im Adminbereich unter „Updates“ steht je Fund, welcher Teil betroffen ist und was hilft. „Per Update auf dem Server behebbar“: Eine höhere Freigabe liegt bereit und behebt alle Funde; sie unter „Updates“ sofort installieren. „Neue Version von FamilienWölkchen nötig“: Ein Update auf dem Server hilft nicht; der Herausgeber muss eine neue Freigabe erstellen, die der Server dann nach seiner Wartezeit installiert.",
	},
	"BACKUP_ERINNERUNG": {
		Schwere: Warnung, Komponenten: []string{"system"}, Art: "sicherung",
		Titel:      "Vollbackup fällig",
		Erklaerung: "Das letzte vollständig ausgelieferte Vollbackup ist älter als die eingestellte Frist, oder es gab noch keines. Gelöschte Nextcloud-Dateien sind ohne Sicherung sofort verloren, weil Papierkorb und Versionen abgeschaltet sind.",
		Abhilfe:    "Im Adminbereich unter „Sicherung“ ein Vollbackup herunterladen und getrennt vom Server aufbewahren, zusammen mit dem privaten Sicherungsschlüssel an einem anderen Ort.",
	},
	"SICHERUNG_LOESCHFEHLER": {
		Schwere: Problem, Komponenten: []string{"system"}, Art: "sicherung",
		Titel:      "Abgelaufenes Sicherungsarchiv nicht gelöscht",
		Erklaerung: "Ein lokales Sicherungsarchiv ist nach 48 Stunden abgelaufen, ließ sich aber nicht löschen. Der Zugriff darauf ist gesperrt; die Bereinigung versucht es jede Minute erneut.",
		Abhilfe:    "Festplatte und Rechte unter /var/lib/familienwoelkchen-sicherungen prüfen.",
	},
	"SICHERUNG_WIEDERHERGESTELLT": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Sicherung wiederhergestellt",
		Erklaerung: "Jemand mit Root-Rechten hat Daten aus einer Sicherung wiederhergestellt. Eine Sicherung kann ältere Einstellungen zurückbringen.",
		Abhilfe:    "Warst du das selbst, die wiederhergestellten Einstellungen im Adminbereich prüfen. Sonst hat eine fremde Person Root-Zugriff.",
	},
	"WIEDERHERSTELLUNG_ABGEBROCHEN": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: map[string]string{
			"zurueckgenommen": "alle Komponenten sind auf dem Stand davor", "offen": "Rücknahme noch nicht vollständig"},
		Titel:      "Wiederherstellung abgebrochen",
		Erklaerung: "Eine Wiederherstellung ist gescheitert oder wurde unterbrochen. Der Server nimmt dann alle Komponenten gemeinsam auf den Stand davor zurück.",
		Abhilfe:    "Ist die Rücknahme vollständig, die Wiederherstellung erneut starten. Sonst zeigt „sudo journalctl -u familienwoelkchen-jobs“ den Grund; der Stand davor liegt unter /var/lib/familienwoelkchen/wiederherstellung.",
	},
	"LUECKE_PRUEFUNG_FEHLER": {
		Schwere: Hinweis, Komponenten: []string{"system"},
		Titel:      "Lückenabgleich nicht möglich",
		Erklaerung: "osv.dev war nicht erreichbar oder antwortete fehlerhaft. Das ist keine Entwarnung.",
		Abhilfe:    "Ausgehende HTTPS-Verbindungen zu api.osv.dev erlauben. Der nächste tägliche Lauf versucht es erneut.",
	},
}

func init() {
	for k, v := range katalogUpdates {
		Katalog[k] = v
	}
}
