# S6-Labor: WireGuard und DNS-Filter in lokalen VMs

Skripte für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; es
wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau, Infrastruktur-VM und
Laborprofil wie in [../../s3/labor/README.md](../../s3/labor/README.md).

```sh
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json   # danach tunnel_netze ergänzen
docs/s1/labor/vm.sh ssh s1-netz 'sudo apt-get install -y wireguard-tools dnsutils curl'
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s6/freigabe-v0.1
docs/s6/labor/abnahme.sh ~/.cache/fw-labor/s6/freigabe-v0.1
```

## Aufbau

```text
s1-netz 198.51.100.2/.3                         s6-ziel 198.51.100.10
  Netznamensräume a … e  ── WireGuard (UDP 51820) ──▶ wg-fw 10.218.0.1/24, fdxx:…:1::1/64
    (je ein Testgerät,                                  │ DNS-Filter :53 (nur Tunnel)
     voller Tunnel)                                     │ NAT ins Internet (QEMU-Uplink)
  Echo-Server 198.51.100.3:7000/7001/6881  ◀────────────┘ und ins Labornetz
  Listenserver https://listen.familie.test (eigene Labor-CA)
```

Die WireGuard-Schnittstelle jedes Geräts entsteht im Wurzelnamensraum der
Infrastruktur-VM und wird in den Namensraum des Geräts verschoben: Ihr UDP-Socket
bleibt im Labornetz, aller übrige Verkehr des Namensraums läuft durch den Tunnel. Die
privaten Schlüssel entstehen auf der Infrastruktur-VM; der Server erhält wie in der
Oberfläche nur den öffentlichen Schlüssel.

Der Listenserver nutzt eine eigene Labor-CA unter `~/.cache/fw-labor/s6/ca/` (reiner
Testschlüssel). Das Skript hängt sie an `/etc/familienwoelkchen/dns-labor-ca.pem` an;
diese Datei liest nur ein Testbuild.

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte S6-Abnahme in einem Lauf |
| `geraet.sh` | Testgerät als Netznamensraum aus einer Gerätekonfiguration (root, Infrastruktur-VM) |
| `verbindung.py` | Echo-Server und Verbindungsproben: gehaltene TCP-Verbindung, BitTorrent-Handshake, DHT, UDP-Tracker |
| `listen.py` | HTTPS-Listenserver für eigene Listen und Listenfehler |
| `sock.py` | Operationen am Adapter- und Filtersocket (root, Ziel-VM) |
| `abnahme-ergebnis.txt` | Ausgabe des abschließenden Laufs |

Labor-Werkzeuge außerhalb des Produkts: wireguard-tools, bind9-dnsutils und curl aus
Debian, OpenSSL für die Listen-CA, Python 3.
