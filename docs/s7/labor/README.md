# S7-Labor: Tor-Modus in lokalen VMs

Skript für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; es
wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau, Infrastruktur-VM,
Testgeräte und Hilfsprogramme wie im [S6-Labor](../../s6/labor/README.md); die Ziel-VM
braucht zusätzlich einen Internetzugang über den QEMU-Uplink, damit Tor das Tor-Netz
erreicht.

```sh
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s7/freigabe-v0.1
docs/s7/labor/abnahme.sh ~/.cache/fw-labor/s7/freigabe-v0.1
```

## Aufbau

```text
s1-netz 198.51.100.2/.3                         s6-ziel 198.51.100.10
  Netznamensräume a, t, u ── WireGuard ──────────▶ wg-fw 10.218.0.1/24
    a: normal                                       │ normal: NAT ins Internet und Labornetz
    t, u: Tor-Modus                                 │ Tor-Geräte: DNS → :5300 (Tor-Lauscher des
  Echo-Server 198.51.100.2 (für a)                  │   Filters) → Tors DNSPort 127.0.0.1:9053
  Echo-Server 198.51.100.3 (nur für t, u:          │   TCP → Tors TransPort 10.218.0.1:9040
    jedes Paket dorthin wäre ein Leck)              │   alles andere abgewiesen
                                                    ▼
                                    ens3 (QEMU-Uplink, Internet) und ens4 (Labornetz):
                                    tcpdump während aller Tor-Phasen
```

## Was das Skript beweist

- **Zähler hinter der Firewall.** Eine Labortabelle `inet fwlabor` hängt mit Priorität 10
  an `forward` und `input`, also hinter die Entscheidungen der eigenen Firewall. Sie zählt
  jedes Paket der Tor-Geräte, das die Firewall durchgelassen hat, außer zu Tors TransPort
  und zum Tor-Lauscher des Filters. In jeder Tor-Phase muss der Zähler bei 0 0 bleiben.
  Das gilt auch bei gestopptem und abgestürztem Tor, ohne Umleitungsregeln, nach einem
  Regelreload, mit dem Gerät zusätzlich im normalen Set, beim Moduswechsel, bei
  fehlgeschlagener Umstellung, nach Abwahl, Neustart und Wiederherstellung.
- **Mitschnitt der äußeren Schnittstellen.** Er zeigt: kein Paket zum Ziel der Tor-Geräte,
  kein DNS an fremde Server, kein IPv6-Nutzverkehr, kein UDP außer DNS des Servers selbst,
  Zeitdienst und DHCP. Die angefragten Testnamen (eine Marke je Lauf) stehen nirgends im
  Klartext. `wg-fw` wird bewusst nicht mitgeschnitten: Dort stehen die Pakete der Geräte
  vor der Firewall.
- **Kein Ausweichen auf den normalen DNS-Pfad.** Die Zähler der DoH-Resolver bleiben bei
  Anfragen der Tor-Geräte unverändert.
- **Normales Gerät.** Gerät a erreicht in jeder Phase Internet, DNS und das Labornetz.

Labor-Werkzeuge außerhalb des Produkts: `tcpdump` und `bind9-dnsutils` auf der Ziel-VM
(nur Labor), `conntrack` aus der Installation, wireguard-tools, curl und Python 3 auf
der Infrastruktur-VM. Die Mitschnitte liegen nur in `/root` der Labor-VM und werden mit
ihr gelöscht (SPEC.md 14: temporäre Testcaptures nur in isolierter Testumgebung).

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte S7-Abnahme in einem Lauf (nutzt `geraet.sh`, `verbindung.py` und `sock.py` aus dem S6-Labor) |
| `abnahme-ergebnis.txt` | Ausgabe des abschließenden Laufs |
