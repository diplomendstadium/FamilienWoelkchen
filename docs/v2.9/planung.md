# v2.9: Planung

Auftrag vom 26. Dezember 2026: Der Server soll sich nachts neu installieren und aus einem
Vollbackup wiederherstellen lassen, ohne dass morgens jemand etwas merkt oder an einem Gerät
etwas ändern muss. Dazu Debian-Quellen vom Projekt selbst, Tor-Freigaben ohne feste Grenze,
Einladungscodes in der Sicherung, kleinerer Nextcloud-Speicher nach dem Umzug, eine einfache
Anleitung und eine Prüfung der gesamten Software.

## Entscheidungen des Herausgebers

- **Tor-Freigaben bleiben außerhalb jeder Sicherung.** Einzige Ausnahme vom Prinzip, die
  Empfänger betrifft: Verschickte Onion-Links gelten nach einer Neuinstallation nicht mehr.
- **Umzug als Häkchen beim Vollbackup.** Die Dienste bleiben danach angehalten.
- **Nach dem Einspielen sofort freigeben,** auch VPN und Mail. Der frühere Prüfzustand
  entfällt; das README sagt, dass alte Archive gelöschte Zugänge zurückbringen.

## Was bisher fehlte

Eine Bestandsaufnahme aller Datenbanken, Schlüssel und Einstellungen gegen die Adapter ergab:

| Lücke bis v2.8 | Folge nach einer Neuinstallation |
|---|---|
| XMPP nicht in Sicherungen | alle Chat-Konten, Kontakte und Gruppen weg |
| GPS-Geräte nicht in Sicherungen | jedes Handy neu einrichten |
| Schlüssel der Einladungscodes fehlte | ausgeteilte Zettel wertlos |
| Port-25-Nachweis ging verloren | keine Mail, bis der Betreiber ihn wiederholt |
| VPN und Mail im Prüfzustand, Gerätenetz erst nach `install` | drei Folgeschritte, sonst kein VPN |
| Erscheinungsbild, Auswahl kleiner Sicherungen, Schlüssel des Podcast-Abrufs fehlten | Einstellungen weg, gespeicherte Proxy-Adresse ungültig |
| Datenbankauszug und Pads höchstens 256 MiB | Vollbackup scheiterte bei größeren Beständen |
| Neue Mails zwischen Sicherung und Neuinstallation | verloren |
| Fehlende Komponente oder Platz erst nach dem Lesen erkannt | Stunden Übertragung umsonst |

## Eigene Festlegungen

- **GPS-Standorte nie sichern:** Sie werden nach 24 Stunden gelöscht; ein Archiv hielte sie
  auf Dauer fest.
- **Backports bleiben draußen,** obwohl der verlinkte Vorschlag sie enthält: Der
  Komponentenrahmen erlaubt nur trixie, trixie-updates und trixie-security. Die Bereiche
  main, contrib, non-free und non-free-firmware sind übernommen.
- **Fremde Paketquellen** entfernt FamilienWölkchen nicht, die Vorprüfung lehnt sie weiter ab.
- **Startsperre als Datei:** `ConditionPathExists` an jeder Unit hält den Umzug auch über
  Neustart, Paketupdate und Aufträge. Das ist einfacher, als jeden Startweg zu kennen.
- **Zu kleiner Speicherbereich wächst beim Einspielen von selbst,** ein belegter wird nie
  vorher geleert.

## Später denkbar

age bietet inzwischen Schlüssel, die auch gegen Quantencomputer schützen sollen. Ein Wechsel
des Sicherungsschlüssels wäre ein eigener Schritt mit Übergangszeit.
