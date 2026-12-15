#!/usr/bin/env python3
# Nachgebildete API von osv.dev für den Lückenabgleich im Labor (nur Labor,
# v1.10). Läuft auf der Infrastruktur-VM; das Laborprofil der Ziel-VM zeigt
# mit osv_url hierher. Drei erfundene Kennungen:
#   LABOR-GO-STD   stdlib, betrifft net/http (im Programm enthalten)
#   LABOR-GO-HTML  golang.org/x/net, betrifft nur golang.org/x/net/html
#                  (nicht einkompiliert: „kein Handlungsbedarf“)
#   LABOR-NPM-WS   npm-Paket ws (Etherpad)
# Jede Abfrage wird mit Name und Version in abfragen.log protokolliert.
#   osv-labor.py ADRESSE PORT VERZEICHNIS
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

FUNDE = {
    ("Go", "stdlib"): ["LABOR-GO-STD"],
    ("Go", "golang.org/x/net"): ["LABOR-GO-HTML"],
    ("npm", "ws"): ["LABOR-NPM-WS"],
}


def go(name, pfad, schwere):
    return {"affected": [{"package": {"name": name, "ecosystem": "Go"},
                          "ecosystem_specific": {"imports": [{"path": pfad}]}}],
            "database_specific": {"severity": schwere}}


DETAILS = {
    "LABOR-GO-STD": go("stdlib", "net/http", "HIGH"),
    "LABOR-GO-HTML": go("golang.org/x/net", "golang.org/x/net/html", "MODERATE"),
    "LABOR-NPM-WS": {"affected": [{"package": {"name": "ws", "ecosystem": "npm"}}],
                     "database_specific": {"severity": "HIGH"}},
}

verzeichnis = sys.argv[3]


class Handler(BaseHTTPRequestHandler):
    def antwort(self, code, daten):
        b = json.dumps(daten).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_POST(self):
        if self.path != "/v1/querybatch":
            return self.antwort(404, {})
        n = int(self.headers.get("Content-Length", "0"))
        qs = json.loads(self.rfile.read(n))["queries"]
        with open(verzeichnis + "/abfragen.log", "a") as f:
            for q in qs:
                f.write("%s %s %s\n" % (q["package"]["ecosystem"], q["package"]["name"], q["version"]))
        res = []
        for q in qs:
            ids = FUNDE.get((q["package"]["ecosystem"], q["package"]["name"]), [])
            res.append({"vulns": [{"id": i} for i in ids]} if ids else {})
        self.antwort(200, {"results": res})

    def do_GET(self):
        i = self.path.removeprefix("/v1/vulns/")
        if i in DETAILS:
            return self.antwort(200, dict(DETAILS[i], id=i))
        self.antwort(404, {})

    def log_message(self, *a):
        pass


ThreadingHTTPServer((sys.argv[1], int(sys.argv[2])), Handler).serve_forever()
