#!/usr/bin/python3 -I
"""Holt Verwaltungsseiten für die Bildschirmfotos des README (nur Labor).

Läuft auf der Infrastruktur-VM mit dem Browser aus docs/s2/labor/
verwaltung-pruefen.py: richtet die Zugänge der Laborinstallation ein (Erstwechsel,
TOTP über oathtool) und speichert die Seiten als HTML. Statt des Stylesheets steht
darin die Marke <!--STIL-->; bilder.sh setzt je Erscheinungsbild das echte ein.
Aufruf: bilder.py ZUGANGSDATEN.json AUSGABEVERZEICHNIS dienst:pfad:datei…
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
for zeile in open(zd):
    e = json.loads(zeile)
    m = re.match(r"https://(admin|mail|vpn)\.", e.get("adresse", ""))
    if m:
        initial[m.group(1)] = e["passwort"]
browser = {}
for s in seiten:
    dienst, pfad, datei = s.split(":")
    if dienst not in browser:
        b = s2.Browser(dienst + "." + s2.DOMAIN, quelle="198.51.100.2")
        seed, _ = s2.einrichten(b, initial[dienst], "labor-bilder-passwort-v25-" + dienst)
        if not seed:
            raise SystemExit(f"{dienst}: Einrichtung fehlgeschlagen")
        browser[dienst] = b
    st, _, d, _ = browser[dienst].req("GET", pfad)
    if st != 200:
        raise SystemExit(f"{dienst}{pfad}: Status {st}")
    d, n = re.subn(r'<link rel="stylesheet"[^>]*>', "<!--STIL-->", d, count=1)
    d = re.sub(r"<script[^>]*></script>|<meta http-equiv=\"refresh\"[^>]*>", "", d)
    if n != 1:
        raise SystemExit(f"{dienst}{pfad}: kein Stylesheet")
    open(os.path.join(aus, datei + ".html"), "w").write(d)
    print("gespeichert", datei)
