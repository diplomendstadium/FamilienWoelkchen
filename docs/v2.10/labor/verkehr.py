#!/usr/bin/python3 -I
"""Verkehr zweier unterscheidbarer Geräte und Auswertung beim Anbieter (nur Labor).

  verkehr.py senden ios|windows    im Netznamensraum eines Testgeräts: TCP und UDP mit den
                                   Merkmalen des Systems (TTL, DSCP, DF, feste Quellports)
  verkehr.py lesen DATEI           Mitschnitt (pcap, Rohpakete) auf der Anbieter-VM: was der
                                   Anbieter je Richtung nach außen sieht
"""
import json
import socket
import struct
import sys
import time

ZIEL = "1.1.1.1"
ART = {"ios": {"ttl": 64, "tos": 0x00, "ports": range(40000, 40004), "df": True},
       "windows": {"ttl": 128, "tos": 0x48, "ports": range(50000, 50004), "df": False}}


def senden(a):
    fertig = 0
    for p in a["ports"]:
        for art in (socket.SOCK_STREAM, socket.SOCK_DGRAM):
            s = socket.socket(socket.AF_INET, art)
            s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            s.setsockopt(socket.IPPROTO_IP, socket.IP_TTL, a["ttl"])
            s.setsockopt(socket.IPPROTO_IP, socket.IP_TOS, a["tos"])
            s.setsockopt(socket.IPPROTO_IP, 10, 2 if a["df"] else 0)  # IP_MTU_DISCOVER
            s.settimeout(8)
            s.bind(("", p))
            try:
                if art == socket.SOCK_STREAM:
                    s.connect((ZIEL, 80))
                    s.sendall(b"HEAD / HTTP/1.0\r\nHost: one.one.one.one\r\n\r\n")
                    fertig += s.recv(12).startswith(b"HTTP/1.")
                else:
                    for _ in range(3):
                        s.sendto(b"\0" * 20, (ZIEL, 3478))
            except OSError as e:
                print("Verbindung:", e, file=sys.stderr)
            s.close()
            time.sleep(0.05)
    print(fertig)


def lesen(datei):
    b = open(datei, "rb").read()
    e = "<" if b[:4] == b"\xd4\xc3\xb2\xa1" else ">"
    if struct.unpack(e + "I", b[20:24])[0] not in (12, 101):
        sys.exit("unerwarteter Verbindungstyp")
    i, r = 24, {"pakete": 0, "absender": set(), "ttl": set(), "tos": set(), "zeitstempel": 0, "syn": 0,
                "geraeteports": 0, "ports_unter_1024": 0, "df_mit_id": 0, "id_folgen": 0}
    letzte = None
    while i + 16 <= len(b):
        n = struct.unpack(e + "I", b[i + 8:i + 12])[0]
        p, i = b[i + 16:i + 16 + n], i + 16 + n
        if p[0] >> 4 != 4 or socket.inet_ntoa(p[16:20]) != ZIEL or p[9] not in (6, 17):
            continue
        kopf = (p[0] & 15) * 4
        r["pakete"] += 1
        r["absender"].add(socket.inet_ntoa(p[12:16]))
        r["ttl"].add(p[8])
        r["tos"].add(p[1])
        kennung, flags = struct.unpack(">HH", p[4:8])
        if flags & 0x4000:
            r["df_mit_id"] += kennung != 0
        else:
            r["id_folgen"] += letzte is not None and 0 < (kennung - letzte) % 65536 < 4
            letzte = kennung
        port = struct.unpack(">H", p[kopf:kopf + 2])[0]
        r["geraeteports"] += any(port in a["ports"] for a in ART.values())
        r["ports_unter_1024"] += port < 1024
        if p[9] == 6 and p[kopf + 13] & 2:
            r["syn"] += 1
            o, ende = kopf + 20, kopf + (p[kopf + 12] >> 4) * 4
            while o < ende and p[o] != 0:
                if p[o] == 1:
                    o += 1
                    continue
                r["zeitstempel"] += p[o] == 8
                o += max(p[o + 1], 2)
    print(json.dumps({k: sorted(v) if isinstance(v, set) else v for k, v in r.items()}))


if sys.argv[1] == "senden":
    senden(ART[sys.argv[2]])
else:
    lesen(sys.argv[2])
