#!/usr/bin/python3 -I
"""XMPP-Gegenstelle der v2.0-Abnahme (Laborwerkzeug, kein Produktcode).

Läuft in der Infrastruktur-VM mit python3-slixmpp und verbindet sich mit
198.51.100.10:5222 (STARTTLS) oder :5223 (direktes TLS), Zertifikat gegen die
Labor-CA geprüft. Ausgabe: eine Zeile JSON, Exitcode 0 bei Erfolg.

  xmpp-labor.py anmelden JID PW [5223]
  xmpp-labor.py senden JID PW AN TEXT
  xmpp-labor.py empfangen JID PW SEKUNDEN
  xmpp-labor.py kontakte JID PW
  xmpp-labor.py raum JID PW RAUM TEXT [MITGLIED ...]
  xmpp-labor.py raum-lesen JID PW RAUM SEKUNDEN
  xmpp-labor.py slot JID PW DATEINAME GROESSE
"""
import asyncio
import json
import ssl
import sys

import slixmpp
from slixmpp.exceptions import IqError, IqTimeout

CA = "/home/labor/pebble.pem"
SERVER = "198.51.100.10"


class Client(slixmpp.ClientXMPP):
    def __init__(self, jid, pw, aufgabe, direkt=False):
        super().__init__(jid, pw)
        self.aufgabe = aufgabe
        self.ergebnis = {"ok": False}
        self.nachrichten = []
        self.ssl_context = ssl.create_default_context(cafile=CA)
        self.enable_direct_tls = direkt
        self.enable_starttls = not direkt
        for p in ("xep_0030", "xep_0045", "xep_0004", "xep_0199", "xep_0363", "xep_0203"):
            self.register_plugin(p)
        self.add_event_handler("session_start", self.start)
        self.add_event_handler("failed_auth", self.fehler)
        self.add_event_handler("message", self.nachricht)
        self.add_event_handler("groupchat_message", self.gruppe)
        self.fertig = asyncio.get_event_loop().create_future()

    def fehler(self, _):
        self.ergebnis = {"ok": False, "fehler": "Anmeldung abgelehnt"}
        if not self.fertig.done():
            self.fertig.set_result(None)

    def nachricht(self, m):
        if m["type"] in ("chat", "normal") and m["body"]:
            self.nachrichten.append({"von": m["from"].bare, "text": m["body"]})

    def gruppe(self, m):
        if m["body"]:
            self.nachrichten.append({"raum": m["from"].bare, "von": m["mucnick"], "text": m["body"],
                                     "verlauf": bool(m["delay"]["stamp"])})

    async def start(self, _):
        try:
            self.send_presence()
            await self.get_roster()
            self.ergebnis = await self.aufgabe(self) or {"ok": True}
        except (IqError, IqTimeout) as e:
            self.ergebnis = {"ok": False, "fehler": str(e)}
        except Exception as e:  # noqa: BLE001 – Laborwerkzeug: alles melden
            self.ergebnis = {"ok": False, "fehler": "%s: %s" % (type(e).__name__, e)}
        if not self.fertig.done():
            self.fertig.set_result(None)


async def beitreten(c, raum, verlauf=0):
    """Tritt einem Raum bei und wartet auf die eigene Präsenz (Status 110)
    oder einen Fehler. join_muc_wait taugt nicht: Ein neu angelegter, noch
    gesperrter Raum (Status 201) schickt keinen Betreff, auf den es wartet."""
    ergebnis = asyncio.get_event_loop().create_future()

    def praesenz(p):
        if p["from"].bare != raum or ergebnis.done():
            return
        if p["type"] == "error":
            ergebnis.set_result("Beitritt abgelehnt: %s" % p["error"]["condition"])
        elif "110" in [str(x) for x in p["muc"]["status_codes"]] or p["from"].resource == c.boundjid.user:
            ergebnis.set_result(None)

    c.add_event_handler("presence", praesenz)
    try:
        c.plugin["xep_0045"].join_muc(raum, c.boundjid.user, maxhistory=str(verlauf))
        return await asyncio.wait_for(ergebnis, 20)
    except asyncio.TimeoutError:
        return "Beitritt: keine Antwort"
    finally:
        c.del_event_handler("presence", praesenz)


