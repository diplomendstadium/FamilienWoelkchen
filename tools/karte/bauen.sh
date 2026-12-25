#!/bin/sh
# Baut das Kartenprogramm für GPS (SPEC.md 10.8) neu: feste Versionen aus
# package-lock.json, ohne Installationsskripte, in einem Wegwerfverzeichnis.
# Danach sind karte.js, arbeiter.js, karte.css und lizenzen.txt unter
# internal/gps/web ersetzt; „git diff“ zeigt, ob sich etwas geändert hat. Bei
# einem Versionswechsel package.json anpassen, „npm install --package-lock-only
# --ignore-scripts“ ausführen und dieses Skript starten.
set -eu
hier=$(cd "$(dirname "$0")" && pwd)
ziel="$hier/../../internal/gps/web"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -r "$hier/package.json" "$hier/package-lock.json" "$hier/eintrag.js" "$hier/gps.css" "$hier/lizenzen" "$tmp/"
cd "$tmp"
npm ci --ignore-scripts --no-audit --no-fund >/dev/null
bau() { ./node_modules/.bin/esbuild "$@" --minify --target=es2022 --legal-comments=none; }
bau eintrag.js --bundle --format=iife --global-name=FWKarte --define:import.meta.url='"/karte/karte.js"' --outfile=karte.js
bau node_modules/maplibre-gl/dist/maplibre-gl-worker.mjs --bundle --format=esm --outfile=arbeiter.js
bau node_modules/maplibre-gl/dist/maplibre-gl.css --outfile=maplibre.css
{ cat maplibre.css; cat gps.css; } > karte.css
{
  echo "Kartenprogramm von GPS: Lizenztexte der gebündelten Pakete."
  echo "Kartendaten: © OpenStreetMap-Mitwirkende, Open Database License (ODbL) 1.0,"
  echo "https://www.openstreetmap.org/copyright – Aufbereitung: Protomaps, https://protomaps.com"
  # Nur Pakete, die esbuild wirklich eingebunden hat.
  ./node_modules/.bin/esbuild eintrag.js --bundle --format=iife --global-name=FWKarte --define:import.meta.url='""' --metafile=meta.json --outfile=/dev/null --log-level=error --allow-overwrite
  python3 -I - <<'P'
import json, os, re
pakete = {"maplibre-gl"}
for p in json.load(open("meta.json"))["inputs"]:
    m = re.match(r"node_modules/((?:@[^/]+/)?[^/]+)/", p)
    if m: pakete.add(m.group(1))
# MapLibre liefert seine Abhängigkeiten schon eingebunden aus.
pakete |= set(json.load(open("node_modules/maplibre-gl/package.json"))["dependencies"])
for p in sorted(pakete):
    d = "node_modules/" + p
    if not os.path.isdir(d) or p.startswith("@types/"): continue
    j = json.load(open(d + "/package.json"))
    print("\n" + "=" * 78 + f"\n{p} {j['version']} ({j.get('license', 'siehe Text')})\n")
    t = [f for f in sorted(os.listdir(d)) if re.match(r"(?i)licen[cs]e", f)]
    # Fehlt der Text im Paket, liegt er aus dem Quellprojekt unter lizenzen/.
    dateien = [d + "/" + f for f in t] or ["lizenzen/" + p.replace("@", "").replace("/", "-") + ".txt"]
    print("\n".join(open(f, encoding="utf-8").read().strip() for f in dateien))
P
} > lizenzen.txt
cp karte.js arbeiter.js karte.css lizenzen.txt "$ziel/"
cd "$ziel"
sha256sum karte.js arbeiter.js karte.css lizenzen.txt
wc -c karte.js arbeiter.js karte.css lizenzen.txt
