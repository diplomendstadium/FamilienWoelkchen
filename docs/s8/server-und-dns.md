# S8 – Testserver, Domains und DNS bei Netcup: Anleitung für den Herausgeber

Stand: 4. Dezember 2026. Gehört zu SPEC.md 22.3: Alle Ressourcen legst du selbst an
und bedienst sie selbst; ich erhalte keine Tokens, Passwörter oder Kontozugänge.
Platzhalter in GROSSBUCHSTABEN ersetzt du durch deine Werte (Abschnitt 1).

**Zeitplan in Kürze**

| Wann | Was | Warum jetzt |
|---|---|---|
| **sofort** | Schritt 2: Port-25-Freigabe bei Hetzner beantragen (oder Bedingungen prüfen) | Hetzner gibt Port 25 erst frei, wenn das Konto einen Monat alt ist und die erste Rechnung bezahlt ist. Das ist die längste Vorlaufzeit. |
| **sofort** | Schritt 3: Posteo-Testpostfach anlegen | Gegenstelle für alle Zustelltests (Referenz nach SPEC.md 22.3) |
| **sofort** | Schritt 4: TTL der Testdomains senken, Altlasten aus den Zonen entfernen | Spätere Korrekturen wirken dann in Minuten statt in einem Tag |
| wenn ich melde „S8-Testbuild bereit“ | Schritte 5 bis 7: VMs anlegen, DNS Phase 1 setzen, Testbuild installieren | Die Mail-Grundlage entsteht zuerst im lokalen Labor; Cloud-VMs braucht es erst für die Abnahme mit echten Gegenstellen |
| nach der Installation | Schritt 8: DNS Phase 2 (Mail-Einträge mit den Werten aus der Mailoberfläche) | DKIM-Schlüssel und Nachweis-TXT erzeugt erst der installierte Server |
| zur Abnahme | Schritt 9: Aktionen im Posteo-Postfach und in Thunderbird | Liste der Testmails folgt mit dem Abnahmeskript |

VMs vorab anzulegen schadet nicht, kostet aber ab dem ersten Tag.

---

## 1. Ressourcen und Werte

| Nr. | Ressource | Zweck | Empfehlung |
|---|---|---|---|
| R1 | Hetzner-Cloud-VM, Debian 13, 2 vCPU, 4 GB RAM, 40 GB, Standort Deutschland, IPv4 und IPv6 | Referenzplattform (SPEC.md E01, 20.2) | kleinster Typ mit diesen Werten; Namen ändern sich, siehe Schritt 5 |
| R2 | zweite VM bei einem anderen Anbieter, Debian 13, ab 2 GB RAM, vollwertige KVM-VM | anbieterunabhängige Vorprüfung, zweiter Port-25-/PTR-Weg | **Netcup VPS** (du hast dort schon ein Konto); möglichst monatlich kündbar |
| R3 | Testdomain `TESTDOMAIN` bei Netcup | Hauptdomain von R1 | eine Domain **ohne** genutzte Postfächer und ohne Webseite |
| R4 | zweite Domain `ZWEITDOMAIN` bei Netcup | weitere Maildomain auf R1 (Domainnachweis, Autoconfig, gemischte Empfänger) | ebenfalls ohne genutzte Postfächer |
| R5 | Subdomain `n2.TESTDOMAIN` | Hauptdomain von R2 | kein drittes Domainpaket nötig; der Installer akzeptiert Subdomains als Hauptdomain |
| R6 | Port-25-Freigabe bei Hetzner (und Prüfung bei Netcup) | Mailversand und -empfang | Schritt 2 |
| R7 | Posteo-Postfach `POSTEO-ADRESSE` | externe Gegenstelle | eigenes Testpostfach, nicht dein privates |
| R8 | Thunderbird ESR auf deinem Rechner | Nachweis der automatischen Einrichtung (SPEC.md 15.2) | aktuelle ESR von thunderbird.net |
| R9 | eigener SSH-Schlüssel nur für die Testserver | Administration der VMs | Schritt 1 |

**Wichtig:** Die Testdomains dürfen keine Mail empfangen, die du brauchst. Die Tests
ändern MX-Einträge, und abgelehnte oder verworfene Testmails sind gewollt.

