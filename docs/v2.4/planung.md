# v2.4: Planung

Anlass: externer Audit vom 23.12.2026 zu v2.3. Bewertung jedes Befunds:
[audits/README.md](../../audits/README.md). Stand: 23.12.2026.

## Blöcke in Reihenfolge

1. **Root und Dienstverzeichnisse** (K-1, E-1, E-2, N-10, N-11, N-14 verwaiste
   Archive): gemeinsamer Helfer, der über Verzeichnis-Deskriptoren arbeitet und keinen
   Symlinks folgt. Sicherungsablage wandert in ein Verzeichnis, das nur root gehört.
   Ein Test sucht nach neuen `os.Chown`/`os.Chmod`/`os.WriteFile` in Dienstverzeichnissen.
2. **Broker-Rechte** (H-1, M-10, M-11, N-3, N-14).
3. **Absturzsicherheit** (H-2, H-3, H-4, M-6, M-16): dauerhafter Zustand mit Auftrag und
   Phase; Fortsetzen oder Zurücknehmen beim Start des Auftragsdienstes; Wiederherstellung
   erst bereitstellen und prüfen, dann tauschen; Etherpad-Checkpoint bis 1 GiB.
4. **Freigabe und Archive** (M-5, M-7, M-8, N-1).
5. **Mail** (M-1, M-2 nur DNS, M-4, N-2, N-4, E-3).
6. **VPN, DNS, Tor, XMPP** (M-3, M-12 bis M-15, N-5 bis N-9, N-13).
7. **Integrität, Etherpad, Tests** (M-9, M-17, M-18, N-12), alle Abhängigkeiten.
8. **Abnahme**: Labor mit Nextcloud, dazu Abbruch per SIGKILL in Update, Sicherung und
   Wiederherstellung sowie die Symlink-Angriffe aus K-1, E-1 und E-2.

## Entscheidungen des Herausgebers (23.12.2026)

- **Sicherungsschlüssel (H-1): Weg A.** Nur ein Root-Befehl im Terminal erzeugt den
  Schlüssel oder trägt einen eigenen ein; der Adminbereich zeigt ihn nur an.
- **NAT64-Zeile in der Firewall:** kommt hinein, die Liste sicherer Zeilen bleibt
  unverändert. v2.4 verlangt deshalb einmal die SSH-Bestätigung im Terminal.
- **SPEC** folgt den umgesetzten Befunden; Push erst mit dem fertigen v2.4.

Die Abwägung zu H-1: Eine Bestätigung im Webdienst genügt nicht, weil ein übernommenes
`fw-admin` sie umgeht. Außerdem entstand der private Schlüssel bis v2.3 in `fw-admin`.

| Weg | Schutz | Preis |
|---|---|---|
| A: Root-Befehl im Terminal erzeugt den Schlüssel oder bestätigt einen eigenen (gewählt) | `fw-admin` sieht den privaten Schlüssel nie und kann den Empfänger nicht ändern | neue Ausnahme in SPEC 3.3.2, einmal Terminal je Schlüsselwechsel |
| B: Einmalcode per Mail vom Broker, Eingabe in der Oberfläche | gut, wenn der Fingerabdruck verglichen wird | hängt an der Mailzustellung; privater Schlüssel entsteht weiter in `fw-admin` |
| C: Wartefrist mit nicht abschaltbarer Meldung | nur Erkennung | Angriff gelingt, wenn niemand reagiert |

Bereits gesetzte Empfänger bleiben beim Update gültig.

## Veröffentlichung

Bericht und Bewertung beschreiben offene Lücken in v2.3. Sie werden erst zusammen mit
v2.4 gepusht.
