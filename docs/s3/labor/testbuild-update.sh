#!/bin/sh
# Testbuild mit Updatepfad (nur Labor): wie docs/s1/labor/testbuild.sh, aber
# mit --test-update-from, damit die Freigabe als U1-Update von FROM angeboten
# wird. Optional MARKER: eine harmlose Zeile in RELEASE_NOTES.md, damit sich
# Freigaben derselben Quelle unterscheiden. Mit NETZ=1 enthält die Firewallvorlage
# eine zusätzliche Kommentarzeile (Update, das Firewall/SSH ändert).
# Nichts wird veröffentlicht.
# Aufruf: [NETZ=1] testbuild-update.sh VERSION FROM AUSGABEVERZEICHNIS [MARKER]
set -eu
ver=$1; from=$2; out=$3; marker=${4:-}
root=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$root" ls-files -z --cached --others --exclude-standard | (cd "$root" && xargs -0 tar -cf - --) | tar -xf - -C "$tmp"
cd "$tmp"
if [ -n "$marker" ]; then mkdir -p release-notes; printf '# FamilienWölkchen %s – TESTBUILD\n\n%s\n' "$ver" "$marker" > "release-notes/$ver.md"; fi
if [ "${NETZ:-}" = 1 ]; then printf '# Laborvariante: geänderte Firewallvorlage\n' >> internal/install/vorlagen/nftables.conf.tmpl; fi
git init -q -b main
git -c user.name=labor -c user.email=labor@labor.invalid add -A
git -c user.name=labor -c user.email=labor@labor.invalid -c commit.gpgsign=false commit -q -m "Testbuild $ver (lokal)"
rm -rf "$out"
GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0='*' \
	tools/release prepare --testbuild --version "$ver" --test-update-from "$from" --commit "$(git rev-parse HEAD)" \
	--signing-public-key "$root/.testkeys/testbuild_ed25519.pub" --output "$out" >/dev/null
"$root/tools/release" sign-test --key "$root/.testkeys/testbuild_ed25519" --dir "$out" >/dev/null
echo "Testbuild $ver (Update ab $from) in $out"
