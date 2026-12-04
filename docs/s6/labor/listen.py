#!/usr/bin/env python3
"""HTTPS-Listenserver für die S6-Abnahme (nur Labor): liefert die Dateien aus
VERZEICHNIS unter https://listen.familie.test/ mit einem Laborzertifikat.
Aufruf: listen.py ADRESSE VERZEICHNIS ZERT SCHLUESSEL"""
import functools
import http.server
import ssl
import sys

addr, verz, zert, key = sys.argv[1:5]
h = functools.partial(http.server.SimpleHTTPRequestHandler, directory=verz)
srv = http.server.ThreadingHTTPServer((addr, 443), h)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain(zert, key)
srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
srv.serve_forever()
