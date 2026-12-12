#!/bin/sh
# Laborprofil für die v1.7-Abnahme (nur Testbuilds): wie
# docs/s1/labor/labor-profil.sh, zusätzlich die Zone kurz.test für die
# Domain-Abkürzung (Stubzone und DS).
# Aufruf: labor-profil-v17.sh INFRA_VM AUSGABE.json
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
infra=$1; out=$2
"$V" scp "$infra" "$here/zone-kurz.sh" vm:/home/labor/zone-kurz.sh
"$V" ssh "$infra" 'sudo sh /home/labor/zone-kurz.sh' >/dev/null
"$here/../../s1/labor/labor-profil.sh" "$infra" "$out" >/dev/null
# Der Schlüssel der neuen Zone erscheint, sobald bind sie signiert hat.
for _ in $(seq 30); do
	ds=$("$V" ssh "$infra" "dig +short @127.0.0.1 kurz.test DNSKEY | awk '\$1==257' | sed 's/^/kurz.test. 30 IN DNSKEY /' | dnssec-dsfromkey -2 -f - kurz.test" | head -1)
	[ -z "$ds" ] || break
	sleep 2
done
[ -n "$ds" ] || { echo "kein DS für kurz.test" >&2; exit 1; }
python3 - "$out" "$ds" <<'P'
import json, sys
out, ds = sys.argv[1:3]
p = json.load(open(out))
p["dns_stubzonen"].append({"zone": "kurz.test", "server": ["198.51.100.2"]})
p["dns_vertrauensanker"].append(ds.strip())
json.dump(p, open(out, "w"), indent=1)
P
echo "Laborprofil: $out"
