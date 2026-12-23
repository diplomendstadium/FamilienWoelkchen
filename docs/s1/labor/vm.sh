#!/bin/sh
# Labor-VMs für S1 (nur lokal, nie für Freigaben). Wie docs/s0/labor/vm.sh,
# zusätzlich mit einer zweiten Netzwerkkarte im isolierten Labornetz
# 198.51.100.0/24 (QEMU-Multicast-Socket, ohne Root auf dem Host).
# Mit FW_LABOR_ARCH=arm64 startet eine emulierte ARM-VM (qemu-system-aarch64,
# TCG, UEFI aus qemu-efi-aarch64); deutlich langsamer als KVM.
# Aufruf:
#   vm.sh start NAME RAM_MIB SSH_PORT DISK_GIB LABOR_IP [LABOR_IP2]
#   vm.sh stop NAME | vm.sh ssh NAME [BEFEHL] | vm.sh scp NAME QUELLE ZIEL | vm.sh rm NAME
set -eu
L=${FW_LABOR:-$HOME/.cache/fw-labor}
ARCH=${FW_LABOR_ARCH:-amd64}
BASE=$L/img/debian-13-genericcloud-$ARCH.qcow2
KEY=$L/ssh/labor
[ -f "$KEY" ] || { mkdir -p "$L/ssh"; ssh-keygen -q -t ed25519 -N '' -C fw-labor -f "$KEY"; }
cmd=$1; name=$2; D=$L/vm/$name
sshopt="-i $KEY -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 -o ServerAliveInterval=15 -o ServerAliveCountMax=20"
MCAST=${FW_LABOR_MCAST:-230.0.0.1:12346}
case $cmd in
start)
  ram=$3; port=$4; disk=$5; ip=$6; ip2=${7:-}
  mkdir -p "$D"
  mac=$(printf '52:54:00:fa:%02x:%02x' "$(echo "$ip" | cut -d. -f3)" "$(echo "$ip" | cut -d. -f4)")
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
disable_root: false
ssh_pwauth: false
package_update: false
UD
    addrs="[$ip/24]"
    [ -n "$ip2" ] && addrs="[$ip/24, $ip2/24]"
    cat > "$D/seed/network-config" <<NC
version: 2
ethernets:
  uplink:
    match: {macaddress: "52:54:00:12:34:56"}
    dhcp4: true
    dhcp6: false
  labor:
    match: {macaddress: "$mac"}
    addresses: $addrs
NC
    xorriso -as mkisofs -quiet -V cidata -J -r -o "$D/seed.iso" "$D/seed" 2>/dev/null
  fi
  echo "$port" > "$D/port"
  if [ "$ARCH" = arm64 ]; then
    [ -f "$D/vars.fd" ] || { cp /usr/share/AAVMF/AAVMF_VARS.fd "$D/vars.fd"; }
    set -- qemu-system-aarch64 -M virt -cpu max -smp 4 -m "$ram" -name "$name" \
      -drive if=pflash,format=raw,readonly=on,file=/usr/share/AAVMF/AAVMF_CODE.no-secboot.fd \
      -drive if=pflash,format=raw,file="$D/vars.fd" \
      -drive file="$D/disk.qcow2",if=virtio -drive file="$D/seed.iso",if=virtio,format=raw,readonly=on
    wartezeit=600
  else
    set -- qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m "$ram" -name "$name" \
      -drive file="$D/disk.qcow2",if=virtio -drive file="$D/seed.iso",media=cdrom
    wartezeit=90
  fi
  "$@" \
    -netdev user,id=n0,hostfwd=tcp:127.0.0.1:"$port"-:22,ipv6=off -device virtio-net-pci,netdev=n0,mac=52:54:00:12:34:56 \
    -netdev socket,id=n1,mcast="$MCAST",localaddr=127.0.0.1 -device virtio-net-pci,netdev=n1,mac="$mac" \
    -display none -serial file:"$D/serial.log" -daemonize -pidfile "$D/pid"
  i=0; until ssh $sshopt -p "$port" labor@127.0.0.1 true 2>/dev/null; do i=$((i+1)); [ $i -lt $wartezeit ] || { echo "VM nicht erreichbar" >&2; exit 1; }; sleep 2; done
  echo "$ARCH" > "$D/arch"
  echo "VM $name läuft ($ARCH, SSH-Port $port, Labor-IP $ip)";;
stop)
  if [ -f "$D/pid" ]; then kill "$(cat "$D/pid")" 2>/dev/null || true; i=0; while kill -0 "$(cat "$D/pid")" 2>/dev/null && [ $i -lt 30 ]; do sleep 1; i=$((i+1)); done; fi
  rm -f "$D/pid";;
rm)
  "$0" stop "$name"; rm -rf "$D";;
ssh)
  shift 2; exec ssh $sshopt -p "$(cat "$D/port")" labor@127.0.0.1 "$@";;
rootssh)
  shift 2; exec ssh $sshopt -p "$(cat "$D/port")" root@127.0.0.1 "$@";;
scp)
  src=$3; dst=$4; p=$(cat "$D/port")
  exec scp -q -r $sshopt -P "$p" "$(echo "$src" | sed 's#^vm:#labor@127.0.0.1:#')" "$(echo "$dst" | sed 's#^vm:#labor@127.0.0.1:#')";;
esac
