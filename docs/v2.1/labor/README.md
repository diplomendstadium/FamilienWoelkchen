# v2.1-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v2.1 (PROZESS.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S2-, S3-, S6-, v1.7-
und v2.0-Labor.

v2.1 ändert Komponentenwahl, Speicherbereiche und Größengrenzen. Deshalb enthält
die Abnahme die festen Grenzfälle aus PROZESS.md 22.3: eine Grenzinstallation auf
25 GB mit allen Komponenten und der größten Nextcloud, einen Messlauf mit 2 GB RAM,
die größte zulässige Tor-Freigabe und einen gedrosselten Upload.

Neu für v2.1:

- [torfreigabe](torfreigabe/main.go) ist das Laborwerkzeug aus v2.0, ergänzt um
  `chiffrat` (schreibt das Chiffrat wie der Browser in eine Datei) und `groesse`
  (fragt die Ablage, ob eine Datei dieser Größe angenommen wird).
- [tor-http.py](tor-http.py) richtet den Zugang unter `tor.` ein (Erstwechsel,
  TOTP über oathtool) und lädt ein Chiffrat wie `tordateien.js` in Teilen zu
  8 MiB über Caddy und die Verwaltung hoch, auf Wunsch gedrosselt
  (125 000 Byte/s ≈ 1 Mbit/s). Es nutzt den Browser aus
  [verwaltung-pruefen.py](../../s2/labor/verwaltung-pruefen.py).

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
PATH=$R/node/node-v26.15.1-linux-x64/bin:$PATH docs/s1/labor/testbuild.sh v2.1 $R/v21/freigabe-v2.1
# v2.0 aus dem v2.0-Labor (derselbe Testschlüssel)
docs/v2.1/labor/abnahme.sh $R/v20/freigabe-v2.0 $R/v21/freigabe-v2.1 a
docs/v2.1/labor/abnahme.sh $R/v20/freigabe-v2.0 $R/v21/freigabe-v2.1 b
docs/v2.1/labor/abnahme.sh $R/v20/freigabe-v2.0 $R/v21/freigabe-v2.1 c
```

Uhrzeiten und Fristen werden nicht abgewartet (PROZESS.md 22.4): Die Grenze von
fünf neuen Postfachzugängen in 24 Stunden, die Pause von 60 bis 240 Minuten
zwischen Geschwindigkeitsmessungen, die Stunde ohne Fortschritt bei unfertigen
Uploads und die Frist von 10 Minuten je Teil sind mit Unit-Tests und eingestellter
Uhr geprüft. Das Labor prüft, dass die Wege im echten System angeschlossen sind.
Warnmails gehen erst ab 08:00 Uhr hinaus; das Labor prüft bei F-05 die Ereignisse,
die Warnmail ist mit Unit-Tests abgedeckt.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Grenzinstallation | 25 GB, 4 GB RAM; zu große Nextcloud abgelehnt mit größter möglicher Größe, ohne Änderung; dann alle Komponenten mit dieser Größe, Exitcode 0; 4 GiB Reserve frei; Speicherbereiche je 500 MB; kein „Plattenplan unterschritten“ |
| A: Nextcloud ohne Netz (F-12) | PHP-FPM und Hintergrundjobs nur `AF_UNIX` und `IPAddressDeny=any`; zweiter Faktor für alle Pflicht (WebDAV mit Kontopasswort 401); `status.php`, Anmeldeseite, Upload und Download über WebDAV mit App-Passwort, Hintergrundjob erfolgreich, Notizen aktiv |
| A: Proxy-Schlüssel (F-11) | über ein VPN-Testgerät: direkter Aufruf zeigt die Adresse mit 64-stelligem Schlüssel; `Origin: null` ohne oder mit falschem Schlüssel 403, mit richtigem 200; fremde Seite 403; Schlüsseldatei root 0600 |
| A: Firewall-Sets (F-10) | Laden der Firewall durch den Installer (Föderation aus): Peers sofort wieder im Set; Set von Hand geleert und Neustart von nftables: Minutenprüfung schreibt binnen zwei Minuten neu, Gerät kommt wieder durch |
| A: größte Tor-Freigabe (F-03) | genannte Grenze zwischen 400 und 500 MB (ext4 braucht auf 500 MB etwa 40 MB); genau diese Größe angenommen, 5 MB mehr abgelehnt; Freigabe knapp unter der Grenze angelegt und aktiv |
| A: gedrosselter Upload (F-04) | 12 MB über Caddy und Verwaltung mit 1 Mbit/s: der erste Teil braucht über eine Minute (alte Frist: 30 s) und kommt an, Freigabe aktiv |
| B: 2 GB RAM ohne Nextcloud | Installation ohne Nextcloud, Exitcode 0; MariaDB, Valkey, PHP-FPM maskiert, kein `cloud.`, kein Startseitenlink; Speicherspitzen aller Dienste, kein Abbruch wegen Speichermangel |
| B: Paketupdate | Neuinstallation von `mariadb-server`, `valkey-server`, `php8.4-fpm` läuft durch, Dienste bleiben maskiert und aus |
| B: Wahl trotz knappem Platz | Platte gefüllt bis zwischen harte Grenze und Plan: normale Wahl scheitert, Wahl trotz Warnung gelingt, „Plattenplan unterschritten“ offen; nach dem Freiräumen von selbst behoben |
| B: Nextcloud nachträglich | Wahl mit 5 GB, läuft, `cloud.` ausgeliefert, Hausmeister über `account-reset nextcloud-hausmeister`; Abwahl maskiert die Dienste und löscht den Speicherbereich |
| C: Update auf 25 GB | v2.0 mit allen Komponenten auf 25 GB; Update auf v2.1 ohne SSH-Bestätigung; Speicherbereiche auf 500 MB verkleinert, Inhalt erhalten; Nextcloud bleibt |
| C: Postfachzugänge (F-05) | fünf neue Zugänge gemeldet (`MAIL_ZUGANG_NEU`), der sechste abgelehnt (`MAIL_ZUGANG_GRENZE`) |
| Betrieb | 14 AppArmor-Profile erzwingend; Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |
