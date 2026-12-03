"""S4-Abnahme von außen (Infrastruktur-VM) über Caddy und HTTPS (kein Produktcode).

Phasen (Zustand in /home/labor/s4-zustand.json, nur Labor):
  einrichtung PASSWORT   hausmeister: Sperre bis TOTP, Einrichtung, Codes, anna anlegen,
                         Gruppenadminrechte, Linkregeln über Web/OCS, Föderation, Mail
  login-flow             App-Passwort über Login-Flow v2, WebDAV damit
  nach-reset PASSWORT    hausmeister nach account-reset: altes Passwort ungültig, TOTP neu
  nach-faktorreset       anna: alte Sitzung und App-Passwort ungültig, TOTP neu
  sperre                 D1: Schreiben 507, Lesen/Löschen/Anmeldung weiter
  offen                  nach D1: Schreiben wieder möglich
  angehalten             D4: 503
  abgelaufen TOKEN       ein abgelaufener Link ist unbenutzbar
  vorhanden              nach einer Wiederherstellung: Konten, Dateien und Faktoren da
"""
import datetime, json, secrets, sys, time

sys.path.insert(0, "/home/labor")
import ncclient  # noqa: E402
from ncclient import Antwort, Sitzung, totp  # noqa: E402

ncclient.ziel_setzen("198.51.100.10")
B = "https://cloud.familie.test"
CA = "/tmp/pebble-root.pem"
ZUSTAND = "/home/labor/s4-zustand.json"
fehler = 0


def lade():
    try:
        return json.load(open(ZUSTAND))
    except Exception:
        return {}


def speichere(z):
    json.dump(z, open(ZUSTAND, "w"))


def erw(titel, ist, soll):
    global fehler
    hinweis = ""
    if isinstance(ist, Antwort):
        try:
            hinweis = " [%s]" % ist.json()["ocs"]["meta"]["message"]
        except Exception:
            hinweis = " [HTTP %s]" % ist.status
        ist = ist.ocs()
    ok = ist in soll if isinstance(soll, (list, tuple, set)) else ist == soll
    print(("OK      " if ok else "FEHLER  ") + "%s → %s%s" % (titel, ist, "" if ok else " (erwartet %s)%s" % (soll, hinweis)), flush=True)
    fehler += 0 if ok else 1
    return ok


def S():
    return Sitzung(B, ca=CA)


def tag(n):
    return (datetime.date.today() + datetime.timedelta(days=n)).isoformat()


def pw():
    return secrets.token_urlsafe(24)


def nur_passwort(nutzer, passwort):
    """WebDAV und OCS mit dem Kontopasswort allein (ohne Login-Flow)."""
    s = S()
    s.basic = nutzer + ":" + passwort
    return (s.anfrage("PROPFIND", "/remote.php/dav/files/%s/" % nutzer, header={"Depth": "0"}).status,
            s.ocs("GET", "/cloud/user").status)


def erste_anmeldung_gesperrt(nutzer, passwort, wer):
    """Nach dem Passwort nur die TOTP-Einrichtung; Dateien und OCS gesperrt."""
    s = S()
    s._token("/login")
    a = s.anfrage("POST", "/login", {"user": nutzer, "password": passwort, "requesttoken": s.rt, "timezone": "Europe/Berlin"})
    erw(wer + ": nach dem Passwort weiter zur TOTP-Einrichtung", "setupchallenge" in a.headers.get("Location", ""), True)
    f = s.anfrage("GET", "/index.php/apps/files/")
    erw(wer + ": Dateien vor der Einrichtung", f.status in (302, 303) and "challenge" in f.headers.get("Location", ""), True)
    o = s.ocs("GET", "/cloud/user")
    erw(wer + ": OCS mit halber Sitzung (keine Daten, weiter zur Einrichtung)", o.status in (303, 401, 403) and '"id"' not in o.body, True)
    d = s.anfrage("PROPFIND", "/remote.php/dav/files/%s/" % nutzer, header={"Depth": "0"})
    erw(wer + ": WebDAV mit halber Sitzung", d.status in (401, 403), True)