def lauf(jid, pw, aufgabe, direkt=False, frist=60):
    c = Client(jid, pw, aufgabe, direkt)
    c.connect(host=SERVER, port=5223 if direkt else 5222)
    loop = asyncio.get_event_loop()
    try:
        loop.run_until_complete(asyncio.wait_for(c.fertig, frist))
    except asyncio.TimeoutError:
        c.ergebnis = {"ok": False, "fehler": "Zeitüberschreitung"}
    c.disconnect()
    try:
        loop.run_until_complete(asyncio.wait_for(c.disconnected, 5))
    except Exception:  # noqa: BLE001
        pass
    return c.ergebnis


def main(a):
    cmd, jid, pw = a[0], a[1], a[2]
    if cmd == "anmelden":
        r = lauf(jid, pw, lambda c: asyncio.sleep(0), direkt=len(a) > 3 and a[3] == "5223")
    elif cmd == "senden":
        async def auf(c):
            c.send_message(mto=a[3], mbody=a[4], mtype="chat")
            await asyncio.sleep(2)
        r = lauf(jid, pw, auf)
    elif cmd == "empfangen":
        async def auf(c):
            await asyncio.sleep(float(a[3]))
            return {"ok": True, "nachrichten": c.nachrichten}
        r = lauf(jid, pw, auf, frist=float(a[3]) + 30)
    elif cmd == "kontakte":
        async def auf(c):
            return {"ok": True, "kontakte": {str(k): c.client_roster[k]["subscription"] for k in c.client_roster if k != c.boundjid.bare}}
        r = lauf(jid, pw, auf)
    elif cmd == "raum":
        raum, text, mitglieder = a[3], a[4], a[5:]
        async def auf(c):
            muc = c.plugin["xep_0045"]
            fehler = await beitreten(c, raum)
            if fehler:
                return {"ok": False, "fehler": fehler}
            form = await muc.get_room_config(raum)
            alle = form.get_values()
            werte = {f: alle[f] for f in ("muc#roomconfig_membersonly", "muc#roomconfig_publicroom") if f in alle}
            await muc.set_room_config(raum, form)
            for m in mitglieder:
                await muc.set_affiliation(raum, "member", jid=slixmpp.JID(m))
            c.send_message(mto=raum, mbody=text, mtype="groupchat")
            await asyncio.sleep(2)
            return {"ok": True, "konfig": werte}
        r = lauf(jid, pw, auf)
    elif cmd == "raum-lesen":
        raum = a[3]
        async def auf(c):
            fehler = await beitreten(c, raum, verlauf=50)
            if fehler:
                return {"ok": False, "fehler": fehler}
            await asyncio.sleep(float(a[4]))
            return {"ok": True, "nachrichten": c.nachrichten}
        r = lauf(jid, pw, auf, frist=float(a[4]) + 30)
    elif cmd == "slot":
        async def auf(c):
            host = "upload." + c.boundjid.domain
            slot = await c.plugin["xep_0363"].request_slot(slixmpp.JID(host), a[3], int(a[4]), "application/octet-stream")
            s = slot["http_upload_slot"]
            kopf = {h.get("name"): h.text for h in s["put"].xml.findall("{urn:xmpp:http:upload:0}header")}
            return {"ok": True, "put": s["put"]["url"], "get": s["get"]["url"], "kopf": kopf}
        r = lauf(jid, pw, auf)
    else:
        raise SystemExit(__doc__)
    print(json.dumps(r, ensure_ascii=False))
    return 0 if r.get("ok") else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
