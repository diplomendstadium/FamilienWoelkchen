#!/bin/sh
# Erzeugt das Laborprofil (nur für Testbuilds) aus der laufenden
# Infrastruktur-VM: DS der Testzone und aktuelle Pebble-Wurzel.
# Aufruf: labor-profil.sh INFRA_VM AUSGABE.json
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
infra=$1; out=$2
L=${FW_LABOR:-$HOME/.cache/fw-labor}/s1
ds=$("$here/vm.sh" ssh "$infra" "dig +short @127.0.0.1 familie.test DNSKEY | awk '\$1==257' | sed 's/^/familie.test. 30 IN DNSKEY /' | dnssec-dsfromkey -2 -f - familie.test" | head -1)
[ -n "$ds" ] || { echo "kein DS erhältlich" >&2; exit 1; }
root=$("$here/vm.sh" ssh "$infra" "curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0")
python3 - "$out" "$ds" "$root" "$L/ca/labor-ca.pem" <<'P'
import json, sys
out, ds, root, ca = sys.argv[1:5]
json.dump({
  "oeffentliche_netze": ["198.51.100.0/24"],
  "acme_verzeichnis": "https://198.51.100.2:14000/dir",
  "acme_api_ca_pem": open(ca).read(),
  "zertifikat_ca_pem": root,
  "caa_aussteller": "letsencrypt.org",
  "dns_stubzonen": [{"zone": "familie.test", "server": ["198.51.100.2"]}],
  "dns_vertrauensanker": [ds.strip()],
  "smtp_pruefziele": ["198.51.100.2", "198.51.100.3"],
}, open(out, "w"), indent=1)
P
echo "Laborprofil: $out"
