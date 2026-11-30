#!/bin/sh
# S0: NTS-Kandidaten mit chrony prüfen (nur NTS-Quellen, kein unauthentisiertes NTP).
set -u
sudo cp -n /etc/chrony/chrony.conf /etc/chrony/chrony.conf.debian
sudo tee /etc/chrony/chrony.conf >/dev/null <<C
server ptbtime1.ptb.de iburst nts
server ptbtime2.ptb.de iburst nts
server nts.netnod.se iburst nts
server time.cloudflare.com iburst nts
ntsdumpdir /var/lib/chrony
driftfile /var/lib/chrony/chrony.drift
makestep 1 3
rtcsync
C
sudo systemctl restart chrony
i=0; until sudo chronyc -n authdata 2>/dev/null | awk 'NR>2 && $3=="NTS" && $9>0' | grep -q .; do i=$((i+1)); [ $i -gt 30 ] && break; sleep 2; done
sleep 20
sudo chronyc -N authdata; echo; sudo chronyc -N sources; echo; sudo chronyc tracking | grep -E "Reference|System time|Leap"
