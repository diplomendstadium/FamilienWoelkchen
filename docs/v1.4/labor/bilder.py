#!/usr/bin/python3 -I
"""Holt Verwaltungsseiten für die Bildschirmfotos des README (nur Labor).

Läuft auf der Infrastruktur-VM mit dem Browser aus docs/s2/labor/
verwaltung-pruefen.py: richtet den Zugang der VPN- und der Adminverwaltung mit
den Initialpasswörtern einer Laborinstallation ein (Erstwechsel, TOTP über
oathtool) und speichert die Seiten mit eingebettetem Stylesheet als HTML, damit
Chromium sie ohne Sitzung darstellen kann.
Aufruf: bilder.py ZUGANGSDATEN.json AUSGABEVERZEICHNIS SEITE…
  SEITE: dienst:pfad:datei, etwa vpn:/anbieter:vpn-anbieter
"""
import importlib.util
import json
import os
import re
import sys

spec = importlib.util.spec_from_file_location("s2", "/home/labor/verwaltung-pruefen.py")
s2 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s2)

zd, aus, seiten = sys.argv[1], sys.argv[2], sys.argv[3:]
initial = {}
for line in open(zd):
    e = json.loads(line)
    m = re.match(r"https://(admin|mail|vpn)\.", e.get("adresse", ""))
    if m:
        initial[m.group(1)] = e["passwort"]
os.makedirs(aus, exist_ok=True)
browser = {}
for s in seiten:
    dienst, pfad, datei = s.split(":")
    b = browser.get(dienst)
    if b is None:
        b = s2.Browser(dienst + "." + s2.DOMAIN, quelle="198.51.100.2")
        seed, _ = s2.einrichten(b, initial[dienst], "labor-bilder-passwort-v14-" + dienst)
        if not seed:
            raise SystemExit(f"{dienst}: Einrichtung fehlgeschlagen")
        browser[dienst] = b
    st, h, d, _ = b.req("GET", pfad)
    if st != 200:
        raise SystemExit(f"{dienst}{pfad}: Status {st}")
    css = b.req("GET", "/stil.css")[2]
    d = re.sub(r'<link rel="stylesheet"[^>]*>', "<style>" + css.replace("\\", "\\\\") + "</style>", d, count=1)
    open(os.path.join(aus, datei + ".html"), "w").write(d)
    print("gespeichert", datei)
