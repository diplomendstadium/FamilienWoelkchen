#!/usr/bin/python3 -I
"""Reaktionen in Einzel- und Gruppenchats (Laborwerkzeug, kein Produktcode).

Läuft auf der Infrastruktur-VM mit python3-slixmpp. Zwei Konten verbinden sich und
tauschen dieselben Nachrichten aus wie Conversations: Reaktionen nach XEP-0444, in
Gruppen mit der stanza-id des Raums (XEP-0359), die Conversations nur beachtet, wenn
der Raum urn:xmpp:sid:0 meldet (StanzaIdManager), und nur mit occupant-id (XEP-0421).

Aufruf: reaktionen.py bestand|pruefen JID1 PW1 JID2 PW2
  bestand  meldet nur, was der Raum heute kann (vor dem Update)
"""
import asyncio
import importlib.util
import sys
import uuid
import xml.etree.ElementTree as ET

import slixmpp

spec = importlib.util.spec_from_file_location("x", "/home/labor/xmpp-labor.py")
x = importlib.util.module_from_spec(spec)
spec.loader.exec_module(x)

SID, OCC, REA = "urn:xmpp:sid:0", "urn:xmpp:occupant-id:0", "urn:xmpp:reactions:0"
modus, j1, p1, j2, p2 = sys.argv[1:6]
fehler = 0


def ok(bed, text):
    global fehler
    print(("OK      " if bed else "FEHLER  ") + text, flush=True)
    fehler += 0 if bed else 1


class Konto(x.Client):
    """Verbindet sich und sammelt jede Nachricht als XML."""

    def __init__(self, jid, pw):
        async def warten(c):
            c.bereit.set()
            await c.ende.wait()
        super().__init__(jid, pw, warten)
        self.bereit, self.ende, self.xml = asyncio.Event(), asyncio.Event(), []
        self.register_handler(slixmpp.xmlstream.handler.Callback(
            "alles", slixmpp.xmlstream.matcher.StanzaPath("message"), lambda m: self.xml.append(m.xml)))

    async def auf(self):
        self.connect(host=x.SERVER, port=5222)
        await asyncio.wait_for(self.bereit.wait(), 30)
        return self

    async def zu(self):
        self.ende.set()
        self.disconnect()
        await asyncio.sleep(1)

    def schicke(self, an, typ, text=None, kinder=(), mid=None):
        mid = mid or str(uuid.uuid4())
        m = self.make_message(mto=an, mtype=typ, mbody=text)
        m["id"] = mid
        for k in kinder:
            m.xml.append(k)
        m.send()
        return mid

    async def finde(self, bed, frist=10):
        for _ in range(frist * 10):
            for m in self.xml:
                if bed(m):
                    return m
            await asyncio.sleep(.1)
        return None


async def beitreten(c, raum, verlauf=0):
    """Wartet auf die eigene Präsenz im Raum. xmpp-labor.beitreten übersieht sie,
    wenn schon jemand im Raum ist: slixmpp meldet sie dann nur unter diesem Namen."""
    da = asyncio.get_event_loop().create_future()
    c.add_event_handler(f"muc::{raum}::self-presence", lambda p: da.done() or da.set_result(None))
    c.add_event_handler(f"muc::{raum}::presence-error", lambda p: da.done() or da.set_result(str(p["error"]["condition"])))
    c.plugin["xep_0045"].join_muc(raum, c.boundjid.user, maxhistory=str(verlauf))
    try:
        return await asyncio.wait_for(da, 20)
    except asyncio.TimeoutError:
        return "keine Antwort"


def reaktion(mid, *emojis):
    r = ET.Element(f"{{{REA}}}reactions", {"id": mid})
    for e in emojis:
        ET.SubElement(r, f"{{{REA}}}reaction").text = e
    # Wie Conversations: Der Server soll Reaktionen für abgemeldete Geräte aufheben.
    return r, ET.Element("{urn:xmpp:hints}store")


def reagiert(m):
    r = m.find(f"{{{REA}}}reactions")
    return (r.get("id"), [k.text for k in r]) if r is not None else None


def ids(m, raum):
    return [k.get("id") for k in m.findall(f"{{{SID}}}stanza-id") if k.get("by") == raum]


def mit_text(text):
    return lambda m: (m.findtext("{jabber:client}body") or "") == text


