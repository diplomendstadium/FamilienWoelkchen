#!/bin/sh
# Prototyp-App aus docs/s0/labor in die Labor-VM kopieren und aktivieren (Aufruf auf dem Host).
set -eu
cd "$(dirname "$0")"; t=$(mktemp)
tar -czf "$t" fw_erstwechsel; ./vm.sh scp "${1:-nc}" "$t" vm:/tmp/fwe.tgz; rm -f "$t"
./vm.sh ssh "${1:-nc}" 'sudo rm -rf /var/www/nextcloud/apps/fw_erstwechsel; sudo tar -C /var/www/nextcloud/apps -xzf /tmp/fwe.tgz; sudo chown -R www-data: /var/www/nextcloud/apps/fw_erstwechsel; occ app:disable fw_erstwechsel >/dev/null 2>&1; occ app:enable fw_erstwechsel; sudo systemctl reload php8.4-fpm'
