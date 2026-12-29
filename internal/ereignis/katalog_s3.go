package ereignis

// Ereigniscodes des Betriebs (S3): Festplattenschutz, Dienstüberwachung,
// Jobs, Selbsttest, Live-Diagnose und Zertifikate.

// DienstParams sind die überwachten Dienste (Parameter von DIENST_AUSGEFALLEN).
var DienstParams = map[string]string{
	"nftables": "Firewall", "ssh": "SSH", "caddy": "HTTPS-Frontend (Caddy)",
	"unbound": "Lokaler Resolver (unbound)", "chrony": "Zeit über NTS (chrony)",
	"broker": "Systembroker", "verwaltung-admin": "Adminbereich", "verwaltung-mail": "Mailverwaltung",
	"verwaltung-vpn": "VPN-Verwaltung", "monitor": "Überwachung", "protokoll": "Vorangestellte Protokollauswertung",
}

// DiagnoseDienste sind die Dienste, deren Rohausgabe Root live mitlesen kann
// (Parameter von DIAGNOSE_LIVE).
var DiagnoseDienste = map[string]string{
	"caddy": "HTTPS-Frontend (Caddy)", "unbound": "Lokaler Resolver (unbound)", "chrony": "Zeit (chrony)",
	"ssh": "SSH", "familienwoelkchen": "Eigene Dienste von FamilienWölkchen", "system": "systemd und übrige Systemdienste",
}

// JobArten sind die Jobarten (Parameter der Jobereignisse).
var JobArten = map[string]string{
	"selbsttest": "Selbsttest", "update": "Update", "backup": "Sicherung", "restore": "Wiederherstellung", "erscheinungsbild": "Erscheinungsbild",
	"wartung": "Wartung", "update-sofort": "Update", "update-netz": "Update mit Firewall-/SSH-Änderung",
	"lueckenabgleich": "Lückenabgleich", "integritaet": "Integritätsprüfung", "reputation": "Reputationsprüfung",
	"sicherung-klein": "Kleine Sicherung", "sicherung-voll": "Vollbackup", "umzug-ende": "Umzug abbrechen",
	"etherpad-abwahl": "Etherpad abwählen", "etherpad-anwahl": "Etherpad wieder wählen",
	"nextcloud-vergroessern": "Nextcloud-Speicher vergrößern",
}

// PlattenGrund nennt den Auslöser einer Schutzstufe.
var PlattenGrund = map[string]string{
	"platz": "freier Speicherplatz", "inoden": "freie Inoden (Dateieinträge)", "enospc": "Schreibfehler „kein Platz“",
}

const plattenAbhilfe = "Im Adminpanel die Belegung je Bereich ansehen. Platz schaffen, indem du selbst Dateien in Nextcloud, alte Mails oder nicht mehr benötigte Pads löschst, oder die Festplatte des Servers beim Anbieter vergrößern. FamilienWölkchen löscht keine Nutzdaten, um Platz zu gewinnen. Der Schutz hebt sich von selbst auf, sobald fünf Minuten lang genug Platz frei ist."