async def lauf():
    a, b = await Konto(j1, p1).auf(), await Konto(j2, p2).auf()
    raum = "reaktion-%s@gruppen.%s" % (uuid.uuid4().hex[:8], a.boundjid.domain)
    f = await beitreten(a, raum)
    muc = a.plugin["xep_0045"]
    form = await muc.get_room_config(raum)
    form.get_values()
    await muc.set_room_config(raum, form)
    await muc.set_affiliation(raum, "member", jid=slixmpp.JID(j2))
    f = f or await beitreten(b, raum)
    info = await a.plugin["xep_0030"].get_info(jid=raum)
    merkmale = set(info["disco_info"]["features"])
    if modus == "bestand":
        t = "vorher " + uuid.uuid4().hex
        a.schicke(raum, "groupchat", t)
        m = await b.finde(mit_text(t))
        print("  Raum meldet stanza-id: %s, occupant-id: %s; Nachricht trägt %d ID(s) des Raums"
              % (SID in merkmale, OCC in merkmale, len(ids(m, raum)) if m is not None else -1))
        ok(not f and m is not None and SID not in merkmale and not ids(m, raum), "Ursache bestätigt: Der Raum vergibt keine Nachrichten-IDs" + (f" ({f})" if f else ""))
        await a.zu(); await b.zu()
        return
    ok(not f and SID in merkmale and OCC in merkmale, "Raum meldet stanza-id und occupant-id" + (f" ({f})" if f else ""))
    ok("urn:xmpp:mam:2" not in merkmale, "Raum führt kein Archiv")

    # Gruppe: gefälschte ID im Namen des Raums, dann echte Nachricht und Reaktion.
    t = "gruppe " + uuid.uuid4().hex
    falsch = ET.Element(f"{{{SID}}}stanza-id", {"by": raum, "id": "gefaelscht"})
    a.schicke(raum, "groupchat", t, [falsch])
    ma, mb = await a.finde(mit_text(t)), await b.finde(mit_text(t))
    ia, ib = (ids(m, raum) if m is not None else [] for m in (ma, mb))
    ok(len(ia) == 1 and ia == ib and ia[0] != "gefaelscht", "jede Gruppennachricht hat genau eine ID, für alle gleich; gefälschte entfernt")
    if not ia:
        ia = ["fehlt"]
    b.schicke(raum, "groupchat", None, reaktion(ia[0], "👍", "🎉"))
    m = await a.finde(lambda m: reagiert(m) == (ia[0], ["👍", "🎉"]) and m.get("type") == "groupchat")
    ok(m is not None and len(m.findall(f"{{{OCC}}}occupant-id")) == 1, "Reaktion in der Gruppe kommt an, mit occupant-id des Absenders")
    b.schicke(raum, "groupchat", None, reaktion(ia[0]))
    ok(await a.finde(lambda m: reagiert(m) == (ia[0], [])) is not None, "Reaktion zurücknehmen")

    # Einzelchat, beide verbunden.
    mid = a.schicke(j2, "chat", "einzeln " + uuid.uuid4().hex)
    ok(await b.finde(lambda m: m.get("id") == mid) is not None, "Einzelnachricht kommt an")
    b.schicke(j1, "chat", None, reaktion(mid, "❤️"))
    ok(await a.finde(lambda m: reagiert(m) == (mid, ["❤️"])) is not None, "Reaktion im Einzelchat kommt an")

    # Anna geht; Bert reagiert; Anna bekommt es beim nächsten Verbinden. Im Raum
    # trägt der Verlauf dieselbe ID.
    await a.zu()
    b.schicke(j1, "chat", None, reaktion(mid, "😂"))
    await asyncio.sleep(2)
    a = await Konto(j1, p1).auf()
    a.send_presence()
    ok(await a.finde(lambda m: reagiert(m) == (mid, ["😂"])) is not None, "Reaktion erreicht auch ein abgemeldetes Gerät beim nächsten Verbinden")
    await beitreten(a, raum, verlauf=20)
    m = await a.finde(mit_text(t))
    ok(m is not None and ids(m, raum) == ia, "Verlauf des Raums trägt dieselbe ID")
    try:
        await a.plugin["xep_0045"].destroy(raum)
    except Exception:  # noqa: BLE001 – nur Aufräumen
        pass
    await a.zu(); await b.zu()


loop = asyncio.new_event_loop()
asyncio.set_event_loop(loop)
loop.run_until_complete(asyncio.wait_for(lauf(), 100))
sys.exit(1 if fehler else 0)
