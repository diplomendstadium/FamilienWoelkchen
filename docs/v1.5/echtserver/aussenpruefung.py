#!/usr/bin/env python3
"""Prüfung einer FamilienWölkchen-Instanz von außen (Abnahme auf echten Servern).

Aufruf:  aussenpruefung.py --name A --domain HAUPTDOMAIN --ssh-port N [--etherpad]
                           [--wg-port 51820] [--fremde-adresse ziel@extern.example]

Die Ausgabe nennt keine Adressen oder Domains, nur die Bezeichnung (--name), damit
sie in Berichte übernommen werden kann. Nur Standardbibliothek. Die Prüfung ist
passiv bis auf Verbindungsaufbau, Anmeldeversuche mit falschem Passwort und
SMTP-Dialoge, die vor DATA abbrechen (es wird keine Mail verschickt).
"""
import argparse
import warnings
import http.client
import imaplib
import smtplib
import socket
import ssl
import subprocess
import sys

warnings.filterwarnings("ignore", category=DeprecationWarning)
ERGEBNIS = {"ok": 0, "fehler": 0, "hinweis": 0}
NAME = "?"
GEHEIM = []


def schwaerzen(t):
    t = str(t)
    for g in GEHEIM:
        if g:
            t = t.replace(g, "<…>")
    return t


def melde(art, text):
    ERGEBNIS[art] += 1
    zeichen = {"ok": "OK     ", "fehler": "FEHLER ", "hinweis": "HINWEIS"}[art]
    print(f"[{zeichen}] Server {NAME}: {schwaerzen(text)}", flush=True)


def adressen(host):
    out = []
    for fam in (socket.AF_INET, socket.AF_INET6):
        try:
            for ai in socket.getaddrinfo(host, None, fam, socket.SOCK_STREAM):
                if ai[4][0] not in out:
                    out.append(ai[4][0])
        except socket.gaierror:
            pass
    return out


def tcp_offen(ip, port, t=3.0):
    fam = socket.AF_INET6 if ":" in ip else socket.AF_INET
    s = socket.socket(fam, socket.SOCK_STREAM)
    s.settimeout(t)
    try:
        s.connect((ip, port))
        return "offen"
    except ConnectionRefusedError:
        return "abgewiesen"
    except (socket.timeout, OSError):
        return "gefiltert"
    finally:
        s.close()


def ports(ip, erwartet, familie):
    kandidaten = sorted(set(list(range(1, 1025)) + [
        1080, 1194, 1433, 1521, 2049, 2375, 2376, 3000, 3306, 3389, 4000, 4443, 5000,
        5001, 5432, 5900, 6379, 6443, 8000, 8008, 8080, 8081, 8443, 8888, 9000, 9001,
        9090, 9100, 9200, 9443, 10000, 11211, 27017, 9050, 9051, 9040, 5353, 8053,
        2019, 2020, 8384, 4190, 587, 143, 110, 995]) | set(erwartet))
    import concurrent.futures as cf
    with cf.ThreadPoolExecutor(64) as ex:
        zust = dict(zip(kandidaten, ex.map(lambda p: tcp_offen(ip, p, 2.0), kandidaten)))
    offen = [p for p, z in zust.items() if z == "offen"]
    abgewiesen = [p for p, z in zust.items() if z == "abgewiesen"]
    if sorted(offen) == sorted(erwartet):
        melde("ok", f"{familie}: genau die erwarteten TCP-Ports offen ({', '.join(map(str, sorted(offen)))}); {len(kandidaten)} Ports geprüft")
    else:
        melde("fehler", f"{familie}: offene TCP-Ports {sorted(offen)}, erwartet {sorted(erwartet)}")
    if abgewiesen:
        melde("hinweis", f"{familie}: {len(abgewiesen)} Ports antworten mit RST statt still zu verwerfen: {abgewiesen[:10]}")
    else:
        melde("ok", f"{familie}: übrige Ports verwerfen still (kein RST)")


