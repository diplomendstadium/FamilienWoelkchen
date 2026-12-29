#!/usr/bin/python3 -I
"""Geräte der Nutzer für die v2.9-Abnahme (nur Labor).

Läuft auf der Infrastruktur-VM. geraete.json entsteht einmal vor dem Umzug und
wird danach nie geändert: Was hier nach der Neuinstallation noch klappt, klappt
auch bei echten Geräten ohne Zutun.

Aufruf: nutzer.py vorher | nachher   (nachher vergleicht mit dem Stand von vorher)
"""
import base64
import hashlib
import imaplib
import json
import re
import ssl
import subprocess
import sys

ZIEL, CA, HEIM = "198.51.100.10", "/home/labor/pebble.pem", "/home/labor"
g = json.load(open(f"{HEIM}/geraete.json"))
fehler = 0


def ok(bed, text):
    global fehler
    print(("OK      " if bed else "FEHLER  ") + text, flush=True)
    fehler += 0 if bed else 1


def curl(host, pfad, *mehr, ns=None):
    a = ["curl", "-s", "-m", "40", "--cacert", CA, "--resolve", f"{host}:443:{ZIEL}", "-w", "\n%{http_code}", *mehr, f"https://{host}{pfad}"]
    if ns:
        a = ["sudo", "ip", "netns", "exec", ns, *a]
    r = subprocess.run(a, capture_output=True)
    b, _, c = r.stdout.rpartition(b"\n")
    return int(c or 0), b


def imap(login, pw):
    c = ssl.create_default_context(cafile=CA)
    c.check_hostname = False
    m = imaplib.IMAP4_SSL(ZIEL, 993, ssl_context=c, timeout=30)
    m.login(login, pw)
    m.select("INBOX")
    uidv = m.response("UIDVALIDITY")[1][0].decode()
    uids = m.uid("search", None, "ALL")[1][0].decode()
    m.logout()
    return uidv + "/" + uids


def xmpp(*a):
    r = subprocess.run(["timeout", "90", "python3", "-I", f"{HEIM}/xmpp-labor.py", *a], capture_output=True, text=True)
    try:
        return json.loads(r.stdout.strip().splitlines()[-1])
    except (IndexError, ValueError):
        return {"ok": False, "fehler": r.stderr[-200:]}


def stand():
    s = {}
    c, b = curl("familie.test", "/", ns="a")
    ok(c == 200, f"VPN-Gerät: Startseite durch den Tunnel ({c})")
    nc = g["nextcloud"]
    c, b = curl("cloud.familie.test", f"/remote.php/dav/files/{nc['login']}/", "-u", f"{nc['login']}:{nc['passwort']}", "-X", "PROPFIND", "-H", "Depth: infinity")
    et = sorted(re.findall(rb"<d:href>([^<]+)</d:href>.*?<d:getetag>([^<]+)</d:getetag>", b, re.S))
    s["nextcloud"] = hashlib.sha256(repr(et).encode()).hexdigest() + f"/{len(et)}"
    ok(c == 207 and len(et) > 2, f"Nextcloud-Programm: angemeldet, {len(et)} Einträge")
    c, b = curl("cloud.familie.test", f"/remote.php/dav/files/{nc['login']}/marke.txt", "-u", f"{nc['login']}:{nc['passwort']}")
    ok(c == 200 and b == b"Marke\n", "Nextcloud-Programm: Datei lesbar")
    try:
        s["mail"] = imap(*g["mail"])
        ok(True, f"Mailprogramm: angemeldet ({s['mail']})")
    except (OSError, imaplib.IMAP4.error) as e:
        ok(False, f"Mailprogramm: {e}")
    r = xmpp("kontakte", *g["xmpp"][0])
    s["xmpp"] = r.get("kontakte")
    ok(r.get("ok") and len(r["kontakte"]) == 1, f"Chat-App: angemeldet, Kontakte {r.get('kontakte', r)}")
    c, b = curl("xmpp.familie.test", g["upload"].split("xmpp.familie.test")[1])
    ok(c == 200 and b == b"Bild im Chat\n", f"Chat-App: verschicktes Bild noch abrufbar ({c})")
    l, p = g["gps"]
    c, b = curl("gps.familie.test", "/pub", "-u", f"{l}:{p}", "-H", "Content-Type: application/json", "-d",
                json.dumps({"_type": "location", "lat": 50.94, "lon": 6.96, "tst": int(subprocess.check_output(["date", "+%s"])), "acc": 9}))
    ok((c, b) == (200, b"[]"), f"OwnTracks: Standort angenommen ({c})")
    c, b = curl("gps.familie.test", g["gps_link"] + "/stand")
    ok(c == 200 and b"50.94" in b, f"GPS: verschickter Link zeigt den Standort ({c})")
    c, b = curl("lernen.familie.test", "/api/anmelden", "-H", "Content-Type: application/json", "-H", "Origin: https://lernen.familie.test",
                "-d", json.dumps({"name": g["lernen"][0], "passwort": g["lernen"][1]}))
    ok(c == 200 and b'"angemeldet":true' in b, f"Lernspiele: Kind meldet sich an ({c})")
    c, b = curl("familie.test", "/stil.css")
    s["stil"] = hashlib.sha256(b).hexdigest()
    c, b = curl("familie.test", "/impressum/")
    ok(b"Labor-Impressum" in b, "Impressum")
    c, b = curl("familie.test", g["proxy"], "-X", "OPTIONS", "-H", "Origin: null", ns="a")
    s["proxy"] = c
    ok(c == 204, f"AudioTeppich: Proxy nimmt die gespeicherte Adresse an ({c})")
    return s


def nachher(alt):
    neu = stand()
    ok(neu["nextcloud"] == alt["nextcloud"], "Nextcloud: jede Datei mit gleichem ETag, nichts wird neu übertragen")
    ok(neu.get("mail") == alt.get("mail"), f"Mail: gleiche UIDs, nichts wird neu geladen ({neu.get('mail')})")
    ok(neu["xmpp"] == alt["xmpp"], "XMPP: Kontaktliste unverändert")
    ok(neu["stil"] == alt["stil"], "Erscheinungsbild unverändert")
    c, b = curl("lernen.familie.test", "/api/konto", "-H", "Content-Type: application/json", "-H", "Origin: https://lernen.familie.test",
                "-d", json.dumps({"name": g.get("neuer_name", "nachher_1"), "passwort": "geheim-2026", "code": g["code"]}))
    ok(c in (200, 201), f"Lernspiele: vor dem Umzug verteilter Einladungscode gilt ({c} {b[:80]!r})")
    r = xmpp("empfangen", *g["xmpp"][1], "4")
    ok(any(n["text"] == "wartet auf dich" for n in r.get("nachrichten", [])), f"XMPP: vor dem Umzug wartende Nachricht kommt an ({r})")
    r = xmpp("raum-lesen", *g["xmpp"][1], g["raum"], "1")
    ok(r.get("ok"), f"XMPP: Mitglied kommt weiter in den Gruppenchat ({r})")


if sys.argv[1] == "vorher":
    json.dump(stand(), open(f"{HEIM}/stand-vorher.json", "w"))
else:
    nachher(json.load(open(f"{HEIM}/stand-vorher.json")))
sys.exit(1 if fehler else 0)
