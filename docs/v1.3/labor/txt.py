#!/usr/bin/env python3
"""Fragt einen TXT-Eintrag beim lokalen Resolver 127.0.0.1:53 ab (nur Labor,
ohne dig). Aufruf: txt.py NAME – gibt die Texte aus, sonst nichts."""
import random
import socket
import struct
import sys

name = sys.argv[1].rstrip(".")
qid = random.randrange(65536)
q = struct.pack(">HHHHHH", qid, 0x0100, 1, 0, 0, 0)
q += b"".join(bytes([len(l)]) + l.encode() for l in name.split(".")) + b"\0" + struct.pack(">HH", 16, 1)
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(5)
s.sendto(q, ("127.0.0.1", 53))
r = s.recv(4096)
an = struct.unpack(">H", r[6:8])[0]
i = 12
while r[i]:
    i += r[i] + 1
i += 5
for _ in range(an):
    if r[i] & 0xC0 == 0xC0:
        i += 2
    else:
        while r[i]:
            i += r[i] + 1
        i += 1
    typ, _, _, rdl = struct.unpack(">HHIH", r[i:i + 10])
    i += 10
    if typ == 16:
        j, t = i, []
        while j < i + rdl:
            t.append(r[j + 1:j + 1 + r[j]].decode())
            j += 1 + r[j]
        print('"' + "".join(t) + '"')
    i += rdl