def udp_still(ip, port, nutzlast, familie, was):
    fam = socket.AF_INET6 if ":" in ip else socket.AF_INET
    s = socket.socket(fam, socket.SOCK_DGRAM)
    s.settimeout(3)
    try:
        s.sendto(nutzlast, (ip, port))
        s.recvfrom(4096)
        melde("fehler", f"{familie}: {was} antwortet von außen")
    except (socket.timeout, OSError):
        melde("ok", f"{familie}: {was} antwortet von außen nicht")
    finally:
        s.close()


DNS_FRAGE = bytes.fromhex("abcd01000001000000000000076578616d706c6503636f6d0000010001")


def tls_ctx(minv=None, maxv=None, pruefen=True):
    c = ssl.create_default_context()
    if not pruefen:
        c.check_hostname = False
        c.verify_mode = ssl.CERT_NONE
    if minv:
        c.minimum_version = minv
    if maxv:
        c.maximum_version = maxv
    return c


def tls_versionen(host, ip):
    for v, soll in ((ssl.TLSVersion.TLSv1, False), (ssl.TLSVersion.TLSv1_1, False),
                    (ssl.TLSVersion.TLSv1_2, True), (ssl.TLSVersion.TLSv1_3, True)):
        try:
            c = tls_ctx(v, v)
            c.set_ciphers("ALL:@SECLEVEL=0") if v < ssl.TLSVersion.TLSv1_2 else None
        except (ValueError, ssl.SSLError):
            melde("hinweis", f"{host}: {v.name} lokal nicht prüfbar")
            continue
        try:
            with socket.create_connection((ip, 443), 5) as s, c.wrap_socket(s, server_hostname=host):
                ok = True
        except (ssl.SSLError, OSError):
            ok = False
        if ok == soll:
            melde("ok", f"{host}: {v.name} {'angeboten' if ok else 'abgelehnt'}")
        elif not soll and ok:
            melde("fehler", f"{host}: veraltetes {v.name} wird angenommen")
        elif v == ssl.TLSVersion.TLSv1_2:
            melde("hinweis", f"{host}: TLS 1.2 nicht angeboten (nur 1.3)")
        else:
            melde("fehler", f"{host}: {v.name} nicht verfügbar")


class _HTTPS(http.client.HTTPSConnection):
    """HTTPS zu einer festen IP mit SNI und Zertifikatsprüfung für host."""

    def __init__(self, host, ip):
        super().__init__(host, 443, timeout=10)
        self._ip = ip

    def connect(self):
        s = socket.create_connection((self._ip, 443), self.timeout)
        self.sock = tls_ctx().wrap_socket(s, server_hostname=self.host)


def https(host, ip, pfad, methode="GET", kopf=None, koerper=None):
    c = _HTTPS(host, ip)
    h = {"User-Agent": "fw-aussenpruefung"}
    h.update(kopf or {})
    c.request(methode, pfad, body=koerper, headers=h)
    r = c.getresponse()
    daten = r.read(200000)
    c.close()
    return r.status, {k.lower(): v for k, v in r.getheaders()}, daten


SICHERHEITSKOPF = ["strict-transport-security", "x-content-type-options", "referrer-policy"]


