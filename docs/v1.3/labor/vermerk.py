#!/usr/bin/env python3
"""Liest eine Mail aus `doveadm fetch text` (nur Labor) und gibt die
dekodierte Kopfzeile X-FamilienWoelkchen-Empfangen und den ersten Textteil aus:
  KOPF <Text oder ->
  TEIL1 <erste Zeile des ersten Textteils>"""
import email
import email.header
import email.policy
import sys

roh = open(sys.argv[1], "rb").read()
if roh.startswith(b"text:\n"):
    roh = roh[len(b"text:\n"):]
m = email.message_from_bytes(roh, policy=email.policy.default)
k = m.get("X-FamilienWoelkchen-Empfangen")
print("KOPF", " ".join(str(k).split()) if k else "-")
teil = next((p for p in m.walk() if p.get_content_type() == "text/plain"), None)
print("TEIL1", " ".join(teil.get_content().split()) if teil else "-")
