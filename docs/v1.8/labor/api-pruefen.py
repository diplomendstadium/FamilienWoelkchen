#!/usr/bin/env python3
"""Prüft die Schnittstelle der Lernspiele von außen (nur Labor, Infrastruktur-VM).

Aufruf: api-pruefen.py TEIL ZUSTAND.json [ARGS …]
  teil1 CODE1 CODE2 FRAGE   Konten anlegen, Regeln, Schutz, Antworten, Bestenliste
  teil2 NEUES_PASSWORT      nach dem Passwort des Admins: Sitzung beendet, Anmeldung
  teil3                     nach der Selbstlöschung: Anmeldung stellt das Konto wieder her
Jede Zeile beginnt mit OK oder FEHLER; Sitzungen liegen in ZUSTAND.json.
Verbindet zu 198.51.100.10 mit dem Namen lernen.familie.test und der Labor-CA.
"""
import http.client
import json
import socket
import ssl
import sys

IP, HOST = "198.51.100.10", "lernen.familie.test"
ORIGIN = "https://" + HOST
CA = "/home/labor/pebble.pem"
PW1, PW2 = "sonne-mond-1", "regen-wind-2"
N1, N2 = "labor_ole8", "labor_zwei"


class Verbindung(http.client.HTTPSConnection):
    def connect(self):
        roh = socket.create_connection((IP, 443), self.timeout)
        self.sock = self._context.wrap_socket(roh, server_hostname=HOST)


def anfrage(methode, weg, koerper=None, cookie=None, origin=ORIGIN, typ="application/json", roh=None):
    ctx = ssl.create_default_context(cafile=CA)
    c = Verbindung(HOST, 443, context=ctx, timeout=30)
    kopf = {"Host": HOST}
    if origin:
        kopf["Origin"] = origin
    if cookie:
        kopf["Cookie"] = cookie
    daten = None
    if roh is not None:
        daten = roh
    elif koerper is not None:
        daten = json.dumps(koerper).encode()
    if daten is not None:
        kopf["Content-Type"] = typ
    c.request(methode, weg, body=daten, headers=kopf)
    r = c.getresponse()
    text = r.read()
    neu = None
    for k, v in r.getheaders():
        if k.lower() == "set-cookie" and v.startswith("__Host-fw-lernen="):
            neu = v.split(";", 1)[0]
    try:
        js = json.loads(text) if text else None
    except ValueError:
        js = None
    return r.status, js, neu, dict((k.lower(), v) for k, v in r.getheaders())


fehler = 0


def pruef(ok, text):
    global fehler
    print(("OK      " if ok else "FEHLER  ") + text)
    if not ok:
        fehler += 1