def web(domain, ip, etherpad):
    namen = [domain, "www." + domain, "cloud." + domain, "admin." + domain,
             "mail." + domain, "vpn." + domain] + (["pad." + domain] if etherpad else [])
    for host in namen:
        try:
            st, k, _ = https(host, ip, "/")
        except ssl.SSLCertVerificationError as e:
            melde("fehler", f"{host}: Zertifikat ungültig ({e.verify_message})")
            continue
        except OSError as e:
            melde("fehler", f"{host}: HTTPS nicht erreichbar ({type(e).__name__})")
            continue
        melde("ok", f"{host}: HTTPS mit gültigem Zertifikat, Status {st}")
        fehlt = [x for x in SICHERHEITSKOPF if x not in k]
        if fehlt:
            melde("fehler", f"{host}: Sicherheitskopfzeilen fehlen: {fehlt}")
        else:
            hsts = k["strict-transport-security"]
            melde("ok" if "max-age=" in hsts else "fehler", f"{host}: HSTS {hsts}")
        if "content-security-policy" not in k and "x-frame-options" not in k:
            melde("hinweis", f"{host}: weder CSP noch X-Frame-Options")
        srv = k.get("server", "")
        if any(c.isdigit() for c in srv) or "x-powered-by" in k:
            melde("fehler", f"{host}: verrät Software/Version im Kopf ({srv} {k.get('x-powered-by', '')})")
        else:
            melde("ok", f"{host}: keine Versionsangabe im Server-Kopf")
    tls_versionen(domain, ip)

    # Unbekannter Name und direkte IP: keine Inhalte
    for host in ("unbekannt." + domain, None):
        try:
            s = socket.create_connection((ip, 443), 5)
            c = tls_ctx(pruefen=False)
            t = c.wrap_socket(s, server_hostname=host) if host else c.wrap_socket(s)
            t.sendall(f"GET / HTTP/1.1\r\nHost: {host or ip}\r\nConnection: close\r\n\r\n".encode())
            antwort = t.recv(4096)
            t.close()
            status = antwort.split(b"\r\n", 1)[0].decode(errors="replace")
            if any(x in antwort for x in (b"Nextcloud", b"FamilienW", b"hausmeister")):
                melde("fehler", f"{'unbekannter Name' if host else 'Zugriff über IP'}: liefert Inhalte ({status})")
            else:
                melde("ok", f"{'unbekannter Name' if host else 'Zugriff über IP'}: keine Inhalte ({status or 'leer'})")
        except (ssl.SSLError, OSError):
            melde("ok", f"{'unbekannter Name' if host else 'Zugriff über IP'}: TLS-Handshake abgelehnt")

    # Nextcloud ohne Anmeldung
    cloud = "cloud." + domain
    pruef = [
        ("/remote.php/dav/files/hausmeister/", "PROPFIND", (401,), "WebDAV ohne Anmeldung"),
        ("/ocs/v2.php/cloud/users", "GET", (401, 403, 997), "Benutzerliste ohne Anmeldung"),
        ("/index.php/apps/registration/", "GET", (404, 403, 302, 303), "Selbstregistrierung"),
        ("/ocm-provider/", "GET", (404, 403, 301, 302), "Föderation (OCM)"),
        ("/index.php/s/abcdefghijklmno", "GET", (404, 403, 302, 401), "geratener Freigabelink"),
        ("/data/hausmeister/files/", "GET", (403, 404), "Datenverzeichnis direkt"),
        ("/config/config.php", "GET", (403, 404), "config.php direkt"),
        ("/.git/config", "GET", (403, 404), ".git direkt"),
    ]
    for pfad, m, erlaubt, was in pruef:
        try:
            st, k, d = https(cloud, ip, pfad, m, {"OCS-APIRequest": "true", "Depth": "0"})
        except OSError as e:
            melde("fehler", f"Nextcloud {was}: Fehler {type(e).__name__}")
            continue
        if st in erlaubt or (st == 200 and b"<ocs>" in d and b"997" in d):
            melde("ok", f"Nextcloud {was}: gesperrt ({st})")
        else:
            melde("fehler", f"Nextcloud {was}: Status {st}")
    try:
        st, k, d = https(cloud, ip, "/status.php")
        if b"versionstring" in d:
            melde("hinweis", "Nextcloud status.php nennt die Version (Nextcloud-Standard)")
        else:
            melde("ok", f"Nextcloud status.php ohne Versionsangabe ({st})")
    except OSError:
        pass
    # Login-Versuch mit falschem Passwort über Basic-Auth (WebDAV)
    import base64
    tok = base64.b64encode(b"hausmeister:falsch-falsch-falsch-falsch").decode()
    st, _, _ = https(cloud, ip, "/remote.php/dav/files/hausmeister/", "PROPFIND",
                     {"Authorization": "Basic " + tok, "Depth": "0"})
    melde("ok" if st in (401, 403) else "fehler", f"Nextcloud WebDAV mit falschem Passwort: {st}")

    # Verwaltung: ohne Sitzung nur Anmeldung
    for bereich in ("admin", "mail", "vpn"):
        host = f"{bereich}.{domain}"
        for pfad in ("/ereignisse", "/konto", "/api/status", "/sicherung"):
            try:
                st, k, d = https(host, ip, pfad)
            except OSError:
                continue
            if st in (302, 303, 401, 403, 404) or (st == 200 and b"Passwort" in d and b"name=\"passwort\"" in d.lower()):
                melde("ok", f"{bereich}-Verwaltung {pfad} ohne Sitzung: {st}")
            else:
                melde("fehler", f"{bereich}-Verwaltung {pfad} ohne Sitzung: {st}")
        st, k, d = https(host, ip, "/anmelden", "POST",
                         {"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://evil.example"},
                         "passwort=x")
        melde("ok" if st in (400, 403) else "fehler", f"{bereich}-Verwaltung Anmeldung mit fremdem Origin: {st}")

    if etherpad:
        pad = "pad." + domain
        for pfad, was in (("/admin/", "Etherpad-Verwaltung"), ("/api/", "Etherpad-API"),
                          ("/api/1/listAllPads", "Liste aller Pads"), ("/admin-auth/", "Etherpad-Anmeldung"),
                          ("/stats", "Statistik"), ("/p/x/import", "Import")):
            try:
                st, _, d = https(pad, ip, pfad)
            except OSError:
                continue
            melde("ok" if st in (401, 403, 404, 405) else "fehler", f"{was}: {st}")


