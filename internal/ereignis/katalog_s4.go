package ereignis

// Ereigniscodes von Nextcloud (S4, SPEC.md 10, 16).

// NextcloudRegeln sind die Regelgruppen der Härtung (Parameter von
// NEXTCLOUD_HAERTUNG_ABWEICHUNG), Schlüssel wie in nextcloud.RegelSchluessel.
var NextcloudRegeln = map[string]string{
	"totp": "Zwei-Faktor-Anmeldung (TOTP) für alle Konten", "links": "Linkfreigaben nur mit Passwort und höchstens 14 Tagen Ablauf",
	"foederation": "Föderation und Lookup-Server abgeschaltet", "mail": "Kein Mailversand, kein „Passwort vergessen“",
	"aussen": "Außenkontakte von Nextcloud abgeschaltet", "passwort": "Mindestlängen für Konto- und Linkpasswörter",
	"speicher": "Papierkorb und Versionen aus, keine Passwortkopie in Tokens", "daten": "Keine IP-Speicherung",
	"verschluesselung": "Keine zusätzliche Verschlüsselung", "rollen": "Kein Nextcloud-Administrator, hausmeister nur Gruppenadmin",
	"notizen": "Notizen-App aktiv",
}

var katalogS4 = map[string]Def{
	"NEXTCLOUD_FAKTOR_ZURUECKGESETZT": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"nextcloud"}, Art: "sicherheit",
		Titel:      "Zweiter Faktor eines Nextcloud-Kontos zurückgesetzt",
		Erklaerung: "Jemand mit Root-Rechten hat mit „familienwoelkchen nextcloud faktor-zuruecksetzen“ TOTP, Wiederherstellungscodes, Sitzungen und App-Passwörter eines Familienkontos entfernt. Bei der nächsten Anmeldung ist die Neueinrichtung Pflicht.",
		Abhilfe:    "Warst du das selbst, ist nichts weiter zu tun. Sonst hat eine fremde Person Root-Zugriff: Server vom Netz nehmen, SSH-Schlüssel prüfen und aus einer Sicherung neu aufsetzen.",
	},
	"NEXTCLOUD_HAERTUNG_ABWEICHUNG": {
		Schwere: Problem, Sicherheit: true, Komponenten: []string{"nextcloud"}, Params: NextcloudRegeln, Art: "sicherheit",
		Titel:      "Nextcloud-Einstellung weicht von der Härtung ab",
		Erklaerung: "Der Selbsttest hat eine Nextcloud-Einstellung gefunden, die schwächer ist als vorgesehen. Über die Nextcloud-Oberfläche ist das nicht möglich; die Änderung kam also über die Kommandozeile oder die Datenbank.",
		Abhilfe:    "„sudo familienwoelkchen install“ erneut ausführen; es stellt die Einstellungen wieder her. War die Änderung nicht von dir, Root-Zugriff prüfen.",
	},
	"NEXTCLOUD_VOLUME_NACHBELEGT": {
		Schwere: Warnung, Komponenten: []string{"nextcloud"}, Art: "platte",
		Titel:      "Nextcloud-Datenvolume war nicht mehr vollständig belegt",
		Erklaerung: "Ein Teil des vorab reservierten Platzes für Nextcloud war wieder freigegeben worden, etwa durch ein fstrim oder eine Plattenoperation des Anbieters. Die Reservierung wurde wiederhergestellt.",
		Abhilfe:    "Nichts zu tun, wenn die Meldung einmalig bleibt. Kein „fstrim -a“ auf dem Server ausführen.",
	},
	"NEXTCLOUD_VOLUME_FEHLER": {
		Schwere: Problem, Komponenten: []string{"nextcloud"}, Art: "platte",
		Titel:      "Nextcloud-Datenvolume nicht in Ordnung",
		Erklaerung: "Das Datenvolume ist nicht eingehängt oder seine Reservierung ließ sich nicht wiederherstellen. Nextcloud kann so die feste Speichergrenze nicht garantieren.",
		Abhilfe:    "Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen. Fehlt Platz auf der Festplatte, zuerst Platz schaffen; danach „sudo familienwoelkchen install“ erneut ausführen.",
	},
	"NEXTCLOUD_VOLUME_FAST_VOLL": {
		Schwere: Warnung, Komponenten: []string{"nextcloud"}, Art: "platte",
		Titel:      "Nextcloud-Speicher fast voll",
		Erklaerung: "Im Nextcloud-Datenvolume sind weniger als 10 Prozent frei. Ist es voll, lehnt Nextcloud neue Dateien ab; vorhandene bleiben lesbar.",
		Abhilfe:    "Nicht mehr benötigte Dateien in Nextcloud löschen (es gibt keinen Papierkorb) oder die Festplatte beim Anbieter vergrößern und danach „sudo familienwoelkchen nextcloud volume-vergroessern“ ausführen.",
	},
	"NEXTCLOUD_FEHLER": {
		Schwere: Problem, Komponenten: []string{"nextcloud"}, Art: "dienste",
		Titel:      "Nextcloud meldet einen schweren Fehler",
		Erklaerung: "Nextcloud hat einen schweren Fehler protokolliert. Der Inhalt der Meldung wird aus Datenschutzgründen nicht gespeichert.",
		Abhilfe:    "Mit „sudo familienwoelkchen diagnose nextcloud“ die Meldungen live ansehen und den Vorgang wiederholen.",
	},
}

func init() {
	for k, v := range katalogS4 {
		Katalog[k] = v
	}
	DienstParams["nextcloud"] = "Nextcloud (PHP-FPM)"
	DienstParams["mariadb"] = "Nextcloud-Datenbank (MariaDB)"
	DienstParams["valkey"] = "Nextcloud-Cache (Valkey)"
	DienstParams["nextcloud-volume"] = "Nextcloud-Datenvolume"
	DiagnoseDienste["nextcloud"] = "Nextcloud und PHP-FPM"
	DiagnoseDienste["mariadb"] = "Nextcloud-Datenbank (MariaDB)"
}
