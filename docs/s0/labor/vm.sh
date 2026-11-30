#!/bin/sh
# Isolierte Labor-VM für S0-Nachweise (nur lokal, nie für Freigaben).
# Aufruf: vm.sh start NAME RAM_MIB SSH_PORT [DISK_GIB]  |  vm.sh stop NAME  |  vm.sh ssh NAME [BEFEHL]
# Basis: offizielles Debian-13-genericcloud-Image, SHA512 gegen cloud.debian.org geprüft.
set -eu
L=${FW_LABOR:-$HOME/.cache/fw-labor}
BASE=$L/img/debian-13-genericcloud-amd64.qcow2
KEY=$L/ssh/labor
[ -f "$KEY" ] || { mkdir -p "$L/ssh"; ssh-keygen -q -t ed25519 -N '' -C fw-labor -f "$KEY"; }
cmd=$1; name=$2; D=$L/vm/$name
sshopt="-i $KEY -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5"
case $cmd in
start)
  ram=$3; port=$4; disk=${5:-12}
  mkdir -p "$D"
  if [ ! -f "$D/disk.qcow2" ]; then
    qemu-img create -q -f qcow2 -F qcow2 -b "$BASE" "$D/disk.qcow2" "${disk}G"
    mkdir -p "$D/seed"
    printf 'instance-id: %s\nlocal-hostname: %s\n' "$name" "$name" > "$D/seed/meta-data"
    cat > "$D/seed/user-data" <<UD
#cloud-config
users:
  - name: labor
    sudo: "ALL=(ALL) NOPASSWD:ALL"
    shell: /bin/bash
    ssh_authorized_keys: ["$(cat "$KEY.pub")"]
ssh_pwauth: false
package_update: false
UD
    xorriso -as mkisofs -quiet -V cidata -J -r -o "$D/seed.iso" "$D/seed" 2>/dev/null
  fi
  echo "$port" > "$D/port"
  qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m "$ram" -name "$name" \
    -drive file="$D/disk.qcow2",if=virtio -drive file="$D/seed.iso",media=cdrom \
    -netdev user,id=n0,hostfwd=tcp:127.0.0.1:"$port"-:22 -device virtio-net-pci,netdev=n0 \
    -display none -serial file:"$D/serial.log" -daemonize -pidfile "$D/pid"
  i=0; until ssh $sshopt -p "$port" labor@127.0.0.1 true 2>/dev/null; do i=$((i+1)); [ $i -lt 90 ] || { echo "VM nicht erreichbar" >&2; exit 1; }; sleep 2; done
  echo "VM $name läuft (SSH-Port $port)";;
stop)
  [ -f "$D/pid" ] && kill "$(cat "$D/pid")" 2>/dev/null || true; rm -f "$D/pid";;
ssh)
  shift 2; exec ssh $sshopt -p "$(cat "$D/port")" labor@127.0.0.1 "$@";;
scp)
  # vm.sh scp NAME QUELLE ZIEL  (ZIEL mit Präfix vm: für die VM)
  src=$3; dst=$4; p=$(cat "$D/port")
  exec scp -q $sshopt -P "$p" "$(echo "$src" | sed 's#^vm:#labor@127.0.0.1:#')" "$(echo "$dst" | sed 's#^vm:#labor@127.0.0.1:#')";;
esac
