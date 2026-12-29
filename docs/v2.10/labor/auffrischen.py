#!/usr/bin/python3 -I
"""Ersetzt in geraete.json, was seit der v2.9-Abnahme abgelaufen ist (nur Labor, Ziel-VM, root).

Aufruf: auffrischen.py < geraete.json > neu.json   (GPS-Link, Einladungscode, Name dafür)
"""
import glob
import json
import sqlite3
import subprocess
import sys
import time

g = json.load(sys.stdin)
db = sqlite3.connect(glob.glob("/var/lib/familienwoelkchen-ortung/*.db")[0])
tab = [r[0] for r in db.execute("SELECT name FROM sqlite_master WHERE type='table'") if r[0] in ("geraet", "device")][0]
gid = db.execute(f"SELECT id FROM {tab} LIMIT 1").fetchone()[0]
r = subprocess.run(["sudo", "-u", "fw-gps", "curl", "-s", "--unix-socket", "/run/familienwoelkchen-ortung/api.sock", "-H", "Content-Type: application/json",
                    "-d", json.dumps({"geraet": gid, "stunden": 24}), "http://x/v1/freigeben"], capture_output=True, text=True)
g["gps_link"] = "/ort/" + json.loads(r.stdout)["daten"]["token"]
r = subprocess.run(["sudo", "-u", "fw-admin", "python3", "-", "lernen", "stapel.anlegen", json.dumps({"bezeichnung": "Klasse 4a", "anzahl": 1})],
                   stdin=open("/home/labor/sock.py"), capture_output=True, text=True)
# Nur Buchstaben: Namen, die sich bloß in Ziffern unterscheiden, gelten als zu ähnlich.
g["neuer_name"] = "kind_" + "".join(chr(97 + int(z)) for z in str(int(time.time()))[-7:])
g["code"] = json.loads(r.stdout)["daten"]["codes"][0]
print(json.dumps(g))
