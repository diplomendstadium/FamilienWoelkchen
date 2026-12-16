#!/bin/sh
# Baut das Browserbündel von typage (npm age-encryption) für die
# Tor-Freigaben (SPEC.md 10.6) neu: feste Versionen aus package-lock.json,
# ohne Installationsskripte, in einem Wegwerfverzeichnis. Danach ist
# internal/tordateien/web/age.js ersetzt; „git diff“ zeigt, ob sich etwas
# geändert hat. Bei einem Versionswechsel package.json anpassen, „npm install
# --package-lock-only --ignore-scripts“ ausführen und dieses Skript starten.
set -eu
hier=$(cd "$(dirname "$0")" && pwd)
ziel="$hier/../../internal/tordateien/web/age.js"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp "$hier/package.json" "$hier/package-lock.json" "$hier/eintrag.js" "$tmp/"
cd "$tmp"
npm ci --ignore-scripts --no-audit --no-fund >/dev/null
./node_modules/.bin/esbuild eintrag.js --bundle --format=iife --global-name=age --minify \
  --target=es2020 --legal-comments=eof --outfile=age.js
cp age.js "$ziel"
sha256sum "$ziel"
