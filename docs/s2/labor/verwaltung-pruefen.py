#!/usr/bin/python3 -I
"""Laborprüfung der Verwaltungsoberflächen von außen (S2, nur Labor).

Läuft auf der Infrastruktur-VM und spricht über Caddy mit dem Zielserver,
wie ein Browser: Cookies, CSRF-Felder, Origin. TOTP-Codes erzeugt oathtool
(eine von pquerna/otp unabhängige Implementierung). Zustand zwischen den
Phasen liegt in /home/labor/s2-zustand.json (Labor-Testdaten, keine echten
Zugangsdaten).

Aufruf: verwaltung-pruefen.py PHASE [ZUGANGSDATEN.json]
Phasen: einrichten, kontingent, nach-reset, nach-neustart, broker-aus
"""
import http.client
import json
import re
import socket
import ssl
import subprocess
import sys
import time
import urllib.parse

ZIEL = "198.51.100.10"
DOMAIN = "familie.test"
CA = "/tmp/pebble-root.pem"
ZUSTAND = "/home/labor/s2-zustand.json"
OEFFENTLICH = "198.51.100.2"
TUNNEL = "198.51.100.3"
fehler = 0


def ok(bed, text):
    global fehler
    print(("OK      " if bed else "FEHLER  ") + text, flush=True)
    if not bed:
        fehler += 1
    return bed


def ctx():
    c = ssl.create_default_context(cafile=CA)
    return c


# Je Browser eine eigene Labor-Quelladresse (Aliase .20 bis .59 auf der
# Infrastruktur-VM), damit Funktionsprüfungen nicht am Kontingent je Quelle
# scheitern; die Kontingentphase verwendet bewusst eine feste Adresse.
_pool = iter(f"198.51.100.{i}" for i in range(20, 60))


class Browser:
    def __init__(self, host, quelle=None):
        self.host, self.quelle, self.cookies = host, quelle or next(_pool), {}

    def req(self, method, path, form=None, header=None):
        conn = http.client.HTTPSConnection(ZIEL, 443, context=ctx(), source_address=(self.quelle, 0), timeout=20)
        # SNI und Hostheader: der echte Name, Verbindung zur Labor-IP.
        conn._create_connection = lambda addr, timeout, src: socket.create_connection((ZIEL, 443), timeout, src)
        conn.host = self.host
        h = {"Host": self.host, "User-Agent": "fw-labor-pruefung"}
        if self.cookies:
            h["Cookie"] = "; ".join(f"{k}={v}" for k, v in self.cookies.items())
        body = None
        if form is not None:
            body = urllib.parse.urlencode(form)
            h["Content-Type"] = "application/x-www-form-urlencoded"
            h["Origin"] = "https://" + self.host
        h.update(header or {})
        conn.request(method, path, body=body, headers=h)
        r = conn.getresponse()
        data = r.read().decode("utf-8", "replace")
        for k, v in r.getheaders():
            if k.lower() == "set-cookie":
                name, _, rest = v.partition("=")
                val = rest.split(";", 1)[0]
                if "Max-Age=0" in v or val == "":
                    self.cookies.pop(name, None)
                else:
                    self.cookies[name] = val
        conn.close()
        return r.status, dict((k.lower(), v) for k, v in r.getheaders()), data, r.getheaders()

    def csrf(self, path):
        s, h, d, _ = self.req("GET", path)
        m = re.search(r'name="csrf" value="([^"]+)"', d)
        if not m:
            raise SystemExit(f"kein CSRF-Token auf {self.host}{path} (Status {s}, {h.get('location')})")
        return m.group(1)

    def post(self, path, formseite=None, **felder):
        f = {"csrf": self.csrf(formseite or path)}
        f.update(felder)
        return self.req("POST", path, f)


def oath(seed, offset=0):
    return subprocess.run(["oathtool", "--totp", "-b", "-N", f"now {offset:+d} seconds" if offset else "now", seed],
                          capture_output=True, text=True, check=True).stdout.strip()


def warte_neuer_schritt():
    time.sleep(31 - (time.time() % 30))


def weiter(r):
    return r[0] == 303, r[1].get("location", "")


