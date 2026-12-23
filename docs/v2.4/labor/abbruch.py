#!/usr/bin/env python3
"""Bricht ein Update oder eine Wiederherstellung an einer bestimmten Stelle ab
(root in der Ziel-VM, nur Labor).
  abbruch.py update PHASE VERZUG kill|strom
  abbruch.py restore KOMPONENTE VERZUG kill|strom
kill: SIGKILL für den Auftragsdienst samt Installer bzw. den Restore-Befehl;
strom: sofortiger Neustart des Kernels ohne Abmelden der Dateisysteme."""
import glob, json, os, subprocess, sys, time

was, stelle, verzug, art = sys.argv[1], sys.argv[2], float(sys.argv[3]), sys.argv[4]


def erreicht():
    pfade = glob.glob("/var/lib/familienwoelkchen/checkpoint/*/checkpoint.json") if was == "update" else \
        glob.glob("/var/lib/familienwoelkchen/wiederherstellung/*.json")
    for p in pfade:
        try:
            d = json.load(open(p))
        except (OSError, ValueError):
            continue
        if was == "update" and d.get("phase") == stelle:
            return True
        if was == "restore" and '"%s"' % stelle in json.dumps([k for k in d.get("komponenten") or [] if k.get("begonnen")]):
            return True
    return False


ende = time.time() + 1500
while not erreicht():
    if time.time() > ende:
        sys.exit("Stelle nicht erreicht")
    time.sleep(0.02)
time.sleep(verzug)
if not erreicht():
    sys.exit("Stelle schon vorbei")
# Nachweis für abnahme.sh, dass der Abbruch wirklich in dieser Phase geschah.
with open("/root/fw-abbruch", "w") as f:
    f.write("%d %s %s\n" % (time.time(), stelle, art))
    f.flush()
    os.fsync(f.fileno())
os.sync()
if art == "strom":
    open("/proc/sys/kernel/sysrq", "w").write("1")
    open("/proc/sysrq-trigger", "w").write("b")
elif was == "update":
    subprocess.run(["systemctl", "kill", "-s", "KILL", "--kill-whom=all", "familienwoelkchen-jobs.service"])
else:
    subprocess.run(["pkill", "-9", "-f", "^familienwoelkchen restore"])
