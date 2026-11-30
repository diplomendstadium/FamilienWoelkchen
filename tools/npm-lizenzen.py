"""Produktive Abhängigkeitshülle eines pnpm-Lockfiles (v9) bestimmen und
Lizenzen je Paketversion aus der npm-Registry abfragen.
Aufruf: python3 -I eplic.py LOCKFILE IMPORTER[,IMPORTER...] OUT.json
"""
import json, sys, yaml, urllib.request, urllib.parse
from concurrent.futures import ThreadPoolExecutor

lock_path, importers, out = sys.argv[1], sys.argv[2].split(","), sys.argv[3]
docs = list(yaml.safe_load_all(open(lock_path)))
lock = docs[-1]
snaps = lock["snapshots"]

def key(name, ver):
    return f"{name}@{ver}"

seen = {}
stack = []
for imp in importers:
    deps = lock["importers"][imp]
    for sect in ("dependencies", "optionalDependencies"):
        for n, d in (deps.get(sect) or {}).items():
            v = d["version"]
            if v.startswith("link:"):
                continue
            stack.append(key(n, v))
while stack:
    k = stack.pop()
    if k in seen:
        continue
    s = snaps.get(k)
    if s is None:
        seen[k] = "missing"
        continue
    seen[k] = "optional" if s.get("optional") else "required"
    for sect in ("dependencies", "optionalDependencies"):
        for n, v in (s.get(sect) or {}).items():
            stack.append(key(n, v))

def base(k):
    # "name@ver(peer...)" -> (name, ver)
    k = k.split("(")[0]
    i = k.rindex("@")
    return k[:i], k[i + 1:]

pkgs = sorted({base(k) for k in seen})

def lic(p):
    n, v = p
    url = "https://registry.npmjs.org/" + urllib.parse.quote(n, safe="@") .replace("/", "%2F") + "/" + v
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            d = json.load(r)
        l = d.get("license")
        if isinstance(l, dict):
            l = l.get("type")
        if l is None and d.get("licenses"):
            l = " OR ".join(x.get("type", "?") if isinstance(x, dict) else str(x) for x in d["licenses"])
        return {"name": n, "version": v, "license": l or "UNBEKANNT",
                "integrity": d.get("dist", {}).get("integrity")}
    except Exception as e:  # noqa
        return {"name": n, "version": v, "license": "FEHLER " + str(e)}

with ThreadPoolExecutor(16) as ex:
    res = list(ex.map(lic, pkgs))
json.dump(res, open(out, "w"), indent=1)
from collections import Counter
c = Counter(r["license"] for r in res)
print(len(res), "Pakete")
for l, n in c.most_common():
    print(f"{n:5d}  {l}")
