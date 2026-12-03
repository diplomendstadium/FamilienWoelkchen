"""S4-Labor A1/A2: hausmeister als Gruppenadmin, Linkfreigaberegeln über Web-Sitzung und OCS.

Voraussetzung: nc-rollen-vorbereiten.sh lief. Aufruf in der VM:
    python3 -I nc-rollen-links-test.py HAUSMEISTER_PASSWORT
"""
import datetime, secrets, subprocess, sys

sys.path.insert(0, "/home/labor")
from ncclient import Antwort, Sitzung  # noqa: E402

fehler = 0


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
    print(("ok      " if ok else "FEHLER  ") + "%s → %s%s" % (titel, ist, "" if ok else " (erwartet %s)%s" % (soll, hinweis)))
    fehler += 0 if ok else 1


def occ(*a):
    return subprocess.run(["occ", *a], capture_output=True, text=True).stdout.strip()


def tag(n):
    return (datetime.date.today() + datetime.timedelta(days=n)).isoformat()


pw = lambda: secrets.token_urlsafe(24)  # noqa: E731

hm = Sitzung()
hm_geheim = hm.anmelden("hausmeister", sys.argv[1])
erw("hausmeister nach TOTP-Einrichtung angemeldet", bool(hm_geheim), True)
erw("Passwortbestätigung", hm.bestaetigen().status, 200)

# --- A1: Gruppenadmin --------------------------------------------------------
anna_pw = pw()
r = hm.ocs("POST", "/cloud/users", {"userid": "anna", "password": anna_pw, "groups[]": "familie", "quota": "5 GB"})
erw("Gruppenadmin legt Konto anna in familie an", r.ocs(), 200)
r = hm.ocs("POST", "/cloud/users", {"userid": "bert", "password": pw()})
erw("Konto ohne Gruppe anlegen", r.ocs(), [400, 403, 106])
erw("Kontingent setzen", hm.ocs("PUT", "/cloud/users/anna", {"key": "quota", "value": "2 GB"}), 200)
erw("Passwort mit 19 Zeichen", hm.ocs("PUT", "/cloud/users/anna", {"key": "password", "value": "a" * 19}), [102, 107, 403, 400])
erw("Passwort mit 20 Zeichen", hm.ocs("PUT", "/cloud/users/anna", {"key": "password", "value": anna_pw}), 200)
erw("anna in admin aufnehmen", hm.ocs("POST", "/cloud/users/anna/groups", {"groupid": "admin"}), [403, 104])
erw("sich selbst in admin aufnehmen", hm.ocs("POST", "/cloud/users/hausmeister/groups", {"groupid": "admin"}), [403, 104])
erw("anna zum Gruppenadmin von admin machen", hm.ocs("POST", "/cloud/users/anna/subadmins", {"groupid": "admin"}), [403, 104])
r = hm.ocs("POST", "/apps/provisioning_api/api/v1/config/apps/core/shareapi_enforce_links_password", {"value": "no"})
erw("Freigaberegel per AppConfig-API abschwächen", r.status, [403, 401])
r = hm.ocs("POST", "/apps/provisioning_api/api/v1/config/apps/files_sharing/outgoing_server2server_share_enabled", {"value": "yes"})
erw("Föderation per AppConfig-API einschalten", r.status, [403, 401])
erw("Adminseite Teilen", hm.anfrage("GET", "/index.php/settings/admin/sharing").status, [403, 302, 303])
erw("Appverwaltung: App aktivieren", hm.ocs("POST", "/apps/appstore/api/v1/apps/enable", {"appIds[]": "files_trashbin"}).status, [403, 401])
erw("Einstellung unverändert", occ("config:app:get", "core", "shareapi_enforce_links_password"), ["yes", "1"])
erw("Papierkorb weiter aus", "files_trashbin" in occ("app:list", "--disabled"), True)

# --- Kontopasswort allein an WebDAV/OCS --------------------------------------
roh = Sitzung()
roh.basic = "anna:" + anna_pw
erw("WebDAV mit Kontopasswort allein", roh.anfrage("PROPFIND", "/remote.php/dav/files/anna/", header={"Depth": "0"}).status, 401)
erw("OCS mit Kontopasswort allein", roh.ocs("GET", "/cloud/user").status, 401)

# --- A2: Linkfreigaben als anna ----------------------------------------------
an = Sitzung()
open("/home/labor/anna-pass", "w").write(anna_pw)
open("/home/labor/anna-totp", "w").write(an.anmelden("anna", anna_pw))
an.bestaetigen()
an.anfrage("MKCOL", "/remote.php/dav/files/anna/ordner")
erw("Datei hochladen (Websitzung)", an.anfrage("PUT", "/remote.php/dav/files/anna/datei.txt", roh=b"hallo").status, [201, 204])
S = "/apps/files_sharing/api/v1/shares"
lp = pw()
link = lambda **k: an.ocs("POST", S, dict({"path": "/datei.txt", "shareType": 3}, **k))  # noqa: E731
erw("Link ohne Passwort und Ablauf", link(), [400, 403])
r = link(password=lp)
erw("Link mit Passwort ohne Ablauf", r.ocs(), [200, 400])
if r.ocs() == 200:
    print("        automatisch gesetzter Ablauf:", r.json()["ocs"]["data"]["expiration"])
