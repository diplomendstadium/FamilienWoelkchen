#!/bin/sh
# Testbuild aus dem aktuellen Arbeitsbaum (auch mit nicht committeten
# Änderungen) für die lokalen Labor-VMs. Baut in einem Wegwerf-Klon mit einem
# rein lokalen Commit; nichts wird gepusht oder veröffentlicht (SPEC.md 5.7).
# Aufruf: docs/s1/labor/testbuild.sh VERSION AUSGABEVERZEICHNIS
set -eu
ver=$1; out=$2
root=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$root" ls-files -z --cached --others --exclude-standard | (cd "$root" && xargs -0 tar -cf - --) | tar -xf - -C "$tmp"
cd "$tmp"
git init -q -b main
git -c user.name=labor -c user.email=labor@labor.invalid add -A
git -c user.name=labor -c user.email=labor@labor.invalid -c commit.gpgsign=false commit -q -m "Testbuild-Arbeitsstand (lokal)"
mkdir -p "$root/.testkeys"
[ -f "$root/.testkeys/testbuild_ed25519" ] || "$root/tools/release" testkey --dir "$root/.testkeys" >/dev/null
rm -rf "$out"
GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0='*' \
	tools/release prepare --testbuild --version "$ver" --commit "$(git rev-parse HEAD)" \
	--signing-public-key "$root/.testkeys/testbuild_ed25519.pub" --output "$out" >/dev/null
"$root/tools/release" sign-test --key "$root/.testkeys/testbuild_ed25519" --dir "$out" >/dev/null
echo "Testbuild $ver in $out (Testschlüssel $(ssh-keygen -l -E sha256 -f "$root/.testkeys/testbuild_ed25519.pub" | awk '{print $2}'))"
