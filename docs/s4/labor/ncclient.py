"""Kleiner Nextcloud-Webclient für S4-Labortests (kein Produktcode).

Meldet sich wie ein Browser an (Formular, TOTP-Einrichtung oder -Abfrage,
Passwortbestätigung) und ruft danach OCS und WebDAV mit der Sitzung auf.
Nur Python-Standardbibliothek; läuft in der Labor-VM mit python3 -I.
"""
import base64, hmac, http.cookiejar, json, re, socket, ssl, struct, time, urllib.error, urllib.parse, urllib.request

# Von außen (Infrastruktur-VM): Namen der Testzone auf die Labor-IP lenken.
ZIEL = None
_gai = socket.getaddrinfo


def ziel_setzen(ip):
    """Alle Namen unter familie.test auf ip auflösen (nur Laborclient)."""
    global ZIEL
    ZIEL = ip

    def gai(host, *a, **k):
        if isinstance(host, str) and host.endswith(".familie.test"):
            host = ZIEL
        return _gai(host, *a, **k)
    socket.getaddrinfo = gai


def totp(secret, t=None):
    k = base64.b32decode(secret.upper() + "=" * (-len(secret) % 8))
    h = hmac.new(k, struct.pack(">Q", int(t or time.time()) // 30), "sha1").digest()
    o = h[-1] & 15
    return "%06d" % ((struct.unpack(">I", h[o:o + 4])[0] & 0x7FFFFFFF) % 1000000)


class Antwort:
    def __init__(self, status, body, headers, url):
        self.status, self.body, self.headers, self.url = status, body, headers, url

    def json(self):
        return json.loads(self.body)

    def ocs(self):
        """OCS-Statuscode aus einer JSON-Antwort (oder None)."""
        try:
            return self.json()["ocs"]["meta"]["statuscode"]
        except Exception:
            return None


class _KeinRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


class Sitzung:
    def __init__(self, basis="http://localhost", ca=None):
        self.basis = basis
        self.jar = http.cookiejar.CookieJar()
        handler = [urllib.request.HTTPCookieProcessor(self.jar), _KeinRedirect]
        if ca:
            handler.append(urllib.request.HTTPSHandler(context=ssl.create_default_context(cafile=ca)))
        self.op = urllib.request.build_opener(*handler)
        self.rt = None
        self.basic = None

    def anfrage(self, methode, pfad, daten=None, header=None, roh=None):
        url = pfad if pfad.startswith("http") else self.basis + pfad
        h = {"Origin": self.basis}
        if self.rt:
            h["requesttoken"] = self.rt
        if self.basic:
            h["Authorization"] = "Basic " + base64.b64encode(self.basic.encode()).decode()
        h.update(header or {})
        body = roh
        if daten is not None:
            body = urllib.parse.urlencode(daten, doseq=True).encode()
            h.setdefault("Content-Type", "application/x-www-form-urlencoded")
        req = urllib.request.Request(url, data=body, method=methode, headers=h)
        try:
            with self.op.open(req, timeout=120) as r:
                return Antwort(r.status, r.read().decode("utf-8", "replace"), r.headers, url)
        except urllib.error.HTTPError as e:
            return Antwort(e.code, e.read().decode("utf-8", "replace"), e.headers, url)

    def _token(self, pfad):
        a = self.anfrage("GET", pfad)
        m = re.search(r'data-requesttoken="([^"]+)"', a.body)
        if m:
            self.rt = m.group(1)
        return a

    def anmelden(self, nutzer, passwort, geheimnis=None):
        """Passwortanmeldung; richtet TOTP bei Bedarf ein. Gibt das TOTP-Geheimnis zurück."""
        self.nutzer, self.passwort = nutzer, passwort
        self._token("/login")
        a = self.anfrage("POST", "/login", {"user": nutzer, "password": passwort,
                                             "requesttoken": self.rt, "timezone": "Europe/Berlin"})
        ziel = a.headers.get("Location", "")
        if "setupchallenge" in ziel:
            self._token("/index.php/login/setupchallenge/totp")
            r = self.anfrage("POST", "/index.php/apps/twofactor_totp/settings/enable", {"state": 1})
            geheimnis = r.json()["secret"]
            self.anfrage("POST", "/index.php/apps/twofactor_totp/settings/enable", {"state": 2, "code": totp(geheimnis)})
            self.anfrage("POST", "/index.php/login/setupchallenge/totp", {"requesttoken": self.rt})
            # Nach der Einrichtung wird regulär mit dem Faktor angemeldet.
            self.jar.clear()
            self.rt = None
            time.sleep(31)
            return self.anmelden(nutzer, passwort, geheimnis)
        if "challenge" in ziel:
            for versuch in range(2):
                self._token("/index.php/login/challenge/totp")
                r = self.anfrage("POST", "/index.php/login/challenge/totp",
                                 {"requesttoken": self.rt, "challenge": totp(geheimnis)})
                if "challenge" not in r.headers.get("Location", ""):
                    break
                # Nextcloud sperrt einen schon verwendeten Zeitschritt; nächsten abwarten.
                time.sleep(31 - time.time() % 30)
            else:
                raise RuntimeError("TOTP abgelehnt")
        elif a.status != 303:
            raise RuntimeError("Anmeldung fehlgeschlagen: %s %s" % (a.status, ziel))
        self._token("/index.php/apps/files/")
        return geheimnis

    def bestaetigen(self):
        """Passwortbestätigung der Websitzung (für Konto- und Freigabeverwaltung)."""
        return self.anfrage("POST", "/index.php/login/confirm", {"password": self.passwort})

    def ocs(self, methode, pfad, daten=None):
        sep = "&" if "?" in pfad else "?"
        return self.anfrage(methode, "/ocs/v2.php" + pfad + sep + "format=json", daten,
                            {"OCS-APIRequest": "true", "Accept": "application/json"})