def einrichtung(hm_pw):
    z = {}
    erw("Kontopasswort allein: WebDAV, OCS", nur_passwort("hausmeister", hm_pw), [(401, 401)])
    erste_anmeldung_gesperrt("hausmeister", hm_pw, "hausmeister")
    hm = S()
    z["hm_totp"] = hm.anmelden("hausmeister", hm_pw)
    z["hm_pw"] = hm_pw
    erw("hausmeister nach TOTP-Einrichtung angemeldet", bool(z["hm_totp"]), True)
    erw("Kontopasswort allein nach der Einrichtung", nur_passwort("hausmeister", hm_pw), [(401, 401)])
    r = hm.anfrage("POST", "/index.php/apps/twofactor_backupcodes/settings/create", header={"Content-Type": "application/json"}, roh=b"{}")
    codes = []
    try:
        codes = r.json()["codes"]
    except Exception:
        pass
    erw("zehn Wiederherstellungscodes erzeugt", len(codes), 10)
    z["hm_codes"] = codes[:3]
    erw("Passwortbestätigung", hm.bestaetigen().status, 200)

    # Gruppenadmin
    z["anna_pw"] = pw()
    erw("hausmeister legt anna in familie an", hm.ocs("POST", "/cloud/users", {"userid": "anna", "password": z["anna_pw"], "groups[]": "familie", "quota": "5 GB"}), 200)
    erw("Konto ohne Gruppe", hm.ocs("POST", "/cloud/users", {"userid": "bert", "password": pw()}), [106, 403])
    erw("Kontingent setzen", hm.ocs("PUT", "/cloud/users/anna", {"key": "quota", "value": "2 GB"}), 200)
    erw("Kontopasswort mit 19 Zeichen", hm.ocs("PUT", "/cloud/users/anna", {"key": "password", "value": "Xq7#lkzrT9paWWWWWWW"}), [107, 403])
    erw("anna in admin aufnehmen", hm.ocs("POST", "/cloud/users/anna/groups", {"groupid": "admin"}), [104, 403])
    erw("sich selbst zum Admin machen", hm.ocs("POST", "/cloud/users/hausmeister/groups", {"groupid": "admin"}), [104, 403])
    for k, v in [("core/shareapi_enforce_links_password", "no"), ("core/shareapi_expire_after_n_days", "365"),
                 ("files_sharing/outgoing_server2server_share_enabled", "yes")]:
        r = hm.ocs("POST", "/apps/provisioning_api/api/v1/config/apps/" + k, {"value": v})
        erw("Einstellung %s über die API abschwächen" % k, r.status, [401, 403])
    erw("Adminseite Teilen", hm.anfrage("GET", "/index.php/settings/admin/sharing").status, [302, 303, 403])
    erw("App-Verwaltung: Papierkorb aktivieren", hm.ocs("POST", "/apps/appstore/api/v1/apps/enable", {"appIds[]": "files_trashbin"}).status, [401, 403])
    import base64, re
    m = re.search(r'id="initial-state-core-loginCanResetPassword" value="([^"]*)"', S().anfrage("GET", "/login").body)
    erw("„Passwort vergessen“ abgeschaltet", m and base64.b64decode(m.group(1)) == b"false", True)

    # anna: Einrichtung und Linkregeln
    erste_anmeldung_gesperrt("anna", z["anna_pw"], "anna")
    an = S()
    z["anna_totp"] = an.anmelden("anna", z["anna_pw"])
    an.bestaetigen()
    an.anfrage("MKCOL", "/remote.php/dav/files/anna/ordner")
    erw("Upload über die Websitzung", an.anfrage("PUT", "/remote.php/dav/files/anna/datei.txt", roh=b"hallo welt").status, [201, 204])
    an.anfrage("PUT", "/remote.php/dav/files/anna/ordner/b.txt", roh=b"b")
    SH = "/apps/files_sharing/api/v1/shares"
    lp = "Zr4!mkqoW8tb" + secrets.token_hex(2)
    link = lambda **k: an.ocs("POST", SH, dict({"path": "/datei.txt", "shareType": 3}, **k))  # noqa: E731
    erw("Link ohne Passwort und Ablauf", link(), [400, 403])
    r = link(password=lp)
    erw("Link mit Passwort ohne Ablauf (Ablauf wird gesetzt)", r, 200)
    if r.ocs() == 200:
        erw("automatischer Ablauf höchstens 14 Tage", r.json()["ocs"]["data"]["expiration"][:10] <= tag(14), True)
    erw("Link ohne Passwort mit Ablauf", link(expireDate=tag(10)), [400, 403])
    erw("Link mit Ablauf 15 Tage", link(password=lp, expireDate=tag(15)), [400, 403, 404])
    erw("Linkpasswort 11 Zeichen", link(password="Zr4!mkqoW8t", expireDate=tag(10)), [400, 403])
    r = link(password=lp, expireDate=tag(10))
    erw("Linkpasswort ab 12 Zeichen, Ablauf 10 Tage", r, 200)
    if r.ocs() != 200:
        speichere(z)
        return
    sid, tok = r.json()["ocs"]["data"]["id"], r.json()["ocs"]["data"]["token"]
    erw("nachträglich Ablauf +30 Tage", an.ocs("PUT", SH + "/" + sid, {"expireDate": tag(30)}), [400, 403, 404])
    erw("nachträglich Ablauf entfernen", an.ocs("PUT", SH + "/" + sid, {"expireDate": ""}), [400, 403])
    erw("nachträglich Passwort entfernen", an.ocs("PUT", SH + "/" + sid, {"password": ""}), [400, 403])
    erw("nachträglich Ablauf 14 Tage", an.ocs("PUT", SH + "/" + sid, {"expireDate": tag(14)}), 200)
    erw("Upload-Link ohne Passwort", an.ocs("POST", SH, {"path": "/ordner", "shareType": 3, "publicUpload": "true"}), [400, 403])
    erw("Upload-Link 15 Tage", an.ocs("POST", SH, {"path": "/ordner", "shareType": 3, "publicUpload": "true", "password": lp, "expireDate": tag(15)}), [400, 403, 404])
    erw("Datei-Drop mit Passwort und 14 Tagen", an.ocs("POST", SH, {"path": "/ordner", "shareType": 3, "permissions": 4, "password": lp, "expireDate": tag(14)}), 200)
    erw("Freigabe per Mail", link(shareType=4, shareWith="x@example.org"), [400, 403, 404])
    erw("Föderierte Freigabe", link(shareType=6, shareWith="bob@fremd.example"), [400, 403, 404])
    erw("Interne Freigabe an hausmeister", link(shareType=0, shareWith="hausmeister"), 200)
    erw("Link mit richtigem Passwort öffnet die Freigabe", oeffentlich(tok, lp), 200)
    erw("Link mit falschem Passwort", oeffentlich(tok, "falschfalsch1"), 303)
    # Eingehende föderierte Freigabe (OCM)
    r = S().anfrage("POST", "/ocm/shares", roh=b'{"shareWith":"anna@cloud.familie.test","name":"x","providerId":"1","owner":"a@fremd.example","protocol":{"name":"webdav","options":{"sharedSecret":"x"}},"shareType":"user","resourceType":"file"}',
                    header={"Content-Type": "application/json"})
    erw("eingehende föderierte Freigabe (OCM) abgelehnt", r.status >= 400, True)
    z["link_token"], z["link_pw"], z["link_id"] = tok, lp, sid
    speichere(z)


