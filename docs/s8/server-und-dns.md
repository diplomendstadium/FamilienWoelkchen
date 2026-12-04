# S8 – Testserver bei Hetzner und DNS bei Netcup: Anleitung für den Herausgeber

Stand: 4. Dezember 2026. Gehört zu SPEC.md 22.3: Alle Ressourcen legst du selbst an
und bedienst sie selbst; ich erhalte keine Tokens, Passwörter oder Kontozugänge zu
Hetzner, Netcup oder dem Testpostfach. Diese Datei ist öffentlich und enthält deshalb
nur Platzhalter in GROSSBUCHSTABEN. Die konkreten Werte (Testdomain, Testpostfach,
temporärer SSH-Schlüssel) stehen ausschließlich in der lokalen, nicht versionierten
Datei `.testumgebung/s8-testserver.md`.

## 1. Ressourcen

| Nr. | Ressource | Zweck |
|---|---|---|
| R1 | ein Hetzner-Cloud-Server mit Port-25-Freigabe, Debian 13 amd64, 2 vCPU, 4 GB RAM, 40 GB, IPv4 und IPv6 | Referenzplattform (SPEC.md E01, 20.2) |
| R2 | Testdomain `TESTDOMAIN` bei Netcup | Hauptdomain der Testinstanz |
| R3 | Subdomain `familie.TESTDOMAIN` | weitere Maildomain (Domainnachweis, Autoconfig, gemischte Empfänger) |
| R4 | Testpostfach `TESTPOSTFACH` bei Posteo | externe Gegenstelle; nur du hast Zugriff |
| R5 | Thunderbird ESR auf deinem Rechner | Nachweis der automatischen Einrichtung (SPEC.md 15.2) |
| R6 | temporärer SSH-Schlüssel des Entwickleragenten | Arbeit direkt auf dem Testserver (SPEC.md 22.3), mit Ablaufdatum |

Die Anbieterunabhängigkeit weist eine lokale generische KVM-VM nach (SPEC.md 20.2);
einen zweiten Cloud-Server gibt es nicht. Die Testdomain darf keine Mail empfangen,
die gebraucht wird: Die Tests ändern MX-Einträge, und abgelehnte oder verworfene
Testmails sind gewollt.

## 2. Server vorbereiten

Die Installation braucht ein **frisches** Debian 13.

- **Server ist neu oder ungenutzt:** Hetzner Console → Server → Reiter **Rebuild** →
  Image **Debian 13** → **Rebuild**. Das löscht alles auf dem Server; IP-Adressen und
  Port-25-Freigabe bleiben.
- **Server wird noch für anderes genutzt:** nicht neu aufsetzen, sondern im selben
  Hetzner-Konto einen neuen Server anlegen (Standort Deutschland, x86, Debian 13, IPv4
  und IPv6, dein SSH-Schlüssel, keine Hetzner-Firewall). Die Port-25-Freigabe gilt
  erfahrungsgemäß für das Konto; die Probe in Abschnitt 3 zeigt es.

**Reverse-DNS:** Console → Server → Reiter **Netzwerk** → bei der IPv4 Menü **…** →
**Reverse DNS bearbeiten** → `mail.TESTDOMAIN`. Dasselbe bei der IPv6 für die Adresse
des Servers (`PRÄFIX::1`).

## 3. Erste Anmeldung, Fingerprint, Port-25-Probe

```bash
ssh root@IPV4
```

Auf dem Server:

```bash
apt-get update && apt-get -y full-upgrade && reboot
```

Nach dem Neustart wieder anmelden und den Host-Fingerprint ausgeben. Den schickst du
mir, damit ich die erste Verbindung gegen ihn prüfe statt ihm blind zu vertrauen:

```bash
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub; ip -4 addr show scope global | grep inet; ip -6 addr show scope global | grep inet6
```

Port-25-Probe (auf deinem Rechner; nur Verbindung, Begrüßung, `QUIT`, keine Mail):