def einrichten(b, initial, neu):
    s = b.post("/anmelden", benutzer="hausmeister", passwort=initial)
    if not ok(weiter(s) == (True, "/einrichtung/passwort"), f"{b.host}: Initialpasswort führt zum Erstwechsel"):
        return None, None
    s = b.req("GET", "/")
    ok(weiter(s) == (True, "/einrichtung/passwort"), f"{b.host}: vor dem Erstwechsel keine Übersicht")
    s = b.post("/einrichtung/passwort", neu=neu, neu2=neu)
    ok(weiter(s) == (True, "/einrichtung/faktor"), f"{b.host}: Erstwechsel führt zur TOTP-Einrichtung")
    s, h, d, _ = b.req("GET", "/einrichtung/faktor")
    seed = re.search(r'<p class="geheim">([A-Z2-7 ]+)</p>', d).group(1).replace(" ", "")
    q = b.req("GET", "/einrichtung/faktor/qr.png")
    ok(q[0] == 200 and q[1].get("content-type") == "image/png" and q[1].get("cache-control") == "no-store", f"{b.host}: QR-Code lokal, no-store")
    b.aktivierungscode = oath(seed)
    s = b.post("/einrichtung/faktor", code=b.aktivierungscode)
    ok(weiter(s) == (True, "/einrichtung/codes"), f"{b.host}: TOTP mit oathtool bestätigt")
    s, h, d, _ = b.req("GET", "/einrichtung/codes")
    codes = re.findall(r"<li>([A-Z2-7]{4}(?:-[A-Z2-7]{4}){6})</li>", d)
    ok(len(codes) == 10, f"{b.host}: zehn Wiederherstellungscodes einmal angezeigt")
    ok(weiter(b.req("GET", "/einrichtung/codes")) == (True, "/"), f"{b.host}: Codes nicht erneut abrufbar")
    return seed, codes


