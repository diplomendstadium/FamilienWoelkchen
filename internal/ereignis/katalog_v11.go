package ereignis

// Integritätsprüfung und Schutz vor Zugriffen im Rechenzentrum (v1.1,
// SPEC.md 16.5). Alle Codes erzeugt nur der Jobausführer als root.

// IntegritaetBereiche sind die Bereiche der Änderungserkennung.
var IntegritaetBereiche = map[string]string{
	"ssh": "SSH-Zugang und sudo", "konten": "Benutzerkonten", "autostart": "Autostart (Dienste, Cron, Kernelmodule)", "ports": "offene Ports",
}

const integritaetDetails = " Einzelheiten zeigt „sudo familienwoelkchen integritaet“ im Terminal."

var katalogV11 = map[string]Def{
	"INTEGRITAET_PAKETDATEI": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Programmdatei eines Debian-Pakets verändert",
		Erklaerung: "Die Integritätsprüfung hat Programmdateien gefunden, deren Inhalt nicht mehr zum installierten Debian-Paket passt. Das ist ein typisches Zeichen für eine Hintertür; selten steckt eine abgebrochene Paketinstallation dahinter.",
		Abhilfe:    "Nicht ignorieren. Sicherung herunterladen, den Server vom Netz nehmen und aus der Sicherung auf einem frischen Server neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_FREIGABE": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Installierte FamilienWölkchen-Dateien verändert",
		Erklaerung: "Dateien der installierten Freigabe passen nicht mehr zum signierten Manifest des Herausgebers, oder das Manifest selbst ist nicht mehr gültig.",
		Abhilfe:    "Nicht ignorieren. Sicherung herunterladen und den Server aus der Sicherung auf einem frischen Server mit der aktuellen Freigabe neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_SUID": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Unbekanntes Programm mit Root-Rechten",
		Erklaerung: "Eine Datei mit SUID- oder SGID-Recht gehört zu keinem Debian-Paket. Solche Dateien laufen mit erhöhten Rechten und sind ein häufiger Weg, Root-Zugriff zu behalten.",
		Abhilfe:    "Hast du die Datei nicht selbst angelegt, den Server als kompromittiert behandeln: Sicherung herunterladen, vom Netz nehmen, neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_UID0": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Weiteres Konto mit Root-Rechten",
		Erklaerung: "Außer root hat ein weiteres Konto die Benutzernummer 0 und damit volle Rechte. FamilienWölkchen legt so ein Konto nie an.",
		Abhilfe:    "Den Server als kompromittiert behandeln: Sicherung herunterladen, vom Netz nehmen, neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_PRELOAD": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Bibliothek wird in jedes Programm geladen",
		Erklaerung: "Die Datei /etc/ld.so.preload ist gesetzt. Damit lädt jedes Programm eine zusätzliche Bibliothek; Schadsoftware versteckt sich so gern vor Prüfwerkzeugen.",
		Abhilfe:    "Hast du sie nicht selbst angelegt, den Server als kompromittiert behandeln: Sicherung herunterladen, vom Netz nehmen, neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_PROZESS": {
		Schwere: Problem, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Verdächtiger Prozess",
		Erklaerung: "Ein Programm läuft aus einem Temporärverzeichnis oder nur aus dem Arbeitsspeicher. Das ist bei FamilienWölkchen und Debian nicht vorgesehen und typisch für Schadsoftware, etwa zum Schürfen von Kryptowährung.",
		Abhilfe:    "Den Server als kompromittiert behandeln: Sicherung herunterladen, vom Netz nehmen, neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_KERNEL": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Kernel mit fremden Modulen",
		Erklaerung: "Der Kernel hat Module geladen, die nicht zu Debian gehören, unsigniert oder proprietär sind. FamilienWölkchen braucht keine solchen Module; Rootkits arbeiten oft so.",
		Abhilfe:    "Hast du selbst einen Treiber installiert, ist das die Ursache. Sonst den Server als kompromittiert behandeln." + integritaetDetails,
	},
	"INTEGRITAET_AENDERUNG": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Params: IntegritaetBereiche, Art: "sicherheit",
		Titel:      "Sicherheitsrelevante Einstellung geändert",
		Erklaerung: "Seit der letzten Prüfung hat sich etwas an SSH-Zugang, Benutzerkonten, Autostart oder offenen Ports geändert, ohne dass FamilienWölkchen es selbst eingerichtet hat. Die Änderung wird einmal gemeldet und dann als neuer Stand übernommen.",
		Abhilfe:    "Warst du das selbst (etwa einen SSH-Schlüssel ergänzt), ist nichts zu tun. Sonst sofort prüfen, wer Root-Zugang hat, und den Server im Zweifel neu aufsetzen." + integritaetDetails,
	},
	"INTEGRITAET_FEHLER": {
		Schwere: Hinweis, NurRoot: true, Komponenten: []string{"system"},
		Titel:      "Integritätsprüfung unvollständig",
		Erklaerung: "Ein Teil der Integritätsprüfung ließ sich nicht ausführen, etwa weil die Paketverwaltung gerade beschäftigt war. Das ist keine Entwarnung.",
		Abhilfe:    "Der nächste tägliche Lauf versucht es erneut. Bleibt die Meldung, mit „sudo familienwoelkchen integritaet“ nachsehen.",
	},
	"HOSTER_GASTAGENT": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "QEMU-Gastagent installiert",
		Erklaerung: "Über den QEMU-Gastagenten kann der Serveranbieter im laufenden System Befehle ausführen und Dateien lesen, etwa für „Root-Passwort zurücksetzen“. Die Installation entfernt ihn; jetzt ist er wieder da.",
		Abhilfe:    "Mit „sudo familienwoelkchen install“ wieder entfernen. Hast du ihn nicht selbst installiert, prüfen, wer Root-Zugang hat.",
	},
	"SYSTEM_NEUSTART_UNERWARTET": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Art: "sicherheit",
		Titel:      "Server unerwartet neu gestartet",
		Erklaerung: "Der Server ist neu gestartet, ohne dass ein Update das verlangt hat. Ursache kann ein Neustart durch dich, eine Wartung oder Störung beim Anbieter sein, aber auch ein Start in ein Rettungssystem, um an die Daten zu kommen.",
		Abhilfe:    "Hast du selbst neu gestartet oder hat der Anbieter eine Wartung angekündigt, ist nichts zu tun. Sonst beim Anbieter nach dem Grund fragen; die Integritätsprüfung lief nach dem Start bereits.",
	},
}

func init() {
	for k, v := range katalogV11 {
		Katalog[k] = v
	}
}
