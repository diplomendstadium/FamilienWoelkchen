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
