# S1-Labor: sicherer Basishost in lokalen VMs

Skripte für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal; es wird nichts
veröffentlicht. Bis einschließlich S7 gelten lokale VMs (SPEC.md 22.3).

## Aufbau

```text
Host ──(QEMU user-mode, NAT ins Internet, SSH-Weiterleitung)── jede VM
          │
          └─ Labornetz 198.51.100.0/24 (QEMU-Multicast-Socket, ohne Root)
               ├─ s1-netz  198.51.100.2/.3  bind9 (DNSSEC-Zone familie.test),
               │                            Pebble (ACME, TLS-ALPN-01 auf Port 443),
               │                            SMTP-Begrüßung auf .2:25 und .3:25
               └─ s1-ziel  198.51.100.10    Zielserver (Debian 13 genericcloud)
```

Das Laborprofil (`testlabor.json`, nur von Testbuilds ladbar) ersetzt genau die
Außenbezüge: Labornetz gilt als öffentlich, Pebble statt Let's Encrypt, Stubzone und
DS-Vertrauensanker für `familie.test`, Labor-Mailserver als Port-25-Prüfziele. NTS-Zeit
und alle übrigen DNS-Namen laufen über das echte Internet.

## Ablauf

```sh
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s1/freigabe-v0.1   # Testbuild aus dem Arbeitsbaum
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
# pebble (go install github.com/letsencrypt/pebble/v2/cmd/pebble@v2.10.3), Labor-CA,
# zone-setzen.sh und netz-einrichten.sh nach /home/labor kopieren, dann:
docs/s1/labor/vm.sh ssh s1-netz 'sudo sh /home/labor/netz-einrichten.sh'
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s1/testlabor.json
docs/s1/labor/vm.sh start s1-ziel 4096 2241 40 198.51.100.10
docs/s1/labor/installieren.sh s1-ziel ~/.cache/fw-labor/s1/freigabe-v0.1 1 -- --domain familie.test --ipv6 nein
docs/s1/labor/basishost-pruefen.sh s1-ziel s1-netz
docs/s1/labor/rohlog-test.sh s1-ziel s1-netz
docs/s1/labor/fehlerinjektion.sh s1-frisch s1-netz ~/.cache/fw-labor/s1/freigabe-v0.1   # frische VM
```

Die Labor-CA für Pebbles API entsteht mit OpenSSL unter `~/.cache/fw-labor/s1/ca/`
(P-256, SAN `IP:198.51.100.2`); ihr privater Schlüssel ist ein reiner Testschlüssel.

## Dateien

| Datei | Zweck |
|---|---|
| `testbuild.sh` | Testbuild aus dem Arbeitsbaum in einem Wegwerf-Klon (lokaler Commit, kein Push) |
| `vm.sh` | Labor-VMs mit zweiter Netzwerkkarte im Labornetz |
| `netz-einrichten.sh`, `zone-setzen.sh` | Infrastruktur-VM; Zonenfälle für die Fehlerinjektion |
| `labor-profil.sh` | Laborprofil aus DS der Testzone und aktueller Pebble-Wurzel |
| `installieren.sh` | Startskript in der Ziel-VM ausführen; SSH-Bestätigung aus einer zweiten, neuen Verbindung |
| `basishost-pruefen.sh` | Prüfung von außen und innen (T01, T02, T06, T07, T34, Sandboxen, Autostart) |
| `rohlog-test.sh` | Markierungen einspeisen, neu starten, Dateisystem und Rohdatenträger durchsuchen |
| `fehlerinjektion.sh` | Fehlerfälle der Vorprüfung (T29) mit Zustandsvergleich vorher/nachher |

Labor-Werkzeuge außerhalb des Produkts: Pebble v2.10.3 (MPL-2.0), bind9 und
bind9-dnsutils aus Debian (MPL-2.0), Python 3 für die SMTP-Begrüßung.
