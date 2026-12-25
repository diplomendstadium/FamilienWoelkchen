#!/bin/sh
# Erzeugt die Deutschlandkarte für GPS (SPEC.md 10.8) aus einem Tagesstand
# der Protomaps-Weltkarte (OpenStreetMap, ODbL) und schreibt Größe und
# SHA-256 nach internal/gps/karte.json. Nur beim Herausgeber, nie auf Servern.
#   tools/karte/karte-bauen.sh JJJJMMTT vX.Y ZIELVERZEICHNIS
# vX.Y ist die Freigabe, bei der die Datei liegen wird. Protomaps hält
# Tagesstände etwa eine Woche vor. deutschland.poly ist der Grenzverlauf von
# Geofabrik (aus OpenStreetMap, ODbL) mit etwas Rand.
set -eu
[ $# = 3 ] || { echo "Aufruf: $0 JJJJMMTT vX.Y ZIELVERZEICHNIS" >&2; exit 2; }
hier=$(cd "$(dirname "$0")" && pwd)
tag=$1; freigabe=$2; mkdir -p "$3"; ziel=$(cd "$3" && pwd)
datei=karte-deutschland.pmtiles
werkzeug=github.com/protomaps/go-pmtiles@v1.31.2
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
python3 -I - "$hier/deutschland.poly" "$tmp/region.geojson" <<'P'
import json, sys
ringe, ring = [], None
for z in open(sys.argv[1]).read().split("\n")[1:]:
    t = z.split()
    if t == ["END"]:
        if ring is None: break
        ringe.append(ring); ring = None
    elif len(t) == 1: ring = []
    elif len(t) == 2: ring.append([float(t[0]), float(t[1])])
json.dump({"type": "Feature", "properties": {}, "geometry": {"type": "MultiPolygon", "coordinates": [[r] for r in ringe]}}, open(sys.argv[2], "w"))
P
GOBIN="$tmp" go install "$werkzeug"
"$tmp/go-pmtiles" extract "https://build.protomaps.com/$tag.pmtiles" "$ziel/voll.pmtiles" --region="$tmp/region.geojson" --maxzoom=14 --download-threads=8
# Stufe 14 auf benannte Straßen verkleinern (sonst wären es 2,6 GB).
(cd "$hier/../.." && go run ./tools/karte/verkleinern "$ziel/voll.pmtiles" "$ziel/$datei")
"$tmp/go-pmtiles" verify "$ziel/$datei"
rm "$ziel/voll.pmtiles"
bytes=$(wc -c < "$ziel/$datei")
# GitHub nimmt je Datei einer Freigabe weniger als 2 GiB an.
[ "$bytes" -lt 2147483648 ] || { echo "Karte zu groß für eine Freigabedatei: $bytes" >&2; exit 1; }
sha=$(sha256sum "$ziel/$datei" | cut -d' ' -f1)
cat > "$hier/../../internal/gps/karte.json" <<J
{
  "freigabe": "$freigabe",
  "datei": "$datei",
  "stand": "$(echo "$tag" | sed 's/^\(....\)\(..\)\(..\)$/\1-\2-\3/')",
  "bytes": $bytes,
  "sha256": "$sha"
}
J
cat "$hier/../../internal/gps/karte.json"
