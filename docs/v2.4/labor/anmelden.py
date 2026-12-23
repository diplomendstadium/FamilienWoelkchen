#!/usr/bin/env python3
"""Anmeldeprobe gegen IMAP (993) oder Submission (465) des Ziels (nur Labor).
  anmelden.py imap|smtp LOGIN PASSWORT ANZAHL PARALLEL QUELLADRESSE
Ausgabe: JSON mit Zahl der Antworten je Art (ok, falsch, gebremst, gestoert, abbruch, fehler)."""
import collections, concurrent.futures, imaplib, json, smtplib, ssl, sys

art, login, pw, n, par, quelle = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4]), int(sys.argv[5]), sys.argv[6]
ZIEL = "198.51.100.10"
ctx = ssl._create_unverified_context()


class Imap(imaplib.IMAP4_SSL):
    def _create_socket(self, timeout):
        import socket
        return ctx.wrap_socket(socket.create_connection((ZIEL, 993), 60, (quelle, 0)), server_hostname="mail.familie.test")


def antwort(t):
    if "Fehlversuche" in t:
        return "gebremst"
    if "AUTHENTICATIONFAILED" in t or t.startswith("535"):
        return "falsch"
    return "gestoert:" + t[:80]


def eine(_):
    try:
        if art == "imap":
            m = Imap(ZIEL, 993, ssl_context=ctx)
            try:
                m.login(login, pw)
                m.logout()
                return "ok"
            except imaplib.IMAP4.abort as e:
                return "abbruch:" + str(e)[:60]
            except imaplib.IMAP4.error as e:
                return antwort(str(e))
        s = smtplib.SMTP_SSL(ZIEL, 465, context=ctx, timeout=60, source_address=(quelle, 0))
        try:
            s.login(login, pw)
            s.quit()
            return "ok"
        except smtplib.SMTPAuthenticationError as e:
            return antwort("%d %s" % (e.smtp_code, e.smtp_error.decode(errors="replace")))
    except Exception as e:
        return "fehler:" + type(e).__name__


with concurrent.futures.ThreadPoolExecutor(par) as ex:
    print(json.dumps(collections.Counter(ex.map(eine, range(n)))))