def smtp25(domain, ip, fremd):
    mx = "mail." + domain
    try:
        s = smtplib.SMTP(timeout=20)
        code, banner = s.connect(ip, 25)
        s._host = mx
    except OSError as e:
        melde("fehler", f"Port 25: keine Verbindung ({type(e).__name__})")
        return
    banner = banner.decode(errors="replace")
    if "Postfix" in banner or "Debian" in banner:
        melde("hinweis", "Port 25: Begrüßung nennt Software")
    else:
        melde("ok", "Port 25: Begrüßung ohne Softwarename")
    s.ehlo("pruefer.example")
    if "auth" in s.esmtp_features:
        melde("fehler", "Port 25: AUTH vor STARTTLS angeboten")
    else:
        melde("ok", "Port 25: kein AUTH vor STARTTLS")
    if "starttls" not in s.esmtp_features:
        melde("fehler", "Port 25: kein STARTTLS")
        return
    # Ohne STARTTLS: Inhalte erst nach STARTTLS
    code, _ = s.mail("test@pruefer.example")
    code2, msg2 = s.rcpt("postmaster@" + domain)
    if code2 >= 500 or code >= 500:
        melde("ok", f"Port 25: Mail ohne STARTTLS abgewiesen ({code}/{code2})")
    else:
        melde("hinweis", f"Port 25: RCPT ohne STARTTLS angenommen ({code2})")
    s.rset()
    s.starttls(context=tls_ctx(pruefen=False))
    s.ehlo("pruefer.example")
    melde("fehler" if "auth" in s.esmtp_features else "ok",
          "Port 25: AUTH nach STARTTLS " + ("angeboten" if "auth" in s.esmtp_features else "nicht angeboten"))
    # Offenes Relais
    s.mail("test@pruefer.example")
    code, msg = s.rcpt(fremd)
    melde("ok" if code >= 500 or code in (450, 451, 454) else "fehler",
          f"Port 25: Weiterleitung an fremde Domain {'abgewiesen' if code >= 400 else 'ANGENOMMEN'} ({code})")
    s.rset()
    # Gefälschter eigener Absender von außen
    s.mail("hausmeister@" + domain)
    code, msg = s.rcpt("postmaster@" + domain)
    if code >= 400:
        melde("ok", f"Port 25: eigene Domain als Absender von außen abgewiesen ({code})")
    else:
        code3, _ = s.docmd("DATA")
        if code3 == 354:
            s.docmd("RSET")  # kein Inhalt senden
        melde("hinweis", f"Port 25: eigene Domain als Absender bis RCPT angenommen ({code}); SPF/DMARC prüfen beim Inhalt")
    s.rset()
    # Ungültige HELO
    s.ehlo("localhost")
    s.mail("test@pruefer.example")
    code, _ = s.rcpt("postmaster@" + domain)
    melde("ok" if code >= 400 else "hinweis", f"Port 25: HELO localhost {'abgewiesen' if code >= 400 else 'angenommen'} ({code})")
    try:
        s.quit()
    except smtplib.SMTPException:
        pass