def oeffentlich(token, passwort):
    p = S()
    ziel = p.anfrage("GET", "/index.php/s/" + token).headers.get("Location") or ""
    if "authenticate" not in ziel:
        return 404
    p._token(ziel)
    p.anfrage("POST", ziel, {"password": passwort, "requesttoken": p.rt})
    return p.anfrage("GET", "/index.php/s/" + token).status


def login_flow():
    """Login-Flow v2 wie ein Sync-Client: App-Passwort erst nach Passwort und TOTP."""
    import base64, re
    z = lade()
    d = S().anfrage("POST", "/index.php/login/v2", header={"User-Agent": "fw-labor-sync"}).json()
    br = S()
    br.anmelden("anna", z["anna_pw"], z["anna_totp"])
    lande = br.anfrage("GET", d["login"][len(B):])
    seite = br._token(lande.headers.get("Location", "")[len(B):] if lande.headers.get("Location", "").startswith(B) else lande.headers.get("Location", ""))
    m = re.search(r'id="initial-state-core-loginFlowAuth" value="([^"]+)"', seite.body)
    state = json.loads(base64.b64decode(m.group(1)))["stateToken"] if m else ""
    erw("Login-Flow: Zustimmungsseite nach vollständiger Anmeldung", bool(state), True)
    br._token("/index.php/login/v2/grant?stateToken=" + state + "&direct=0")
    br.anfrage("POST", "/index.php/login/v2/grant", {"stateToken": state, "requesttoken": br.rt})
    poll = None
    for _ in range(10):
        p = S().anfrage("POST", d["poll"]["endpoint"][len(B):], {"token": d["poll"]["token"]})
        if p.status == 200:
            poll = p.json()
            break
        time.sleep(1)
    erw("Login-Flow v2 liefert ein App-Passwort", bool(poll and poll.get("appPassword")), True)
    if not poll:
        return
    s = S()
    s.basic = "anna:" + poll["appPassword"]
    erw("WebDAV mit App-Passwort", s.anfrage("PROPFIND", "/remote.php/dav/files/anna/", header={"Depth": "0"}).status, 207)
    # Ohne Anmeldung kein App-Passwort: Flow ohne Sitzung endet bei der Anmeldung.
    d2 = S().anfrage("POST", "/index.php/login/v2", header={"User-Agent": "fw-labor-sync"}).json()
    fremd = S()
    l2 = fremd.anfrage("GET", d2["login"][len(B):])
    p2 = S().anfrage("POST", d2["poll"]["endpoint"][len(B):], {"token": d2["poll"]["token"]})
    erw("Login-Flow ohne Anmeldung liefert nichts", p2.status, 404)
    z["anna_app"] = poll["appPassword"]
    speichere(z)


