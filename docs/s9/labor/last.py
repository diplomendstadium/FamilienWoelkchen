#!/usr/bin/python3 -I
"""Referenzlast und Dauerprüfung (SPEC.md 20.2, T26) – Labortreiber, kein Produktcode.

Läuft als root auf dem Testserver (Dienst fw-last.service) und überlebt den
geplanten Neustart: Zustand und Messwerte liegen unter /root/last. Domain und
Adressen stammen aus der Installation; im Repository stehen keine Testwerte.

Aufruf:
  last.py einrichten        Konten, Geräte und Zustand anlegen (einmalig)
  last.py fuellen GB        Nextcloud mit synthetischen Dateien füllen
  last.py vpn-zugang        VPN-Verwaltung zurücksetzen und mit eigenem TOTP einrichten
                            (nur Testserver, V-S9-3); Zugang in vpn-zugang.json
  last.py lauf              Dauerlast mit Messung und Spitzenlastfällen
  last.py neuer-lauf DAUER_H TAKT UPDATEVERZ
                            Messwerte des bisherigen Laufs nach lauf-START/ verschieben und
                            einen neuen Lauf vorbereiten; TAKT verkürzt die Abstände der
                            Spitzenlastfälle und Mailrunden (1 = stündlich, 0.4 = alle 24 min)
  last.py dns NS            (intern) DNS-Last im Netznamensraum NS
  last.py durchsatz NS URL  (intern) Download über das Gerät im Namensraum NS
  last.py auswerten [VERZ]  Zusammenfassung der Messwerte (Standard: laufender Lauf)
"""
import base64, csv, hashlib, http.client, imaplib, json, os, random, re, smtplib, socket, ssl, statistics
import subprocess, sys, threading, time, urllib.parse
from email.message import EmailMessage

D = "/root/last"
ZUSTAND = D + "/zustand.json"
INST = "/var/lib/familienwoelkchen/installation.json"
STOP = threading.Event()
SCHREIB = threading.Lock()


def jetzt():
    return time.time()


def protokoll(datei, *werte):
    """Hängt eine CSV-Zeile mit Zeitstempel an."""
    with SCHREIB, open(os.path.join(D, datei), "a", newline="") as f:
        csv.writer(f).writerow([int(jetzt())] + list(werte))


def notiz(text):
    protokoll("ereignisse.csv", text)


def lade():
    return json.load(open(ZUSTAND))