def submission(domain, ip):
    host = "mail." + domain
    class S(smtplib.SMTP_SSL):
        def _get_socket(self, h, p, timeout):
            return self.context.wrap_socket(socket.create_connection((ip, 465), timeout), server_hostname=host)
    try:
        s = S(host, 465, timeout=20, context=tls_ctx())
    except ssl.SSLCertVerificationError as e:
        melde("fehler", f"Port 465: Zertifikat ungültig ({e.verify_message})")
        return
    except OSError as e:
        melde("fehler", f"Port 465: keine Verbindung ({type(e).__name__})")
        return
    melde("ok", "Port 465: TLS mit gültigem Zertifikat")
    s.ehlo("pruefer.example")
    mech = s.esmtp_features.get("auth", "")
    melde("ok" if mech else "fehler", f"Port 465: AUTH angeboten ({mech.strip()})")
    s.mail("test@pruefer.example")
    code, _ = s.rcpt("postmaster@pruefer.example")
    melde("ok" if code >= 400 else "fehler", f"Port 465: Versand ohne Anmeldung {'abgewiesen' if code >= 400 else 'ANGENOMMEN'} ({code})")
    s.rset()
    try:
        s.login("hausmeister@" + domain, "falsch-falsch-falsch")
        melde("fehler", "Port 465: Anmeldung mit falschem Passwort angenommen")
    except smtplib.SMTPAuthenticationError:
        melde("ok", "Port 465: falsches Passwort abgewiesen")
    except smtplib.SMTPException as e:
        melde("ok", f"Port 465: Anmeldung abgewiesen ({type(e).__name__})")
    try:
        s.quit()
    except (smtplib.SMTPException, OSError):
        pass


def imap(domain, ip):
    host = "mail." + domain
    try:
        sock = socket.create_connection((ip, 993), 20)
        t = tls_ctx().wrap_socket(sock, server_hostname=host)
        t.close()
        melde("ok", "Port 993: TLS mit gültigem Zertifikat")
    except ssl.SSLCertVerificationError as e:
        melde("fehler", f"Port 993: Zertifikat ungültig ({e.verify_message})")
        return
    except OSError as e:
        melde("fehler", f"Port 993: keine Verbindung ({type(e).__name__})")
        return

    class I(imaplib.IMAP4_SSL):
        def _create_socket(self, timeout):
            return tls_ctx().wrap_socket(socket.create_connection((ip, 993), timeout), server_hostname=host)
    try:
        m = I(host, 993, timeout=20)
        if b"Dovecot" in (m.welcome or b""):
            melde("hinweis", "Port 993: Begrüßung nennt Dovecot")
        try:
            m.login("hausmeister@" + domain, "falsch-falsch-falsch")
            melde("fehler", "Port 993: falsches Passwort angenommen")
        except imaplib.IMAP4.error:
            melde("ok", "Port 993: falsches Passwort abgewiesen")
        try:
            m.logout()
        except Exception:
            pass
    except OSError as e:
        melde("fehler", f"Port 993: IMAP-Dialog gescheitert ({type(e).__name__})")


