#!/usr/bin/python3 -I
"""OMEMO-Gegenstelle der v2.3-Abnahme (Laborwerkzeug, kein Produktcode).

Spielt die Teile einer OMEMO-App, die der Server sieht: Geräteliste und
Schlüsselbündel im PEP des Kontos, verschlüsselte Nachrichten mit der
Geräte-ID im Kopf. Die Schlüssel sind Platzhalter, verschlüsselt wird nichts.
ART ist „a“ (eu.siacs.conversations.axolotl) oder „2“ (urn:xmpp:omemo:2).

Läuft in der Infrastruktur-VM mit python3-slixmpp gegen 198.51.100.10:5222
(STARTTLS, Zertifikat gegen die Labor-CA); FW_XMPP_SERVER und FW_XMPP_CA
(„keine“: ohne Prüfung, nur Entwicklungs-VM) ändern das. Ausgabe: eine Zeile
JSON, Exitcode 0 bei Erfolg.

  omemo-labor.py geraet JID PW RESSOURCE ART ID
      trägt ID in die eigene Geräteliste ein (falls nötig) und
      veröffentlicht ihr Bündel
  omemo-labor.py senden JID PW RESSOURCE ART ID AN
      sendet eine Nachricht mit <encrypted><header sid=ID>
  omemo-labor.py liste JID PW ART [KONTO]
      liest die Geräteliste von KONTO (Standard: das eigene) und welche
      Bündel es gibt
  omemo-labor.py verbunden JID PW RESSOURCE SEKUNDEN
      bleibt SEKUNDEN mit RESSOURCE verbunden
"""
import asyncio
import json
import os
import ssl
import sys
import xml.etree.ElementTree as ET

import slixmpp
from slixmpp.exceptions import IqError, IqTimeout

SERVER = os.environ.get("FW_XMPP_SERVER", "198.51.100.10")
CA = os.environ.get("FW_XMPP_CA", "/home/labor/pebble.pem")

ARTEN = {
    "a": {"ns": "eu.siacs.conversations.axolotl", "liste": "eu.siacs.conversations.axolotl.devicelist", "tag": "list"},
    "2": {"ns": "urn:xmpp:omemo:2", "liste": "urn:xmpp:omemo:2:devices", "tag": "devices"},
}


def buendel_knoten(art, gid):
    if art == "a":
        return "eu.siacs.conversations.axolotl.bundles:" + gid, "current"
    return "urn:xmpp:omemo:2:bundles", gid


class Client(slixmpp.ClientXMPP):
    def __init__(self, jid, pw, aufgabe):
        super().__init__(jid, pw)
        self.aufgabe = aufgabe
        self.ergebnis = {"ok": False}
        if CA == "keine":
            self.ssl_context = ssl.create_default_context()
            self.ssl_context.check_hostname = False
            self.ssl_context.verify_mode = ssl.CERT_NONE
        else:
            self.ssl_context = ssl.create_default_context(cafile=CA)
        for p in ("xep_0030", "xep_0004", "xep_0060", "xep_0199"):
            self.register_plugin(p)
        self.add_event_handler("session_start", self.start)
        self.add_event_handler("failed_auth", self.fehler)
        self.fertig = asyncio.get_event_loop().create_future()

    def fehler(self, _):
        self.ergebnis = {"ok": False, "fehler": "Anmeldung abgelehnt"}
        if not self.fertig.done():
            self.fertig.set_result(None)

    async def start(self, _):
        try:
            self.send_presence()
            self.ergebnis = await self.aufgabe(self) or {"ok": True}
        except (IqError, IqTimeout) as e:
            self.ergebnis = {"ok": False, "fehler": str(e)}
        except Exception as e:  # noqa: BLE001 – Laborwerkzeug: alles melden
            self.ergebnis = {"ok": False, "fehler": "%s: %s" % (type(e).__name__, e)}
        if not self.fertig.done():
            self.fertig.set_result(None)