```bash
MXS=$(for d in posteo.de gmx.net mailbox.org; do dig +short MX "$d" @1.1.1.1 | sort -n | head -1 | cut -d' ' -f2; done); ssh root@IPV4 "for mx in $(echo $MXS); do echo \"== \$mx\"; timeout 10 bash -c \"exec 3<>/dev/tcp/\$mx/25 && head -n1 <&3 && printf 'QUIT\r\n' >&3\" || echo 'keine Verbindung'; done"
```

Erwartet: je Ziel eine Zeile mit `220`.

## 4. Temporären SSH-Schlüssel des Entwickleragenten hinterlegen

Der Befehl mit dem konkreten Schlüssel steht in `.testumgebung/s8-testserver.md`. Er
hängt an `/root/.ssh/authorized_keys` eine Zeile der Form

```text
expiry-time="JJJJMMTT" ssh-ed25519 AAAA… claude-fw-test-temporaer
```

an. `expiry-time` lässt OpenSSH den Schlüssel nach dem Datum selbst ablehnen. Entfernen
jederzeit mit:

```bash
ssh root@IPV4 "sed -i '/claude-fw-test-temporaer/d' /root/.ssh/authorized_keys"
```

Dein eigener Schlüssel bleibt davon unberührt. Die Installation behält beide (SSH nur
mit Schlüssel, Root-Anmeldung nur mit Schlüssel).

## 5. Netcup-Zone vorbereiten

**Customer Control Panel (CCP):** <https://www.customercontrolpanel.de> → **Domains**
→ Lupe neben `TESTDOMAIN` → Reiter **DNS**. Im Feld **Host** steht `@` für die Domain
selbst, sonst nur der vordere Teil. Nach jeder Änderung **DNS Records speichern**.

1. **TTL** der Zone auf `300` setzen. Spätere Korrekturen wirken erst nach Ablauf der
   alten TTL schnell (bei Netcup oft 86400 s).
2. **Vorgabe-Einträge löschen:** `@`, `www` und `*` vom Typ A und AAAA (Parkseiten),
   `@` vom Typ MX und der SPF-TXT bei `@` (Netcup-Mailserver). Der Platzhalter `*`
   würde sonst jeden nicht angelegten Namen auf eine fremde Adresse zeigen lassen; die
   Vorprüfung bricht dann ab (SPEC.md 9.2).
3. **DNSSEC** (Reiter **DNSSEC**) aktivieren, falls aus. Empfohlen, nicht zwingend.

## 6. DNS Phase 1 (vor der Installation)

| Host | Typ | Ziel |
|---|---|---|
| `@`, `www`, `cloud`, `mail`, `vpn`, `admin`, `pad` | A | `IPV4` (je Name ein Eintrag) |
| `@`, `www`, `cloud`, `mail`, `vpn`, `admin`, `pad` | AAAA | `IPV6` (je Name ein Eintrag) |
| `v6check` | AAAA | `IPV6` (**nur** AAAA, kein A) |
| `@` | CAA | `0 issue "letsencrypt.org"` |

Prüfen (auf deinem Rechner, `dig` aus dem Paket `bind9-dnsutils`):

```bash
D=TESTDOMAIN; for n in "" www. cloud. mail. vpn. admin. pad.; do printf '%-24s A=%s AAAA=%s\n' "$n$D" "$(dig +short "$n$D" A @1.1.1.1 | paste -sd,)" "$(dig +short "$n$D" AAAA @1.1.1.1 | paste -sd,)"; done; echo "v6check A=$(dig +short v6check.$D A @1.1.1.1) AAAA=$(dig +short v6check.$D AAAA @1.1.1.1)"; echo "CAA=$(dig +short $D CAA @1.1.1.1)"; echo "* =$(dig +short x-gibt-es-nicht.$D A @1.1.1.1)"
```

Erwartet: überall genau die Adressen des Servers, bei `v6check` kein A, `CAA` mit
`letsencrypt.org`, beim nicht angelegten Namen keine Ausgabe.

## 7. DNS Phase 2 (Mail, nach der Installation)

Die verbindlichen Sollwerte zeigt die Mailoberfläche je Domain mit Prüfstatus
(SPEC.md 15.1); dort kopierst du sie heraus. Form und Bedeutung:

