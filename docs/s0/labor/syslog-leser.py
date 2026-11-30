"""Labor: empfängt die syslog-Weiterleitung von journald (ForwardToSyslog) auf
/run/systemd/journal/syslog und zählt Postfix-Zustellergebnisse flüchtig im RAM.
Gibt bei SIGTERM nur Summen aus; speichert nichts."""
import os, re, signal, socket, sys, collections
p = "/run/systemd/journal/syslog"
try: os.unlink(p)
except FileNotFoundError: pass
s = socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM); s.bind(p); os.chmod(p, 0o666)
z = collections.Counter(); rx = re.compile(r"postfix/(\w+)\[\d+\]: [0-9A-F]+: to=<[^>]*>, relay=([^ ,]+).* status=(\w+)")
def ende(*_):
    for k, v in sorted(z.items()): print(v, *k)
    sys.stdout.flush(); os._exit(0)
signal.signal(signal.SIGTERM, ende)
while True:
    m = rx.search(s.recv(65536).decode("utf-8", "replace"))
    if m:
        art = "lokal" if "dovecot-lmtp" in m.group(2) else "extern"
        z[(m.group(1), art, m.group(3))] += 1
