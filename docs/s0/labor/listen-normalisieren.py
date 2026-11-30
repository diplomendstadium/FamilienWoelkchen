"""Labor: sechs Filterlisten normalisieren und deduplizieren (Messung, nicht der Produktparser).
Hosts-Einträge sperren genau den Namen (|name^), Adblock-||name^-Einträge auch Subdomains.
Exakte Einträge, die schon durch eine Subdomain-Regel eines Elternnamens abgedeckt sind, entfallen.
Aufruf: python3 -I listen-normalisieren.py AUSGABE LISTE..."""
import re, sys
LOKAL = {"localhost", "localhost.localdomain", "local", "broadcasthost", "ip6-localhost",
         "ip6-loopback", "ip6-localnet", "ip6-mcastprefix", "ip6-allnodes", "ip6-allrouters",
         "ip6-allhosts", "0.0.0.0"}
name = re.compile(r"^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)+$")
exakt, sub, roh, verworfen = set(), set(), 0, 0
for p in sys.argv[2:]:
    for z in open(p, encoding="utf-8", errors="replace"):
        z = z.strip().lower()
        if not z or z[0] in "#!" or z.startswith("@@"):
            continue
        roh += 1
        f = z.split()
        if len(f) >= 2 and f[0] in ("0.0.0.0", "127.0.0.1", "::", "::1"):
            d, ziel = f[1], exakt
        elif z.startswith("||") and z.endswith("^"):
            d, ziel = z[2:-1], sub
        elif len(f) == 1 and "$" not in z and "/" not in z:
            d, ziel = z, exakt
        else:
            verworfen += 1; continue
        if d in LOKAL or not name.match(d):
            verworfen += 1; continue
        ziel.add(d)
def abgedeckt(d, ab):
    t = d.split(".")
    return any(".".join(t[i:]) in sub for i in range(ab, len(t) - 1))
exakt = {d for d in exakt if not abgedeckt(d, 0)}   # Name selbst oder Elternname mit ||-Regel
sub2 = {d for d in sub if not abgedeckt(d, 1)}       # nur Elternnamen
with open(sys.argv[1], "w") as o:
    for d in sorted(sub2): o.write(f"||{d}^\n")
    for d in sorted(exakt): o.write(f"|{d}^\n")
print(f"Rohregeln {roh}, verworfen {verworfen}, Subdomain-Regeln {len(sub2)}, exakte Regeln {len(exakt)}, zusammen {len(sub2)+len(exakt)}")
