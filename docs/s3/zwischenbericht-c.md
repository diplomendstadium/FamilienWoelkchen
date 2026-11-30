# S3 Zwischenbericht C – Sicherungsgrundlage

Stand: 30. November 2026. Lokale VMs, Testbuilds.

## Umgesetzt

| Bereich (SPEC.md) | Umsetzung |
|---|---|
| Format und Schlüssel (17.1) | `internal/sicherung`: tar in age (`filippo.io/age` v1.3.2, nur X25519, keine Plugins); Manifest mit Format, Zeiten, Programmversion, höchster authentifizierter Freigabe, Komponenten mit Schema und SHA-256 je Datei, Ausschlüssen und Fristen. Schlüsselpaar im Panel mit frischer Bestätigung erzeugt: privater Schlüssel genau einmal angezeigt, gespeichert nur der Empfänger; alternativ eigener Empfänger |
| Komponenten | Adapterschnittstelle; in S3 „Betriebseinstellungen“ (Allowlist, keine Geheimnisse, kein Freigabestand). Nie gesichert: Zugänge admin/mail/vpn, Sitzungen, Release-Schlüssel |
| Kleine Archive (17.3) | Auftrag `sicherung-klein` mit Reservierung, höchstens 256 MiB je Archiv und 512 MiB insgesamt (zu groß wird abgelehnt, nicht gekürzt), Ablage nur für `fw-admin`, Download nur über die angemeldete Route mit frischer Bestätigung, Zugriff endet nach genau 48 Stunden, Bereinigung minütlich, Löschfehler gemeldet und gesperrt |
| Erinnerung (17.2) | Frist 30 Tage (7–90), Ereignis und Benachrichtigung, solange kein Vollbackup ausgeliefert wurde |
| Wiederherstellung (17.5) | `sudo familienwoelkchen restore --archiv DATEI` nur als root im Terminal, Schlüssel verdeckt und nur flüchtig; vollständige Prüfung (Schlüssel, Format, Version, Pfade, Typen, Größen, Prüfsummen, Vollständigkeit) vor jeder Änderung; Versionsuntergrenze = höchste Freigabe der Sicherung; Zusammenfassung mit Ausschlüssen und Bestätigung; Ereignis `SICHERUNG_WIEDERHERGESTELLT` |

## Nachweise

Go-Tests u. a. für falschen Schlüssel, manipuliertes Chiffrat, Traversal, absolute
Pfade, Symlinks, Übergröße, überzählige Dateien, falsches Format,
Versionsuntergrenze, 48-Stunden-Grenze und Ablagegrenze.
Laborabnahme [labor/abnahme-c.sh](labor/abnahme-c.sh): 16 von 16 Prüfungen bestanden:
Erinnerung, Ablehnung ohne Empfänger und von Plugin-Empfängern, Schlüssel über die
Oberfläche (privater Teil einmal, no-store), Archiv bereit für genau 48 Stunden,
Ablage `fw-admin` 0700/0600, Download verschlüsselt, `restore` ohne root/Terminal
abgelehnt, falscher Schlüssel und manipuliertes Archiv ohne Änderung abgelehnt,
Abbruch ohne Änderung, Wiederherstellung mit Ereignis, Zugänge unverändert,
abgelaufenes Archiv gelöscht und nicht mehr abrufbar.

## Grenzen

- Das Vollbackup als Stream an den Browser und die Wiederherstellung im
  eingeschränkten Einrichtungsmodus mit Upload folgen mit den Komponenten (S4–S8)
  und vollständig in S9; bis dahin bleibt die Vollbackup-Erinnerung offen.
- Komponentenauswahl erst, wenn es mehr als eine Komponente gibt.
- Wartungscheckpoints liegen unverschlüsselt in einem Root-Verzeichnis (0700); SPEC.md
  17.4 erlaubt eine Verschlüsselung, verlangt sie aber nicht.