var katalogS3 = map[string]Def{
	"DISK_GUARD_D1": {
		Schwere: Warnung, Komponenten: []string{"system"}, Params: PlattenGrund, Art: "platte",
		Titel:      "Festplattenschutz Stufe D1: geschützt",
		Erklaerung: "Weniger als 4 GiB sind für die Dienste frei. Nextcloud nimmt keine neuen Dateien an; Updates und Sicherungen beginnen nur mit eigener Platzreservierung.",
		Abhilfe:    plattenAbhilfe,
	},
	"DISK_GUARD_D2": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: PlattenGrund, Art: "platte",
		Titel:      "Festplattenschutz Stufe D2: eingeschränkt",
		Erklaerung: "Weniger als 3,5 GiB sind frei. Zusätzlich sind neue Pads gesperrt und nicht nötige Hintergrundarbeiten pausiert.",
		Abhilfe:    plattenAbhilfe,
	},
	"DISK_GUARD_D3": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: PlattenGrund, Art: "platte",
		Titel:      "Festplattenschutz Stufe D3: kritisch",
		Erklaerung: "Weniger als 3 GiB sind frei. Zusätzlich sind Padbearbeitung und neue Mailannahme vorübergehend gesperrt.",
		Abhilfe:    plattenAbhilfe,
	},
	"DISK_GUARD_D4": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: PlattenGrund, Art: "platte",
		Titel:      "Festplattenschutz Stufe D4: Notbetrieb",
		Erklaerung: "Weniger als 2 GiB sind frei oder ein Schreibvorgang scheiterte an fehlendem Platz. Schreibende Datendienste sind geordnet gestoppt; Adminbereich, SSH und Firewall laufen weiter.",
		Abhilfe:    plattenAbhilfe,
	},
	"DIENST_AUSGEFALLEN": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: DienstParams, Art: "dienste",
		Titel:      "Dienst ausgefallen",
		Erklaerung: "Ein Dienst läuft nicht, obwohl er laufen sollte, und ließ sich nicht von selbst wieder starten.",
		Abhilfe:    "Im Adminpanel den Selbsttest starten. Bleibt der Dienst aus, auf dem Server „sudo familienwoelkchen diagnose DIENST“ ausführen und die Rohausgabe lesen, oder „sudo familienwoelkchen install“ erneut ausführen.",
	},
	"JOB_FEHLGESCHLAGEN": {
		Schwere: Problem, Komponenten: []string{"system"}, Params: JobArten,
		Titel:      "Auftrag fehlgeschlagen",
		Erklaerung: "Ein Auftrag (etwa Selbsttest oder Update) endete mit einem Fehler. Der genaue Fehlercode steht beim Auftrag.",
		Abhilfe:    "Den Auftrag im Adminpanel ansehen und dem dort genannten nächsten Schritt folgen.",
	},
	"JOB_UNTERBROCHEN": {
		Schwere: Warnung, Komponenten: []string{"system"}, Params: JobArten,
		Titel:      "Auftrag unterbrochen",
		Erklaerung: "Ein Auftrag lief, als der Server neu startete oder der Ausführungsdienst abbrach. Er wurde anhand seines letzten sicheren Zwischenstands beendet.",
		Abhilfe:    "Den Auftrag bei Bedarf erneut starten. Ein halb ausgeführter Schritt wird dabei nicht doppelt angewendet.",
	},
	"SELBSTTEST_PROBLEME": {
		Schwere: Warnung, Komponenten: []string{"system"},
		Titel:      "Selbsttest hat Probleme gefunden",
		Erklaerung: "Der letzte Selbsttest hat mindestens eine Prüfung mit „Problem“ bewertet.",
		Abhilfe:    "Im Adminpanel unter „Selbsttest“ die Ergebnisse ansehen und den genannten nächsten Schritten folgen.",
	},
	"DIAGNOSE_LIVE": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true, Komponenten: []string{"system"}, Params: DiagnoseDienste, Art: "sicherheit",
		Titel:      "Live-Diagnose gestartet",
		Erklaerung: "Jemand mit Root-Rechten liest die Rohausgabe eines Dienstes live im Terminal mit. Sie kann Adressen von Besuchern enthalten. Gespeichert wird nichts; der Abgriff endet mit dem Befehl, spätestens nach 60 Minuten.",
		Abhilfe:    "Warst du das selbst, ist nichts zu tun. Sonst hat eine fremde Person Root-Zugriff: Server vom Netz nehmen, SSH-Schlüssel prüfen und aus einer Sicherung neu aufsetzen.",
	},
	"ZERTIFIKAT_LAEUFT_AB": {
		Schwere: Problem, Komponenten: []string{"system"}, Art: "zertifikat",
		Titel:      "HTTPS-Zertifikat läuft bald ab",
		Erklaerung: "Mindestens ein Zertifikat ist weniger als 14 Tage gültig. Normalerweise erneuert Caddy Zertifikate 30 Tage vor Ablauf.",
		Abhilfe:    "Prüfen, dass Port 443 aus dem Internet erreichbar ist und die DNS-Einträge stimmen (Selbsttest). Danach „sudo systemctl restart caddy“.",
	},
	"TLS_ZERTIFIKAT_FEHLER": {
		Schwere: Problem, Komponenten: []string{"system"}, Art: "zertifikat",
		Titel:      "Zertifikat konnte nicht ausgestellt oder erneuert werden",
		Erklaerung: "Caddy meldete einen Fehler beim Beziehen eines Zertifikats von Let's Encrypt. Caddy versucht es selbstständig erneut.",
		Abhilfe:    "Selbsttest starten: Er prüft DNS-Einträge und Port 443. Hält der Fehler mehr als einen Tag an, „sudo familienwoelkchen diagnose caddy“ ausführen.",
	},
	"ZEIT_NICHT_SYNCHRON": {
		Schwere: Problem, Komponenten: []string{"system"},
		Titel:      "Serverzeit nicht über NTS gesichert",
		Erklaerung: "chrony meldete, dass keine NTS-gesicherte Zeitquelle erreichbar ist. Ohne sichere Zeit können Anmeldecodes und Zertifikate scheitern.",
		Abhilfe:    "Ausgehende Verbindungen auf TCP 4460 und UDP 123 erlauben. Mit „sudo familienwoelkchen diagnose chrony“ die Ursache ansehen.",
	},
	"PROTOKOLL_UEBERLAST": {
		Schwere: Hinweis, Komponenten: []string{"system"},
		Titel:      "Viele Rohausgaben verworfen",
		Erklaerung: "Die vorangestellte Auswertung hat mehr Rohausgaben erhalten, als sie in einer Sekunde prüft. Überzählige Zeilen wurden ungelesen verworfen; nichts wurde gespeichert.",
		Abhilfe:    "Meist ein Dienst in einer Fehlerschleife. Die Liste der ausgefallenen Dienste prüfen.",
	},
}