erw("Link ohne Passwort mit Ablauf 10 Tage", link(expireDate=tag(10)), [400, 403])
erw("Link mit Ablauf 15 Tage", link(password=lp, expireDate=tag(15)), [400, 403, 404])
erw("Linkpasswort 11 Zeichen", link(password="abcdefghijk", expireDate=tag(10)), [400, 403])
r = link(password="Xq7#lkzrT9pa", expireDate=tag(10))
erw("Linkpasswort 12 Zeichen, Ablauf 10 Tage", r.ocs(), 200)
if r.ocs() != 200:
    sys.exit("Abbruch: kein gültiger Link")
sid = r.json()["ocs"]["data"]["id"]
token = r.json()["ocs"]["data"]["token"]
erw("nachträglich Ablauf +30 Tage", an.ocs("PUT", S + "/" + sid, {"expireDate": tag(30)}), [400, 403, 404])
erw("nachträglich Ablauf entfernen", an.ocs("PUT", S + "/" + sid, {"expireDate": ""}), [400, 403])
erw("nachträglich Passwort entfernen", an.ocs("PUT", S + "/" + sid, {"password": ""}), [400, 403])
erw("nachträglich Ablauf 14 Tage", an.ocs("PUT", S + "/" + sid, {"expireDate": tag(14)}), 200)
erw("Upload-Link ohne Passwort", an.ocs("POST", S, {"path": "/ordner", "shareType": 3, "publicUpload": "true"}), [400, 403])
erw("Upload-Link 15 Tage", an.ocs("POST", S, {"path": "/ordner", "shareType": 3, "publicUpload": "true",
                                              "password": lp, "expireDate": tag(15)}).ocs(), [400, 403, 404])
erw("Datei-Drop mit Passwort und 14 Tagen", an.ocs("POST", S, {"path": "/ordner", "shareType": 3, "permissions": 4,
                                                              "password": lp, "expireDate": tag(14)}).ocs(), 200)
erw("Freigabe per Mail", link(shareType=4, shareWith="x@example.org"), [400, 403, 404])
erw("Föderierte Freigabe", link(shareType=6, shareWith="bob@fremd.example"), [400, 403, 404])
erw("Interne Freigabe an hausmeister", link(shareType=0, shareWith="hausmeister"), 200)

# Öffentlicher Zugriff: Passwort nötig; abgelaufen unbenutzbar
pub = Sitzung()
erw("öffentlicher Link ohne Passwort", pub.anfrage("GET", "/index.php/s/" + token + "/download").status, [401, 403, 302, 303])
def oeffentlich(token, passwort):
    """Link wie ein Browser öffnen: Passwortformular, danach Download."""
    p = Sitzung()
    ziel = p.anfrage("GET", "/index.php/s/" + token).headers.get("Location") or ""
    if "authenticate" not in ziel:
        return 404
    p._token(ziel)
    p.anfrage("POST", ziel, {"password": passwort, "requesttoken": p.rt})
    # 200 = Freigabeseite sichtbar, 303 = weiter zum Passwortformular
    return p.anfrage("GET", "/index.php/s/" + token).status


erw("gültiger Link mit Passwort (Browser)", oeffentlich(token, "Xq7#lkzrT9pa"), 200)
erw("gültiger Link mit falschem Passwort", oeffentlich(token, "falschfalsch1"), 303)
subprocess.run(["sudo", "mariadb", "nextcloud", "-e",
                "UPDATE oc_share SET expiration='2000-01-01 00:00:00' WHERE id=%s" % int(sid)], check=True)
subprocess.run(["sudo", "systemctl", "restart", "valkey-server"], check=True)
erw("abgelaufener Link mit Passwort (Browser)", oeffentlich(token, "Xq7#lkzrT9pa"), 404)
jobs = occ("background-job:list", "--class=OCA\\Files_Sharing\\ExpireSharesJob", "--output=json")
import json as _j
for j in _j.loads(jobs or "[]"):
    occ("background-job:execute", "--force-execute", str(j["id"]))
rest = subprocess.run(["sudo", "mariadb", "-N", "nextcloud", "-e", "SELECT COUNT(*) FROM oc_share WHERE id=%s" % int(sid)],
                      capture_output=True, text=True).stdout.strip()
erw("abgelaufener Link vom Hintergrundjob entfernt", rest, "0")
print("FEHLER insgesamt:", fehler)
sys.exit(1 if fehler else 0)