Lege die Werte einmal auf deinem Rechner fest. Die folgenden Befehle verwenden sie.
Kopiere den Block, ersetze die Beispielwerte und füge ihn in jedes neue Terminal ein:

```bash
export TESTDOMAIN="beispiel-test.de"        # R3
export ZWEITDOMAIN="beispiel-zwei.de"       # R4
export N2DOMAIN="n2.$TESTDOMAIN"            # R5
export POSTEO="testpostfach@posteo.de"      # R7
```

## 2. Sofort: Port 25 bei Hetzner

Hetzner sperrt in der Cloud ausgehend die Ports 25 und 465 für alle neuen Server.
Nach eigener Aussage kannst du eine Freigabe beantragen, sobald das Konto **einen Monat
alt ist und die erste Rechnung bezahlt** ist; entschieden wird im Einzelfall. Die
Freigabe gilt erfahrungsgemäß für das Konto, nicht für einen einzelnen Server.

1. In der Hetzner Console (<https://console.hetzner.com>) prüfen, seit wann das Konto
   besteht und ob eine Rechnung bezahlt ist. Hat dein Konto bereits eine Freigabe
   (dein Referenzserver hat eine, SPEC.md 2.2), ist nichts zu tun – weiter mit Schritt 3.
2. Ist das Konto neu: jetzt ein kleines Projekt anlegen und Schritt 5 schon ausführen,
   damit die Monatsfrist und die erste Rechnung beginnen.
3. Sobald die Bedingungen erfüllt sind: Console → oben rechts Konto-Menü →
   **Limits** → **Limit-Erhöhung beantragen** → Art „Ports 25/465 freischalten“ (oder als
   Support-Anfrage). Textvorschlag:

   > Ich betreibe zu Testzwecken einen eigenen kleinen Mailserver (Postfix/Dovecot)
   > für eine Familieninstallation mit etwa drei Domains und unter zehn Mails am Tag.
   > SPF, DKIM, DMARC und Reverse-DNS werden gesetzt; es gibt keine Massenmails und
   > keinen offenen Relay. Bitte schalten Sie ausgehend Port 25 für mein Projekt frei.
   > Server: fw-test-1, IPv4 IPV4-VON-R1.

4. Die Antwort kommt per Mail. Gib mir nur „Port 25 frei: ja/nein“ zurück.

**Netcup:** Eine Standardsperre ist dort nicht dokumentiert. Ob Port 25 ausgehend geht,
prüft Schritt 6.4 auf der VM; bei einer Sperre über den Netcup-Support freischalten
lassen. In der Netcup-Firewall im SCP (bei VPS ab Generation 12) darf keine eigene
Regel Port 25 sperren.

## 3. Sofort: Posteo-Testpostfach

1. Auf <https://posteo.de> ein Postfach anlegen (1 € im Monat). Ein eigener Name wie
   `fw-test-…@posteo.de` macht spätere Verwechslungen unmöglich.
2. In den Posteo-Einstellungen nichts weiter ändern; insbesondere keine Weiterleitung.
3. Mir nur die Adresse nennen, nie das Passwort.

## 4. Sofort: Testdomains bei Netcup vorbereiten

Die DNS-Zonen bearbeitest du im **Customer Control Panel (CCP)**:
<https://www.customercontrolpanel.de> → **Domains** → Lupe neben der Domain →
Reiter **DNS**. Im Feld **Host** steht `@` für die Domain selbst, sonst nur der vordere
Teil (`www`, `mail`, `n2` …). Nach jeder Änderung unten **DNS Records speichern**.

Für **TESTDOMAIN** und **ZWEITDOMAIN** jeweils:

1. **TTL senken.** Oben in den Zoneneinstellungen die TTL auf `300` setzen und speichern.
   Erst nach Ablauf der alten TTL (Standard bei Netcup oft 86400 s = 1 Tag) wirken
   spätere Änderungen schnell.
2. **Vorgabe-Einträge entfernen**, die Netcup beim Domainkauf anlegt und die sonst
   falsche Ziele liefern:
   - `@`, `www` und `*` vom Typ **A** und **AAAA** (zeigen auf Netcup-Parkseiten),
   - `@` vom Typ **MX** (zeigt auf Netcup-Mailserver),
   - TXT bei `@` mit `v=spf1 …` (Netcup-Mailserver).

   Der Platzhalter `*` ist besonders tückisch: Er beantwortet jeden Namen, den du nicht
   ausdrücklich anlegst, etwa `pad.`, mit einer fremden Adresse. Die Vorprüfung bricht
   dann mit „fremdes A-Ziel“ ab (SPEC.md 9.2).
3. **DNSSEC:** Reiter **DNSSEC** → „DNSSEC Status“ aktivieren, falls noch aus. Nicht
   zwingend, aber empfohlen; ohne DNSSEC gibt es für eingehende Mails kein DANE.
4. **CAA** bei `@` anlegen (gilt auch für alle Subdomains):

   | Host | Typ | Ziel |
   |---|---|---|
   | `@` | CAA | `0 issue "letsencrypt.org"` |

   Falls das CCP CAA in drei Felder aufteilt: Flag `0`, Tag `issue`,
   Wert `letsencrypt.org`.

Prüfen von deinem Rechner (`dig` steckt unter Debian/Ubuntu im Paket
`bind9-dnsutils`, unter macOS ist es vorinstalliert):

```bash
dig +short SOA "$TESTDOMAIN" @1.1.1.1
```

```bash
dig +short "*.$TESTDOMAIN" A @1.1.1.1; dig +short "$TESTDOMAIN" MX @1.1.1.1; dig +short "$TESTDOMAIN" CAA @1.1.1.1
```

Erwartet: SOA vorhanden, keine Ausgabe für `*` und MX, CAA mit `letsencrypt.org`.
Dasselbe mit `$ZWEITDOMAIN` (ohne CAA-Pflicht; schadet aber nicht).

## 5. VM R1 bei Hetzner anlegen

### 5.1 SSH-Schlüssel nur für die Testserver (auf deinem Rechner)

```bash
ssh-keygen -t ed25519 -f ~/.ssh/fw-test -C fw-test
```

```bash
cat ~/.ssh/fw-test.pub
```

### 5.2 Server in der Console

1. <https://console.hetzner.com> → Projekt (z. B. „FamilienWölkchen-Test“) →
   **Server hinzufügen**.
2. **Standort:** Nürnberg oder Falkenstein (Deutschland).
3. **Image:** Debian 13.
4. **Typ:** Shared vCPU, x86 (**nicht** Arm), kleinster Typ mit 2 vCPU, 4 GB RAM und
   mindestens 40 GB Platte.
5. **Netzwerk:** öffentliche IPv4 **und** IPv6 angehakt.
6. **SSH-Schlüssel:** Inhalt von `~/.ssh/fw-test.pub` einfügen, Name `fw-test`.
7. **Firewalls, Volumes, Backups, Cloud-Config:** nichts. FamilienWölkchen richtet
   die Firewall selbst ein; eine Hetzner-Firewall wäre eine zweite Fehlerquelle.
8. **Name:** `fw-test-1` → **Kostenpflichtig erstellen**.
9. Notiere IPv4 und IPv6 aus der Serverübersicht (IPv6 erscheint als `/64`-Netz; die
   Adresse des Servers ist darin die mit `::1` am Ende).

Alternativ mit der Kommandozeile `hcloud` (braucht ein API-Token, das du in der Console
unter Projekt → Sicherheit → API-Tokens erzeugst und nur selbst verwendest):

```bash
hcloud context create fw-test
```

```bash
hcloud ssh-key create --name fw-test --public-key-from-file ~/.ssh/fw-test.pub
```

```bash
hcloud server-type list
```

```bash
hcloud server create --name fw-test-1 --image debian-13 --location nbg1 --ssh-key fw-test --type TYP-AUS-DER-LISTE
```

### 5.3 Reverse-DNS (PTR) setzen

Console → Server `fw-test-1` → Reiter **Netzwerk** → bei der IPv4 das Menü **…** →
**Reverse DNS bearbeiten** → `mail.TESTDOMAIN`. Dasselbe bei der IPv6 für die Adresse
`IPV6-PRÄFIX::1`. Mit `hcloud`:

```bash
hcloud server set-rdns fw-test-1 --ip IPV4-VON-R1 --hostname "mail.$TESTDOMAIN"
```

```bash
hcloud server set-rdns fw-test-1 --ip IPV6-VON-R1 --hostname "mail.$TESTDOMAIN"
```

Fehlt PTR oder passt er nicht, warnt die Installation nur (SPEC.md 9.2); für die
Abnahme muss er stimmen.

### 5.4 Erste Anmeldung und Port-25-Probe

```bash
ssh -i ~/.ssh/fw-test root@IPV4-VON-R1
```

Auf der VM einmal das System aktualisieren und neu starten:

```bash
apt-get update && apt-get -y full-upgrade && reboot
```

Dann **auf deinem Rechner** die ausgehende Probe starten. Sie ermittelt die Mailserver
von Posteo, GMX und mailbox.org über DNS und baut von der VM aus nur die Verbindung auf
Port 25 auf, liest die Begrüßung und sendet `QUIT` – keine Mail:

```bash
MXS=$(for d in posteo.de gmx.net mailbox.org; do dig +short MX "$d" @1.1.1.1 | sort -n | head -1 | cut -d' ' -f2; done); ssh -i ~/.ssh/fw-test root@IPV4-VON-R1 "for mx in $(echo $MXS); do echo \"== \$mx\"; timeout 10 bash -c \"exec 3<>/dev/tcp/\$mx/25 && head -n1 <&3 && printf 'QUIT\r\n' >&3\" || echo 'keine Verbindung'; done"
```

Erwartet bei freigegebenem Port 25: je Ziel eine Zeile, die mit `220` beginnt. Steht bei
allen drei „keine Verbindung“, sperrt der Anbieter den Port. Die Probe prüft nur die
IP-Familie, die die VM zuerst wählt; die Installation prüft später IPv4 und IPv6 getrennt.
Schicke mir die Ausgabe.

## 6. VM R2 bei Netcup anlegen

1. VPS bestellen (Debian 13 ist im SCP als Image wählbar; x86, ab 2 GB RAM). Auf die
   Vertragslaufzeit achten.
2. **Server Control Panel (SCP):** <https://www.servercontrolpanel.de> → Server →
   **Medien** → **Images** → Debian 13 (minimal) → bei „SSH-Key“ den Inhalt von
   `~/.ssh/fw-test.pub` einfügen → installieren. Hostname `fw-test-2`.
3. **IP-Adressen:** SCP → Server → **Netzwerk**. Notiere die IPv4 und das IPv6-Netz.
   Welche IPv6 der Server tatsächlich nutzt, zeigt nach der Anmeldung:

   ```bash
   ip -6 addr show scope global
   ```

4. **Reverse-DNS:** SCP → Server → **Netzwerk** → beim rDNS-Eintrag der IPv4 (Stift)
   `mail.n2.TESTDOMAIN` eintragen; für die IPv6-Adresse aus Punkt 3 ebenso. Weicht die
   Oberfläche ab, schreib mir kurz, was du siehst.
5. **Anmeldung, Update und Port-25-Probe** genau wie in 5.4, mit `IPV4-VON-R2`.

## 7. DNS Phase 1 (vor der Installation)

Ein Eintrag je Zeile im CCP. Für jede VM brauchen die Namen genau eine A-Adresse und
mit IPv6 genau eine AAAA-Adresse; zusätzliche fremde Ziele führen zum Abbruch.

### 7.1 Zone TESTDOMAIN – für R1

| Host | Typ | Ziel |
|---|---|---|
| `@` | A | `IPV4-VON-R1` |
| `www` | A | `IPV4-VON-R1` |
| `cloud` | A | `IPV4-VON-R1` |
| `mail` | A | `IPV4-VON-R1` |
| `vpn` | A | `IPV4-VON-R1` |
| `admin` | A | `IPV4-VON-R1` |
| `pad` | A | `IPV4-VON-R1` |
| `@` | AAAA | `IPV6-VON-R1` |
| `www` | AAAA | `IPV6-VON-R1` |
| `cloud` | AAAA | `IPV6-VON-R1` |
| `mail` | AAAA | `IPV6-VON-R1` |
| `vpn` | AAAA | `IPV6-VON-R1` |
| `admin` | AAAA | `IPV6-VON-R1` |
| `pad` | AAAA | `IPV6-VON-R1` |
| `v6check` | AAAA | `IPV6-VON-R1` (**nur** AAAA, kein A) |

### 7.2 Zone TESTDOMAIN – für R2 (Hauptdomain `n2.TESTDOMAIN`)

| Host | Typ | Ziel |
|---|---|---|
| `n2` | A | `IPV4-VON-R2` |
| `www.n2` | A | `IPV4-VON-R2` |
| `cloud.n2` | A | `IPV4-VON-R2` |
| `mail.n2` | A | `IPV4-VON-R2` |
| `vpn.n2` | A | `IPV4-VON-R2` |
| `admin.n2` | A | `IPV4-VON-R2` |
| `pad.n2` | A | `IPV4-VON-R2` |

R2 testen wir zunächst **ohne IPv6**: dann darf für diese Namen **kein** AAAA existieren
(SPEC.md 6). Damit ist auch dieser Zweig auf echter Hardware abgedeckt.

### 7.3 Prüfen

```bash
for n in "" www. cloud. mail. vpn. admin. pad.; do printf '%-28s A=%s AAAA=%s\n' "$n$TESTDOMAIN" "$(dig +short "$n$TESTDOMAIN" A @1.1.1.1 | paste -sd,)" "$(dig +short "$n$TESTDOMAIN" AAAA @1.1.1.1 | paste -sd,)"; done; dig +short "v6check.$TESTDOMAIN" A @1.1.1.1; dig +short "v6check.$TESTDOMAIN" AAAA @1.1.1.1
```

```bash
for n in "" www. cloud. mail. vpn. admin. pad.; do printf '%-30s A=%s AAAA=%s\n' "$n$N2DOMAIN" "$(dig +short "$n$N2DOMAIN" A @1.1.1.1 | paste -sd,)" "$(dig +short "$n$N2DOMAIN" AAAA @1.1.1.1 | paste -sd,)"; done
```

```bash
dig +short -x IPV4-VON-R1 @1.1.1.1; dig +short -x IPV6-VON-R1 @1.1.1.1; dig +short -x IPV4-VON-R2 @1.1.1.1
```

Erwartet: überall genau die eigene Adresse, bei `v6check` kein A, bei `n2` kein AAAA,
PTR jeweils `mail.TESTDOMAIN.` bzw. `mail.n2.TESTDOMAIN.`. Schicke mir die Ausgabe.

**Installation des Testbuilds:** Die Befehle (Übertragen der Testfreigabe, Prüfung des
Startskripts mit dem Testschlüssel, `install`) liefere ich mit dem S8-Testbuild. Testbuilds
werden nie veröffentlicht (SPEC.md 5.7).

## 8. DNS Phase 2 (Mail, nach der Installation)

Die **verbindlichen Sollwerte** zeigt die Mailoberfläche unter `https://mail.TESTDOMAIN`
je Domain mit Prüfstatus an (SPEC.md 15.1); dort kopierst du sie heraus. Damit du weißt,
was kommt, hier Form und Bedeutung:

### 8.1 Hauptdomain TESTDOMAIN

| Host | Typ | Ziel | Bedeutung |
|---|---|---|---|
| `@` | MX | Priorität `10`, Ziel `mail.TESTDOMAIN` | Mails an `…@TESTDOMAIN` gehen an deinen Server |
| `@` | TXT | `v=spf1 a:mail.TESTDOMAIN -all` | nur dein Server darf für die Domain senden |
| `SELEKTOR._domainkey` | TXT | `v=DKIM1; k=rsa; p=…` (aus der Mailoberfläche) | öffentlicher Schlüssel für die Signaturprüfung |
| `_dmarc` | TXT | `v=DMARC1; p=reject; adkim=s; aspf=s` (aus der Mailoberfläche) | Empfänger lehnen Mails ab, die SPF und DKIM nicht bestehen |

Den DKIM-Wert als **einen** Text einfügen. Er ist länger als 255 Zeichen; prüfe nach dem
Speichern mit `dig`, dass er vollständig ankommt (Abschnitt 8.4), und melde mir, falls
das CCP ihn kürzt oder ablehnt.

### 8.2 Weitere Domain ZWEITDOMAIN (auf R1)

Zuerst der Domainnachweis, den die Mailoberfläche beim Hinzufügen anzeigt:

| Host | Typ | Ziel |
|---|---|---|
| `_familienwoelkchen` | TXT | Nachweiswert aus der Mailoberfläche |

Nach bestandener Prüfung (Name und Format zeigt die Mailoberfläche verbindlich an):

| Host | Typ | Ziel |
|---|---|---|
| `@` | MX | Priorität `10`, Ziel `mail.TESTDOMAIN` |
| `@` | TXT | `v=spf1 a:mail.TESTDOMAIN -all` |
| `SELEKTOR._domainkey` | TXT | eigener DKIM-Wert dieser Domain |
| `_dmarc` | TXT | wie oben |
| `autoconfig` | CNAME | `mail.TESTDOMAIN` (für die automatische Einrichtung in Thunderbird) |

Alle Domains zeigen mit MX auf `mail.TESTDOMAIN`, auch die weitere Domain: Es gibt einen
Mailserver für alle Maildomains der Instanz.

### 8.3 R2 (`n2.TESTDOMAIN`)

Wie 8.1 mit Host-Präfix `n2`: MX bei Host `n2` auf `mail.n2.TESTDOMAIN`, SPF-TXT bei
`n2`, DKIM bei `SELEKTOR._domainkey.n2`, DMARC bei `_dmarc.n2`.

### 8.4 Prüfen

```bash
dig +short "$TESTDOMAIN" MX @1.1.1.1; dig +short "$TESTDOMAIN" TXT @1.1.1.1; dig +short "_dmarc.$TESTDOMAIN" TXT @1.1.1.1
```

```bash
dig +short "SELEKTOR._domainkey.$TESTDOMAIN" TXT @1.1.1.1
```

Die Mailoberfläche prüft dieselben Einträge selbst und zeigt je Eintrag den Status; für
die Abnahme reicht ihr Ergebnis plus diese Ausgabe.

## 9. Aktionen im Posteo-Postfach und in Thunderbird (Abnahme)

Kommt mit dem Abnahmeskript als nummerierte Liste: Eingangsnachweis über die
Prüfadresse (SPEC.md 15.1), Mails an Catchall-, gesperrte und Postfach-Aliase,
Antworten mit Absenderkorrektur, Prüfung der Kopfzeilen bei Posteo
(`dkim=pass`, `spf=pass`, `dmarc=pass`) und die automatische Einrichtung in Thunderbird
für `TESTDOMAIN` und `ZWEITDOMAIN`. Fehlerinjektionen bündele ich, damit du möglichst
wenige Handgriffe hast.

## 10. Zugang für mich

Du entscheidest je Stufe (SPEC.md 22.3):

- **A – ohne Zugang:** Du führst die vorbereiteten Befehle aus und schickst mir die
  Ausgabe. Sicherste Variante, mehr Handgriffe für dich.
- **B – SSH-Zugang zu den Test-VMs:** Du hinterlegst auf R1 und R2 einen öffentlichen
  Schlüssel, den ich dir dafür nenne, und entfernst ihn nach der Abnahme. Ich erhalte
  weiterhin keine Konten bei Hetzner, Netcup oder Posteo.

## Quellen

- Hetzner, Port-25-Sperre und Freigabe: <https://docs.hetzner.com/cloud/servers/faq/>
- Netcup, DNS-Einstellungen im CCP: <https://helpcenter.netcup.com/en/wiki/domain/dns-settings>
- Netcup, Firewall im SCP: <https://www.netcup.com/en/blog/webhosting/new-netcup-firewall>
- Let's Encrypt, CAA: <https://letsencrypt.org/de/docs/caa/>
