# v2.9-Labor: Umzug und Wiederherstellung

Skripte für den Nachweis der Version v2.9 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds (SPEC.md 5.7). Netz-VM und
Hilfsfunktionen wie im [v2.8-Labor](../../v2.8/labor/README.md).

```sh
R=~/.cache/fw-labor
UPDATE_FROM=v2.8 docs/s1/labor/testbuild.sh v2.9 $R/v29/freigabe-v2.9
docs/v2.9/labor/abnahme.sh $R/v28/freigabe-v2.8 $R/v29/freigabe-v2.9        # alles, oder einzelne Teile
```

`v29-alt` ist eine Kopie der VM mit allen Komponenten aus der v2.8-Abnahme. `nutzer.py`
spielt die Geräte der Nutzer: Es merkt sich deren Zugänge vor dem Umzug und benutzt danach
genau dieselben. `admin.py` bedient den Adminbereich wie ein Browser.

| Teil | Nachweis |
|---|---|
| a | Bestand auf v2.8: Nextcloud mit 2 GB, Mail, Pads, Lernspiele, XMPP, GPS, VPN |
| u | Update auf v2.9, Paketquellen von Debian selbst |
| r | Vollbackup aus v2.8 auf v2.9 eingespielt |
| m | Umzugsbackup: Abbruch und Stromausfall im Download, Neustart, Startversuche, Update gesperrt, „Umzug abbrechen“ |
| n | Neue VM mit 5 GB für Nextcloud, ein Befehl, danach alle Geräte ohne Änderung |
| k | Voller Speicher, fehlende Komponente, abgeschnittenes Archiv |
| b | Selbsttest, Integritätsprüfung, AppArmor |

`torfreigabe-gross.sh VM [MB]` prüft danach eine große Tor-Freigabe in Chromium: erste
Anmeldung unter tor., Upload mit Verschlüsselung, Onion-Seite, Entschlüsselung. Das Tor-Netz
bleibt außen vor, der Onion-Socket kommt über SSH.

## Was das Labor gefunden hat

Diese Fehler zeigten sich erst in den VMs und sind in v2.9 behoben:

- Nach einem Stromausfall im Download blieb der Server angehalten: Der Vermerk der Sperre lag
  noch nicht auf der Platte (Teil m).
- Beim ersten Passwort eines Verwaltungsbereichs beendete der Kernel den Dienst, weil zwei
  Argon2-Berechnungen gleichzeitig Speicher belegten (`torfreigabe-gross.sh`).
- Der Selbsttest direkt nach dem Einspielen meldete Etherpad als Problem, während es noch
  startete (Teil b).
- Endete `schluessel.txt` ohne Zeilenumbruch, wie viele Editoren sie speichern, klebte der
  Schlüssel am Archiv, und `restore` lehnte ab.

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt).
