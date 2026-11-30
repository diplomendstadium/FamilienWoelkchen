#!/usr/bin/python3 -I
"""Laborprüfung der Betriebsseiten des Adminbereichs von außen (S3, nur Labor).

Läuft auf der Infrastruktur-VM neben verwaltung-pruefen.py (S2), dessen
Browser, oathtool-Anbindung und Einrichtungsablauf es wiederverwendet.
Zustand in /home/labor/s3-zustand.json (Labor-Testdaten).

Aufruf: betrieb-pruefen.py PHASE [ZUGANGSDATEN.json]
Phasen: einrichten, betrieb, sicherung, abgelaufen
"""
import importlib.util
import json
import re
import sys
import time

spec = importlib.util.spec_from_file_location("s2", "/home/labor/verwaltung-pruefen.py")
s2 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s2)
ok, Browser, weiter = s2.ok, s2.Browser, s2.weiter
ZUSTAND = "/home/labor/s3-zustand.json"
NEU = "labor-admin-passwort-s3-2026"


def phase_einrichten(zd):
    initial = None
    for line in open(zd):
        e = json.loads(line)
        if e["adresse"].startswith("https://admin."):
            initial = e["passwort"]
    b = Browser("admin." + s2.DOMAIN)
    seed, _ = s2.einrichten(b, initial, NEU)
    json.dump({"pw": {"admin": NEU}, "seed": {"admin": seed}}, open(ZUSTAND, "w"))


def phase_betrieb():
    st = json.load(open(ZUSTAND))
    b = s2.anmelden("admin", st)
    if not ok(b is not None, "Anmeldung im Adminbereich"):
        return
    s, h, d, _ = b.req("GET", "/")
    ok(s == 200 and "CPU, Mittel 7 Tage" in d and "RAM, Mittel 7 Tage" in d and "Festplatte, jetzt" in d, "Übersicht: drei Anzeigen")
    ok(re.search(r'stroke-dasharray="\d+ 100"', d) is not None and "Messzeit" in d, "Anzeigen mit Wert und Messzeit (lokales SVG)")
    ok("Festplattenschutz Stufe D0 (normal)" in d, "Übersicht: Festplattenschutz D0")
    ok("<script" not in d and "script-src" not in h.get("content-security-policy", "x") and "default-src 'none'" in h.get("content-security-policy", ""), "keine Skripte, CSP unverändert streng")
    ok("Als behoben markieren" in d, "Fehlerübersicht mit „als behoben markieren“")
    # Selbsttest über die Oberfläche
    r = b.post("/selbsttest")
    ok(weiter(r) == (True, "/selbsttest"), "Selbsttest gestartet")
    sah_refresh, ende = False, time.time() + 240
    while time.time() < ende:
        s, h, d, _ = b.req("GET", "/selbsttest")
        if 'http-equiv="refresh"' in d:
            sah_refresh = True
            time.sleep(3)
            continue
        break
    ok(sah_refresh, "laufender Selbsttest: Seite lädt sich selbst neu (begrenztes Polling)")
    ok("Letztes Ergebnis" in d and "erfolgreich" in d, "Selbsttest abgeschlossen und angezeigt")
    m = re.search(r"(\d+) in Ordnung, (\d+) Hinweise, (\d+) Probleme, (\d+) nicht prüfbar", d)
    ok(m is not None, "Selbsttest: Zählung " + (m.group(0) if m else "fehlt"))
    if m:
        ok(int(m.group(1)) >= 15 and int(m.group(3)) == 0, "Selbsttest: keine Probleme im Labor")
    ok("Nächster Schritt" in d, "Selbsttest: konkrete nächste Schritte bei Hinweisen")
    # Lesende Schnittstellen
    j = json.loads(b.req("GET", "/api/v1/metriken")[2])
    ok(j["metrik"]["messzeit"] > 0 and 0 <= j["metrik"]["cpu"] <= 1000 and j["platte"]["stufe"] == "D0", "/api/v1/metriken")
    j = json.loads(b.req("GET", "/api/v1/jobs")[2])
    ok(any(x["art"] == "selbsttest" and x["zustand"] == "succeeded" for x in j["jobs"]) and all(not x.get("ergebnis") for x in j["jobs"]), "/api/v1/jobs ohne Ergebnisinhalte")
    # Zustandsänderungen nur mit CSRF und Origin
    ok(b.req("POST", "/ereignis/behoben", {"code": "DIENST_AUSGEFALLEN", "komponente": "system", "param": "caddy"})[0] == 403, "behoben ohne CSRF abgelehnt")
    f = {"csrf": b.csrf("/selbsttest")}
    ok(b.req("POST", "/selbsttest", f, {"Origin": "https://evil.example"})[0] == 403, "Selbsttest mit fremdem Origin abgelehnt")
    # Benachrichtigungen
    s, h, d, _ = b.req("GET", "/benachrichtigungen")
    ok("kein Sammelpostfach" in d and "immer an" in d, "Benachrichtigungen: Zustellweg ehrlich, Sicherheit immer an")
    ok(b.post("/benachrichtigungen", art="sicherheit", an="nein")[0] == 400, "Sicherheitsereignisse nicht abschaltbar")
    ok(weiter(b.post("/benachrichtigungen", art="platte", an="nein")) == (True, "/benachrichtigungen"), "Festplatten-Hinweise abschaltbar")
    ok(">aus<" in b.req("GET", "/benachrichtigungen")[2], "Abschaltung gespeichert")
    b.post("/benachrichtigungen", art="platte", an="ja")


