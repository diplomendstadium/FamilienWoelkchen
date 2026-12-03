#!/bin/sh
# S4-Labor: Härtung, TOTP-Erzwingung und hausmeister als Gruppenadmin (Labor-VM).
set -eu
sh /home/labor/docs/s0/labor/nc-haertung.sh
occ config:system:delete overwriteprotocol >/dev/null
occ config:app:set password_policy minLength --value=20 >/dev/null
occ config:app:set password_policy minLength_sharing --value=12 >/dev/null
occ config:app:set password_policy passwordContexts --value='["account","sharing"]' >/dev/null
occ app:enable twofactor_totp >/dev/null; occ app:enable twofactor_backupcodes >/dev/null
occ twofactorauth:enforce --on >/dev/null
occ group:add familie >/dev/null 2>&1 || true
occ user:info fw-system >/dev/null 2>&1 || { SYS=$(head -c 32 /dev/urandom | base64); OC_PASS=$SYS occ user:add --password-from-env --group=admin fw-system >/dev/null; }
occ user:disable fw-system >/dev/null
occ group:adduser familie hausmeister >/dev/null
occ group:removeuser admin hausmeister >/dev/null 2>&1 || true
sudo mariadb nextcloud -e "INSERT IGNORE INTO oc_group_admin (gid, uid) VALUES ('familie','hausmeister')"
occ user:auth-tokens:list hausmeister --output=json | jq -r '.[].id' | while read -r i; do occ user:auth-tokens:delete hausmeister "$i" >/dev/null; done
occ user:delete anna >/dev/null 2>&1 || true
occ user:delete bert >/dev/null 2>&1 || true
occ twofactorauth:disable hausmeister totp >/dev/null 2>&1 || true
sudo systemctl restart valkey-server   # RAM-Zähler der Ratenbegrenzung leeren
echo vorbereitet