def speichere(z):
    tmp = ZUSTAND + ".neu"
    with open(os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
        json.dump(z, f, indent=1)
    os.replace(tmp, ZUSTAND)


def sh(*a, eingabe=None, pruefen=True, env=None):
    r = subprocess.run(a, input=eingabe, capture_output=True, text=True, env=env)
    if pruefen and r.returncode != 0:
        raise RuntimeError(f"{a[0]} {a[1] if len(a) > 1 else ''}: {r.stderr.strip()[:300]}")
    return r.stdout


def rpc(sock, op, args=None, timeout=120):
    s = socket.socket(socket.AF_UNIX)
    s.settimeout(timeout)
    s.connect(sock)
    s.sendall((json.dumps({"v": 1, "op": op, "args": args or {}}) + "\n").encode())
    a = json.loads(s.makefile().readline())
    s.close()
    return a


# --- HTTPS zum eigenen Server (öffentliche IPv4, SNI je Hostname) ---------

CTX = ssl.create_default_context()


class Ziel:
    def __init__(self, z):
        self.domain, self.ip = z["domain"], z["ipv4"]

    def verbindung(self, name, timeout=120):
        host = f"{name}.{self.domain}" if name else self.domain
        c = http.client.HTTPSConnection(self.ip, 443, timeout=timeout, context=CTX)
        # SNI und Zertifikatsprüfung auf den Hostnamen, Verbindung zur IP.
        c.host = host
        c._create_connection = lambda addr, *a, **k: socket.create_connection((self.ip, 443), *a, **k)
        return c, host


def anfrage(ziel, name, methode, pfad, body=None, kopf=None, lesen=True, timeout=120):
    c, host = ziel.verbindung(name, timeout)
    k = {"Host": host}
    k.update(kopf or {})
    t0 = jetzt()
    c.request(methode, pfad, body=body, headers=k)
    r = c.getresponse()
    daten = r.read() if lesen else None
    c.close()
    return r.status, daten, jetzt() - t0


# --- Einrichtung ----------------------------------------------------------

OCC = "/root/occ"


def occ(*a, env=None):
    e = dict(os.environ)
    e.update(env or {})
    return sh(OCC, *a, env=e)


def wg_paar():
    priv = sh("wg", "genkey").strip()
    pub = sh("wg", "pubkey", eingabe=priv + "\n").strip()
    return priv, pub


def einrichten():
    os.makedirs(D, exist_ok=True)
    inst = json.load(open(INST))
    e = inst["eingaben"]
    z = {"domain": e["domain"], "ipv4": e.get("ipv4") or inst.get("ipv4"), "nextcloud": [], "vpn": {},
         "pad": "lasttest-" + time.strftime("%Y%m%d"), "start": None, "spitzen": {}}
    if not z["ipv4"]:
        z["ipv4"] = sh("sh", "-c", "ip -4 route get 1.1.1.1 | sed -n 's/.* src \\([0-9.]*\\).*/\\1/p'").strip()
    # Drei Nextcloud-Konten mit App-Passwort (WebDAV wie ein Sync-Client).
    vorhanden = occ("user:list", "--output=json")
    for i in (1, 2, 3):
        u = f"last{i}"
        if u not in json.loads(vorhanden):
            pw = base64.b32encode(os.urandom(20)).decode().lower()
            occ("user:add", "--password-from-env", "--display-name", f"Last {i}", u, env={"OC_PASS": pw})
        tok = occ("user:auth-tokens:add", u).strip().splitlines()
        app = [l for l in tok if re.fullmatch(r"[A-Za-z0-9-]{20,}", l.strip().split()[-1])]
        z["nextcloud"].append({"name": u, "app": app[-1].strip().split()[-1]})
    # Zwei VPN-Geräte: normal und Tor (SPEC.md 20.2).
    for art in ("normal", "tor"):
        priv, pub = wg_paar()
        a = rpc("/run/familienwoelkchen-wg/vpn.sock", "anlegen",
                {"name": f"Last {art}", "public_key": pub, "ablauf": 0, "modus": art})
        if not a.get("ok"):
            raise RuntimeError(f"VPN-Gerät {art}: {a}")
        gid = a["daten"]["id"] if "id" in a["daten"] else a["daten"]["geraet"]["id"]
        k = rpc("/run/familienwoelkchen-wg/vpn.sock", "konfig", {"id": gid})["daten"]
        z["vpn"][art] = {"id": gid, "priv": priv, "konfig": k["konfig"].replace(k["platzhalter"], priv)}
    if os.path.exists("/tmp/vf.py"):
        sh("python3", "/tmp/vf.py", pruefen=False)
    speichere(z)
    print("eingerichtet:", ", ".join(u["name"] for u in z["nextcloud"]), "| VPN:", ", ".join(z["vpn"]))


def wg_konfig(text):
    teil, w = None, {"Interface": {}, "Peer": {}}
    for l in text.splitlines():
        l = l.strip()
        if l.startswith("["):
            teil = l.strip("[]")
        elif "=" in l and teil:
            k, v = l.split("=", 1)
            w[teil][k.strip()] = v.strip()
    return w


def netns(z, art):
    """Legt den Namensraum mit dem WireGuard-Gerät an (idempotent, nach Neustart erneut)."""
    ns = "last" + art[0]
    if ns in sh("ip", "netns", "list"):
        return ns
    k = wg_konfig(z["vpn"][art]["konfig"])
    i, p = k["Interface"], k["Peer"]
    dev = ns + "wg"
    sh("ip", "link", "del", dev, pruefen=False)
    sh("ip", "netns", "add", ns)
    sh("ip", "link", "add", dev, "type", "wireguard")
    pk = os.path.join(D, ns + ".key")
    with open(os.open(pk, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
        f.write(z["vpn"][art]["priv"] + "\n")
    port = p["Endpoint"].rsplit(":", 1)[1]
    cmd = ["wg", "set", dev, "private-key", pk, "peer", p["PublicKey"], "endpoint", f"{z['ipv4']}:{port}",
           "allowed-ips", "0.0.0.0/0,::/0", "persistent-keepalive", "25"]
    if p.get("PresharedKey"):
        psk = os.path.join(D, ns + ".psk")
        with open(os.open(psk, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
            f.write(p["PresharedKey"] + "\n")
        cmd[5:5] = []
        cmd += ["preshared-key", psk]
    sh(*cmd)
    sh("ip", "link", "set", dev, "netns", ns)
    sh("ip", "-n", ns, "link", "set", "lo", "up")
    for a in i["Address"].split(","):
        sh("ip", "-n", ns, "addr", "add", a.strip(), "dev", dev)
    sh("ip", "-n", ns, "link", "set", dev, "up")
    sh("ip", "-n", ns, "route", "add", "default", "dev", dev)
    if ":" in i["Address"]:
        sh("ip", "-n", ns, "-6", "route", "add", "default", "dev", dev, pruefen=False)
    os.makedirs(f"/etc/netns/{ns}", exist_ok=True)
    with open(f"/etc/netns/{ns}/resolv.conf", "w") as f:
        for d in i.get("DNS", "").split(","):
            if d.strip():
                f.write(f"nameserver {d.strip()}\n")
    return ns


# --- Füllen ---------------------------------------------------------------

def dav(z, u, methode, pfad, body=None, kopf=None, lesen=True, timeout=600):
    auth = base64.b64encode(f"{u['name']}:{u['app']}".encode()).decode()
    k = {"Authorization": "Basic " + auth, "OCS-APIRequest": "true"}
    k.update(kopf or {})
    return anfrage(Ziel(z), "cloud", methode, f"/remote.php/dav/files/{u['name']}{pfad}", body, k, lesen, timeout)


class Zufall:
    """Datei-Inhalt als Strom ohne großen Speicher (nicht komprimierbar)."""

    def __init__(self, n):
        self.rest = n
        self.h = hashlib.sha256()

    def read(self, k=-1):
        if self.rest <= 0:
            return b""
        k = min(self.rest, 1 << 20 if k is None or k < 0 else k)
        b = os.urandom(k)
        self.rest -= k
        self.h.update(b)
        return b


def hochladen(z, u, pfad, n):
    q = Zufall(n)
    st, _, dt = dav(z, u, "PUT", pfad, q, {"Content-Length": str(n)})
    return st, dt, q.h.hexdigest()


def fuellen(gb):
    z = lade()
    ziel = int(float(gb) * (1 << 30))
    je = ziel // len(z["nextcloud"])
    ts = [threading.Thread(target=fuellen_konto, args=(z, u, je)) for u in z["nextcloud"]]
    for t in ts:
        t.start()
    for t in ts:
        t.join()
    notiz(f"gefuellt {gb} GB")


def fuellen_konto(z, u, je):
    if True:
        for d in ("/fuell", "/fuell/klein", "/fuell/gross", "/sync"):
            dav(z, u, "MKCOL", d)
        n = 0
        # Ein Zwanzigstel als viele kleine Dateien (Inoden, Datenbankzeilen), Rest groß.
        i = 0
        while n < je // 20:
            g = random.randint(4 << 10, 256 << 10)
            st, _, _ = hochladen(z, u, f"/fuell/klein/k{i:06d}.bin", g)
            if st not in (201, 204):
                raise RuntimeError(f"PUT klein {st}")
            n += g
            i += 1
        j = 0
        while n < je:
            g = min(512 << 20, je - n)
            st, dt, _ = hochladen(z, u, f"/fuell/gross/g{j:03d}.bin", g)
            if st not in (201, 204):
                raise RuntimeError(f"PUT groß {st}")
            n += g
            j += 1
            print(f"{u['name']}: {n >> 20} MiB ({dt:.0f} s für {g >> 20} MiB)", flush=True)


# --- Lastteile ------------------------------------------------------------

def schleife(name, intervall, f, *a):
    """Ruft f periodisch auf; Fehler werden gezählt, nicht verschluckt."""
    while not STOP.is_set():
        t0 = jetzt()
        try:
            f(*a)
        except Exception as e:  # Lastteil läuft weiter, Fehler steht im Protokoll
            protokoll("fehler.csv", name, type(e).__name__, str(e)[:200])
        STOP.wait(max(1, intervall - (jetzt() - t0)))


def nc_sync(z, u, zaehler):
    """Sync-Client: zehn kleine Dateien hoch, Liste, alte löschen."""
    zaehler[0] += 1
    for i in range(10):
        st, dt, _ = hochladen(z, u, f"/sync/s{zaehler[0] % 30:02d}-{i}.bin", random.randint(1 << 10, 128 << 10))
        protokoll("nextcloud.csv", u["name"], "put-klein", st, f"{dt:.3f}")
    st, _, dt = dav(z, u, "PROPFIND", "/sync/", None, {"Depth": "1"})
    protokoll("nextcloud.csv", u["name"], "propfind", st, f"{dt:.3f}")


def nc_gross(z, u):
    """Große Datei hoch, herunter, vergleichen, löschen."""
    n = 300 << 20
    st, dt, h = hochladen(z, u, "/sync/gross.bin", n)
    protokoll("nextcloud.csv", u["name"], "put-gross", st, f"{dt:.3f}")
    c, host = Ziel(z).verbindung("cloud", 900)
    auth = base64.b64encode(f"{u['name']}:{u['app']}".encode()).decode()
    t0 = jetzt()
    c.request("GET", f"/remote.php/dav/files/{u['name']}/sync/gross.bin", headers={"Host": host, "Authorization": "Basic " + auth})
    r = c.getresponse()
    g = hashlib.sha256()
    while True:
        b = r.read(1 << 20)
        if not b:
            break
        g.update(b)
    c.close()
    protokoll("nextcloud.csv", u["name"], "get-gross", r.status if g.hexdigest() == h else "abweichend", f"{jetzt() - t0:.3f}")
    st, _, dt = dav(z, u, "DELETE", "/sync/gross.bin")
    protokoll("nextcloud.csv", u["name"], "delete-gross", st, f"{dt:.3f}")


def verwaltung(z):
    """Verwaltungsaufrufe ohne Anmeldung (Startseite und Anmeldeseite)."""
    for name in ("admin", "mail", "vpn"):
        st, _, dt = anfrage(Ziel(z), name, "GET", "/anmelden")
        protokoll("verwaltung.csv", name, st, f"{dt:.3f}")
    st, _, dt = anfrage(Ziel(z), "", "GET", "/")
    protokoll("verwaltung.csv", "start", st, f"{dt:.3f}")


# Angemeldete Verwaltung (V-S9-3): eigener Zugang der VPN-Verwaltung.

VPNZUGANG = D + "/vpn-zugang.json"


def totp(seed, t=None):
    k = base64.b32decode(seed + "=" * (-len(seed) % 8))
    h = __import__("hmac").new(k, int((t or jetzt()) // 30).to_bytes(8, "big"), "sha1").digest()
    o = h[-1] & 15
    return "%06d" % ((int.from_bytes(h[o:o + 4], "big") & 0x7FFFFFFF) % 1000000)


class Browser:
    """Sitzung mit Cookies, CSRF-Feld und Origin wie ein Browser."""

    def __init__(self, z, name):
        self.z, self.name, self.kekse = z, name, {}

    def req(self, methode, pfad, form=None):
        c, host = Ziel(self.z).verbindung(self.name, 30)
        k = {"Host": host}
        if self.kekse:
            k["Cookie"] = "; ".join(f"{a}={b}" for a, b in self.kekse.items())
        body = None
        if form is not None:
            body = urllib.parse.urlencode(form)
            k["Content-Type"] = "application/x-www-form-urlencoded"
            k["Origin"] = "https://" + host
        t0 = jetzt()
        c.request(methode, pfad, body=body, headers=k)
        r = c.getresponse()
        d = r.read().decode("utf-8", "replace")
        dt = jetzt() - t0
        for a, v in r.getheaders():
            if a.lower() == "set-cookie":
                n, _, rest = v.partition("=")
                w = rest.split(";", 1)[0]
                if "Max-Age=0" in v or w == "":
                    self.kekse.pop(n, None)
                else:
                    self.kekse[n] = w
        c.close()
        return r.status, r.getheader("Location", ""), d, dt

    def post(self, pfad, formseite=None, **felder):
        m = re.search(r'name="csrf" value="([^"]+)"', self.req("GET", formseite or pfad)[2])
        f = {"csrf": m.group(1) if m else ""}
        f.update(felder)
        return self.req("POST", pfad, f)


def vpn_zugang():
    z = lade()
    r = subprocess.run(["script", "-qec", "familienwoelkchen account-reset vpn", "/dev/null"], input="vpn\n\n",
                       capture_output=True, text=True, timeout=120)
    m = re.search(r"Passwort: (\S+)", r.stdout)
    if not m:
        raise SystemExit("account-reset ohne Passwort: " + r.stdout[-300:])
    b = Browser(z, "vpn")
    st, ort, _, _ = b.post("/anmelden", benutzer="hausmeister", passwort=m.group(1).strip())
    if ort != "/einrichtung/passwort":
        raise SystemExit(f"Anmeldung mit Startpasswort: {st} {ort}")
    neu = base64.b32encode(os.urandom(20)).decode().lower()
    st, ort, _, _ = b.post("/einrichtung/passwort", neu=neu, neu2=neu)
    if ort != "/einrichtung/faktor":
        raise SystemExit(f"Erstwechsel: {st} {ort}")
    seed = re.search(r'<p class="geheim">([A-Z2-7 ]+)</p>', b.req("GET", "/einrichtung/faktor")[2]).group(1).replace(" ", "")
    st, ort, _, _ = b.post("/einrichtung/faktor", code=totp(seed))
    if ort != "/einrichtung/codes":
        raise SystemExit(f"TOTP-Einrichtung: {st} {ort}")
    b.req("GET", "/einrichtung/codes")
    with open(os.open(VPNZUGANG, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
        json.dump({"passwort": neu, "seed": seed}, f)
    print("VPN-Verwaltung eingerichtet; Zugang in", VPNZUGANG)


SITZUNG = {}


def verwaltung_angemeldet(z):
    """Angemeldete Seiten der VPN-Verwaltung; meldet sich bei Bedarf neu an."""
    if not os.path.exists(VPNZUGANG):
        return
    zg = json.load(open(VPNZUGANG))
    b = SITZUNG.get("vpn")
    if b is None:
        b = Browser(z, "vpn")
        st, ort, _, _ = b.post("/anmelden", benutzer="hausmeister", passwort=zg["passwort"])
        if ort != "/anmelden/faktor":
            raise RuntimeError(f"Anmeldung {st} {ort}")
        time.sleep(31 - jetzt() % 30)  # ein noch nicht benutzter TOTP-Schritt
        st, ort, _, _ = b.post("/anmelden/faktor", code=totp(zg["seed"]))
        if ort != "/":
            raise RuntimeError(f"Faktor {st} {ort}")
        SITZUNG["vpn"] = b
        protokoll("ereignisse.csv", "vpn-verwaltung angemeldet")
    for pfad in ("/", "/dns", "/anleitungen", "/konto", f"/geraete/{z['vpn']['normal']['id']}"):
        st, ort, _, dt = b.req("GET", pfad)
        if st != 200:
            SITZUNG.pop("vpn", None)
        protokoll("verwaltung.csv", "vpn-angemeldet" + pfad, st, f"{dt:.3f}")


# WebSocket (RFC 6455) mit Socket.IO 4 für Etherpad.

class WS:
    def __init__(self, z, pfad):
        raw = socket.create_connection((z["ipv4"], 443), timeout=60)
        host = "pad." + z["domain"]
        self.s = CTX.wrap_socket(raw, server_hostname=host)
        key = base64.b64encode(os.urandom(16)).decode()
        self.s.sendall((f"GET {pfad} HTTP/1.1\r\nHost: {host}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                        f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\nOrigin: https://{host}\r\n\r\n").encode())
        kopf = b""
        while b"\r\n\r\n" not in kopf:
            b = self.s.recv(1)
            if not b:
                raise ConnectionError("Handshake abgebrochen")
            kopf += b
        if b" 101 " not in kopf.split(b"\r\n")[0]:
            raise ConnectionError("kein Upgrade: " + kopf.split(b"\r\n")[0].decode())
        self.puffer = b""

    def _lies(self, n):
        while len(self.puffer) < n:
            b = self.s.recv(65536)
            if not b:
                raise ConnectionError("Verbindung zu")
            self.puffer += b
        d, self.puffer = self.puffer[:n], self.puffer[n:]
        return d

    def senden(self, text):
        p = text.encode()
        m = os.urandom(4)
        h = bytes([0x81])
        if len(p) < 126:
            h += bytes([0x80 | len(p)])
        elif len(p) < 65536:
            h += bytes([0xFE]) + len(p).to_bytes(2, "big")
        else:
            h += bytes([0xFF]) + len(p).to_bytes(8, "big")
        self.s.sendall(h + m + bytes(b ^ m[i % 4] for i, b in enumerate(p)))

    def empfangen(self):
        while True:
            a, b = self._lies(2)
            n = b & 0x7F
            if n == 126:
                n = int.from_bytes(self._lies(2), "big")
            elif n == 127:
                n = int.from_bytes(self._lies(8), "big")
            p = self._lies(n)
            op = a & 0x0F
            if op == 8:
                raise ConnectionError("Close")
            if op in (1, 2):
                return p.decode(errors="replace")

    def zu(self):
        try:
            self.s.close()
        except OSError:
            pass


def b36(n):
    z = "0123456789abcdefghijklmnopqrstuvwxyz"
    s = ""
    while True:
        n, r = divmod(n, 36)
        s = z[r] + s
        if n == 0:
            return s


def editor(z, nr, pause):
    """Ein Etherpad-Editor: verbindet sich, schreibt alle pause Sekunden ein Zeichen."""
    pad = z["pad"]
    ws = WS(z, f"/socket.io/?padId={urllib.parse.quote(pad)}&EIO=4&transport=websocket")
    try:
        ws.empfangen()  # Engine.IO open
        ws.senden("40")
        token = "t." + base64.b32encode(os.urandom(15)).decode().lower()
        rev, laenge, wartet, gesendet, autor = None, None, False, 0.0, None
        while not STOP.is_set():
            try:
                m = ws.empfangen()
            except socket.timeout:
                if wartet:
                    raise ConnectionError("keine Bestätigung in 30 s")
                m = ""
            if m == "2":
                ws.senden("3")
            elif m.startswith("40"):
                ws.senden('42' + json.dumps(["message", {"component": "pad", "type": "CLIENT_READY", "padId": pad,
                                                         "sessionID": "null", "token": token,
                                                         "userInfo": {"colorId": None, "name": f"Last {nr}"}}]))
            elif m.startswith("42"):
                _, msg = json.loads(m[2:])
                t, d = msg.get("type"), msg.get("data") or {}
                if t == "CLIENT_VARS":
                    cv = d["collab_client_vars"]
                    rev, laenge = cv["rev"], len(cv["initialAttributedText"]["text"])
                    autor = d["userId"]  # Einfügungen tragen das Autorattribut (Etherpad verlangt es)
                elif t == "COLLABROOM" and d.get("type") == "NEW_CHANGES":
                    k = re.match(r"Z:([0-9a-z]+)([<>])([0-9a-z]+)", d["changeset"])
                    a, v, b = int(k.group(1), 36), k.group(2), int(k.group(3), 36)
                    rev, laenge = d["newRev"], a + b if v == ">" else a - b
                elif t == "COLLABROOM" and d.get("type") == "ACCEPT_COMMIT":
                    rev, laenge, wartet = d["newRev"], laenge + 1, False
                    protokoll("etherpad.csv", nr, "commit", f"{jetzt() - gesendet:.3f}")
                elif t == "disconnect" or msg.get("disconnect"):
                    raise ConnectionError("disconnect " + str(msg.get("disconnect")))
            if rev is not None and not wartet and jetzt() - gesendet >= pause:
                ws.senden('42' + json.dumps(["message", {"type": "COLLABROOM", "component": "pad", "data": {
                    "type": "USER_CHANGES", "baseRev": rev, "changeset": f"Z:{b36(laenge)}>1*0+1$x",
                    "apool": {"numToAttrib": {"0": ["author", autor]}, "nextNum": 1}}}]))
                wartet, gesendet = True, jetzt()
                ws.s.settimeout(30)
            elif not wartet:
                ws.s.settimeout(max(0.5, pause - (jetzt() - gesendet)))
    finally:
        ws.zu()


def editor_dauer(z, nr, pause):
    while not STOP.is_set():
        try:
            editor(z, nr, pause)
        except Exception as e:
            protokoll("fehler.csv", f"etherpad{nr}", type(e).__name__, str(e)[:200])
            STOP.wait(10)


def mail_runde(z, nr):
    """Eine Mail von außen an eigen@, Abruf per IMAP, eine Mail nach außen (Posteo-Testpostfach)."""
    pf = json.load(open("/root/pf.json"))["daten"]
    an = pf["login"]
    m = EmailMessage()
    m["From"] = "lasttest@absender.example"
    m["To"] = an
    m["Subject"] = f"Lasttest eingehend {nr}"
    m["Message-ID"] = f"<last.{time.time_ns()}@absender.example>"
    m.set_content("Synthetische Mail der Referenzlast.\n" + "x" * 2000 + "\n")
    t0 = jetzt()
    s = smtplib.SMTP(z["ipv4"], 25, local_hostname="mx.absender.example", timeout=90)
    s.starttls(context=ssl._create_unverified_context())
    s.ehlo("mx.absender.example")
    try:
        s.sendmail("lasttest@absender.example", [an], m.as_bytes())
        protokoll("mail.csv", "ein", "angenommen", f"{jetzt() - t0:.3f}")
    except smtplib.SMTPException as e:
        protokoll("mail.csv", "ein", "abgelehnt", str(e)[:120])
    s.quit()
    time.sleep(20)
    t0 = jetzt()
    im = imaplib.IMAP4_SSL(z["ipv4"], 993, ssl_context=ssl._create_unverified_context(), timeout=60)
    im.login(pf["login"], pf["passwort"])
    im.select("INBOX")
    _, ids = im.search(None, f'SUBJECT "Lasttest eingehend {nr}"')
    gefunden = len(ids[0].split())
    for i in ids[0].split():
        im.fetch(i, "(RFC822)")
        im.store(i, "+FLAGS", "\\Deleted")
    im.expunge()
    im.logout()
    protokoll("mail.csv", "imap", gefunden, f"{jetzt() - t0:.3f}")
    ziel = z.get("mail_aussen")
    if ziel:
        m = EmailMessage()
        m["From"] = an
        m["To"] = ziel
        m["Subject"] = f"FamilienWoelkchen Lasttest ausgehend {nr}"
        m.set_content("Testmail der 24-Stunden-Referenzlast. Bitte ignorieren.\n")
        t0 = jetzt()
        s = smtplib.SMTP_SSL(z["ipv4"], 465, context=ssl._create_unverified_context(), timeout=90)
        s.login(pf["login"], pf["passwort"])
        try:
            s.sendmail(an, [ziel], m.as_bytes())
            protokoll("mail.csv", "aus", "angenommen", f"{jetzt() - t0:.3f}")
        except smtplib.SMTPException as e:
            protokoll("mail.csv", "aus", "abgelehnt", str(e)[:120])
        s.quit()


# --- DNS-Last im Namensraum (eigener Prozess) -----------------------------

NAMEN = ["debian.org", "wikipedia.org", "example.org", "heise.de", "tagesschau.de", "posteo.de", "mozilla.org",
         "kernel.org", "doubleclick.net", "googleadservices.com", "ads.example.com", "openstreetmap.org",
         "github.com", "python.org", "golang.org", "nextcloud.com", "torproject.org", "bahn.de", "dwd.de",
         "zdf.de"]


def dns_frage(name, typ=1):
    q = os.urandom(2) + b"\x01\x00\x00\x01\x00\x00\x00\x00\x00\x00"
    for t in name.split("."):
        q += bytes([len(t)]) + t.encode()
    return q + b"\x00" + typ.to_bytes(2, "big") + b"\x00\x01"


def dns_last(ns, rate):
    server = [l.split()[1] for l in open(f"/etc/netns/{ns}/resolv.conf") if l.startswith("nameserver")][0]
    fam = socket.AF_INET6 if ":" in server else socket.AF_INET
    s = socket.socket(fam, socket.SOCK_DGRAM)
    s.settimeout(2)
    ok = fehl = 0
    lat = []
    t_block = jetzt()
    while True:
        t0 = jetzt()
        n = random.choice(NAMEN)
        if random.random() < 0.2:
            n = f"x{random.randrange(1 << 30)}.{n}"  # Cache-Fehlschlag
        try:
            s.sendto(dns_frage(n, random.choice((1, 28))), (server, 53))
            s.recvfrom(4096)
            ok += 1
            lat.append(jetzt() - t0)
        except OSError:
            fehl += 1
        if jetzt() - t_block >= 60:
            lat.sort()
            p95 = lat[int(len(lat) * 0.95)] if lat else 0
            print(f"{int(jetzt())},{ns},{ok},{fehl},{(ok + fehl) / (jetzt() - t_block):.1f},{p95:.4f}", flush=True)
            ok = fehl = 0
            lat = []
            t_block = jetzt()
        time.sleep(max(0, 1 / rate - (jetzt() - t0)))


def durchsatz(ns, url):
    """Lädt url über das Gerät und gibt Bytes/s aus."""
    u = urllib.parse.urlsplit(url)
    t0 = jetzt()
    c = http.client.HTTPSConnection(u.hostname, 443, timeout=600, context=CTX)
    c.request("GET", u.path, headers={"User-Agent": "fw-lasttest"})
    r = c.getresponse()
    n, anfang = 0, b""
    while True:
        b = r.read(1 << 16)
        if not b:
            break
        if n < 200:
            anfang += b[:200]
        n += len(b)
    tor = re.search(rb'"IsTor":\s*(true|false)', anfang)
    print(f"{r.status},{n},{n / (jetzt() - t0):.0f}" + (f",IsTor={tor.group(1).decode()}" if tor else ""))


def ns_aufruf(ns, *a, timeout=900):
    return subprocess.run(["ip", "netns", "exec", ns, "python3", "-I", os.path.abspath(__file__), *a],
                          capture_output=True, text=True, timeout=timeout)


def vpn_messung(z, runde):
    """Stündlich: Durchsatz über das normale Gerät, Tor-Ausgang über das Tor-Gerät.
    Den Tor-Durchsatz misst nur die erste Runde (das Tor-Netz nicht belasten)."""
    runde[0] += 1
    ziele = [("normal", "https://fsn1-speed.hetzner.com/100MB.bin"), ("tor", "https://check.torproject.org/api/ip")]
    if runde[0] == 1:
        ziele.append(("tor", "https://fsn1-speed.hetzner.com/100MB.bin"))
    for art, url in ziele:
        ns = netns(z, art)
        try:
            r = ns_aufruf(ns, "durchsatz", ns, url)
            protokoll("vpn.csv", art, url, (r.stdout or r.stderr).strip()[-200:])
        except subprocess.TimeoutExpired:
            protokoll("vpn.csv", art, url, "Zeitüberschreitung (900 s)")


# --- Messung ----------------------------------------------------------------

def cg(unit, datei):
    try:
        return open(f"/sys/fs/cgroup/system.slice/{unit}/{datei}").read()
    except OSError:
        return ""


def einheiten():
    """Pfade der gemessenen Dienste unter system.slice (auch in Unter-Slices wie verwaltung@)."""
    basis = "/sys/fs/cgroup/system.slice"
    pfade = [u for u in os.listdir(basis) if u.endswith(".service")]
    for sl in os.listdir(basis):
        if sl.endswith(".slice") and "familienwoelkchen" in sl:
            pfade += [f"{sl}/{u}" for u in os.listdir(os.path.join(basis, sl)) if u.endswith(".service")]
    return sorted(p for p in pfade if "familienwoelkchen" in p or p.split("@")[0].split(".")[0] in (
        "mariadb", "caddy", "postfix", "dovecot", "unbound", "chrony", "valkey-server", "tor"))


def messen():
    mi = dict(l.split(":", 1) for l in open("/proc/meminfo"))
    avail = int(mi["MemAvailable"].split()[0]) // 1024
    v = os.statvfs("/")
    frei = v.f_bavail * v.f_frsize >> 20
    v = os.statvfs("/srv/nextcloud")
    ncfrei = v.f_bavail * v.f_frsize >> 20
    last = open("/proc/loadavg").read().split()[0]
    oom = 0
    for u in einheiten():
        for l in cg(u, "memory.events").splitlines():
            if l.startswith("oom_kill "):
                oom += int(l.split()[1])
    q = sum(len(fs) for d in ("incoming", "active", "deferred", "hold")
            for _, _, fs in os.walk(f"/var/spool/postfix/{d}"))
    dbs = sum(os.path.getsize(os.path.join(p, f)) for d in ("/var/lib/familienwoelkchen", "/var/lib/familienwoelkchen-maild",
                                                             "/var/lib/familienwoelkchen-wg", "/var/lib/familienwoelkchen-dns")
              if os.path.isdir(d) for p, _, fs in os.walk(d) for f in fs if ".db" in f) >> 20
    mysql = sum(os.path.getsize(os.path.join(p, f)) for p, _, fs in os.walk("/var/lib/mysql") for f in fs) >> 20
    protokoll("system.csv", avail, frei, ncfrei, last, oom, q, dbs, mysql)
    zeile = []
    for u in einheiten():
        c = cg(u, "memory.current").strip()
        if c:
            zeile += [u.rsplit("/", 1)[-1].replace(".service", ""), int(c) >> 20, (int(cg(u, "memory.peak").strip() or 0)) >> 20]
    protokoll("dienste.csv", *zeile)


def kernel_oom():
    r = sh("journalctl", "-k", "-b", "--no-pager", "-q", "-g", "Out of memory|oom-kill", pruefen=False)
    return len([l for l in r.splitlines() if l.strip()])


# --- Spitzenlastfälle -------------------------------------------------------

def spitzen(z, start):
    """Führt jeden Fall einmal zu seiner Stunde aus; der Zustand überlebt den Neustart."""
    plan = [
        (1.0, "angriff", angriff),
        (2.0, "listen", listen_spitze),
        (3.0, "nextcloud-scan", lambda z: protokoll("spitzen.csv", "files-scan", zeit(lambda: occ("files:scan", "--all")))),
        (4.0, "wartung", lambda z: protokoll("spitzen.csv", "wartung", json.dumps(
            rpc("/run/familienwoelkchen/broker.sock", "job.starten", {"art": "wartung"}))[:200])),
        (5.0, "update", update),
        (6.0, "absturz", absturz),
        (7.0, "vollbackup", vollbackup),
        (9.0, "neustart", neustart),
    ]
    takt = float(z.get("takt_h", 1.0))
    for stunde, name, f in plan:
        if name in z["spitzen"]:
            continue
        while not STOP.is_set() and jetzt() < start + stunde * takt * 3600:
            STOP.wait(30)
        if STOP.is_set():
            return
        z["spitzen"][name] = int(jetzt())
        speichere(z)
        notiz("spitze " + name)
        try:
            f(z)
        except Exception as e:
            protokoll("fehler.csv", "spitze-" + name, type(e).__name__, str(e)[:200])
        notiz("spitze " + name + " ende")


def listen_spitze(z):
    """Listenaktualisierung; danach erzwingt eine kurze Testfreigabe einen
    Neuaufbau bei aktiver alter Tabelle (wie nachts bei geänderten Listen, B-S9-7)."""
    sock = "/run/familienwoelkchen-dns/dns.sock"
    protokoll("spitzen.csv", "listen", json.dumps(rpc(sock, "listen.aktualisieren", {}, 900))[:200])
    while rpc(sock, "status", {}, 60).get("daten", {}).get("aktualisierung_laeuft"):
        STOP.wait(10)
    vorher = rpc(sock, "status", {}, 60).get("daten", {}).get("freigaben") or []
    t0 = jetzt()
    rpc(sock, "freigaben.setzen", {"namen": vorher + ["lasttest-neuaufbau.example"]}, 60)
    STOP.wait(120)
    rpc(sock, "freigaben.setzen", {"namen": vorher}, 60)
    STOP.wait(120)
    protokoll("spitzen.csv", "neuaufbau", f"{jetzt() - t0:.0f} s", json.dumps(
        {k: v for k, v in rpc(sock, "status", {}, 60).get("daten", {}).items() if k in ("regeln", "filterset_seit")}))


def zeit(f):
    t0 = jetzt()
    f()
    return f"{jetzt() - t0:.1f}"


def angriff(z):
    """Begrenzter Angriff gegen Anmeldung und Padneuanlage (nur eigener Server)."""
    codes = {}
    for i in range(60):
        c, host = Ziel(z).verbindung("admin")
        c.request("GET", "/anmelden", headers={"Host": host})
        r = c.getresponse()
        seite = r.read().decode(errors="replace")
        keks = "; ".join(v.split(";", 1)[0] for k, v in r.getheaders() if k.lower() == "set-cookie")
        csrf = re.search(r'name="csrf" value="([^"]*)"', seite)
        body = urllib.parse.urlencode({"csrf": csrf.group(1) if csrf else "", "benutzer": "hausmeister",
                                       "passwort": "falsch" * 4})
        c.request("POST", "/anmelden", body=body, headers={"Host": host, "Content-Type": "application/x-www-form-urlencoded",
                                                           "Origin": f"https://{host}", "Cookie": keks})
        r = c.getresponse()
        text = r.read().decode(errors="replace")
        st = f"{r.status}{'-gesperrt' if re.search('zu viele|gesperrt|später', text, re.I) else ''}"
        c.close()
        codes[st] = codes.get(st, 0) + 1
    protokoll("spitzen.csv", "angriff-login", json.dumps(codes))
    ok = abgelehnt = 0
    for i in range(40):
        try:
            ws = WS(z, f"/socket.io/?padId=lastangriff{i}{os.getpid()}&EIO=4&transport=websocket")
            ws.empfangen()
            ws.senden("40")
            ws.empfangen()
            ws.senden('42' + json.dumps(["message", {"component": "pad", "type": "CLIENT_READY",
                                                     "padId": f"lastangriff-{i}-{int(jetzt())}", "sessionID": "null",
                                                     "token": "t." + os.urandom(10).hex(), "userInfo": {}}]))
            ws.s.settimeout(15)
            while True:
                m = ws.empfangen()
                if m.startswith("42"):
                    t = json.loads(m[2:])[1]
                    if t.get("type") == "CLIENT_VARS":
                        ok += 1
                    else:
                        abgelehnt += 1
                    break
                if m == "2":
                    ws.senden("3")
            ws.zu()
        except Exception:
            abgelehnt += 1
    protokoll("spitzen.csv", "angriff-pads", ok, abgelehnt)


def vollbackup(z):
    """Direkter Backupstream mit Nextcloud und Mail; die Bytes werden nur gezählt."""
    t0 = jetzt()
    # Das Skript kommt über stdin: fw-admin darf /root/last nicht lesen.
    with open("/dev/null", "wb") as nul, open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "voll.py"), "rb") as skript:
        r = subprocess.run(["setpriv", "--reuid=fw-admin", "--regid=fw-admin", "--init-groups", "python3", "-I",
                            "-", json.dumps({"nextcloud": True, "mail": True})],
                           stdin=skript, stdout=nul, stderr=subprocess.PIPE, timeout=6 * 3600, cwd="/")
    r.stderr = r.stderr.decode("utf-8", "replace")
    protokoll("spitzen.csv", "vollbackup", r.returncode, f"{jetzt() - t0:.0f} s",
              r.stderr.strip()[-300:].replace("\n", " | "))


def erreichbar(z):
    """Welche Fachkomponenten antworten gerade (von außen gesehen)?"""
    w = {}
    for name, host, pfad in (("nextcloud", "cloud", "/status.php"), ("etherpad", "pad", "/"), ("verwaltung", "admin", "/anmelden")):
        try:
            w[name] = anfrage(Ziel(z), host, "GET", pfad, timeout=10)[0] == 200
        except Exception:
            w[name] = False
    for name, port, tls, gruss in (("imap", 993, True, b"* OK"), ("smtp", 25, False, b"220")):
        try:
            s = socket.create_connection((z["ipv4"], port), timeout=10)
            if tls:
                s = ssl._create_unverified_context().wrap_socket(s)
            s.settimeout(10)
            w[name] = s.recv(256).startswith(gruss)
            s.close()
        except Exception:
            w[name] = False
    return w


def aktiv(u):
    return sh("systemctl", "is-active", u, pruefen=False).strip() == "active"


ABSTURZ = ["caddy", "familienwoelkchen-nextcloud-php", "mariadb", "valkey-server", "familienwoelkchen-etherpad",
           "dovecot", "postfix", "familienwoelkchen-maild", "familienwoelkchen-dns", "unbound", "familienwoelkchen-tor",
           "familienwoelkchen-vpn", "familienwoelkchen-verwaltung@admin", "familienwoelkchen-broker",
           "familienwoelkchen-monitor", "familienwoelkchen-protokoll"]


def absturz(z):
    """T03: je Dienst SIGKILL, dann je drei Diensten eine erzwungene Speichergrenze."""
    vorher = erreichbar(z)
    protokoll("absturz.csv", "vorher", json.dumps(vorher))
    for u in ABSTURZ:
        unit = u + ".service"
        sh("systemctl", "kill", "-s", "KILL", unit, pruefen=False)
        t0 = jetzt()
        time.sleep(2)
        waehrend = erreichbar(z)
        while not aktiv(unit) and jetzt() - t0 < 90:
            time.sleep(1)
        zurueck = f"{jetzt() - t0:.0f}" if aktiv(unit) else "nicht-neu-gestartet"
        if not aktiv(unit):
            sh("systemctl", "start", unit, pruefen=False)
        time.sleep(15)
        nachher = erreichbar(z)
        protokoll("absturz.csv", "kill", u, zurueck, ",".join(k for k, v in waehrend.items() if not v and vorher.get(k)),
                  ",".join(k for k, v in nachher.items() if not v and vorher.get(k)))
    for u in ("familienwoelkchen-etherpad", "familienwoelkchen-dns", "familienwoelkchen-nextcloud-php"):
        unit = u + ".service"
        alt_max = sh("systemctl", "show", "-p", "MemoryMax", "--value", unit).strip()
        alt_high = sh("systemctl", "show", "-p", "MemoryHigh", "--value", unit).strip()
        ev = lambda: int(([l.split()[1] for l in cg(unit, "memory.events").splitlines() if l.startswith("oom_kill ")] or ["0"])[0])
        cur = int(cg(unit, "memory.current").strip() or 0)
        oom0 = ev()
        grenze = max(8 << 20, cur // 3)
        sh("systemctl", "set-property", "--runtime", unit, f"MemoryHigh={grenze}", f"MemoryMax={grenze}", pruefen=False)
        time.sleep(20)
        waehrend = erreichbar(z)
        oom = ev() - oom0
        sh("systemctl", "set-property", "--runtime", unit, f"MemoryMax={alt_max}", f"MemoryHigh={alt_high}", pruefen=False)
        for f in ("50-MemoryMax.conf", "50-MemoryHigh.conf"):
            try:
                os.remove(f"/run/systemd/system.control/{unit}.d/{f}")
            except OSError:
                pass
        sh("systemctl", "daemon-reload", pruefen=False)
        t0 = jetzt()
        while not aktiv(unit) and jetzt() - t0 < 90:
            time.sleep(1)
        if not aktiv(unit):
            sh("systemctl", "start", unit, pruefen=False)
        time.sleep(15)
        nachher = erreichbar(z)
        protokoll("absturz.csv", "grenze", u, f"{grenze >> 20}MiB", f"oom_kill+{oom}",
                  sh("systemctl", "show", "-p", "MemoryMax", "--value", unit).strip(),
                  ",".join(k for k, v in waehrend.items() if not v and vorher.get(k)),
                  ",".join(k for k, v in nachher.items() if not v and vorher.get(k)))


def update(z):
    """Softwareupdate aus lokalen Dateien (manueller U1-Weg) unter Last; Ziel steht in zustand.json."""
    u = z.get("update")
    if not u:
        protokoll("spitzen.csv", "update", "kein Ziel eingetragen")
        return
    t0 = jetzt()
    with open(os.path.join(D, "update.log"), "w") as log, \
            open(os.open(os.path.join(D, "update-zugang.txt"), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as zg:
        r = subprocess.run(["sh", "familienwoelkchen-install.sh", "--nicht-interaktiv", "--fingerprint-bestaetigt", u["fp"],
                            "--domain", z["domain"], "--ipv6", "ja", "--aktualisieren", "--zugangsdaten-fd", "3"],
                           cwd=u["dir"], stdout=log, stderr=subprocess.STDOUT, preexec_fn=lambda: os.dup2(zg.fileno(), 3), close_fds=False, timeout=3 * 3600)
    protokoll("spitzen.csv", "update", r.returncode, f"{jetzt() - t0:.0f} s")


def neustart(z):
    notiz("neustart ausgeloest")
    STOP.set()
    subprocess.run(["systemctl", "reboot"])


# --- Lauf -------------------------------------------------------------------

def lauf():
    z = lade()
    if not z.get("start"):
        z["start"] = int(jetzt())
        speichere(z)
    start = z["start"]
    ende = start + int(float(z.get("dauer_h", 24)) * 3600)
    if jetzt() >= ende:
        notiz("lauf beendet")
        return
    notiz("lauf (neu) gestartet")
    protokoll("system.csv", "kernel-oom", kernel_oom())
    for art in z["vpn"]:
        try:
            netns(z, art)
        except Exception as e:
            protokoll("fehler.csv", "netns-" + art, type(e).__name__, str(e)[:200])
    teile = [threading.Thread(target=schleife, args=("messung", 60, messen), daemon=True),
             threading.Thread(target=schleife, args=("verwaltung", 10, verwaltung, z), daemon=True),
             threading.Thread(target=schleife, args=("verwaltung-angemeldet", 10, verwaltung_angemeldet, z), daemon=True),
             threading.Thread(target=schleife, args=("vpn", 3600, vpn_messung, z, [0]), daemon=True),
             threading.Thread(target=spitzen, args=(z, start), daemon=True)]
    for i, u in enumerate(z["nextcloud"]):
        teile.append(threading.Thread(target=schleife, args=(f"sync-{u['name']}", 120, nc_sync, z, u, [0]), daemon=True))
        teile.append(threading.Thread(target=lambda u=u, i=i: (STOP.wait(600 * (i + 1)),
                                                                schleife(f"gross-{u['name']}", 3600, nc_gross, z, u)),
                                      daemon=True))
    for nr in (1, 2, 3):
        teile.append(threading.Thread(target=editor_dauer, args=(z, nr, 5 + nr), daemon=True))
    mailnr = [z.get("mailnr", 0)]

    def mail():
        mailnr[0] += 1
        z["mailnr"] = mailnr[0]
        mail_runde(z, mailnr[0])

    teile.append(threading.Thread(target=schleife, args=("mail", int(4 * 3600 * float(z.get("takt_h", 1.0))), mail), daemon=True))
    dnsp = {}
    for art, rate in (("normal", 25), ("tor", 2)):
        ns = "last" + art[0]
        f = open(os.path.join(D, f"dns-{art}.csv"), "a")
        dnsp[art] = subprocess.Popen(["ip", "netns", "exec", ns, "python3", "-I", os.path.abspath(__file__), "dns", ns, str(rate)],
                                     stdout=f, stderr=subprocess.STDOUT)
    for t in teile:
        t.start()
    while not STOP.is_set() and jetzt() < ende:
        STOP.wait(30)
    STOP.set()
    for p in dnsp.values():
        p.terminate()
    if jetzt() >= ende:
        notiz("lauf beendet")
        protokoll("system.csv", "kernel-oom", kernel_oom())


# --- Auswertung -------------------------------------------------------------

def p95(werte):
    w = sorted(werte)
    return w[int(len(w) * 0.95)] if w else float("nan")


def neuer_lauf(dauer_h, takt, updateverz):
    """Archiviert die Messwerte des bisherigen Laufs und setzt Start und Spitzen zurück."""
    z = lade()
    if z.get("start"):
        ziel = os.path.join(D, f"lauf-{z['start']}")
        os.makedirs(ziel, exist_ok=True)
        for f in os.listdir(D):
            if f.endswith(".csv") or f == "update.log":
                os.replace(os.path.join(D, f), os.path.join(ziel, f))
        print("bisheriger Lauf archiviert in", ziel)
    if not os.path.isfile(os.path.join(updateverz, "familienwoelkchen-install.sh")):
        raise SystemExit("kein Freigabeverzeichnis: " + updateverz)
    z.update({"start": None, "spitzen": {}, "mailnr": 0, "dauer_h": float(dauer_h), "takt_h": float(takt)})
    z["update"]["dir"] = os.path.abspath(updateverz)
    speichere(z)
    print(f"neuer Lauf vorbereitet: {dauer_h} h, Takt {takt}, Update aus {z['update']['dir']}")


def auswerten(verz=None):
    z = lade()
    D = verz or globals()["D"]
    zeilen = lambda f: list(csv.reader(open(os.path.join(D, f)))) if os.path.exists(os.path.join(D, f)) else []
    sysz = [r for r in zeilen("system.csv") if len(r) == 9]
    if sysz:
        avail = [int(r[1]) for r in sysz]
        frei = [int(r[2]) for r in sysz]
        print(f"Zeitraum: {time.strftime('%d.%m. %H:%M', time.localtime(int(sysz[0][0])))} bis "
              f"{time.strftime('%d.%m. %H:%M', time.localtime(int(sysz[-1][0])))} ({(int(sysz[-1][0]) - int(sysz[0][0])) / 3600:.1f} h)")
        print(f"MemAvailable MiB: min {min(avail)}, median {statistics.median(avail):.0f}, max {max(avail)}")
        print(f"Frei / MiB: min {min(frei)}, max {max(frei)}; Nextcloud-Volume frei min {min(int(r[3]) for r in sysz)}")
        print(f"Last (1 min): max {max(float(r[4]) for r in sysz):.2f}; cgroup-OOM-Kills max {max(int(r[5]) for r in sysz)}")
        print(f"Postfix-Queue max {max(int(r[6]) for r in sysz)}; eigene DBs MiB {sysz[0][7]} → {sysz[-1][7]}; "
              f"MariaDB MiB {sysz[0][8]} → {sysz[-1][8]}")
    print("Kernel-OOM je Boot:", [r[2] for r in zeilen("system.csv") if len(r) == 3 and r[1] == "kernel-oom"])
    spitze = {}
    for r in zeilen("dienste.csv"):
        for i in range(1, len(r) - 2, 3):
            spitze[r[i]] = max(spitze.get(r[i], 0), int(r[i + 2]))
    print("Spitzen je Dienst (memory.peak, MiB):", ", ".join(f"{k.replace('familienwoelkchen-', 'fw-')} {v}"
                                                             for k, v in sorted(spitze.items(), key=lambda x: -x[1])))
    vw = zeilen("verwaltung.csv")
    for art, w in (("ohne Anmeldung", [r for r in vw if not r[1].startswith("vpn-angemeldet")]),
                   ("angemeldet (VPN)", [r for r in vw if r[1].startswith("vpn-angemeldet")])):
        if w:
            print(f"Verwaltung {art}: {len(w)} Aufrufe, p95 {p95([float(r[3]) for r in w]):.3f} s, "
                  f"max {max(float(r[3]) for r in w):.3f} s, Status {sorted(set(r[2] for r in w))}")
    nc = zeilen("nextcloud.csv")
    for art in ("put-klein", "propfind", "put-gross", "get-gross", "delete-gross"):
        w = [r for r in nc if r[2] == art]
        if w:
            print(f"Nextcloud {art}: {len(w)}, p95 {p95([float(r[4]) for r in w]):.2f} s, Status {sorted(set(r[3] for r in w))}")
    ep = zeilen("etherpad.csv")
    if ep:
        print(f"Etherpad: {len(ep)} Änderungen bestätigt, p95 {p95([float(r[3]) for r in ep]):.3f} s")
    for art in ("normal", "tor"):
        d = [r.strip().split(",") for r in open(os.path.join(D, f"dns-{art}.csv")) if re.match(r"^\d+,", r)] \
            if os.path.exists(os.path.join(D, f"dns-{art}.csv")) else []
        if d:
            ok = sum(int(r[2]) for r in d)
            fehl = sum(int(r[3]) for r in d)
            print(f"DNS {art}: {ok} Antworten, {fehl} ohne Antwort, mittlere Rate {statistics.mean(float(r[4]) for r in d):.1f}/s, "
                  f"p95 max {max(float(r[5]) for r in d):.3f} s")
    for r in zeilen("vpn.csv"):
        print("VPN", time.strftime("%H:%M", time.localtime(int(r[0]))), r[1], r[3])
    for r in zeilen("mail.csv"):
        print("Mail", time.strftime("%H:%M", time.localtime(int(r[0]))), *r[1:])
    for r in zeilen("absturz.csv"):
        print("T03", *r[1:])
    for r in zeilen("spitzen.csv"):
        print("Spitze", time.strftime("%H:%M", time.localtime(int(r[0]))), *r[1:])
    f = zeilen("fehler.csv")
    zaehl = {}
    for r in f:
        zaehl[(r[1], r[2])] = zaehl.get((r[1], r[2]), 0) + 1
    print("Fehler:", ", ".join(f"{a}/{b} ×{n}" for (a, b), n in sorted(zaehl.items())) or "keine")


if __name__ == "__main__":
    a = sys.argv[1:]
    if a[:1] == ["einrichten"]:
        einrichten()
    elif a[:1] == ["fuellen"]:
        fuellen(a[1])
    elif a[:1] == ["vpn-zugang"]:
        vpn_zugang()
    elif a[:1] == ["lauf"]:
        lauf()
    elif a[:1] == ["dns"]:
        dns_last(a[1], float(a[2]))
    elif a[:1] == ["durchsatz"]:
        durchsatz(a[1], a[2])
    elif a[:1] == ["neuer-lauf"]:
        neuer_lauf(a[1], a[2], a[3])
    elif a[:1] == ["auswerten"]:
        auswerten(a[1] if len(a) > 1 else None)
    else:
        print(__doc__)
        sys.exit(2)
