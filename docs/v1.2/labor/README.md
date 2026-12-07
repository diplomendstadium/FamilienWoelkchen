# v1.2-Labor: Abnahme in lokalen VMs

Skripte für die reproduzierbaren Nachweise der Version v1.2 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3- und S6-Labor.

```sh
docs/s1/labor/testbuild.sh v1.2 ~/.cache/fw-labor/v12/freigabe-v1.2
REF=v1.0 docs/s1/labor/testbuild.sh v1.0 ~/.cache/fw-labor/v12/freigabe-v1.0
REF=v1.1 docs/s1/labor/testbuild.sh v1.1 ~/.cache/fw-labor/v12/freigabe-v1.1
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
R=~/.cache/fw-labor/v12
docs/v1.2/labor/abnahme.sh $R/freigabe-v1.2 $R/freigabe-v1.0 $R/freigabe-v1.1
```

`REF=TAG` baut den Testbuild aus dem Stand des Tags statt aus dem Arbeitsverzeichnis;
der v1.1-Testbuild hat wie die veröffentlichte v1.1 keinen Updatepfad. Der
v1.2-Testbuild nimmt den Pfad aus `release/release-policy.json` (ab v1.0), wie die
echte Freigabe.

`TEILE="1 2 3"` wählt Teile aus. Uhrzeiten werden nicht abgewartet (SPEC.md 22.4):
Vor 08:00 Uhr prüft der Warnweg, dass keine Mail hinausgeht, ab 08:00 Uhr die Mail
selbst; die Uhrzeitregel prüft `internal/mail/postfachwarnung_test.go`.

Nach jedem Update wartet das Skript, bevor es prüft: auf den Neustart, wenn
Debian-Updates einen verlangen (eine Minute nach dem Update), und darauf, dass
der Jobausführer der alten Version seine Warteschlange abgearbeitet hat. Ein
Selbsttest in diesen Sekunden liefe noch mit dem alten Code.

**Profile einfahren.** `BESCHWERDE=1 TEILE=1 docs/v1.2/labor/abnahme.sh …` lädt die
Profile im Beschwerdemodus (Laborprofil `apparmor_beschwerde`, nur in Testbuilds
wirksam) und listet am Ende jeden Zugriff, den ein erzwingendes Profil verweigert
hätte. Damit wurden die Regeln in `internal/install/apparmor.go` vervollständigt;
die Abnahme selbst läuft erzwingend und verlangt, dass nichts verweigert wird.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| 1 Installation | frische Installation v1.2; acht Profile `familienwoelkchen-*` erzwingend geladen; DNS-Filter, Maildienst, Monitor, Protokolldienst und VPN-Dienst laufen unter ihrem Profil, der Broker ohne; Selbsttest „AppArmor-Profile der Dienste“ in Ordnung; Hoster-Schutz wie v1.1 |
| 1 Werkzeuge (10.1) | jede Werkzeugdatei byte-genau gleich dem Repository; keine frühere Domain, kein Kontakt; Namen ohne Domainendung; Podcast-Abruf von außen 403 ohne Quelltext |
| 1 Anmeldung (7.1) | `anmelden.py` auf der Infrastruktur-VM: Anmeldeseiten von Admin, Mail und VPN ohne Namensfeld, hausmeister unsichtbar für Passwortmanager; falsches Passwort ohne Namen 401; Initialpasswort ohne Namen führt zum Erstwechsel, das neue Passwort wird gespeichert (Verwaltungen unter AppArmor) |
| 1 VPN | WireGuard-Gerät über die VPN-Verwaltung; aus seinem Netznamensraum holt der Podcast-Abruf eine Datei, der DNS-Filter antwortet |
| 1 Mail | Domain, Alias und Postfach über die Mailverwaltung; Postfach zu etwa 60 Prozent gefüllt; drei Minuten nach dem Start des Maildienstes ab 08:00 Uhr die Warnmail per LMTP, vorher keine |
| 1 Integrität und Neustart | Integritätsprüfung ohne Befund; nach `systemctl reboot` keine fehlgeschlagene Unit, alle Profile erzwingend, Dienste darunter, `SYSTEM_NEUSTART_UNERWARTET`; über den ganzen Teil keine AppArmor-Verweigerung |
| 2 v1.0 → v1.2 | v1.0 installiert; angebotene v1.1 ohne Updatepfad wird abgelehnt (`U1_FREIGABE_ABGELEHNT/pfad`, der Fehler der veröffentlichten v1.1); danach Update auf v1.2 in höchstens 20 Minuten (der Installer läuft dabei unter der Speichergrenze des v1.0-Jobausführers), Profile geladen, Integritätsprüfung ohne Befund, nichts verweigert |
| 3 v1.1 → v1.2 | v1.1 installiert, Update auf v1.2 mit denselben Prüfungen |

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte v1.2-Abnahme in einem Lauf |
| `anmelden.py` | Anmeldung ohne Namensfeld wie ein Browser (Cookies, CSRF, Origin) |
| `abnahme-ergebnis.txt` | Ausgabe des abschließenden Laufs |
