#!/usr/bin/python3 -I
"""Adminbereich wie im Browser bedienen (v2.9, nur Labor, Infrastruktur-VM).

Aufruf: admin.py einrichten PASSWORT
        admin.py voll [umzug] [abbruch BYTES]   Vollbackup nach stdout
        admin.py seite PFAD | umzug-ende
Zustand (Passwort, TOTP-Schlüssel der Wegwerf-VM) in /home/labor/admin-zustand.json.
"""
import http.client
import importlib.util
import json
import re
import socket
import sys
import time

spec = importlib.util.spec_from_file_location("s2", "/home/labor/verwaltung-pruefen.py")
s2 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s2)
s2.CA = "/home/labor/pebble.pem"
HOST, ZUSTAND = "admin.familie.test", "/home/labor/admin-zustand.json"
NEU = "labor-neues-passwort-admin-2029"


def anmelden():
    z = json.load(open(ZUSTAND))
    b = s2.Browser(HOST)
    if int(time.time()) // 30 == z.get("schritt"):
        s2.warte_neuer_schritt()
    b.post("/anmelden", benutzer="hausmeister", passwort=NEU)
    r = b.post("/anmelden/faktor", code=s2.oath(z["seed"]))
    z["schritt"] = int(time.time()) // 30
    json.dump(z, open(ZUSTAND, "w"))
    if r[0] != 303:
        raise SystemExit(f"Anmeldung gescheitert: {r[0]} {r[2][:300]}")
    return b


def voll(b, umzug, abbruch):
    f = {"csrf": b.csrf("/sicherung"), "nextcloud": "an", "mail": "an"}
    if umzug:
        f["umzug"] = "an"
    c = http.client.HTTPSConnection(s2.ZIEL, 443, context=s2.ctx(), source_address=(b.quelle, 0), timeout=900)
    c._create_connection = lambda a, t, src: socket.create_connection((s2.ZIEL, 443), t, src)
    c.host = HOST
    import urllib.parse
    c.request("POST", "/sicherung/voll", body=urllib.parse.urlencode(f), headers={"Host": HOST, "Origin": "https://" + HOST,
              "Content-Type": "application/x-www-form-urlencoded", "Cookie": "; ".join(f"{k}={v}" for k, v in b.cookies.items())})
    r = c.getresponse()
    if r.status != 200:
        raise SystemExit(f"Vollbackup: {r.status} {r.getheader('location')} {re.sub('<[^>]+>', ' ', r.read().decode())[-400:]}")
    n, soll = 0, int(r.getheader("content-length"))
    while x := r.read(1 << 20):
        sys.stdout.buffer.write(x)
        n += len(x)
        if abbruch and n >= abbruch:
            print(f"abgebrochen nach {n} von {soll}", file=sys.stderr)
            return
    print(f"{n} von {soll} Bytes", file=sys.stderr)


a = sys.argv[1:]
if a[0] == "einrichten":
    b = s2.Browser(HOST)
    seed, _ = s2.einrichten(b, a[1], NEU)
    json.dump({"seed": seed, "schritt": int(time.time()) // 30}, open(ZUSTAND, "w"))
elif a[0] == "voll":
    voll(anmelden(), "umzug" in a, int(a[a.index("abbruch") + 1]) if "abbruch" in a else 0)
elif a[0] == "umzug-ende":
    print(anmelden().post("/sicherung/umzug-ende", "/sicherung")[0])
else:
    s, h, d, _ = anmelden().req("GET", a[1])
    print(s, re.sub(r"\s+", " ", re.sub("<[^>]+>", " ", d.split("<main>")[-1])))
