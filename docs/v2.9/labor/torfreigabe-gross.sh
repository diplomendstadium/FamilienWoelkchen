#!/bin/sh
# Große Tor-Freigabe im Browser des Entwicklungsrechners (v2.9, nur Labor):
# vergrößert den Speicherbereich, gibt dem Zugang tor. ein neues Startpasswort und
# führt torfreigabe-browser.mjs aus. Das Tor-Netz bleibt außen vor: Der Onion-Socket
# kommt über SSH, die Seite merkt keinen Unterschied.
# Aufruf: torfreigabe-gross.sh VM [MB] [BYTE_DAZU]
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh; L=${FW_LABOR:-$HOME/.cache/fw-labor}
vm=$1; mb=${2:-1200}; dazu=${3:-1500000000}
tmp=$(mktemp -d); pids=
trap 'kill $pids 2>/dev/null || true; rm -rf "$tmp"' EXIT
innen() { "$V" ssh "$vm" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":$2}'"; }
echo "  vorher: $(innen 'df -h --output=size,avail /srv/torablage | tail -1')"
br tordateien.vergroessern "{\"um\":$dazu}" | cut -c1-200
i=0; until [ "$(innen 'df -BM --output=avail /srv/torablage | tail -1' | tr -dc 0-9)" -gt "$mb" ]; do i=$((i+1)); [ $i -lt 90 ] || { echo "Bereich nicht vergrößert" >&2; exit 1; }; sleep 2; done
echo "  nachher: $(innen 'df -h --output=size,avail /srv/torablage | tail -1')"
pw=$(innen "printf 'tor\n\n' | sudo script -qec 'familienwoelkchen account-reset tor' /dev/null" | tr -d '\r' | grep -aoE '[A-Za-z0-9_-]{32,}' | tail -1)
[ -n "$pw" ] || { echo "kein Startpasswort" >&2; exit 1; }
cat > "$tmp/relais.py" <<'P'
import socket, threading
s = socket.create_server(("127.0.0.1", 8099))
def pumpe(a, b):
    try:
        while d := a.recv(1 << 16): b.sendall(d)
        b.shutdown(socket.SHUT_WR)
    except OSError: pass
while True:
    c, _ = s.accept(); u = socket.socket(socket.AF_UNIX); u.connect("/run/familienwoelkchen-torablage-onion/onion.sock")
    for x, y in ((c, u), (u, c)): threading.Thread(target=pumpe, args=(x, y), daemon=True).start()
P
innen 'sudo systemctl stop fw-relais 2>/dev/null; cat > /tmp/relais.py; sudo systemd-run --quiet --collect --unit=fw-relais --uid=fw-toronion python3 -I /tmp/relais.py' < "$tmp/relais.py"
ssh -i "$L/ssh/labor" -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -N \
	-L 127.0.0.1:18443:198.51.100.10:443 -L 127.0.0.1:18099:127.0.0.1:8099 -p "$(cat "$L/vm/$vm/port")" labor@127.0.0.1 & pids=$!
sleep 2
head -c "${mb}M" /dev/urandom > "$tmp/Urlaubsfilm.bin"
o=${AUSGABE:-$tmp/browser}
PATH=$(ls -d "$L"/node/node-v*-linux-x64/bin 2>/dev/null | tail -1):$PATH node "$here/torfreigabe-browser.mjs" 18443 18099 "$pw" "$tmp/Urlaubsfilm.bin" "$o" && rc=0 || rc=$?
rm -rf "$o/profil" "$o/Urlaubsfilm.bin"
innen 'sudo systemctl stop fw-relais'
exit $rc
