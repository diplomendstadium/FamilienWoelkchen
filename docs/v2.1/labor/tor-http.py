#!/usr/bin/python3 -I
"""Tor-Freigabe über die Verwaltung unter tor. hochladen, wie der Browser (v2.1-Labor).

Läuft auf der Infrastruktur-VM und nutzt den Browser und die oathtool-Anbindung
aus docs/s2/labor/verwaltung-pruefen.py (dort als /home/labor/verwaltung-pruefen.py).
Das Chiffrat erzeugt vorher das Laborwerkzeug torfreigabe (Unterbefehl chiffrat).
Der Upload geht in Teilen zu 8 MiB über Caddy an die Verwaltung; mit RATE in
Bytes je Sekunde sendet er gedrosselt wie ein langsamer Anschluss (Befund F-04).
Zustand (Labor-Testdaten) in /home/labor/v21-tor.json.

Aufruf: tor-http.py einrichten ZUGANGSDATEN.json
        tor-http.py hochladen CHIFFRAT.age RATE
Ausgabe: eine JSON-Zeile.
"""
import http.client
import importlib.util
import json
import socket
import sys
import time
import urllib.parse

spec = importlib.util.spec_from_file_location("s2", "/home/labor/verwaltung-pruefen.py")
s2 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s2)
HOST = "tor." + s2.DOMAIN
ZUSTAND = "/home/labor/v21-tor.json"
QUELLE = s2.OEFFENTLICH
TEIL = 8 << 20
NEU = "labor-tor-passwort-v21-2026"


def einrichten(zd):
    initial = None
    for line in open(zd):
        e = json.loads(line)
        if e["adresse"].startswith("https://" + HOST):
            initial = e["passwort"]
    if not initial:
        raise SystemExit("keine Zugangsdaten für " + HOST)
    b = s2.Browser(HOST, QUELLE)
    seed, _ = s2.einrichten(b, initial, NEU)
    if not seed:
        raise SystemExit("Einrichtung von " + HOST + " gescheitert")
    json.dump({"pw": NEU, "seed": seed}, open(ZUSTAND, "w"))
    print(json.dumps({"ok": s2.fehler == 0}))


def anmelden():
    st = json.load(open(ZUSTAND))
    b = s2.Browser(HOST, QUELLE)
    if s2.weiter(b.post("/anmelden", benutzer="hausmeister", passwort=st["pw"])) != (True, "/anmelden/faktor"):
        raise SystemExit("Anmeldung: Passwort abgelehnt")
    s2.warte_neuer_schritt()
    if s2.weiter(b.post("/anmelden/faktor", code=s2.oath(st["seed"]))) != (True, "/"):
        raise SystemExit("Anmeldung: Code abgelehnt")
    return b


def verbindung(timeout):
    conn = http.client.HTTPSConnection(s2.ZIEL, 443, context=s2.ctx(), source_address=(QUELLE, 0), timeout=timeout)
    conn._create_connection = lambda addr, t, src: socket.create_connection((s2.ZIEL, 443), t, src)
    conn.host = HOST
    return conn


def json_post(b, csrf, path, felder):
    """Formular-POST wie fetch() in tordateien.js; lange Frist, weil „fertig“
    den Onion-Dienst anlegt (bis zu zwei Minuten)."""
    f = {"csrf": csrf}
    f.update(felder)
    conn = verbindung(180)
    conn.request("POST", path, body=urllib.parse.urlencode(f), headers={
        "Host": HOST, "User-Agent": "fw-labor-pruefung", "Origin": "https://" + HOST,
        "Content-Type": "application/x-www-form-urlencoded",
        "Cookie": "; ".join(f"{k}={v}" for k, v in b.cookies.items())})
    r = conn.getresponse()
    d = r.read().decode("utf-8", "replace")
    conn.close()
    try:
        return r.status, json.loads(d)
    except ValueError:
        return r.status, {"ok": False, "meldung": d[:200]}


def teil(b, csrf, fid, ab, daten, rate):
    """Sendet einen Teil; mit rate > 0 höchstens rate Bytes je Sekunde."""
    conn = verbindung(900)
    conn.putrequest("POST", f"/freigaben/{fid}/teil?ab={ab}", skip_host=True, skip_accept_encoding=True)
    for k, v in (("Host", HOST), ("User-Agent", "fw-labor-pruefung"), ("Content-Type", "application/octet-stream"),
                 ("Content-Length", str(len(daten))), ("X-FW-CSRF", csrf), ("Origin", "https://" + HOST),
                 ("Cookie", "; ".join(f"{k2}={v2}" for k2, v2 in b.cookies.items()))):
        conn.putheader(k, v)
    conn.endheaders()
    t0 = time.monotonic()
    stueck = 16 << 10
    for i in range(0, len(daten), stueck):
        conn.send(daten[i:i + stueck])
        if rate > 0:
            soll = (i + stueck) / rate
            warte = soll - (time.monotonic() - t0)
            if warte > 0:
                time.sleep(warte)
    r = conn.getresponse()
    body = r.read().decode("utf-8", "replace")
    conn.close()
    dauer = time.monotonic() - t0
    try:
        d = json.loads(body)
    except ValueError:
        d = {"ok": False, "meldung": body[:200]}
    return r.status, d, dauer


def hochladen(datei, rate):
    chiffrat = open(datei, "rb").read()
    b = anmelden()
    csrf = b.csrf("/neu")
    s, d = json_post(b, csrf, "/freigaben/neu", {"tage": "1", "grenze": "1", "notiz": "Labor gedrosselt", "groesse": str(len(chiffrat))})
    if not d.get("ok"):
        print(json.dumps({"ok": False, "schritt": "neu", "status": s, "antwort": d}, ensure_ascii=False))
        return 1
    fid = d["daten"]["id"]
    dauern = []
    for ab in range(0, len(chiffrat), TEIL):
        s, d, dauer = teil(b, csrf, fid, ab, chiffrat[ab:ab + TEIL], rate)
        dauern.append(round(dauer, 1))
        if s != 200 or not d.get("ok") or d["daten"]["hochgeladen"] != min(ab + TEIL, len(chiffrat)):
            print(json.dumps({"ok": False, "schritt": "teil", "ab": ab, "status": s, "antwort": d, "dauern": dauern}, ensure_ascii=False))
            return 1
    s, d = json_post(b, csrf, f"/freigaben/{fid}/fertig", {})
    ok = s == 200 and d.get("ok") and d["daten"].get("onion")
    print(json.dumps({"ok": bool(ok), "id": fid, "groesse": len(chiffrat), "dauern": dauern,
                      "onion": (d.get("daten") or {}).get("onion", "")}, ensure_ascii=False))
    return 0 if ok else 1


if __name__ == "__main__":
    if sys.argv[1] == "einrichten":
        einrichten(sys.argv[2])
    elif sys.argv[1] == "hochladen":
        sys.exit(hochladen(sys.argv[2], int(sys.argv[3])))
    else:
        raise SystemExit(__doc__)
