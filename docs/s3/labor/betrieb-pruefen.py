#!/usr/bin/python3 -I
"""Laborprüfung der Betriebsseiten des Adminbereichs von außen (S3, nur Labor).

Läuft auf der Infrastruktur-VM neben verwaltung-pruefen.py (S2), dessen
Browser, oathtool-Anbindung und Einrichtungsablauf es wiederverwendet.
Zustand in /home/labor/s3-zustand.json (Labor-Testdaten).

Aufruf: betrieb-pruefen.py PHASE [ZUGANGSDATEN.json]
Phasen: einrichten, betrieb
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


if __name__ == "__main__":
    {"einrichten": lambda: phase_einrichten(sys.argv[2]), "betrieb": phase_betrieb}[sys.argv[1]]()
    print(f"Fehler: {s2.fehler}")
    sys.exit(1 if s2.fehler else 0)
