# S3-Labor: Betrieb und Sicherungsgrundlage in lokalen VMs

Skripte für die reproduzierbaren Nachweise der Zwischenberichte unter
[../](../). **Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit
Testbuilds; es wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau,
Infrastruktur-VM und Laborprofil wie in [../../s2/labor/README.md](../../s2/labor/README.md)
(Profil unter `~/.cache/fw-labor/s2/testlabor.json`, nach jedem Start der
Infrastruktur-VM neu erzeugen, weil Pebble eine neue Wurzel erzeugt).

## Ablauf Teilpaket A

```sh
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json   # danach tunnel_netze ergänzen
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s3/freigabe-v0.1
docs/s3/labor/abnahme-a.sh ~/.cache/fw-labor/s3/freigabe-v0.1
```

## Dateien

| Datei | Zweck |
|---|---|
| `abnahme-a.sh` | Teilpaket A in einem Lauf auf frischer Ziel-VM `s3-ziel`: Dienste und Sandboxen, Metriken, Selbsttest im Terminal, Jobautomat (angehalten, Abbruch, Absturz), Dienstausfall, Live-Diagnose samt Spurensuche auf dem Rohdatenträger, Benachrichtigungen ohne Mailweg, Adminseiten von außen, Festplattenschutz mit Füllen und Hysterese, Wiederholung, Neustart, S1-Regression |
| `betrieb-pruefen.py` | Prüfung der Adminseiten von außen über Caddy (nutzt Browser und oathtool-Anbindung aus `docs/s2/labor/verwaltung-pruefen.py`) |

## Ablauf Teilpakete B und C

```sh
F=~/.cache/fw-labor/s3/freigaben
cp -r ~/.cache/fw-labor/s3/freigabe-v0.1 $F/v0.1
docs/s3/labor/testbuild-update.sh v0.2 v0.1 $F/v0.2 "Laborfreigabe v0.2"
docs/s3/labor/testbuild-update.sh v0.3 v0.1 $F/v0.3 "Laborfreigabe v0.3"
NETZ=1 docs/s3/labor/testbuild-update.sh v0.4 v0.1 $F/v0.4-netz "Laborfreigabe v0.4"
docs/s3/labor/testbuild-update.sh v0.9 v0.1 $F/fremd-v0.9 fremd
# v0.9 mit einem fremden Ed25519-Schlüssel neu signieren (ssh-keygen -Y sign, Namespace
# familienwoelkchen-release); das Releasewerkzeug verweigert fremde Schlüssel.
docs/s3/labor/abnahme-b.sh $F
docs/s3/labor/abnahme-c.sh ~/.cache/fw-labor/s3/freigabe-v0.1
```

Der Laborserver für Freigaben läuft auf der Infrastruktur-VM als transiente Unit
`fw-freigaben` (Python `http.server`, Port 8080) und bietet je Prüfschritt andere Tags
an; das Laborprofil der Ziel-VM nennt ihn als `freigabe_quelle`. Er ist nur im
Labornetz erreichbar; Testbuilds werden nie veröffentlicht.

| Datei | Zweck |
|---|---|
| `abnahme-b.sh` | U1: fremder Schlüssel, veränderte Datei, Wartezeit ab erstem Sichten, Rücknahme nach Fehlerinjektion, Sofortupdate im Terminal, Rückstufung, Platzmangel, Firewalländerung; U2: echte Debian-Updates mit Neustart, fremde Quelle; Lückenabgleich mit osv.dev und Fehlerfall |
| `abnahme-c.sh` | Erinnerung, Schlüssel über die Oberfläche, kleine Sicherung, Download, Rechte, Wiederherstellung (falscher Schlüssel, manipuliertes Archiv, Abbruch, Erfolg), Zugänge unverändert, Ablauf nach 48 Stunden |
| `testbuild-update.sh` | Testbuild mit Updatepfad, optional geänderter Firewallvorlage |
| `installieren.sh` | Installation mit wählbarem Laborprofil |
| `profil-setzen.py` | Laborprofil der Ziel-VM ändern (Fehlerinjektion, Laborquellen) |
