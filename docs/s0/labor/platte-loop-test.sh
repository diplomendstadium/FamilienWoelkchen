#!/bin/sh
# S0-Nachweis hartes Plattenbudget: vorab belegtes Loop-Volume (Labor-VM).
set -u
IMG=/srv/fw-test.img; MNT=/mnt/fw-test
fr(){ df -B1M --output=avail / | tail -1 | tr -d ' '; }
al(){ du -B1M "$IMG" | cut -f1; }
echo "frei vorher:                  $(fr) MiB"
sudo fallocate -l 2G "$IMG"; sudo chmod 600 "$IMG"
echo "frei nach fallocate 2 GiB:    $(fr) MiB, belegt Abbild $(al) MiB"
sudo mkfs.ext4 -q -m 0 -E nodiscard "$IMG"; sudo mkdir -p "$MNT"
sudo mount -o loop,nodiscard,nosuid,nodev,noexec "$IMG" "$MNT"
L=$(findmnt -no SOURCE "$MNT"); echo "Loop-Gerät: $L, discard_max_bytes=$(cat /sys/block/$(basename $L)/queue/discard_max_bytes)"
echo "nutzbar im Volume:            $(df -B1M --output=avail "$MNT" | tail -1 | tr -d ' ') MiB"
sudo dd if=/dev/zero of="$MNT/fuell" bs=1M count=4000 status=none 2>&1 | tail -1
echo "Füllen bis voll: $(ls -l --block-size=M "$MNT/fuell" | awk '{print $5}'), frei Host $(fr) MiB"
sudo rm "$MNT/fuell"; sync
sudo fstrim -v "$MNT" 2>&1
echo "nach rm + fstrim: Abbild belegt $(al) MiB, frei Host $(fr) MiB"
sudo fallocate -l 2G "$IMG"
echo "nach erneutem fallocate:      Abbild belegt $(al) MiB, frei Host $(fr) MiB"
echo 1 | sudo tee /sys/block/$(basename $L)/queue/discard_max_bytes >/dev/null 2>&1; echo "discard_max_bytes setzbar? $(cat /sys/block/$(basename $L)/queue/discard_max_bytes)"
systemctl cat fstrim.service 2>/dev/null | grep ExecStart
sudo umount "$MNT"; sudo rm -f "$IMG"
