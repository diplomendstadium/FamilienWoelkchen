# v2.7-Labor: Abnahme in lokalen VMs

Skripte für den Nachweis der Version v2.7 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; nichts wird veröffentlicht
(SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im [S1-Labor](../../s1/labor/README.md).

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
UPDATE_FROM=v2.6 docs/s1/labor/testbuild.sh v2.7 $R/v27/freigabe-v2.7
docs/s1/labor/vm.sh start v27-neu 4096 2286 32 198.51.100.10        # leer: Teile i, s
docs/v2.7/labor/abnahme.sh $R/v26/final3/freigabe-v2.6 $R/v27/freigabe-v2.7 is
```

Teil g braucht eine eigene leere VM (`FW_LABOR_ZIEL`), Teil u eine Kopie der VM aus der
v2.6-Abnahme (v2.6 mit Nextcloud und Bestand). Mit einer Kopie der Infrastruktur-VM
(`FW_LABOR_NETZ`) in einem eigenen Netz (`FW_LABOR_MCAST`) laufen sie nebeneinander.

| Teil | Nachweis |
|---|---|
| g | Gegenprobe zu H01: Startet der Jobausführer alle zwei Sekunden, scheitert die frische Installation von v2.6 beim Entpacken von Nextcloud |
| i | dieselbe Installation mit v2.7 gelingt mit allen acht Komponenten; Schlussmeldung und nftables nennen dieselben Ports, sechs Startpasswörter, keine fehlgeschlagene Unit |
| s | Installer, Aufträge und Wiederherstellung schließen sich aus, Wartende nennen den Grund, geprüftes Archiv wird vermerkt |
| u | Update v2.6 → v2.7 mit Bestand; ein Auftrag, der selbst den Installer startet, blockiert sich nicht |
