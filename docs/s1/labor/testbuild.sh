#!/bin/sh
# Testbuild aus dem aktuellen Arbeitsbaum (auch mit nicht committeten
# Änderungen) für die lokalen Labor-VMs. Baut in einem Wegwerf-Klon mit einem
# rein lokalen Commit; nichts wird gepusht oder veröffentlicht (SPEC.md 5.7).
# Aufruf: [UPDATE_FROM=vX.Y] [REF=TAG] docs/s1/labor/testbuild.sh VERSION AUSGABEVERZEICHNIS
# Mit UPDATE_FROM bietet die Freigabe einen U1-Updatepfad ab dieser Version an
# (überschreibt release/release-policy.json); ohne gilt der Pfad aus der Policy
# wie bei einer echten Freigabe. Mit REF wird der Stand eines Tags gebaut.
set -eu
ver=$1; out=$2
root=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if [ -n "${REF:-}" ]; then
	# Stand eines Tags oder Commits statt des Arbeitsbaums (etwa REF=v1.0).
	git -C "$root" archive "$REF" | tar -xf - -C "$tmp"
else
	git -C "$root" ls-files -z --cached --others --exclude-standard | (cd "$root" && xargs -0 tar -cf - --) | tar -xf - -C "$tmp"
fi
cd "$tmp"
git init -q -b main
git -c user.name=labor -c user.email=labor@labor.invalid add -A
git -c user.name=labor -c user.email=labor@labor.invalid -c commit.gpgsign=false commit -q -m "Testbuild-Arbeitsstand (lokal)"
mkdir -p "$root/.testkeys"
[ -f "$root/.testkeys/testbuild_ed25519" ] || "$root/tools/release" testkey --dir "$root/.testkeys" >/dev/null
# Etherpad-Bündel (S5): je Stand von Plugin, Pin und Architektur einmal bauen
# und zwischenspeichern; der Pin wird im Wegwerf-Klon gesetzt und lokal
# committet. Stände ab v2.2 brauchen zusätzlich das arm64-Bündel.
ec=${FW_LABOR:-$HOME/.cache/fw-labor}/etherpad
mkdir -p "$ec"
archs=amd64
grep -q etherpad-arm64 cmd/fw-release/prepare.go && archs="amd64 arm64"
epargs=
for a in $archs; do
	if [ "$a" = amd64 ]; then feld=bundle_sha256; zus=; else feld=bundle_sha256_$a; zus="--arch $a"; fi
	k=$( (grep -v bundle_sha256 release/etherpad.json; git ls-files -s etherpad; [ "$a" = amd64 ] || echo "$a") | sha256sum | cut -c1-16)
	if [ ! -f "$ec/$k.tar.gz" ]; then
		rm -f "$ec/$k.neu.tar.gz"
		tools/release etherpad $zus --output "$ec/$k.neu.tar.gz" --pin-aktualisieren >/dev/null 2>&1 ||
			tools/release etherpad $zus --output "$ec/$k.neu.tar.gz" >/dev/null 2>&1 || true
		[ -s "$ec/$k.neu.tar.gz" ] || { echo "Etherpad-Bündel ($a) nicht baubar" >&2; exit 1; }
		mv "$ec/$k.neu.tar.gz" "$ec/$k.tar.gz"
		git checkout -q release/etherpad.json
	fi
	sum=$(sha256sum "$ec/$k.tar.gz" | cut -d' ' -f1)
	sed -i "s/\"$feld\": \"[0-9a-f]*\"/\"$feld\": \"$sum\"/" release/etherpad.json
	if [ "$a" = amd64 ]; then epargs="--etherpad $ec/$k.tar.gz"; else epargs="$epargs --etherpad-$a $ec/$k.tar.gz"; fi
done
git -c user.name=labor -c user.email=labor@labor.invalid -c commit.gpgsign=false commit -q -am "Etherpad-Pin (lokal)" || true
rm -rf "$out"
GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0='*' \
	tools/release prepare --testbuild --version "$ver" --commit "$(git rev-parse HEAD)" \
	--signing-public-key "$root/.testkeys/testbuild_ed25519.pub" $epargs ${UPDATE_FROM:+--test-update-from "$UPDATE_FROM"} --output "$out" >/dev/null
"$root/tools/release" sign-test --key "$root/.testkeys/testbuild_ed25519" --dir "$out" >/dev/null
echo "Testbuild $ver in $out (Testschlüssel $(ssh-keygen -l -E sha256 -f "$root/.testkeys/testbuild_ed25519.pub" | awk '{print $2}'))"
