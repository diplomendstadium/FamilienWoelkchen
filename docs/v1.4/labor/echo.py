#!/usr/bin/env python3
"""Antwortet auf GET mit der Absenderadresse (nur Labor): zeigt, über welchen
Weg ein Gerät ins Netz kommt. Aufruf: echo.py ADRESSE PORT"""
import http.server
import sys


class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        b = (self.client_address[0] + "\n").encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def log_message(self, *a):
        pass


http.server.ThreadingHTTPServer((sys.argv[1], int(sys.argv[2])), H).serve_forever()
