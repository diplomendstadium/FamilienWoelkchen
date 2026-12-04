#!/usr/bin/env python3
"""Verbindungsproben für die S6-Abnahme (nur Labor, kein Produktcode).

  server ADDR             TCP-Echo auf 7000 und 6881, UDP-Echo auf 7001 und 6881
  halten HOST PORT SEK    hält eine TCP-Verbindung und meldet das letzte Echo
  tcp HOST PORT HEX       sendet HEX nach dem Verbindungsaufbau und meldet
                          ANTWORT, RESET, KEINE oder ABGEWIESEN
  udp HOST PORT HEX       sendet ein Datagramm und meldet ANTWORT oder KEINE
"""
import socket
import socketserver
import sys
import threading
import time


class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        if isinstance(self.request, tuple):
            data, s = self.request
            s.sendto(data, self.client_address)
            return
        self.request.settimeout(120)
        try:
            while True:
                b = self.request.recv(4096)
                if not b:
                    return
                self.request.sendall(b)
        except OSError:
            return


class TCP(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


class UDP(socketserver.ThreadingUDPServer):
    allow_reuse_address = True
    daemon_threads = True


def server(addr):
    srv = [TCP((addr, 7000), Echo), TCP((addr, 6881), Echo), UDP((addr, 7001), Echo), UDP((addr, 6881), Echo)]
    for s in srv:
        threading.Thread(target=s.serve_forever, daemon=True).start()
    while True:
        time.sleep(3600)


def halten(host, port, sek):
    t0 = time.time()
    letzt = None
    try:
        c = socket.create_connection((host, port), timeout=5)
    except OSError as e:
        print("NICHT_VERBUNDEN", e)
        return
    print("VERBUNDEN", flush=True)
    c.settimeout(0.4)
    while time.time() - t0 < sek:
        try:
            c.sendall(b"x")
            if c.recv(16):
                letzt = time.time() - t0
        except socket.timeout:
            pass
        except OSError as e:
            print("FEHLER %.1f %s" % (time.time() - t0, e))
            break
        time.sleep(0.5)
    print("LETZTES_ECHO %.1f" % (letzt if letzt is not None else -1))
    print("ENDE %.1f" % (time.time() - t0))


def tcp(host, port, hexdaten):
    try:
        c = socket.create_connection((host, port), timeout=5)
    except ConnectionRefusedError:
        print("ABGEWIESEN")
        return
    except OSError as e:
        print("ABGEWIESEN", e)
        return
    c.settimeout(3)
    try:
        c.sendall(bytes.fromhex(hexdaten))
        print("ANTWORT" if c.recv(4096) else "GESCHLOSSEN")
    except ConnectionResetError:
        print("RESET")
    except socket.timeout:
        print("KEINE")


def udp(host, port, hexdaten):
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.settimeout(3)
    s.sendto(bytes.fromhex(hexdaten), (host, port))
    try:
        s.recvfrom(4096)
        print("ANTWORT")
    except (socket.timeout, ConnectionRefusedError):
        print("KEINE")


if __name__ == "__main__":
    a = sys.argv[1:]
    if a[0] == "server":
        server(a[1])
    elif a[0] == "halten":
        halten(a[1], int(a[2]), float(a[3]))
    elif a[0] == "tcp":
        tcp(a[1], int(a[2]), a[3])
    elif a[0] == "udp":
        udp(a[1], int(a[2]), a[3])
    else:
        sys.exit(__doc__)
