#!/usr/bin/python3 -I
"""Laborprüfung der Anmeldung ohne Namensfeld (v1.2, nur Labor).

Läuft auf der Infrastruktur-VM und spricht über Caddy mit dem Zielserver wie
ein Browser (Cookies, CSRF, Origin). Prüft je Verwaltung: Die Anmeldeseite
zeigt kein Feld „Benutzername“, schickt hausmeister unsichtbar für
Passwortmanager mit; ein falsches Passwort wird abgewiesen, auch ohne Namen;
das Initialpasswort führt ohne Namensfeld zum Erstwechsel, und der Erstwechsel
schreibt das neue Passwort (Datenbankzugriff der Verwaltung unter AppArmor).
Danach richtet es TOTP ein und ruft jede verlinkte Seite der Verwaltung einmal
ab (nur GET, zwei Ebenen), damit die Verwaltungen unter ihrem AppArmor-Profil
alle Seiten einmal aufbauen.

Aufruf: anmelden.py ZUGANGSDATEN.json PEBBLE.pem
"""
import base64
import hashlib
import hmac
import html
import http.client
import json
import struct
import time
import re
import socket
import ssl
import sys
import urllib.parse

ZIEL = "198.51.100.10"
DOMAIN = "familie.test"
fehler = 0


def ok(bed, text):
    global fehler
    print(("OK      " if bed else "FEHLER  ") + text, flush=True)
    if not bed:
        fehler += 1


class Browser:
    def __init__(self, host, ca, quelle):
        self.host, self.ca, self.quelle, self.cookies = host, ca, quelle, {}

    def req(self, method, path, form=None):
        conn = http.client.HTTPSConnection(ZIEL, 443, context=ssl.create_default_context(cafile=self.ca),
                                           source_address=(self.quelle, 0) if self.quelle else None, timeout=30)
        conn._create_connection = lambda addr, timeout, src: socket.create_connection((ZIEL, 443), timeout, src)
        conn.host = self.host
        h = {"Host": self.host, "User-Agent": "fw-labor-pruefung"}
        if self.cookies:
            h["Cookie"] = "; ".join(f"{k}={v}" for k, v in self.cookies.items())
        body = None
        if form is not None:
            body = urllib.parse.urlencode(form)
            h["Content-Type"] = "application/x-www-form-urlencoded"
            h["Origin"] = "https://" + self.host
        conn.request(method, path, body=body, headers=h)
        r = conn.getresponse()
        data = r.read().decode("utf-8", "replace")
        for k, v in r.getheaders():
            if k.lower() == "set-cookie":
                name, _, rest = v.partition("=")
                val = rest.split(";", 1)[0]
                if "Max-Age=0" in v or val == "":
                    self.cookies.pop(name, None)
                else:
                    self.cookies[name] = val
        conn.close()
        return r.status, dict((k.lower(), v) for k, v in r.getheaders()), data

    def post(self, path, **felder):
        s, h, d = self.req("GET", path)
        m = re.search(r'name="csrf" value="([^"]+)"', d)
        if not m:
            return s, h, d
        f = {"csrf": m.group(1)}
        f.update(felder)
        return self.req("POST", path, f)


def totp(geheim):
    k = base64.b32decode(geheim.replace(" ", "").upper() + "=" * (-len(geheim.replace(" ", "")) % 8))
    h = hmac.new(k, struct.pack(">Q", int(time.time()) // 30), hashlib.sha1).digest()
    o = h[-1] & 15
    return "%06d" % ((struct.unpack(">I", h[o:o + 4])[0] & 0x7FFFFFFF) % 1000000)


def rundgang(b, dienst):
    """Ruft alle verlinkten Seiten bis zur zweiten Ebene ab (nur GET)."""
    gesehen, offen, schlecht = set(), ["/"], []
    for _ in range(2):
        neu = []
        for pfad in offen:
            if pfad in gesehen:
                continue
            gesehen.add(pfad)
            s, h, d = b.req("GET", pfad)
            if s >= 500 or s in (401, 403):
                schlecht.append(f"{pfad} ({s})")
            for l in re.findall(r'href="(/[^"#]*)"', d):
                l = html.unescape(l)
                if not l.startswith("//") and not l.endswith((".css", ".js", ".png")) and l not in gesehen:
                    neu.append(l)
        offen = neu
    ok(len(gesehen) > 3 and not schlecht,
       f"{dienst}: {len(gesehen)} Seiten ohne Fehler aufgebaut" + (": " + ", ".join(schlecht) if schlecht else ""))


def main():
    zd, ca = sys.argv[1], sys.argv[2]
    z = {}
    for line in open(zd):
        e = json.loads(line)
        z[e["adresse"].split("//")[1].split(".")[0]] = e["passwort"]
    for dienst in ("admin", "mail", "vpn"):
        b = Browser(dienst + "." + DOMAIN, ca, None)
        s, h, d = b.req("GET", "/anmelden")
        ok(s == 200 and "Benutzername" not in d
           and 'name="benutzer" value="hausmeister" autocomplete="username" hidden' in d
           and 'autocomplete="current-password"' in d,
           f"{dienst}: Anmeldeseite ohne Namensfeld, hausmeister unsichtbar für Passwortmanager")
        s, h, d = b.post("/anmelden", passwort="falsch-falsch-falsch-falsch")
        ok(s == 401 and "Das Passwort ist falsch" in d, f"{dienst}: falsches Passwort ohne Namen abgewiesen")
        s, h, d = b.post("/anmelden", benutzer="hausmeister", passwort=z[dienst])
        ok(s == 303 and h.get("location") == "/einrichtung/passwort", f"{dienst}: Initialpasswort führt zum Erstwechsel")
        neu = f"labor-neues-passwort-{dienst}-2026"
        s, h, d = b.post("/einrichtung/passwort", benutzer="hausmeister", neu=neu, neu2=neu)
        ok(s == 303 and h.get("location") == "/einrichtung/faktor", f"{dienst}: Erstwechsel gespeichert, weiter zur TOTP-Einrichtung")
        s, h, d = b.req("GET", "/einrichtung/faktor")
        m = re.search(r'<p class="geheim">([^<]+)</p>', d)
        if not m:
            ok(False, f"{dienst}: TOTP-Geheimnis nicht gefunden")
            continue
        s, h, d = b.post("/einrichtung/faktor", code=totp(html.unescape(m.group(1)).strip()))
        ok(s == 303 and h.get("location") == "/einrichtung/codes", f"{dienst}: TOTP eingerichtet")
        b.req("GET", "/einrichtung/codes")
        rundgang(b, dienst)
    sys.exit(1 if fehler else 0)


if __name__ == "__main__":
    main()
