#!/usr/bin/env python3
"""Ruft eine Operation am VPN- oder DNS-Socket auf (nur Labor, als root).
Aufruf: sock.py vpn|dns OP [ARGS_JSON]"""
import json
import socket
import sys

pfad = {"vpn": "/run/familienwoelkchen-wg/vpn.sock", "dns": "/run/familienwoelkchen-dns/dns.sock"}[sys.argv[1]]
args = json.loads(sys.argv[3]) if len(sys.argv) > 3 else {}
s = socket.socket(socket.AF_UNIX)
s.settimeout(150)
s.connect(pfad)
s.sendall((json.dumps({"v": 1, "op": sys.argv[2], "args": args}) + "\n").encode())
b = b""
while not b.endswith(b"\n"):
    c = s.recv(65536)
    if not c:
        break
    b += c
print(b.decode().strip())
