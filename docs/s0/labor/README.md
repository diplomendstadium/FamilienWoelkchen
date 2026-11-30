# S0-Labor (Teilpaket C)

Skripte und Prototypen für die isolierten Nachweise in
[../teilpaket-c.md](../teilpaket-c.md). **Kein Produktcode, nicht Teil einer
Freigabe.** Die Go-Prototypen sind eigene Module (eigene `go.mod`) und gehören nicht
zum Hauptmodul.

## Labor-VM

`vm.sh` startet eine lokale QEMU/KVM-VM aus dem offiziellen
`debian-13-genericcloud-amd64.qcow2` (Ablage unter `~/.cache/fw-labor/img/`, SHA512
gegen `https://cloud.debian.org/images/cloud/trixie/latest/SHA512SUMS` prüfen).
Zugang nur mit einem eigenen Laborschlüssel unter `~/.cache/fw-labor/ssh/`.

```sh
docs/s0/labor/vm.sh start nc 4096 2221 20   # Name, RAM in MiB, SSH-Port, Platte in GiB
docs/s0/labor/vm.sh ssh nc 'free -m'
docs/s0/labor/vm.sh scp nc DATEI vm:/home/labor/
docs/s0/labor/vm.sh stop nc
```

## Inhalt

| Datei | Zweck |
|---|---|
| `occ`, `nc-weblogin.sh`, `nc-login-totp.sh`, `nc-totp-setup.sh`, `totp.py` | Hilfen in der VM: occ als www-data, Browseranmeldung und TOTP per curl |
| `fw_erstwechsel/`, `nc-app-install.sh`, `nc-erstwechsel-test.sh` | Prototyp der Integrationsapp und Prüfung des Erstwechsels (E-C1) |
| `nc-totp-reset-test.sh` | TOTP-Rücksetzung und Tokenwiderruf (N4) |
| `nc-haertung.sh`, `nc-aussenkontakte.sh` | Härtungsstand und Mitschnitt der Außenkontakte (N6) |
| `platte-loop-test.sh` | vorab belegtes Loop-Volume und fstrim (E-C6) |
| `dovecot-labor.conf`, `dovecot-last.sh` | Dovecot 2.4.1 und Messung der Passwortverfahren (E-C3) |
| `milter/`, `mail-einrichten.sh`, `mail-absender-test.sh`, `dkim-pruefen.py` | Absenderkorrektur vor DKIM (M1) |
| `mail-status-test.sh`, `syslog-leser.py` | Zustellstatus über die syslog-Weiterleitung (E-C7) |
| `dnsfilter/`, `dns-test.sh`, `dns-ram.sh`, `listen-normalisieren.py` | DNS-Zähler, Tor-DNS und RAM der Filterlisten (D1, E-C4, E-C5) |
| `nts-test.sh` | NTS-Quellen mit chrony (D2) |
| `ram-profil.sh`, `ram-messung.sh`, `messwerte/` | RAM-Messung 4 GB und 2 GB (E-C9, E-C10) |

Das App-Token des Testkontos `anna` liegt in der VM unter `/home/labor/anna-token`
(`occ user:auth-tokens:add anna`). Die Skripte setzen den Aufbau aus
`../teilpaket-c.md` Abschnitt 0 voraus und laufen
in der Labor-VM, sofern nicht anders angegeben.
