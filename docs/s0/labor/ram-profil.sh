#!/bin/sh
# Sparmaßnahmen nach SPEC.md 20.1 (Reihenfolge 1–4) für die RAM-Messung. Aufruf: ram-profil.sh 4g|2g
set -eu
P=${1:-4g}
if [ "$P" = 4g ]; then BP=128M; CH=6; OPC=96; EP=${EP:-512}; else BP=64M; CH=4; OPC=64; EP=${EP:-256}; fi
# 1. PHP-FPM
sudo sed -i -E "s/^pm = .*/pm = ondemand/; s/^;?pm.max_children = .*/pm.max_children = $CH/; s/^;?pm.process_idle_timeout = .*/pm.process_idle_timeout = 60s/" /etc/php/8.4/fpm/pool.d/www.conf
printf "opcache.enable=1\nopcache.memory_consumption=%s\nopcache.interned_strings_buffer=8\nopcache.max_accelerated_files=10000\nopcache.revalidate_freq=60\n" $OPC | sudo tee /etc/php/8.4/fpm/conf.d/90-fw-labor.ini >/dev/null
printf "apc.shm_size=32M\n" | sudo tee -a /etc/php/8.4/fpm/conf.d/90-fw-labor.ini >/dev/null
# 2. MariaDB
printf "[mysqld]\ninnodb_buffer_pool_size=%s\ninnodb_log_buffer_size=8M\nmax_connections=30\nperformance_schema=OFF\nkey_buffer_size=8M\ntmp_table_size=16M\nmax_heap_table_size=16M\ntable_open_cache=400\nthread_cache_size=4\n" $BP | sudo tee /etc/mysql/mariadb.conf.d/90-fw-labor.cnf >/dev/null
# 3. DNS-Filter: kompakte Tabelle der deduplizierten sechs Listen
sudo tee /etc/systemd/system/fw-dnsfilter.service >/dev/null <<U
[Unit]
Description=FamilienWölkchen DNS-Filter (Labor)
After=tor@default.service unbound.service
[Service]
User=fwdns
Environment=GOMEMLIMIT=96MiB
ExecStart=/usr/local/bin/fw-dnsfilter -kompakt /srv/listen/alle-dedupliziert.lst -normal 127.0.0.1:5353 -tor 127.0.0.1:5354
[Install]
WantedBy=multi-user.target
U
# 4. Etherpad (Node) und Tor mit festen Grenzen
sudo sed -i "s|^ExecStart=/usr/bin/node .*|ExecStart=/usr/bin/node --max-old-space-size=$EP --require tsx/cjs node/server.ts|" /etc/systemd/system/etherpad.service
printf "DNSPort 127.0.0.1:9053\nMaxMemInQueues 64 MB\n" | sudo tee /etc/tor/torrc.d/labor.conf >/dev/null
sudo systemctl daemon-reload
sudo systemctl restart php8.4-fpm mariadb tor@default etherpad fw-dnsfilter
sudo systemctl enable fw-dnsfilter etherpad fw-milter >/dev/null 2>&1
echo "Profil $P aktiv"
