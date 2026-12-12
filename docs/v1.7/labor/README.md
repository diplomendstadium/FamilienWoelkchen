# v1.7-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v1.7 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S6- und
[v1.5-Labor](../../v1.5/labor/README.md) (Testzone `zone-v15.sh`).

Die Abnahme ist auf Wunsch des Herausgebers schlank, aber ihr Ausgangsstand ist der
einer betroffenen Produktivinstanz: v1.6 mit Nextcloud 35.0.3, deren automatisches
Update auf 35.0.4 unter v1.6 scheitert. Weil der Installer immer die neueste
Nextcloud-Version im Rahmen wählt, begrenzt ein Laborpatch den v1.6-Testbuild auf
35.0.3 ([v1.6-nextcloud-35.0.3.patch](v1.6-nextcloud-35.0.3.patch), nur Installation;
der Updater bleibt unverändert). Für die Domain-Abkürzung legt
[labor-profil-v17.sh](labor-profil-v17.sh) in der Infrastruktur-VM die zweite,
DNSSEC-signierte Zone `kurz.test` an ([zone-kurz.sh](zone-kurz.sh)) und nimmt sie
mit Stubzone und DS ins Laborprofil auf; Pebble prüft gegen denselben Nameserver.

```sh
R=~/.cache/fw-labor/v17
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
# v1.6 mit Laborpatch, mit demselben Testschlüssel wie v1.7
git worktree add --detach /tmp/fw-v16 v1.6
git -C /tmp/fw-v16 apply "$PWD/docs/v1.7/labor/v1.6-nextcloud-35.0.3.patch"
cp -a .testkeys /tmp/fw-v16/
(cd /tmp/fw-v16 && docs/s1/labor/testbuild.sh v1.6 $R/freigabe-v1.6-nc3)
docs/s1/labor/testbuild.sh v1.7 $R/freigabe-v1.7
docs/v1.7/labor/abnahme.sh $R/freigabe-v1.6-nc3 $R/freigabe-v1.7
```

Für das Etherpad-Bündel braucht der Wirt Node.js 26 im `PATH` (offizielles Archiv
von nodejs.org, gegen `SHASUMS256.txt` geprüft). Die VMs brauchen Zugang zu
download.nextcloud.com und apps.nextcloud.com. Uhrzeiten und Fristen werden nicht
abgewartet (SPEC.md 22.4).

## Was das Skript prüft

| Schritt | Nachweis |
|---|---|
| Installation v1.6 | Laborpatch-Testbuild mit Etherpad, Nextcloud 35.0.3 |
| Befund nachgestellt | `familienwoelkchen update` unter v1.6: Nextcloud-Update zurückgenommen, Code 35.0.4 mit Rechten 0700 (für Nextcloud unlesbar) |
| Update im Terminal | v1.6 → v1.7; Installer repariert die Rechte des vorhandenen Codes; Fußleiste `v1.7` |
| Nextcloud-Update (18.3, T57) | 35.0.4, schon im Update-Lauf (Nextcloud-Schritt des alten Programms nach der Reparatur) oder sonst in einem zweiten Lauf mit v1.7: aktiv, Wartungsmodus aus, Notizen 6.1.2, `status.php` antwortet, Cron-Timer läuft, Code und Apps lesbar, keine offenen `NC_UPDATE_*`, Ergebnis in `status.updates` |
| Domain-Abkürzung (6.2, T56) | `kurz.test` mit `www` leitet mit Pebble-Zertifikat per 302 auf den 1x1-Trainer; AAAA ohne IPv6 und fehlender A-Eintrag erkannt, ohne Weiterleitung; nachträglich gesetzter Eintrag wird mit „Jetzt prüfen“ aktiv; entfernte Abkürzung leitet nicht mehr weiter; Name der Hauptdomain abgelehnt; eigene Namen unverändert |
| Werkzeuge (10.1) | alle Dateien byte-gleich mit dem Repository |
| Etherpad | Version 3.3.26, Startseite erreichbar |
| Betrieb | keine Ausfallmeldung, acht AppArmor-Profile erzwingend, Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen |

Kfz-Kosten (Hilfe, Glättung, Jahreslinien, Beschriftung, verfügbare rollierende
Jahreskosten) und Zählerstände (Spendenlink) sind in Chromium über einen lokalen
Webserver geprüft, die Verwaltungsseite „Domain-Abkürzung“ als gerenderte Seite;
`internal/sonstiges` prüft Prüfsummen und CSP-Hashes, `internal/verwaltung` die Seite
mit Eingaben, frischer Bestätigung und Rücksprung.

Ergebnis des Laufs: [abnahme-ergebnis.txt](abnahme-ergebnis.txt). Abnahme der veröffentlichten Dateien (SPEC.md 26.3, Teil 2): [abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
