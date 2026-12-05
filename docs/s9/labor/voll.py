# Testclient: spielt die Verwaltung (fw-admin) beim Vollbackup nach.
# Aufruf: python3 voll.py '{"nextcloud":true,"mail":true}' [ABBRUCH_BYTES] [PAUSE_S_JE_64K] > datei.age
import json, socket, sys, time
args = json.loads(sys.argv[1])
abbruch = int(sys.argv[2]) if len(sys.argv) > 2 else 0
pause = float(sys.argv[3]) if len(sys.argv) > 3 else 0
s = socket.socket(socket.AF_UNIX); s.connect("/run/familienwoelkchen/broker.sock")
s.sendall((json.dumps({"v": 1, "op": "sicherung.voll.starten", "args": args}) + "\n").encode())
r = json.loads(s.makefile().readline())
d = r.get("daten") or r.get("Daten") or {}
tok = d.get("token")
if not tok:
    print("Start:", r, file=sys.stderr); sys.exit(1)
for i in range(150):
    try:
        c = socket.socket(socket.AF_UNIX); c.connect("/run/familienwoelkchen-voll/strom.sock"); break
    except OSError:
        time.sleep(0.2)
c.sendall(("TOKEN %s\n" % tok).encode())
f = c.makefile("rb")
kopf = json.loads(f.readline())
print("Kopf:", kopf, file=sys.stderr)
if "laenge" not in kopf:
    sys.exit(2)
n = kopf["laenge"]; out = sys.stdout.buffer; got = 0
while got < n:
    b = f.read(min(1 << 16, n - got))
    if not b:
        break
    out.write(b); got += len(b)
    if abbruch and got >= abbruch:
        print("ABBRUCH bei", got, file=sys.stderr); sys.exit(3)
    if pause:
        time.sleep(pause)
out.flush()
c.sendall(("FERTIG %d\n" % got).encode())
time.sleep(0.5)
print("geliefert", got, "von", n, file=sys.stderr)
