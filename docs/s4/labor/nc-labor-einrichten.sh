#!/bin/sh
# S4-Labor: Nextcloud 35 in einer frischen Labor-VM für die Teilpaket-A-Nachweise
# (kein Produktcode). Läuft in der VM als labor mit sudo. Aufruf: nc-labor-einrichten.sh [VOLUME_MIB]
set -eu
V=${NC_VERSION:-35.0.3}; VOL=${1:-3072}
export DEBIAN_FRONTEND=noninteractive
sudo apt-get -q update >/dev/null
sudo apt-get -q -y --no-install-recommends install mariadb-server php8.4-fpm php8.4-cli php8.4-mysql \
  php8.4-gd php8.4-curl php8.4-mbstring php8.4-xml php8.4-zip php8.4-intl php8.4-bcmath php8.4-gmp \
  php8.4-apcu php8.4-redis valkey-server caddy gnupg bzip2 jq oathtool python3 >/dev/null
cd /tmp
[ -f nextcloud-$V.tar.bz2 ] || curl -sSfO https://download.nextcloud.com/server/releases/nextcloud-$V.tar.bz2
curl -sSfO https://download.nextcloud.com/server/releases/nextcloud-$V.tar.bz2.asc
curl -sSf https://nextcloud.com/nextcloud.asc | gpg --batch --import 2>/dev/null
gpg --batch --status-fd 1 --verify nextcloud-$V.tar.bz2.asc nextcloud-$V.tar.bz2 2>/dev/null | grep -q "VALIDSIG 28806A878AE423A28372792ED75899B9A724937A" \
  || { echo "Signatur ungültig" >&2; exit 1; }
sudo rm -rf /var/www/nextcloud; sudo mkdir -p /var/www
sudo tar -C /var/www -xjf nextcloud-$V.tar.bz2; sudo chown -R www-data: /var/www/nextcloud

# Vorab belegtes Volume (SPEC 10.3)
sudo mkdir -p /var/lib/nc-vol /srv/nextcloud
[ -f /var/lib/nc-vol/daten.img ] || { sudo fallocate -l ${VOL}M /var/lib/nc-vol/daten.img; sudo mkfs.ext4 -q -m 0 -E nodiscard /var/lib/nc-vol/daten.img; }
sudo tee /etc/systemd/system/srv-nextcloud.mount >/dev/null <<U
[Unit]
Description=Nextcloud-Datenvolume
[Mount]
What=/var/lib/nc-vol/daten.img
Where=/srv/nextcloud
Type=ext4
Options=loop,nodiscard,nosuid,nodev,noexec
[Install]
WantedBy=multi-user.target
U
sudo systemctl daemon-reload; sudo systemctl enable --now srv-nextcloud.mount
sudo mkdir -p /srv/nextcloud/daten /srv/nextcloud/tmp; sudo chown www-data: /srv/nextcloud/daten /srv/nextcloud/tmp; sudo chmod 750 /srv/nextcloud/daten

# Valkey nur per Unix-Socket, ohne Persistenz
sudo tee /etc/valkey/valkey.conf >/dev/null <<U
port 0
unixsocket /run/valkey/valkey.sock
unixsocketperm 770
save ""
appendonly no
maxmemory 32mb
maxmemory-policy allkeys-lru
dir /var/lib/valkey
U
sudo usermod -aG valkey www-data; sudo systemctl restart valkey-server

# PHP-FPM
P=/etc/php/8.4/fpm
sudo sed -i 's/^;\?clear_env.*/clear_env = no/; s/^pm.max_children.*/pm.max_children = 6/' $P/pool.d/www.conf
printf 'memory_limit=512M\nupload_max_filesize=16G\npost_max_size=16G\nupload_tmp_dir=/srv/nextcloud/tmp\nsys_temp_dir=/srv/nextcloud/tmp\nopcache.interned_strings_buffer=16\napc.enable_cli=1\n' | sudo tee $P/conf.d/90-nc.ini $P/../cli/conf.d/90-nc.ini >/dev/null
sudo systemctl restart php8.4-fpm

# Datenbank
sudo mariadb -e "CREATE DATABASE IF NOT EXISTS nextcloud CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci; CREATE USER IF NOT EXISTS nextcloud@localhost IDENTIFIED VIA unix_socket; GRANT ALL ON nextcloud.* TO nextcloud@localhost;" 2>/dev/null || \
sudo mariadb -e "CREATE DATABASE IF NOT EXISTS nextcloud CHARACTER SET utf8mb4; CREATE USER IF NOT EXISTS 'nextcloud'@'localhost' IDENTIFIED BY 'laborlaborlabor'; GRANT ALL ON nextcloud.* TO 'nextcloud'@'localhost';"
sudo mariadb -e "CREATE USER IF NOT EXISTS 'nextcloud'@'localhost' IDENTIFIED BY 'laborlaborlabor'; ALTER USER 'nextcloud'@'localhost' IDENTIFIED BY 'laborlaborlabor'; GRANT ALL ON nextcloud.* TO 'nextcloud'@'localhost';"

occ(){ sudo -u www-data php /var/www/nextcloud/occ "$@"; }
HP=$(head -c 24 /dev/urandom | base64 | tr -d '/+=' ); echo "$HP" > /home/labor/hausmeister-pass
occ maintenance:install --database=mysql --database-name=nextcloud --database-user=nextcloud \
  --database-pass=laborlaborlabor --database-host=localhost --admin-user=hausmeister --admin-pass="$HP" \
  --data-dir=/srv/nextcloud/daten >/dev/null
sc(){ occ config:system:set "$@" >/dev/null; }
sc auth.storeCryptedPassword --value=false --type=boolean
sc trusted_domains 0 --value=localhost
sc trusted_domains 1 --value=cloud.labor.test
sc overwriteprotocol --value=https
sc tempdirectory --value=/srv/nextcloud/tmp
sc memcache.local --value='\OC\Memcache\APCu'
sc memcache.distributed --value='\OC\Memcache\Redis'
sc memcache.locking --value='\OC\Memcache\Redis'
sc redis host --value=/run/valkey/valkey.sock
sc redis port --value=0 --type=integer
sc log_type --value=syslog
sc loglevel --value=2 --type=integer
sh "$(dirname "$0")/../../s0/labor/nc-haertung.sh" 2>/dev/null || true
occ background:cron >/dev/null

sudo tee /etc/caddy/Caddyfile >/dev/null <<U
{
	auto_https off
	admin off
}
http://localhost:80, http://cloud.labor.test:80 {
	root * /var/www/nextcloud
	redir /.well-known/carddav /remote.php/dav 301
	redir /.well-known/caldav /remote.php/dav 301
	@forbidden path /.htaccess /data/* /config/* /db_structure /.xml /README /3rdparty/* /lib/* /templates/* /occ /console.php
	respond @forbidden 404
	php_fastcgi unix//run/php/php8.4-fpm.sock {
		env front_controller_active true
	}
	file_server
}
U
sudo systemctl restart caddy
curl -s http://localhost/status.php; echo
