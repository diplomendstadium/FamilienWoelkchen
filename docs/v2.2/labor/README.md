# v2.2-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v2.2 (PROZESS.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S5-, S6-, v1.7-
und v2.0-Labor.

v2.2 bringt ARM-Server (arm64). Teil B läuft deshalb in einer emulierten ARM-VM:
`FW_LABOR_ARCH=arm64 docs/s1/labor/vm.sh start …` startet `qemu-system-aarch64`
(Maschine `virt`, UEFI aus dem Paket `qemu-efi-aarch64`) mit dem Debian-Abbild
`debian-13-genericcloud-arm64.qcow2` unter `~/.cache/fw-labor/img` (Prüfsumme aus
`SHA512SUMS` von cloud.debian.org). Auf dem Host nötig:

```sh
sudo apt install qemu-system-arm qemu-efi-aarch64
```

Die Emulation ist für Rechenarbeit etwa zehnmal langsamer als KVM; die Fristen des
Skripts sind entsprechend lang.

`testbuild.sh` baut ab v2.2 beide Etherpad-Bündel (`--arch arm64`) und übergibt sie
an `prepare`. Für das Update auf ARM entsteht ein zweiter Testbuild v2.3 aus
demselben Stand; er wird nie veröffentlicht.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
export PATH=$R/node/node-v26.15.1-linux-x64/bin:$PATH
docs/s1/labor/testbuild.sh v2.2 $R/v22/freigabe-v2.2
UPDATE_FROM=v2.2 docs/s1/labor/testbuild.sh v2.3 $R/v22/freigabe-v2.3
# v2.1 aus dem v2.1-Labor (derselbe Testschlüssel)
docs/v2.2/labor/abnahme.sh $R/v21/freigabe-v2.1 $R/v22/freigabe-v2.2 $R/v22/freigabe-v2.3 a
docs/v2.2/labor/abnahme.sh $R/v21/freigabe-v2.1 $R/v22/freigabe-v2.2 $R/v22/freigabe-v2.3 b
```

Teil B braucht die Sicherung aus Teil A (`$R/v22/s.age` und Schlüssel).

Der erste Lauf von Teil B fand zwei Fehler, die in v2.2 behoben sind: Die
Wiederherstellung erzeugte für die planmäßig angehaltene Nextcloud eine
Ausfallmeldung, und der Installer wartete nur 30 Sekunden auf den DNS-Filter, der
unter Emulation nach der Wiederherstellung (mit geladenen Sperrlisten) 51 Sekunden
zum Start brauchte.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Fehlerbilder in v2.1 | v2.1 mit allen Komponenten; XMPP-Anmeldung von außen gelingt, aus dem Netznamensraum eines WireGuard-Testgeräts ist 5222 gesperrt; Startseite ohne Link auf `tor.` |
| A: Update v2.1 → v2.2 | ohne SSH-Bestätigung |
| A: XMPP aus dem VPN | Regel für `komponenten_tcp` in `vpn_ein`; Anmeldung aus dem VPN über 5222 (STARTTLS) und 5223 (TLS), von außen weiterhin; andere Ports aus dem VPN bleiben zu |
| A: Tor-Freigaben | Startseite verweist nach dem Update auf `tor.`; Abwahl entfernt den Link, Wiederwahl setzt ihn |
| A: Befehle | Anmeldeseiten von admin., tor., vpn., mail. empfehlen `account-reset` mit ihrem Zugang; `diagnose xmpp` gültig, `diagnose familienwoelkchen-xmpp` abgelehnt |
| A: Sicherung | Alias, Pads, Nextcloud-Datei mit App-Passwort, VPN-Gerät; kleine Sicherung mit Etherpad, Nextcloud, Mail und VPN |
| B: ARM-Installation | v2.2 mit allen Komponenten auf arm64; Startskript meldet arm64; Programm und Node.js sind ARM-Programme (ELF-Maschine `b7 00`); Etherpad mit `rusty-store-kv-linux-arm64-gnu` ohne x64-Pakete legt Pads an; Nextcloud; XMPP aus dem VPN und von außen; Tor-Link, Lernspiele |
| B: Umzug | Wiederherstellung der amd64-Sicherung auf arm64: Pads, Nextcloud-Datei (gleiche Prüfsumme, App-Passwort gilt), Postfach, VPN-Gerät; keine Ausfallmeldung während der Wiederherstellung (Auftrag „restore“) |
| B: Gerätenetz | Nennt die Wiederherstellung ein anderes Gerätenetz, übernimmt es `sudo familienwoelkchen install` mit Bestätigung aus einer zweiten SSH-Verbindung (Betreiberschritt wie im README); danach Selbsttest ohne Problem |
| B: Update auf ARM | v2.2 → v2.3 über das signierte `release-arm64.json`, danach XMPP aus dem VPN (neues Gerät), Etherpad, Nextcloud |
| Betrieb | in jedem Teil 14 AppArmor-Profile erzwingend, Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |
