#!/usr/bin/python3 -I
"""Laborprüfung von GPS von außen (v2.6, nur Labor).

Läuft auf der Infrastruktur-VM mit dem Browser aus docs/s2/labor/
verwaltung-pruefen.py und sendet Standorte wie OwnTracks im HTTP-Modus (mit curl,
Basic Authentication über HTTPS). Zustand in /home/labor/gps-zustand.json.
Aufruf: gps-pruefen.py einrichten PASSWORT | bestand | links-aus
"""
import base64
import importlib.util
import json
import re
import sys
import time

spec = importlib.util.spec_from_file_location("s2", "/home/labor/verwaltung-pruefen.py")
s2 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s2)
ok, HOST, ZUSTAND = s2.ok, "gps.familie.test", "/home/labor/gps-zustand.json"


def melde(login, pw, koerper, typ="application/json"):
    b = s2.Browser(HOST)
    kopf = {"Authorization": "Basic " + base64.b64encode(f"{login}:{pw}".encode()).decode(), "Content-Type": typ,
            "X-Limit-U": login, "X-Limit-D": "handy", "User-Agent": "Owntracks-Android/oss/420600069"}
    # req() kodiert Formulare; für JSON den Rumpf direkt senden.
    import http.client
    import socket
    c = http.client.HTTPSConnection(s2.ZIEL, 443, context=s2.ctx(), source_address=(b.quelle, 0), timeout=20)
    c._create_connection = lambda a, t, src: socket.create_connection((s2.ZIEL, 443), t, src)
    c.host = HOST
    c.request("POST", "/pub", body=koerper.encode(), headers={"Host": HOST, **kopf})
    r = c.getresponse()
    return r.status, r.read().decode()


def ort(lat, lon, vor, **mehr):
    # Felder wie OwnTracks 2.6.0 (Android) sie sendet.
    return json.dumps({"_type": "location", "BSSID": "02:00:00:00:00:00", "SSID": "Geheimes WLAN", "acc": 14, "alt": 60, "batt": 71, "bs": 1,
                       "conn": "w", "created_at": int(time.time()), "lat": lat, "lon": lon, "m": 2, "t": "p", "tid": "an",
                       "tst": int(time.time()) - vor, "vac": 3, "vel": 4, **mehr})


def einrichten(passwort):
    b = s2.Browser(HOST)
    s, h, d, _ = b.req("GET", "/anmelden")
    ok(s == 200 and "account-reset gps" in d and "strict-transport-security" in h and "<script" not in d, "Anmeldeseite unter gps., Zugang gps, ohne Skript")
    for p in ("/stand", "/verlauf/0011223344556677", "/kachel/0/0/0"):
        ok(b.req("GET", p)[0] == 401, f"{p} ohne Anmeldung → 401")
    s2.einrichten(b, passwort, "labor-neues-passwort-gps-2026")
    g = {}
    for name in ("Annas Handy", "Oma im Urlaub"):
        s, h, d, _ = b.post("/geraeteliste/neu", "/geraeteliste", name=name)
        f = re.findall(r'<td><code(?: class="umbruch")?>([^<]+)</code></td>', d)
        ok(s == 200 and len(f) == 3 and f[0] == f"https://{HOST}/pub", f"Gerät „{name}“ angelegt, Zugangsdaten einmal gezeigt")
        g[name] = f[1:]
    a, o = g["Annas Handy"], g["Oma im Urlaub"]
    ok(melde(a[0], "falsch-falsch", ort(50.94, 6.96, 0))[0] == 401, "falsches Gerätepasswort → 401")
    for i in range(12):
        r = melde(*a, ort(round(50.90 + i * 0.004, 3), 6.96, 3600 - i * 300))
    ok(r == (200, "[]"), "Standorte im Format von OwnTracks angenommen, Antwort []")
    ok(melde(*a, json.dumps({"_type": "status", "android": {}})) == (200, "[]"), "andere Meldungen angenommen und verworfen")
    melde(*o, ort(39.57, 2.65, 60))
    s, h, d, _ = b.req("GET", "/stand")
    st = {x["name"]: x for x in json.loads(d)["geraete"]}
    ok(s == 200 and st["Annas Handy"]["ort"]["in_karte"] and not st["Oma im Urlaub"]["ort"]["in_karte"], "Köln liegt auf der Karte, Mallorca nicht")
    ok("Geheimes" not in d, "WLAN-Name der App nicht gespeichert")
    v = json.loads(b.req("GET", "/verlauf/" + st["Annas Handy"]["id"])[2])
    ok(len(v) == 12, f"Verlauf mit {len(v)} Punkten")
    s, h, d, _ = b.req("GET", "/kachel/13/4254/2744")
    ok(s == 200 and h.get("content-encoding") == "gzip", "Kartenkachel von Köln vom eigenen Server")
    s, h, d, _ = b.req("GET", "/")
    ok("bei OpenStreetMap ansehen" in d and "script-src 'self'; worker-src 'self'" in h["content-security-policy"], "Seite mit OSM-Link für das Gerät außerhalb, strenge Richtlinie")
    links = {}
    for n in ("Annas Handy", "Oma im Urlaub"):
        b.post("/links/neu", "/", geraet=st[n]["id"], stunden="4")
    for n, u in re.findall(r"<strong>([^<]+)</strong>, gilt bis .*?value=\"([^\"]+)\"", b.req("GET", "/")[2], re.S):
        links[n] = u.split(HOST)[1]
    ok(len(links) == 2, "zwei Freigabelinks erstellt")
    f = s2.Browser(HOST)
    s, h, d, _ = f.req("GET", links["Annas Handy"])
    ok(s == 200 and "50.9" not in d and h.get("referrer-policy") == "no-referrer" and "noindex" in h.get("x-robots-tag", ""), "Freigabeseite ohne Anmeldung, ohne Standort im Text")
    s, h, d, _ = f.req("GET", links["Annas Handy"] + "/stand")
    ok(s == 200 and '"lat":50.944' in d and "akku\":-1" in d and "50.9," not in d and a[0] not in d, "Freigabe zeigt nur den aktuellen Standort")
    ok(f.req("GET", "/ort/" + "A" * 22)[0] == 404, "fremdes Token → 404")
    a_ = [f.req("GET", p) for p in ("/ort/../v1/stand", "/v1/stand", "/ort/x/../../v1/stand", "/karte/../v1/stand", "/ort/%2e%2e/v1/stand")]
    ok(all(x[0] != 200 and "geraete" not in x[2] for x in a_), f"API des Ortungsdienstes von außen nicht erreichbar {[x[0] for x in a_]}")
    json.dump({"links": links, "geraete": g}, open(ZUSTAND, "w"))


def bestand():
    z = json.load(open(ZUSTAND))
    f = s2.Browser(HOST)
    s, h, d, _ = f.req("GET", z["links"]["Annas Handy"] + "/stand")
    ok(s == 200 and '"lat":50.944' in d, "Freigabelink und Standort bestehen weiter")
    ok(melde(*z["geraete"]["Annas Handy"], ort(50.95, 6.96, 0))[0] == 200, "Gerät sendet weiter")


def links_aus():
    z = json.load(open(ZUSTAND))
    f = s2.Browser(HOST)
    try:
        s = f.req("GET", z["links"]["Annas Handy"])[0]
    except OSError:
        s = 0
    ok(s != 200, f"Freigabelink nach der Abwahl tot ({s or 'kein TLS'})")


{"einrichten": lambda: einrichten(sys.argv[2]), "bestand": bestand, "links-aus": links_aus}[sys.argv[1]]()
sys.exit(1 if s2.fehler else 0)