def roh_post(b, path, form):
    """Wie Browser.req, liefert aber die Antwort als Bytes (Archivdownload)."""
    import http.client, socket, urllib.parse
    conn = http.client.HTTPSConnection(s2.ZIEL, 443, context=s2.ctx(), source_address=(b.quelle, 0), timeout=60)
    conn._create_connection = lambda addr, timeout, src: socket.create_connection((s2.ZIEL, 443), timeout, src)
    conn.host = b.host
    h = {"Host": b.host, "User-Agent": "fw-labor-pruefung", "Origin": "https://" + b.host,
         "Content-Type": "application/x-www-form-urlencoded", "Cookie": "; ".join(f"{k}={v}" for k, v in b.cookies.items())}
    conn.request("POST", path, body=urllib.parse.urlencode(form), headers=h)
    r = conn.getresponse()
    data = r.read()
    conn.close()
    return data if r.status == 200 else b""


def warte_archiv(b, ende=120):
    t = time.time() + ende
    while time.time() < t:
        d = b.req("GET", "/sicherung")[2]
        if 'http-equiv="refresh"' not in d:
            return d
        time.sleep(3)
    return d


def phase_sicherung():
    st = json.load(open(ZUSTAND))
    b = s2.anmelden("admin", st)  # Anmeldung mit Faktor gilt fünf Minuten als frische Bestätigung
    if not ok(b is not None, "Anmeldung im Adminbereich"):
        return
    d = b.req("GET", "/sicherung")[2]
    ok("Noch kein Empfängerschlüssel" in d and "Vollbackup ist fällig" in d and "noch keines" in d, "ohne Schlüssel: Hinweis und Vollbackup-Erinnerung")
    s, h, d, _ = b.post("/sicherung/schluessel", "/sicherung")
    m = re.search(r'<p class="geheim">(AGE-SECRET-KEY-1[0-9A-Z]+)</p>', d)
    ok(s == 200 and m is not None and h.get("cache-control") == "no-store", "Schlüsselpaar erzeugt, privater Schlüssel einmal angezeigt (no-store)")
    if not m:
        return
    open("/home/labor/s3-schluessel.txt", "w").write(m.group(1) + "\n")
    ok("AGE-SECRET-KEY" not in b.req("GET", "/sicherung")[2], "privater Schlüssel nicht erneut abrufbar")
    ok(weiter(b.post("/sicherung/erstellen", "/sicherung")) == (True, "/sicherung"), "kleine Sicherung gestartet")
    d = warte_archiv(b)
    ids = re.findall(r'name="id" value="(\d+)"', d)
    ok(len(ids) == 1 and "abrufbar bis" in d, "Archiv bereit, 48 Stunden abrufbar")
    if not ids:
        return
    s, h, data, _ = b.req("POST", "/sicherung/herunterladen", {"csrf": b.csrf("/sicherung"), "id": ids[0]})
    ok(s == 200 and h.get("content-disposition", "").startswith('attachment; filename="familienwoelkchen-sicherung-') and data.startswith("age-encryption.org/v1"),
       "Download nur über die angemeldete Route, verschlüsselt (age)")
    open("/home/labor/s3-sicherung.age", "wb").write(roh_post(b, "/sicherung/herunterladen", {"csrf": b.csrf("/sicherung"), "id": ids[0]}))
    st["archiv"] = ids[0]
    st["cookie_admin"] = b.cookies
    json.dump(st, open(ZUSTAND, "w"))


def phase_abgelaufen():
    st = json.load(open(ZUSTAND))
    b = s2.anmelden("admin", st)
    if not ok(b is not None, "Anmeldung nach Ablauf"):
        return
    d = b.req("GET", "/sicherung")[2]
    ok("nach 48 Stunden gelöscht" in d or "abgelaufen, Zugriff gesperrt" in d, "nach 48 Stunden: Archiv als gelöscht/gesperrt angezeigt")
    s, h, data, _ = b.req("POST", "/sicherung/herunterladen", {"csrf": b.csrf("/sicherung"), "id": st["archiv"]})
    ok(s == 404 and "content-disposition" not in h, "nach 48 Stunden nicht mehr herunterladbar")


if __name__ == "__main__":
    {"einrichten": lambda: phase_einrichten(sys.argv[2]), "betrieb": phase_betrieb, "sicherung": phase_sicherung,
     "abgelaufen": phase_abgelaufen}[sys.argv[1]]()
    print(f"Fehler: {s2.fehler}")
    sys.exit(1 if s2.fehler else 0)