def phase_einrichten(zugangsdaten):
    z = {}
    for line in open(zugangsdaten):
        e = json.loads(line)
        z[e["adresse"].split("//")[1].split(".")[0]] = e["passwort"]
    ok(sorted(z) == ["admin", "mail", "vpn"] and len(set(z.values())) == 3, "drei getrennte Initialpasswörter")
    ok(all(len(p) >= 32 for p in z.values()), "Initialpasswörter mindestens 32 Zeichen")
    # Startseite und Platzhalter
    for host in (DOMAIN, "www." + DOMAIN):
        s, h, d, _ = Browser(host).req("GET", "/")
        ok(s == 200 and "private Cloud" in d and "admin.familie.test" in d and "strict-transport-security" in h and "server" not in h,
           f"{host}: Startseite mit Hinweistext, Links, HSTS, ohne Server-Kopfzeile")
        ok("<script" not in d and not re.search(r'(src|href)="(https?:)?//(?!(admin|mail|vpn)\.familie\.test/)', d), f"{host}: nur eigene Ressourcen")
    s, h, d, _ = Browser(DOMAIN).req("GET", "/stil.css")
    ok(s == 200 and "text/css" in h.get("content-type", ""), "Startseite: eigenes Stylesheet")
    for p in ("/admin", "/../etc/passwd", "/.git/config"):
        ok(Browser(DOMAIN).req("GET", p)[0] == 404, f"Startseite: {p} → 404")
    # Kopfzeilen und Cookies je Oberfläche
    for d_ in ("admin", "mail", "vpn"):
        b = Browser(d_ + "." + DOMAIN)
        s, h, d, raw = b.req("GET", "/anmelden")
        csp = h.get("content-security-policy", "")
        ok(s == 200 and "default-src 'none'" in csp and "script-src" not in csp and h.get("cache-control") == "no-store"
           and "strict-transport-security" in h and "server" not in h and "<script" not in d,
           f"{d_}: Anmeldeseite mit CSP ohne Skripte, no-store, HSTS")
    # Fremder Hostheader bei passendem SNI
    b = Browser("admin." + DOMAIN)
    s = b.req("GET", "/anmelden", header={"Host": "evil.example"})
    ok(s[0] in (403, 421), f"fremder Hostheader abgewiesen ({s[0]})")
    # Ersteinrichtung admin
    st = {"pw": {}, "seed": {}, "codes": {}}
    adm = Browser("admin." + DOMAIN)
    neu = "labor-neues-passwort-admin-2026"
    seed, codes = einrichten(adm, z["admin"], neu)
    st["pw"]["admin"], st["seed"]["admin"], st["codes"]["admin"] = neu, seed, codes
    raw = [v for k, v in adm.req("GET", "/")[3] if k.lower() == "set-cookie"]
    s, h, d, _ = adm.req("GET", "/")
    ok(s == 200 and d.count(">läuft<") == 9 and "nicht erreichbar" not in d, "admin: Übersicht zeigt neun Dienste über den Broker, alle laufen")
    s, h, d, _ = adm.req("GET", "/api/v1/status")
    j = json.loads(d)
    ok(s == 200 and len(j["dienste"]) == 9 and all(v == "active" for v in j["dienste"].values()) and j["installation"]["phase"] == "fertig",
       "admin: /api/v1/status alle neun Dienste aktiv, Installation fertig")
    # CSRF und Origin über Caddy
    s = adm.req("POST", "/konto/codes-neu", {"csrf": "falsch"})
    ok(s[0] == 403, "CSRF-Token falsch → 403")
    tok = adm.csrf("/konto")
    s = adm.req("POST", "/konto/codes-neu", {"csrf": tok}, header={"Origin": "https://mail." + DOMAIN})
    ok(s[0] == 403, "fremder Origin → 403")
    # Die Adminsitzung gilt nicht in der Mailverwaltung
    m = Browser("mail." + DOMAIN)
    m.cookies["__Host-fw-mail"] = adm.cookies.get("__Host-fw-admin", "")
    ok(weiter(m.req("GET", "/")) == (True, "/anmelden"), "Adminsitzung gilt nicht in der Mailverwaltung")
    m.cookies = {}
    s = m.post("/anmelden", benutzer="hausmeister", passwort=neu)
    ok(s[0] == 401, "neues Adminpasswort öffnet die Mailverwaltung nicht")
    seed_m, codes_m = einrichten(m, z["mail"], "labor-neues-passwort-mail-2026")
    st["pw"]["mail"], st["seed"]["mail"], st["codes"]["mail"] = "labor-neues-passwort-mail-2026", seed_m, codes_m
    ok(m.req("GET", "/api/v1/status")[0] == 404, "Mailverwaltung liefert keinen Systemstatus")
    # Replay und Wiederherstellungscode
    neu2 = Browser("admin." + DOMAIN)
    ok(weiter(neu2.post("/anmelden", benutzer="hausmeister", passwort=neu)) == (True, "/anmelden/faktor"), "admin: Anmeldung verlangt den Faktor")
    # Genau der bei der Aktivierung verwendete Code: innerhalb der Toleranz als
    # schon verwendet abgelehnt, danach als abgelaufen; nie angenommen.
    s = neu2.post("/anmelden/faktor", code=adm.aktivierungscode)
    ok(s[0] == 401 and ("schon verwendet" in s[2] or "abgelaufen" in s[2]), "admin: bereits verwendeter Code wird nicht erneut angenommen (Replay)")
    warte_neuer_schritt()
    ok(weiter(neu2.post("/anmelden/faktor", code=oath(seed))) == (True, "/"), "admin: nächster Code gilt")
    drei = Browser("admin." + DOMAIN)
    drei.post("/anmelden", benutzer="hausmeister", passwort=neu)
    ok(weiter(drei.post("/anmelden/faktor", code=codes[0].lower())) == (True, "/"), "admin: Wiederherstellungscode ersetzt den Faktor")
    vier = Browser("admin." + DOMAIN)
    vier.post("/anmelden", benutzer="hausmeister", passwort=neu)
    ok(vier.post("/anmelden/faktor", code=codes[0])[0] == 401, "admin: Wiederherstellungscode gilt nur einmal")
    st["cookie_admin"] = adm.cookies
    json.dump(st, open(ZUSTAND, "w"))


def phase_kontingent():
    # vpn: Zugang noch im Erstzustand; Fehlversuche über verschiedene öffentliche Quellen.
    spoof = 0
    for i in range(5):
        b = Browser("vpn." + DOMAIN, OEFFENTLICH)
        # Ein gefälschter Header darf das Kontingent nicht umgehen (Caddy ersetzt ihn).
        s = b.post("/anmelden", benutzer="hausmeister", passwort="falsch-falsch-falsch-falsch",
                   ) if i == 0 else b.req("POST", "/anmelden", {"csrf": b.csrf("/anmelden"), "benutzer": "hausmeister", "passwort": "falsch-falsch-falsch-falsch"},
                                          header={"X-FW-Client-IP": f"192.0.2.{i}"})
        spoof += s[0] == 401
    b = Browser("vpn." + DOMAIN, OEFFENTLICH)
    s = b.req("POST", "/anmelden", {"csrf": b.csrf("/anmelden"), "benutzer": "hausmeister", "passwort": "x" * 25}, header={"X-FW-Client-IP": "192.0.2.99"})
    ok(spoof == 5 and s[0] == 429 and "retry-after" in s[1], "vpn: sechster Versuch derselben Quelle trotz gefälschtem X-FW-Client-IP begrenzt (429)")
    t = Browser("vpn." + DOMAIN, TUNNEL)
    s = t.post("/anmelden", benutzer="hausmeister", passwort="falsch-falsch-falsch-falsch")
    ok(s[0] == 401, "vpn: Tunnelquelle hat eigenes Kontingent (falsches Passwort weiter geprüft)")


