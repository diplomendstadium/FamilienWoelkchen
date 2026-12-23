# v2.4-Labor: Abnahme in lokalen VMs

Skripte für den reproduzierbaren Nachweis der Version v2.4 (PROZESS.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S5-, S6-, v1.7- und
v2.0-Labor.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
export PATH=$R/node/node-v26.15.1-linux-x64/bin:$PATH
UPDATE_FROM=v2.3 docs/s1/labor/testbuild.sh v2.4 $R/v24/freigabe-v2.4
UPDATE_FROM=v2.4 docs/s1/labor/testbuild.sh v2.5 $R/v24/freigabe-v2.5
# v2.3 aus dem v2.3-Labor (derselbe Testschlüssel)
docs/v2.4/labor/abnahme.sh $R/v23/freigabe-v2.3 $R/v24/freigabe-v2.4 $R/v24/freigabe-v2.5
```

Teil `x` (arm64, emuliert) läuft gleichzeitig in einem zweiten, getrennten Labornetz
mit eigener Infrastruktur-VM:

```sh
export FW_LABOR_MCAST=230.0.0.1:12399
docs/s1/labor/vm.sh start n24arm 1024 2290 8 198.51.100.2 198.51.100.3   # einrichten wie s1-netz
FW_LABOR_INFRA=n24arm FW_LABOR_ZIEL=v24-arm FW_LABOR_PORT=2291 \
  docs/v2.4/labor/abnahme.sh $R/v23/freigabe-v2.3 $R/v24/freigabe-v2.4 $R/v24/freigabe-v2.5 xce
```

## Was das Skript prüft

| Teil | Befunde | Nachweis |
|---|---|---|
| a | – | v2.3 mit allen Komponenten und Bestand (Postfächer, Pads, Nextcloud-Datei, Impressum, kleine Sicherung) |
| n | K-1, E-1, E-2 | Gegenprobe: Dieselben Angriffe wie in Teil c gelingen in v2.3. Beschädigt die Installation; vorher den VM-Stand sichern (`qemu-img snapshot`) und danach zurücksetzen |
| b | K-1, N-9 | Update aus dem Adminbereich wird wegen der Firewalländerung zurückgestellt; mit `--netz-bestaetigen` und Bestätigung aus einer zweiten SSH-Verbindung gelingt es; vorhandene Sicherung zieht um, ein Symlink daneben nicht; Bestand vollständig |
| c | K-1, E-1, E-2, H-1 | Symlinks in den Ordnern von `fw-admin`, `fw-maild` und `fw-etherpad` bleiben bei Sicherung, Installer und Wiederherstellung wirkungslos; Sicherungsschlüssel nur im Terminal mit Bestätigung |
| d | H-3, M-16 | Wiederherstellung bei Etherpad und Mail per SIGKILL, bei Nextcloud per Stromausfall abgebrochen: bisheriger Stand zurück; danach vollständige Wiederherstellung; kleine Sicherung im Wartungsmodus abgeschossen |
| e | M-4 | 30 richtige Anmeldungen ungebremst, von 40 gleichzeitigen falschen höchstens der Vorrat von 20 (plus 5 je Minute) geprüft, gemeinsame Grenze mit dem Mailversand, bekanntes Mailprogramm kommt während des Angriffs hinein, ohne Anmeldeschutz keine Anmeldung |
| f | N-12, M-9, M-17 | Editor mit dem verkleinerten Bündel, Autorenbezüge nach dem Löschen, Abwahl ohne Reste, Wiederwahl ohne Fehlalarm, fremdes Systemkonto gemeldet |
| g | H-2, H-4 | Update auf v2.5 mit Stromausfall und SIGKILL während der Installation und SIGKILL während des Checkpoints: v2.4 vollständig zurück; danach gelingt das Update |
| x | – | frische Installation v2.4 auf arm64 ohne Nextcloud, danach c und e |

Bei E-1 setzt ein Prozess unter dem Dienstkonto die Symlinks laufend neu, sonst
ersetzt sie der echte Dienst vor dem Installer. Bei E-2 genügen einmal gelegte Symlinks,
weil die Wiederherstellung den Dienst samt seinen Prozessen anhält. Die Ziele liegen unter `/etc`,
weil der Auftragsdienst `/root` nur lesend sieht.

`abbruch.py` wartet in der VM auf die Phase im Vermerk des Updates oder der
Wiederherstellung und bricht dann ab. „Stromausfall“ ist ein sofortiger Neustart des
Kernels ohne Abmelden der Dateisysteme (sysrq). `anmelden.py` meldet sich aus der
Infrastruktur-VM von zwei Adressen aus an.

Testadressen, Domains und Schlüssel gehören nur zum Labor; das Ergebnis enthält keine
Passwörter oder Onion-Adressen.
