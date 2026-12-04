# S5-Labor: Etherpad in lokalen VMs

Skripte für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; es
wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau, Infrastruktur-VM und
Laborprofil wie in [../../s3/labor/README.md](../../s3/labor/README.md).

```sh
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json   # danach tunnel_netze ergänzen
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s5/freigabe-v0.1             # baut auch das Etherpad-Bündel (Cache)
docs/s5/labor/abnahme.sh ~/.cache/fw-labor/s5/freigabe-v0.1
```

`testbuild.sh` baut das Etherpad-Bündel mit `tools/release etherpad` und speichert es
unter `~/.cache/fw-labor/etherpad/` je Stand von Plugin und `release/etherpad.json`;
der Pin wird nur im Wegwerf-Klon gesetzt. Der Wirt braucht Node.js 26, git und `age`,
die VMs Internetzugang (Debian-Spiegel, deb.nodesource.com, download.nextcloud.com).

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte S5-Abnahme in einem Lauf |
| `pad-pruefen.cjs` | echte Editorverbindungen (socket.io aus dem Bündel) über Caddy gegen `https://pad.familie.test`: Neuanlage, Starttext, zwei Editoren, gleichzeitiges Schreiben, Nur-Lesen, Chat, Textgrenze, offene Editoren, Neuanlagen in Folge |
| `trennung-pruefen.cjs` | Editorverbindung, die die Trennung ignoriert: nach Sperren oder Löschen kein Verlauf mehr, gelöschtes Pad bleibt gelöscht, Server trennt die Verbindung (Plugin 0.2.1; erwartet „io server disconnect“ und kein „VERLAUF ERHALTEN“) |
