#!/usr/bin/python3 -I
"""Laborprofil der Ziel-VM ändern (nur Labor, Testbuild): profil-setzen.py SCHLUESSEL JSONWERT
JSONWERT null entfernt den Schlüssel."""
import json, sys
p = "/etc/familienwoelkchen/testlabor.json"
d = json.load(open(p))
v = json.loads(sys.argv[2])
if v is None:
    d.pop(sys.argv[1], None)
else:
    d[sys.argv[1]] = v
json.dump(d, open(p, "w"))