def teil1(zustand, code1, code2, frage):
    s, js, _, kopf = anfrage("GET", "/")
    csp = kopf.get("content-security-policy", "")
    pruef(s == 200 and "default-src 'none'" in csp and "frame-ancestors 'none'" in csp,
          "Übersicht über HTTPS mit Labor-CA, CSP ohne fremde Quellen")
    s, _, _, kopf = anfrage("GET", "/einmaleins.html")
    csp = kopf.get("content-security-policy", "")
    pruef(s == 200 and "require-trusted-types-for 'script'" in csp and "trusted-types fw-lernen" in csp
          and "unsafe-inline" not in csp, "1x1-Trainer mit Trusted Types und ohne unsafe-inline")
    s, js, _, _ = anfrage("GET", "/api/sitzung")
    pruef(s == 200 and bool(js) and js.get("angemeldet") is False, "ohne Cookie nicht angemeldet")
    s, _, _, _ = anfrage("GET", "/api/einmaleins/bestenliste")
    pruef(s == 401, f"Bestenliste ohne Anmeldung abgewiesen ({s})")

    s, js, k1, _ = anfrage("POST", "/api/konto", {"name": N1, "passwort": PW1, "code": code1})
    pruef(s == 200 and k1, f"Konto {N1} mit Einladungscode angelegt ({s})")
    s, js, _, _ = anfrage("POST", "/api/konto", {"name": "labor_neu", "passwort": PW1, "code": code1})
    pruef(s >= 400, f"derselbe Code ein zweites Mal abgewiesen ({s}: {js and js.get('fehler')})")
    s, js, _, _ = anfrage("POST", "/api/konto", {"name": "LABOR_0LE8", "passwort": PW1, "code": code2})
    pruef(s >= 400, f"Name mit gleicher Grundform (LABOR_0LE8) abgewiesen ({s})")
    s, js, _, _ = anfrage("POST", "/api/konto", {"name": "kleiner_furz", "passwort": PW1, "code": code2})
    pruef(s >= 400, f"gesperrtes Wort als Teil des Namens abgewiesen ({s})")
    s, js, _, _ = anfrage("POST", "/api/konto", {"name": "labor_kurz", "passwort": "abc12", "code": code2})
    pruef(s >= 400, f"Passwort mit 5 Zeichen abgewiesen ({s})")
    s, js, _, _ = anfrage("POST", "/api/konto", {"name": "labor_x", "passwort": PW1, "code": "AAAA-BBBB-CCCC"})
    pruef(s >= 400, f"unbekannter Code abgewiesen ({s})")

    # Schutz der Schnittstelle
    s, _, _, _ = anfrage("POST", "/api/anmelden", {"name": N1, "passwort": PW1}, origin="https://boese.test")
    pruef(s == 403, f"fremder Origin abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/anmelden", {"name": N1, "passwort": PW1}, origin=None)
    pruef(s == 403, f"ohne Origin abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/anmelden", {"name": N1, "passwort": PW1}, typ="text/plain")
    pruef(s in (400, 415), f"falscher Content-Type abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/anmelden", roh=json.dumps({"name": N1, "passwort": "x" * 5000}).encode())
    pruef(s in (400, 413), f"Körper über 4 KiB abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/anmelden", roh=b'{"name":"%s","passwort":"%s","admin":true}' % (N1.encode(), PW1.encode()))
    pruef(s == 400, f"unbekanntes Feld abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/anmelden", roh=b'{"name":"a","name":"%s","passwort":"%s"}' % (N1.encode(), PW1.encode()))
    pruef(s == 400, f"doppeltes Feld abgewiesen ({s})")
    s, _, _, _ = anfrage("POST", "/api/einmaleins/antwort", {"aufgabe": "mul-3-99", "antwort": 297}, cookie=k1)
    pruef(s == 400, f"unbekannte Aufgabe abgewiesen ({s})")

    # Zehn Antworten: Übungstag, Bestenliste
    heute = 0
    for b in range(1, 11):
        s, js, _, _ = anfrage("POST", "/api/einmaleins/antwort", {"aufgabe": f"mul-3-{b}", "antwort": 3 * b}, cookie=k1)
        if s == 200:
            heute = js["heute"]
    pruef(heute == 10, f"zehn Antworten angenommen (heute {heute})")
    s, js, _, _ = anfrage("GET", "/api/einmaleins/stand", cookie=k1)
    pruef(s == 200, "Spielstand des Kontos lesbar")
    s, js, _, _ = anfrage("POST", "/api/erdkundig/antwort", {"frage": frage, "richtig": True}, cookie=k1)
    pruef(s == 200, f"Erdkundig nimmt eine Antwort an ({s})")
    s, js, k2, _ = anfrage("POST", "/api/konto", {"name": N2, "passwort": PW2, "code": code2})
    pruef(s == 200 and k2, f"zweites Konto {N2} angelegt ({s})")
    s, js, _, _ = anfrage("GET", "/api/einmaleins/bestenliste", cookie=k2)
    namen = json.dumps(js, ensure_ascii=False)
    pruef(s == 200 and N1 in namen and N2 not in namen,
          f"Bestenliste für Angemeldete: {N1} (Übungstag) ja, {N2} (ohne) nein")
    s, js, _, _ = anfrage("GET", "/api/erdkundig/bestenliste", cookie=k2)
    pruef(s == 200 and N1 not in json.dumps(js, ensure_ascii=False),
          "Erdkundig-Bestenliste erst nach einem Übungstag dort")
    json.dump({"k1": k1, "k2": k2}, open(zustand, "w"))


def teil2(zustand, neu):
    z = json.load(open(zustand))
    s, js, _, _ = anfrage("GET", "/api/sitzung", cookie=z["k1"])
    pruef(s == 200 and js and js.get("angemeldet") is False, "neues Passwort durch den Admin beendet die Sitzung")
    s, _, _, _ = anfrage("POST", "/api/anmelden", {"name": N1, "passwort": PW1})
    pruef(s == 401, f"altes Passwort gilt nicht mehr ({s})")
    s, _, k1, _ = anfrage("POST", "/api/anmelden", {"name": "LABOR_OLE8", "passwort": neu})
    pruef(s == 200 and k1, f"Anmeldung mit neuem Passwort, Name in anderer Schreibweise ({s})")
    s, _, _, _ = anfrage("POST", "/api/konto/loeschen", {"passwort": PW2}, cookie=z["k2"])
    pruef(s == 200, f"{N2} löscht sein Konto selbst ({s})")
    s, js, _, _ = anfrage("GET", "/api/einmaleins/bestenliste", cookie=k1)
    pruef(s == 200 and N2 not in json.dumps(js, ensure_ascii=False), "selbst gelöschtes Konto nicht in der Bestenliste")
    z["k1"] = k1
    json.dump(z, open(zustand, "w"))


def teil3(zustand):
    s, js, k2, _ = anfrage("POST", "/api/anmelden", {"name": N2, "passwort": PW2})
    pruef(s == 200 and k2, f"Anmeldung binnen 24 Stunden stellt {N2} wieder her ({s})")


if __name__ == "__main__":
    teil, zustand = sys.argv[1], sys.argv[2]
    {"teil1": lambda: teil1(zustand, *sys.argv[3:6]), "teil2": lambda: teil2(zustand, sys.argv[3]),
     "teil3": lambda: teil3(zustand)}[teil]()
    sys.exit(1 if fehler else 0)
