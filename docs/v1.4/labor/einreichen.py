#!/usr/bin/env python3
"""Submission-Probe gegen Port 465 des Ziels (nur Labor). Meldet je Nachricht
„ANGENOMMEN“ oder den Ablehnungscode mit Text.
  einreichen.py LOGIN PASSWORT ABSENDER EMPFAENGER[,EMPFAENGER…] ANZAHL"""
import smtplib
import ssl
import sys

login, pw, absender, an, anzahl = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4].split(","), int(sys.argv[5])
for i in range(anzahl):
    s = smtplib.SMTP_SSL("127.0.0.1", 465, context=ssl._create_unverified_context(), timeout=60)
    s.login(login, pw)
    body = ("From: %s\r\nTo: %s\r\nSubject: Grenze %d\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"
            "Probe der Versandgrenze.\r\n" % (absender, ", ".join(an), i + 1))
    try:
        abgelehnt = s.sendmail(absender, an, body.encode())
        print("ANGENOMMEN" + (" teilweise " + repr(abgelehnt) if abgelehnt else ""))
    except smtplib.SMTPRecipientsRefused as e:
        c, m = list(e.recipients.values())[0]
        print(c, m.decode(errors="replace"))
    except smtplib.SMTPResponseException as e:
        print(e.smtp_code, e.smtp_error.decode(errors="replace"))
    s.quit()
