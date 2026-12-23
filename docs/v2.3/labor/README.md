# v2.3-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v2.3 (PROZESS.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, v1.7- und
v2.0-Labor.

v2.3 ändert nur XMPP: Löschung inaktiver Konten mit gesperrten Namen und das
Prosody-Modul `mod_fw_geraete` für alte OMEMO-Geräte. Nichts davon hängt von der
Architektur ab; die Abnahme läuft deshalb nur auf amd64 (KVM) und installiert nur
XMPP als wählbare Komponente.

`omemo-labor.py` spielt in der Infrastruktur-VM die Teile einer OMEMO-App, die der
Server sieht: Geräteliste und Schlüsselbündel im PEP des Kontos (alte Fassung
`eu.siacs.conversations.axolotl` und OMEMO 2) und Nachrichten mit
`<encrypted><header sid=…>`. Die Schlüssel sind Platzhalter; verschlüsselt wird
nichts, weil der Server Inhalte nie sieht.

Fristen werden nicht abgewartet: Das Skript setzt die Tage der Geräte im Speicher
`fw_geraete` und die letzte Aktivität der Konten (`account_activity`) in Prosodys
Datenbank sowie den Zeitpunkt der Vorwarnung im Register zurück und startet dann
den Auftrag `xmpp-pruefen` direkt.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
export PATH=$R/node/node-v26.15.1-linux-x64/bin:$PATH
docs/s1/labor/testbuild.sh v2.3 $R/v23/freigabe-v2.3
UPDATE_FROM=v2.3 docs/s1/labor/testbuild.sh v2.4 $R/v23/freigabe-v2.4
# v2.2 aus dem v2.2-Labor (derselbe Testschlüssel)
docs/v2.3/labor/abnahme.sh $R/v22/freigabe-v2.2 $R/v23/freigabe-v2.3 $R/v23/freigabe-v2.4
```

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| v2.2 | Installation mit XMPP; vier Konten aus dem Adminbereich; Geräte und Bündel beider OMEMO-Fassungen veröffentlicht und für Kontakte lesbar |
| Update v2.2 → v2.3 | Modul installiert, in `modules_enabled`, `fw_geraete_tage = 28`, Prüfwert der Module in der Konfiguration; Selbsttest, Integritätsprüfung, AppArmor |
| Alte OMEMO-Geräte | erstes Aufräumen: vorhandene Geräte zählen ab heute, nichts entfällt; nach 30 Tagen entfallen Geräte und Bündel nicht verbundener Geräte in beiden Fassungen, Geräte einer verbundenen Ressource bleiben; ein entferntes Gerät trägt sich wieder ein; eine verschlüsselte Nachricht hält ihr Gerät aktiv; `diagnose xmpp` ohne Meldungen des Moduls |
| Inaktive Konten | Vorwarnung (`XMPP_KONTEN_INAKTIV` mit Zahl) genau einmal, Löschtag in 14 Tagen in der Kontenliste, Schalter „behalten“ ohne Termin; nach der Frist gelöscht (`XMPP_KONTEN_GELOESCHT`), verbundenes und behaltenes Konto bleiben; Name gesperrt auch in anderer Schreibweise; gelöschtes Konto meldet sich nicht mehr an; Abmeldung setzt die Frist neu, danach ist die Vorwarnung behoben; Schalter wieder aus |
| Update v2.3 → v2.4 | kurz vorher eine SMTP-Verbindung, sodass ein `smtpd`-Kindprozess Port 25 hält (Laborbefund: daran scheiterten Update und Rücknahme); Update gelingt ohne Meldung „Dienst nach dem Update nicht funktionsfähig“; Aufräumen läuft, Anmeldung gelingt |

Fristen der Konten: Abmeldungen zählen als Aktivität. Bevor das Skript die letzte
Aktivität zurücksetzt, wartet es deshalb, bis keine Sitzung der Laborclients mehr
offen ist; sonst überschriebe eine späte Abmeldung den Wert (erster Lauf).