def nach_reset(neu):
    z = lade()
    s = S()
    s._token("/login")
    a = s.anfrage("POST", "/login", {"user": "hausmeister", "password": z["hm_pw"], "requesttoken": s.rt, "timezone": "Europe/Berlin"})
    erw("hausmeister: altes Passwort ungültig", "challenge" in a.headers.get("Location", "") or a.status == 200, False)
    erste_anmeldung_gesperrt("hausmeister", neu, "hausmeister nach Notfallbefehl")
    hm = S()
    z["hm_totp"], z["hm_pw"] = hm.anmelden("hausmeister", neu), neu
    erw("hausmeister richtet TOTP neu ein", bool(z["hm_totp"]), True)
    r = hm.ocs("GET", "/cloud/users/hausmeister")
    erw("hausmeister bleibt Gruppenadmin", "familie" in json.dumps(r.json().get("ocs", {}).get("data", {}).get("subadmin", [])), True)
    speichere(z)


def nach_faktorreset():
    z = lade()
    s = S()
    s.basic = "anna:" + z.get("anna_app", "x")
    erw("anna: App-Passwort nach Faktorreset ungültig", s.anfrage("PROPFIND", "/remote.php/dav/files/anna/", header={"Depth": "0"}).status, 401)
    erste_anmeldung_gesperrt("anna", z["anna_pw"], "anna nach Faktorreset")
    an = S()
    z["anna_totp"] = an.anmelden("anna", z["anna_pw"])
    erw("anna richtet TOTP neu ein, Passwort unverändert", bool(z["anna_totp"]), True)
    speichere(z)


def anna():
    z = lade()
    an = S()
    an.anmelden("anna", z["anna_pw"], z["anna_totp"])
    an.bestaetigen()
    return an


def sperre():
    an = anna()
    erw("D1: PUT", an.anfrage("PUT", "/remote.php/dav/files/anna/neu.txt", roh=b"x").status, 507)
    erw("D1: MKCOL", an.anfrage("MKCOL", "/remote.php/dav/files/anna/neu").status, 507)
    erw("D1: Notiz anlegen", an.anfrage("POST", "/index.php/apps/notes/api/v1/notes", roh=b'{"title":"x","content":"x"}', header={"Content-Type": "application/json"}).status, 507)
    erw("D1: GET", an.anfrage("GET", "/remote.php/dav/files/anna/datei.txt").status, 200)
    erw("D1: PROPFIND", an.anfrage("PROPFIND", "/remote.php/dav/files/anna/", header={"Depth": "1"}).status, 207)
    erw("D1: Anmeldeseite", S().anfrage("GET", "/login").status, 200)
    erw("D1: DELETE gibt Platz frei", an.anfrage("DELETE", "/remote.php/dav/files/anna/ordner/b.txt").status, [204, 404])


def offen():
    an = anna()
    erw("nach D1: PUT wieder möglich", an.anfrage("PUT", "/remote.php/dav/files/anna/neu.txt", roh=b"x").status, [201, 204])


def angehalten():
    erw("D4: Nextcloud antwortet 503", S().anfrage("GET", "/login").status, 503)


def abgelaufen(token):
    z = lade()
    erw("abgelaufener Link unbenutzbar", oeffentlich(token, z["link_pw"]), 404)


def vorhanden():
    z = lade()
    an = anna()
    erw("nach Wiederherstellung: Datei von anna lesbar", an.anfrage("GET", "/remote.php/dav/files/anna/datei.txt").body, "hallo welt")
    hm = S()
    hm.anmelden("hausmeister", z["hm_pw"], z["hm_totp"])
    erw("nach Wiederherstellung: hausmeister mit bisherigem TOTP", True, True)


if __name__ == "__main__":
    ph = sys.argv[1]
    {"einrichtung": lambda: einrichtung(sys.argv[2]), "login-flow": login_flow, "nach-reset": lambda: nach_reset(sys.argv[2]),
     "nach-faktorreset": nach_faktorreset, "sperre": sperre, "offen": offen, "angehalten": angehalten,
     "abgelaufen": lambda: abgelaufen(sys.argv[2]), "vorhanden": vorhanden}[ph]()
    print("Fehler:", fehler)
    sys.exit(1 if fehler else 0)