def oeffentlich(c, viele=False):
    """Veröffentlichungsoptionen wie in echten Apps: für alle lesbar; der
    gemeinsame Bündelknoten von OMEMO 2 fasst beliebig viele Einträge."""
    form = c.plugin["xep_0004"].make_form(ftype="submit")
    form.add_field(var="FORM_TYPE", ftype="hidden", value="http://jabber.org/protocol/pubsub#publish-options")
    form.add_field(var="pubsub#access_model", value="open")
    if viele:
        form.add_field(var="pubsub#max_items", value="max")
    return form


async def liste_lesen(c, art, konto):
    a = ARTEN[art]
    try:
        r = await c.plugin["xep_0060"].get_items(slixmpp.JID(konto), a["liste"])
    except IqError as e:
        if e.condition == "item-not-found":
            return []
        raise
    ids = []
    for item in r["pubsub"]["items"]:
        l = item.xml.find("{%s}%s" % (a["ns"], a["tag"]))
        if l is not None:
            ids += [d.get("id") for d in l.findall("{%s}device" % a["ns"])]
    return ids


async def buendel_da(c, art, konto, gid):
    knoten, iid = buendel_knoten(art, gid)
    try:
        r = await c.plugin["xep_0060"].get_item(slixmpp.JID(konto), knoten, iid)
    except IqError as e:
        if e.condition == "item-not-found":
            return False
        raise
    return len(r["pubsub"]["items"]) > 0


def lauf(jid, pw, aufgabe, frist=60):
    c = Client(jid, pw, aufgabe)
    c.connect(host=SERVER, port=5222)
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
    if cmd == "geraet":
        ressource, art, gid = a[3], a[4], a[5]
        jid = jid + "/" + ressource
        async def auf(c):
            x = ARTEN[art]
            ids = await liste_lesen(c, art, c.boundjid.bare)
            if gid not in ids:
                ids.append(gid)
                l = ET.Element("{%s}%s" % (x["ns"], x["tag"]))
                for i in ids:
                    ET.SubElement(l, "{%s}device" % x["ns"], {"id": i})
                await c.plugin["xep_0060"].publish(c.boundjid.bare, x["liste"], id="current", payload=l, options=oeffentlich(c))
            b = ET.Element("{%s}bundle" % x["ns"])
            ET.SubElement(b, "{%s}spk" % x["ns"], {"id": "1"}).text = "TGFib3I="
            knoten, iid = buendel_knoten(art, gid)
            await c.plugin["xep_0060"].publish(c.boundjid.bare, knoten, id=iid, payload=b, options=oeffentlich(c, art == "2"))
            return {"ok": True, "ids": ids}
        r = lauf(jid, pw, auf)
    elif cmd == "senden":
        ressource, art, gid, an = a[3], a[4], a[5], a[6]
        jid = jid + "/" + ressource
        async def auf(c):
            x = ARTEN[art]
            m = c.make_message(mto=an, mbody="Diese Nachricht ist mit OMEMO verschlüsselt (Labor).", mtype="chat")
            enc = ET.SubElement(m.xml, "{%s}encrypted" % x["ns"])
            ET.SubElement(enc, "{%s}header" % x["ns"], {"sid": gid})
            ET.SubElement(enc, "{%s}payload" % x["ns"]).text = "TGFib3I="
            m.send()
            await asyncio.sleep(2)
        r = lauf(jid, pw, auf)
    elif cmd == "liste":
        art = a[3]
        async def auf(c):
            konto = a[4] if len(a) > 4 else c.boundjid.bare
            ids = await liste_lesen(c, art, konto)
            buendel = [i for i in ids if await buendel_da(c, art, konto, i)]
            return {"ok": True, "ids": ids, "buendel": buendel}
        r = lauf(jid, pw, auf)
    elif cmd == "verbunden":
        ressource, sek = a[3], float(a[4])
        jid = jid + "/" + ressource
        r = lauf(jid, pw, lambda c: asyncio.sleep(sek), frist=sek + 30)
    else:
        raise SystemExit(__doc__)
    print(json.dumps(r, ensure_ascii=False))
    return 0 if r.get("ok") else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
