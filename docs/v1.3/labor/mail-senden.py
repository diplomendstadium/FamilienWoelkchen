#!/usr/bin/env python3
"""SMTP-Proben gegen Port 25 des Ziels (nur Labor).
  mail-senden.py senden EMPFAENGER… BETREFF   Mail an einen oder mehrere Empfänger
  mail-senden.py orcpt EMPFAENGER ORCPT       RCPT mit ORCPT-Parameter; meldet den Code"""
import os
import smtplib
import sys

ZIEL = os.environ.get("ZIEL", "198.51.100.10")
s = smtplib.SMTP(ZIEL, 25, local_hostname="ns1.familie.test", timeout=60)
s.ehlo("ns1.familie.test")
if s.has_extn("starttls"):
    import ssl
    ctx = ssl.create_default_context()
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    s.starttls(context=ctx)
    s.ehlo("ns1.familie.test")
if sys.argv[1] == "senden":
    *an, betreff = sys.argv[2:]
    body = ("From: Labor <labor@absender.example>\r\nTo: %s\r\nSubject: %s\r\n"
            "Content-Type: text/plain; charset=utf-8\r\n\r\nInhalt der Labormail.\r\n" % (", ".join(an), betreff))
    print(s.sendmail("labor@absender.example", an, body.encode()))
    print("GESENDET")
else:
    print("DSN" if s.has_extn("dsn") else "KEIN_DSN")
    s.mail("labor@absender.example")
    code, msg = s.docmd("RCPT TO:<%s> ORCPT=rfc822;%s" % (sys.argv[2], sys.argv[3]))
    print(code, msg.decode(errors="replace"))
s.quit()
