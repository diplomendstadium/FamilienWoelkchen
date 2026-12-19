# v2.0-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v2.0 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S5-, S6- und
v1.7-Labor.

Neu für v2.0:

- [xmpp-labor.py](xmpp-labor.py) ist die XMPP-Gegenstelle in der Infrastruktur-VM
  (python3-slixmpp aus Debian). Sie meldet sich an (STARTTLS auf 5222, direktes TLS
  auf 5223, Zertifikat gegen die Labor-CA), sendet und empfängt Nachrichten, liest
  Kontaktlisten, legt Gruppenchats an und fordert Upload-Plätze an.
- [torfreigabe](torfreigabe/main.go) legt eine Tor-Freigabe so an wie der Browser
  der Verwaltung: tar mit PAX-Kopf, age mit scrypt-Passphrase, Teile zu 8 MiB über
  den API-Socket der Ablage, als `fw-tordateien`. Es entschlüsselt die über Tor
  geladene Datei zur Probe. Die Verwaltung selbst verlangt eine Anmeldung mit zweitem
  Faktor; ihre Seiten sind mit Unit-Tests und als Vorschau im Browser geprüft.
- [zone-v20.sh](zone-v20.sh) setzt die Laborzone mit `lernen.`, `tor.`, `xmpp.` und
  `gruppen.xmpp.` nach Bedarf.

Die Infrastruktur-VM ruft die Onion-Adressen über ein echtes Tor (Paket `tor` aus
Debian) ab; die VMs brauchen dafür Zugang ins Internet, ebenso zu
packages.prosody.im, download.nextcloud.com und apps.nextcloud.com.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
PATH=$R/node/node-v26.15.0-linux-x64/bin:$PATH docs/s1/labor/testbuild.sh v2.0 $R/v20/freigabe-v2.0
go build -o $R/v20/torfreigabe ./docs/v2.0/labor/torfreigabe
# v1.10 aus dem v1.10-Labor (derselbe Testschlüssel)
docs/v2.0/labor/abnahme.sh $R/v110/freigabe-v1.10 $R/v20/freigabe-v2.0 a
docs/v2.0/labor/abnahme.sh $R/v110/freigabe-v1.10 $R/v20/freigabe-v2.0 b
```

Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4): Ablauf von Blöcken,
Uploads und Offline-Nachrichten, die Tagesmeldung der PIN, die Sperre nach 100
Fehlversuchen und der tägliche Auftrag ab 04:30 Uhr sind mit Unit-Tests und
eingestellter Uhr geprüft (`internal/xmpp`). Das Labor löst den täglichen Auftrag
`xmpp-pruefen` direkt aus. Das Zählmodul schreibt alle fünf Minuten; die Statistik
prüft das Skript erst am Ende von Teil A, wenn diese Zeit ohnehin vergangen ist.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Installation | v2.0 frisch mit `--komponenten etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp`, Exitcode 0 |
| A: Blöcke 2–4 | `pad.` mit „Über dieses Etherpad“ und Hauptversion; Speicherspitze des DNS-Filters beim Listenaufbau unter 90 % der Grenze; ausgehender Verkehr je Monat |
| A: XMPP-Grundlagen (10.7) | Prosody 13 aus der Prosody-Quelle, eigene Unit, `prosody.service` maskiert; 5222/5223/5269 offen, 5280 und 5347 zu; 5280 lokal nur für Caddy; 5223 mit gültigem Zertifikat; öffentliche Seite mit CSP; Startseite verweist auf `xmpp.` |
| A: Konten und Nachrichten | Konten im Adminbereich, ähnlicher Name abgelehnt; Anmeldung über 5222 und 5223, falsches Passwort abgelehnt; Nachricht an ein abgemeldetes Konto zugestellt |
| A: Blöcke und Gruppen | Block mit drei Konten, gegenseitige Kontakte mit beidseitiger Freigabe; Gruppenchat nur für Mitglieder, nicht gelistet; Verlauf aus dem Arbeitsspeicher für Mitglieder, Nichtmitglied abgewiesen |
| A: Uploads | Upload über `https://xmpp.…/file_share/` und Abruf mit gleichem Inhalt; über 20 MB abgelehnt |
| A: PIN-Seite | Formular nur mit PIN; Konto mit eigenem Namen und Passwort; fremder Origin abgewiesen; nach drei falschen PINs ist die Quelle gesperrt; Adminbereich zeigt Herkunft und Fehlversuche |
| A: Föderation | Aus: 5269 zu, Prosody ohne s2s, Anmeldung geht weiter; wieder an: 5269 offen; beides ohne SSH-Bestätigung |
| A: Tor-Freigaben (10.6) | Freigabe mit Grenze 1; Onion-Seite über Tor ohne Domain, Server- und Datumskopf; Download entschlüsselbar (Name und Typ im Chiffrat); danach endet die Freigabe und die Onion-Adresse verschwindet |
| A: Statistik und Löschen | Tagesstatistik mit Nachrichten 1:1 und in Gruppen, aktiven Konten, Konten, Uploads und Belegung; gelöschtes Konto ohne Anmeldung und ohne Upload; gelöschter Block ohne Konten |
| B: Update | v1.10 mit Pad; Update auf v2.0 ohne SSH-Bestätigung; leeres Set der Komponentenports, 5222 zu; Tor-Freigaben eingeschaltet; XMPP ohne DNS-Eintrag aus mit Grund und `XMPP_UPDATE_AUS`; Pad und Zähler erhalten |
| B: Wahl im Adminbereich | Nach dem DNS-Eintrag `xmpp-anwahl` ohne SSH-Bestätigung, Ports offen, Konto anlegen und anmelden; Abwahl löscht alles; erneute Wahl beginnt leer |
| Betrieb | 14 AppArmor-Profile erzwingend; Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt).
