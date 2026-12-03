# S4-Labor: Nextcloud in lokalen VMs

Skripte für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; es
wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau, Infrastruktur-VM und
Laborprofil wie in [../../s3/labor/README.md](../../s3/labor/README.md).

## Teil A: Nachweise vor der Umsetzung (eigene Nextcloud-VM, HTTP auf localhost)

```sh
docs/s0/labor/vm.sh start s4-nc 4096 2260 30
# docs/s0/labor/occ, nc-haertung.sh, totp.py und docs/s4/labor/* in die VM kopieren, dann in der VM:
sh docs/s4/labor/nc-labor-einrichten.sh          # Nextcloud 35.0.3, Volume 3 GiB, Valkey, Caddy
sh nc-rollen-vorbereiten.sh && python3 -I nc-rollen-links-test.py "$(cat hausmeister-pass)"
cd /tmp && sh /home/labor/nc-platte-test.sh
```

Ergebnisse: [ergebnis-a1-a2.txt](ergebnis-a1-a2.txt) (Gruppenadmin statt Admin,
Linkregeln über OCS, 40/40), [ergebnis-a3-a4.txt](ergebnis-a3-a4.txt) (Schreibsperre per
Caddy, Body-Grenze, parallele Uploads gegen ein volles Volume, 25/25).

## Teil B: Abnahme mit dem Produkt (Testbuild, HTTPS über Caddy)

```sh
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json   # danach tunnel_netze ergänzen
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s4/freigabe-v0.1
docs/s4/labor/abnahme.sh ~/.cache/fw-labor/s4/freigabe-v0.1
```

Die Abnahme braucht Internetzugang aus den VMs (Debian-Spiegel, download.nextcloud.com,
apps.nextcloud.com, github.com für das Notes-Archiv) und den Wirt mit `age`.

## Dateien

| Datei | Zweck |
|---|---|
| `nc-labor-einrichten.sh` | Nextcloud 35 mit Signaturprüfung, vorab belegtem Volume, Valkey und Caddy in einer Labor-VM (Teil A) |
| `nc-rollen-vorbereiten.sh` | Härtung, TOTP-Pflicht, hausmeister als Gruppenadmin (Teil A) |
| `nc-rollen-links-test.py` | Gruppenadminrechte und Linkregeln über Websitzung und OCS (Teil A) |
| `nc-platte-test.sh` | Schreibsperre (507), Body-Grenze, parallele Uploads, Chunks, Reste (Teil A) |
| `ncclient.py` | kleiner Webclient: Anmeldung mit TOTP-Einrichtung, Passwortbestätigung, OCS, WebDAV; HTTPS mit Labor-CA |
| `nc-pruefen.py` | Prüfung von außen in Phasen (Einrichtung, Login-Flow, nach Notfallbefehl, nach Faktorreset, Sperrstufen, abgelaufener Link, nach Wiederherstellung) |
| `abnahme.sh` | gesamte S4-Abnahme in einem Lauf |