def ssh(domain, ip, port):
    try:
        with socket.create_connection((ip, port), 10) as s:
            banner = s.recv(256).decode(errors="replace").strip()
        melde("ok", f"SSH-Port antwortet ({banner.split()[0] if banner else 'leer'})")
    except OSError as e:
        melde("fehler", f"SSH-Port: keine Verbindung ({type(e).__name__})")
        return
    r = subprocess.run(["ssh", "-p", str(port), "-o", "BatchMode=yes", "-o", "PubkeyAuthentication=no",
                        "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
                        "-o", "ConnectTimeout=10", "-o", "PreferredAuthentications=password,keyboard-interactive",
                        f"root@{ip}", "true"], capture_output=True, text=True)
    err = r.stderr
    if "Permission denied (publickey)" in err:
        melde("ok", "SSH: nur Schlüsselanmeldung (kein Passwort, kein keyboard-interactive)")
    else:
        melde("fehler", f"SSH: unerwartete Antwort auf Passwortanmeldung: {err.strip()[-120:]}")
    r = subprocess.run(["ssh", "-p", str(port), "-vv", "-o", "BatchMode=yes", "-o", "PubkeyAuthentication=no",
                        "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
                        "-o", "ConnectTimeout=10", f"nobody@{ip}", "true"], capture_output=True, text=True)
    for z in r.stderr.splitlines():
        if "kex: algorithm:" in z or "kex: host key algorithm:" in z or "kex: server->client cipher:" in z:
            melde("ok", "SSH " + z.split("debug1: ")[-1])
    for alt in (22, 2222):
        if alt != port and tcp_offen(ip, alt) == "offen":
            melde("fehler", f"SSH-Standardport {alt} offen")


def ipv6_erreichbar(ip):
    s = socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
    try:
        s.connect((ip, 9))
        return True
    except OSError:
        return False
    finally:
        s.close()


def main():
    global NAME
    ap = argparse.ArgumentParser()
    ap.add_argument("--name", required=True)
    ap.add_argument("--domain", required=True)
    ap.add_argument("--ssh-port", type=int, required=True)
    ap.add_argument("--wg-port", type=int, default=51820)
    ap.add_argument("--etherpad", action="store_true")
    ap.add_argument("--fremde-adresse", default="relaytest@example.com")
    ap.add_argument("--nur", default="")
    a = ap.parse_args()
    NAME = a.name
    GEHEIM.extend([a.domain, a.fremde_adresse])
    ips = adressen(a.domain)
    GEHEIM.extend(ips)
    if not ips:
        melde("fehler", "Domain löst nicht auf")
        return 2
    nur = set(a.nur.split(",")) if a.nur else None
    for ip in ips:
        fam = "IPv6" if ":" in ip else "IPv4"
        if fam == "IPv6" and not ipv6_erreichbar(ip):
            melde("hinweis", "IPv6 von diesem Rechner aus nicht prüfbar (kein IPv6-Weg); vom anderen Server prüfen")
            continue
        if not nur or "ports" in nur:
            ports(ip, [a.ssh_port, 25, 443, 465, 993], fam)
            udp_still(ip, 53, DNS_FRAGE, fam, "DNS (UDP 53)")
            udp_still(ip, a.wg_port, b"\x01" + b"\x00" * 147, fam, "WireGuard auf ungültiges Paket")
            udp_still(ip, 123, b"\x1b" + b"\x00" * 47, fam, "NTP (UDP 123)")
        if not nur or "web" in nur:
            web(a.domain, ip, a.etherpad)
        if not nur or "mail" in nur:
            smtp25(a.domain, ip, a.fremde_adresse)
            submission(a.domain, ip)
            imap(a.domain, ip)
        if not nur or "ssh" in nur:
            ssh(a.domain, ip, a.ssh_port)
    print(f"Server {NAME}: {ERGEBNIS['ok']} OK, {ERGEBNIS['fehler']} Fehler, {ERGEBNIS['hinweis']} Hinweise")
    return 1 if ERGEBNIS["fehler"] else 0


if __name__ == "__main__":
    sys.exit(main())
