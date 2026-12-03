# S5 – Etherpad: Zwischenstand

Stand: 3. Dezember 2026. Status: **in Arbeit**, noch kein Stufenbericht.

## Umgesetzt und geprüft

**Plugin `ep_familienwoelkchen`** ([../../etherpad/ep_familienwoelkchen/](../../etherpad/ep_familienwoelkchen/)),
CommonJS ohne eigene Abhängigkeiten, nutzt nur Etherpad-Interna (`DB`, `PadManager`,
`PadMessageHandler`, `Changeset`):

| Teil | Verhalten |
|---|---|
| Fristen (11.2) | `padCreate`: Ablauf 24 h nach Anlage; `padUpdate` (echte Revision): zwei Kalendermonate in Europe/Berlin; Lesen, Beitritt und Heartbeat ändern nichts. Pads ohne Metadaten (Wiederherstellung, Altbestand) erhalten beim Laden eine Frist aus der letzten Revision |
| Bereinigung (11.2) | vor der Freigabe des Servers (Hook `expressCreateServer`, im Labor: Pad entfernt, bevor der Socket lauscht) und alle 5 Minuten; offene Verbindungen werden vorher getrennt; vor dem Löschen wird der gespeicherte Ablauf erneut gelesen (gleichzeitige letzte Bearbeitung gewinnt); entfernt Revisionen, Chat, Readonly-Zuordnung, Metadaten, Zähler und verwaiste Autoren samt Cookie-Zuordnung |
| Zugriff | `/p/NAME`: Namen klein, 1–50 Zeichen `a-z0-9_-`, Großschreibung per 301 umgeleitet, sonst neutrale 404; gesperrt 410; Padgrenze oder Plattenschutz 503; abgelaufen = sofort entfernt und neu anlegbar; Import 404; Socket: `onAccessCheck` und `handleMessage` setzen dieselben Regeln durch |
| Grenzen (11.3, 7.5) | 1.000 Pads, 256 KiB Text (`newLen` des Changesets), 30 Verbindungen, neue Pads 3/min (Burst 5) je Adresse und 10/min gesamt, Öffnen 30/min (Burst 60) je Adresse; Adressen nur im RAM, IPv6 als /64 |
| Plattenschutz (19.2) | Sperrdatei des Brokers (`offen`, `keine-neuen`, `schreibsperre`) und Belegung des Datenvolumes (unter 15 % frei keine neuen Pads, unter 5 % Schreibsperre); bei Schreibsperre werden offene Verbindungen getrennt |
| Zähler (11.3) | `userJoin` zählt je Berliner Monat; nur laufender und vorheriger Monat; Topliste fünf nach Aufrufen, Gleichstand nach Pad-ID |
| Verwaltung (11.4, 3.3.1) | `/fw-intern/…` nur mit Schlüssel (Vergleich in konstanter Zeit, sonst 404): `uebersicht`, `pad?name=`, `sperren`, `entsperren`, `loeschen`, `alle-loeschen` (Abwahl), `bereinigen` |

Nachweise: `node --test etherpad/ep_familienwoelkchen/test/` (16/16: Monatsende,
Schaltjahr, Jahreswechsel nur in Berlin, Sommerzeitlücke und -doppeldeutigkeit,
400 Stichtage, Namen, Begrenzer, /64); Lauf gegen Etherpad 3.3.22 (Produktions-
abhängigkeiten aus dem gesperrten Lockfile, 608 Pakete, SQLite-Treiber) auf einem
Unix-Socket: Anlage/Änderung/Frist, Sperren (410) und Entsperren, Löschen, interne
Schnittstelle ohne Schlüssel 404, Import 404, Bereinigung beim Neustart vor dem
Lauschen, danach keine Pad-, Readonly-, Autoren- oder Plugin-Schlüssel mehr im
Datenspeicher.

## Laborbefunde

1. `Pad.remove` legt `pad2readonly` parallel zum Löschen neu an (Wettlauf in
   Etherpad 3.3.22); das Plugin entfernt die Zuordnung danach selbst.
2. Autoren (`globalAuthor`, `token2author`) bleiben nach dem Löschen aller ihrer Pads
   bestehen; das Plugin entfernt sie (außer bei offener Verbindung).
3. Unix-Socket-Pfade über 107 Zeichen scheitern mit `EINVAL`; der Produktpfad ist kurz.
4. Etherpad 3.3.22 hat neben dem Versionsabruf (`privacy.updateCheck`) einen eigenen
   Updater (`updates.tier`, Quelle GitHub); beide werden abgeschaltet
   (`updateCheck: false`, `pluginCatalog: false`, `updates.tier: "off"`).

## Architektur (Routineentscheidungen innerhalb der SPEC)

- **Bündel:** Etherpad 3.3.22 aus dem Git-Tag, `pnpm install --recursive --prod
  --frozen-lockfile` (pnpm 12.4.2 laut `packageManager`), Plugin über den
  Etherpad-Pluginweg aus lokalem Pfad; als gebündelte U1-Komponente in der Freigabe.
- **Datenbank:** ueberdb2-Treiber `sqlite` (über `rusty-store-kv`, MIT, im Lockfile)
  auf einem eigenen vorab belegten ext4-Volume von 1 GiB wie bei Nextcloud: hartes
  Budget ohne gemeinsame Datenbank mit Nextcloud.
- **Netz:** Etherpad lauscht nur auf einem Unix-Socket; Caddy leitet ausschließlich
  `/p/…`, Editor-Assets und `/socket.io/` weiter (Allowlist), nie `/admin`, `/api`,
  `/health`, `/fw-intern`.

## Offen bis zum Stufenbericht

- Releasewerkzeug: Bündelbau, neue Manifestrolle, Lizenzhinweise und SBOM für Etherpad
- Installer-Schritt: Dienstkonto, Volume, Einstellungen, systemd-Sandbox mit Heapgrenze
  je Profil, Caddy-Allowlist, Startseite mit Erklärung und Zufallsnamen
- Adminpanel: Zähler, Topliste, Suche, Sperren/Löschen mit frischer Bestätigung, Abwahl
- Broker: Sperrdatei für D2/D3 und geordneter Stopp; Selbsttest; Sicherungsadapter;
  U1-Update des Bündels; Lückenabgleich
- Laborabnahme mit gleichzeitiger Bearbeitung im Browser, Ablauf, Neustart, Sicherung