| Host | Typ | Ziel | Bedeutung |
|---|---|---|---|
| `@` | MX | Priorität `10`, `mail.TESTDOMAIN` | Mails an `…@TESTDOMAIN` gehen an den Server |
| `@` | TXT | `v=spf1 a:mail.TESTDOMAIN -all` | nur der Server sendet für die Domain |
| `SELEKTOR._domainkey` | TXT | `v=DKIM1; k=rsa; p=…` | öffentlicher DKIM-Schlüssel |
| `_dmarc` | TXT | `v=DMARC1; p=reject; …` | Empfänger lehnen ungeprüfte Mails ab |

Weitere Maildomain `familie.TESTDOMAIN` (alles in derselben Netcup-Zone):

| Host | Typ | Ziel |
|---|---|---|
| `_familienwoelkchen.familie` | TXT | Nachweiswert aus der Mailoberfläche (zuerst) |
| `familie` | MX | Priorität `10`, `mail.TESTDOMAIN` |
| `familie` | TXT | `v=spf1 a:mail.TESTDOMAIN -all` |
| `SELEKTOR._domainkey.familie` | TXT | eigener DKIM-Wert |
| `_dmarc.familie` | TXT | wie oben |
| `autoconfig.familie` | CNAME | `mail.TESTDOMAIN` |

Den DKIM-Wert als einen Text einfügen; er ist länger als 255 Zeichen. Kürzt oder
verweigert das CCP ihn, melde es mir.

## 8. Testpostfach (nur du hast Zugriff)

Vorbereitung jetzt: Im Posteo-Postfach prüfen, dass keine Weiterleitung und keine
Filterregel eingerichtet ist, die Mails verschiebt. Den Ordner **Spam** bei allen
Tests mit ansehen.

Während der Abnahme bekommst du von mir nummerierte, gebündelte Aufträge mit genauen
Adressen. Es sind diese Arten:

| Art | Was du tust | Was du mir zurückmeldest |
|---|---|---|
| Eingangsnachweis | eine Mail an die angezeigte Prüfadresse senden (30 Minuten gültig) | „gesendet um HH:MM“, eventuelle Fehlermeldung von Posteo |
| Mails an Aliase | Mails an die genannten Adressen senden, teils mehrere Empfänger in einer Mail | Uhrzeit, eventuelle Rückläufer von Posteo mit deren Fehlertext |
| Mails vom Server prüfen | die von mir gesendeten Mails im Posteingang (oder Spam) suchen | angekommen ja/nein, sichtbarer Absender, und aus dem Quelltext der Mail die Zeilen `From:`, `Authentication-Results:` und `DKIM-Signature:` (nur die Teile `d=` und `s=`) |
| Absenderkorrektur | auf eine Mail eines bestimmten Alias antworten, später die Antwort prüfen | sichtbarer Absender der Antwort |

Den Quelltext zeigt Posteo in der geöffneten Mail über das Menü der Mail
(„Quelltext anzeigen“). Bitte nichts weiterleiten und keine anderen Inhalte des
Postfachs schicken.

## 9. Thunderbird (Abnahme)

Ein Konto mit Adresse und Passwort aus der Mailoberfläche anlegen, einmal für
`…@TESTDOMAIN` und einmal für `…@familie.TESTDOMAIN`, ohne „Manuell einrichten“.
Zurückmelden: Welche Servereinstellungen Thunderbird gefunden hat (Bildschirmfoto der
Übersicht vor „Fertig“).

## 10. Nach der Abnahme

Temporären Schlüssel entfernen (Abschnitt 4); Server und Domain setzt du selbst
zurück.

## Quellen

- Hetzner Cloud FAQ (Port 25, Reverse-DNS): <https://docs.hetzner.com/cloud/servers/faq/>
- Netcup, DNS im CCP: <https://helpcenter.netcup.com/en/wiki/domain/dns-settings>
- Let's Encrypt, CAA: <https://letsencrypt.org/de/docs/caa/>
- OpenSSH `authorized_keys`, Option `expiry-time`: `man 8 sshd`
