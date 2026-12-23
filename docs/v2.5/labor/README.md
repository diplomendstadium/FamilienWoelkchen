# v2.5-Labor: Abnahme in lokalen VMs

Skripte für den Nachweis der Version v2.5 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; nichts wird veröffentlicht
(SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im [S1-Labor](../../s1/labor/README.md).

Ausgangsstand ist eine Kopie der VM aus der v2.4-Abnahme (Stand „nach-b“: v2.4 mit allen
Komponenten samt Nextcloud und Bestand). v2.6 ist eine künstliche Fassung: v2.5 mit einem
leeren, wirkungslosen Set `labor_probe` in der Firewall, damit ein Update entsteht, das
eine Bestätigung verlangt.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
mkdir -p $R/vm/v25-ziel && cp $R/vm/v24-ziel/disk.qcow2 $R/vm/v24-ziel/seed.iso $R/vm/v25-ziel/
qemu-img snapshot -a nach-b $R/vm/v25-ziel/disk.qcow2
docs/s1/labor/vm.sh start v25-ziel 4096 2285 32 198.51.100.10
UPDATE_FROM=v2.4 docs/s1/labor/testbuild.sh v2.5 $R/v25/freigabe-v2.5
docs/v2.5/labor/abnahme.sh $R/v25/freigabe-v2.5 $R/v25/freigabe-v2.6
```

| Teil | Nachweis |
|---|---|
| v | Laborprofil und Zertifikate passen zur neu gestarteten Labor-CA; v2.4 läuft mit Bestand |
| u | Update v2.4 → v2.5 ohne Bestätigung; Bestand, Dienste und Neon-Werkstatt unverändert; Selbsttest, Integritätsprüfung, AppArmor |
| m | Matrix auf acht Hostnamen mit passender Richtlinie und in Nextcloud; Regen in Chromium über HTTPS sichtbar und bewegt; zurück zur Neon-Werkstatt |
| n | Update v2.5 → v2.6: Aufforderung im Terminal, Bestätigung erst danach aus einer zweiten SSH-Verbindung, Countdown und Rückmeldung |

`bilder.sh` nimmt danach die Bildschirmfotos unter `docs/bilder/` in allen vier
Erscheinungsbildern auf (vor Teil n, damit die Bilder v2.5 zeigen). Danach sind sie auf
256 Farben verkleinert und die Bilder des Adminbereichs unter den drei Anzeigen
abgeschnitten. Werte darauf stammen aus dem Labor.
