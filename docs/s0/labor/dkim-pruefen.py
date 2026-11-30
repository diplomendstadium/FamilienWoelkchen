"""Unabhängige DKIM-Prüfung (dkimpy) einer zugestellten Mail gegen den Labor-Schlüssel.
Aufruf: python3 -I dkim-pruefen.py MAILDATEI TXT-DATEI"""
import sys, dkim
msg = open(sys.argv[1], "rb").read()
txt = open(sys.argv[2], "rb").read().strip()
def dns(name, timeout=5):
    return txt if name == b"fw1._domainkey.labor.test." else None
print("DKIM gültig" if dkim.verify(msg, dnsfunc=dns) else "DKIM UNGÜLTIG")