def phase_nach_reset(neues_initial):
    st = json.load(open(ZUSTAND))
    adm = Browser("admin." + DOMAIN)
    adm.cookies = st["cookie_admin"]
    ok(weiter(adm.req("GET", "/")) == (True, "/anmelden"), "Notfallbefehl beendet bestehende Sitzungen")
    b = Browser("admin." + DOMAIN)
    ok(b.post("/anmelden", benutzer="hausmeister", passwort=st["pw"]["admin"])[0] == 401, "altes Passwort ungültig")
    seed, codes = einrichten(b, neues_initial, "labor-passwort-nach-reset-2026")
    ok(seed != st["seed"]["admin"], "nach Reset neues TOTP-Geheimnis erzwungen")
    c = Browser("admin." + DOMAIN)
    c.post("/anmelden", benutzer="hausmeister", passwort="labor-passwort-nach-reset-2026")
    ok(c.post("/anmelden/faktor", code=st["codes"]["admin"][5])[0] == 401, "alte Wiederherstellungscodes ungültig")
    s, h, d, _ = b.req("GET", "/")
    ok("Root-Notfallbefehl zurückgesetzt" in d, "Ereignis ACCOUNT_EMERGENCY_RESET im Adminbereich sichtbar")
    # Mailzugang ist unberührt
    m = Browser("mail." + DOMAIN)
    ok(weiter(m.post("/anmelden", benutzer="hausmeister", passwort=st["pw"]["mail"])) == (True, "/anmelden/faktor"), "Mailzugang vom Reset unberührt")
    st["pw"]["admin"], st["seed"]["admin"], st["codes"]["admin"] = "labor-passwort-nach-reset-2026", seed, codes
    st["cookie_admin"] = b.cookies
    json.dump(st, open(ZUSTAND, "w"))


def anmelden(dienst, st):
    b = Browser(dienst + "." + DOMAIN)
    if weiter(b.post("/anmelden", benutzer="hausmeister", passwort=st["pw"][dienst])) != (True, "/anmelden/faktor"):
        return None
    warte_neuer_schritt()
    if weiter(b.post("/anmelden/faktor", code=oath(st["seed"][dienst]))) != (True, "/"):
        return None
    return b


def phase_nach_neustart():
    st = json.load(open(ZUSTAND))
    adm = Browser("admin." + DOMAIN)
    adm.cookies = st["cookie_admin"]
    ok(weiter(adm.req("GET", "/")) == (True, "/anmelden"), "Neustart beendet Sitzungen (nur RAM)")
    b = anmelden("admin", st)
    ok(b is not None, "nach Neustart: Anmeldung mit Passwort und TOTP")
    if b:
        j = json.loads(b.req("GET", "/api/v1/status")[2])
        ok(all(v == "active" for v in j["dienste"].values()), "nach Neustart: alle Dienste aktiv")
    st["cookie_admin"] = b.cookies if b else {}
    json.dump(st, open(ZUSTAND, "w"))


def phase_broker_aus():
    st = json.load(open(ZUSTAND))
    b = anmelden("admin", st)
    ok(b is not None, "Broker gestoppt: Anmeldung funktioniert weiter")
    if b:
        s, h, d, _ = b.req("GET", "/")
        ok(s == 200 and "Systembroker ist nicht erreichbar" in d, "Broker gestoppt: Übersicht erklärt den Ausfall")


if __name__ == "__main__":
    ph = sys.argv[1]
    {"einrichten": lambda: phase_einrichten(sys.argv[2]), "kontingent": phase_kontingent,
     "nach-reset": lambda: phase_nach_reset(sys.argv[2]), "nach-neustart": phase_nach_neustart,
     "broker-aus": phase_broker_aus}[ph]()
    print(f"Fehler: {fehler}")
    sys.exit(1 if fehler else 0)
