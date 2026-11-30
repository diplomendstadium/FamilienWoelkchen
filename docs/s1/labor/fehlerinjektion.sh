#!/bin/sh
# Fehlerinjektion für die Vorprüfung (SPEC.md 9.1–9.3, T29) auf einer frischen
# Ziel-VM. Jeder Fall muss mit Exitcode 10, dem erwarteten Fehlercode und ohne
# dauerhafte Änderung enden (Ausnahme: Warnfälle, die mit 0 enden).
# Aufruf: fehlerinjektion.sh ZIEL_VM INFRA_VM FREIGABE_DIR
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
z=$1; n=$2; rel=$3
L=${FW_LABOR:-$HOME/.cache/fw-labor}/s1
fails=0
innen() { "$here/vm.sh" ssh "$z" "$@"; }
aussen() { "$here/vm.sh" ssh "$n" "$@"; }
"$here/vm.sh" ssh "$z" 'rm -rf /home/labor/freigabe && mkdir -p /home/labor/freigabe'
for f in "$rel"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$here/vm.sh" scp "$z" "$f" vm:/home/labor/freigabe/; done
"$here/vm.sh" scp "$z" "$L/testlabor.json" vm:/home/labor/testlabor.json
aussen "sudo apt-get -q -y install nftables >/dev/null 2>&1"
zustand='dpkg-query -W -f "\${Package} \${Version}\n" | md5sum; sudo iptables-save | grep -v "^#" | sed "s/\[[0-9]*:[0-9]*\]//" | md5sum; getent passwd | md5sum; ls /etc/familienwoelkchen /var/lib/familienwoelkchen /opt/familienwoelkchen 2>&1 | md5sum; sudo find /etc -newer /home/labor/zeitmarke -type f 2>/dev/null | grep -v -e "^/etc/ld.so.cache" | md5sum'
# FAELLE="name1 name2" wählt einzelne Fälle; leer = alle.
soll() { [ -z "${FAELLE:-}" ] || case " $FAELLE " in *" $1 "*) true ;; *) false ;; esac; }
fall() { # NAME ERWARTETER_EXIT ERWARTETER_CODE PROFIL [OPTIONEN]
	soll "$1" || return 0
	name=$1; want=$2; code=$3; profil=$4; shift 4
	innen "touch /home/labor/zeitmarke; sleep 1"
	vor=$(innen "$zustand")
	rc=$(innen "cd /home/labor/freigabe && sudo sh familienwoelkchen-install.sh --vorpruefung --domain familie.test --ipv6 nein --nicht-interaktiv --testlabor $profil $* >/home/labor/fall-$name.log 2>&1; echo \$?")
	nach=$(innen "$zustand")
	hat=$(innen "grep -c '$code' /home/labor/fall-$name.log")
	ok=1
	[ "$rc" = "$want" ] || ok=0
	[ "$hat" -ge 1 ] || ok=0
	[ "$vor" = "$nach" ] || ok=0
	if [ $ok -eq 1 ]; then echo "OK      $name: Exit $rc, $code, keine dauerhafte Änderung"
	else echo "FEHLER  $name: Exit $rc (erwartet $want), Code gefunden: $hat, Zustand gleich: $([ "$vor" = "$nach" ] && echo ja || echo nein)"; fails=$((fails+1)); fi
}
P=/home/labor/testlabor.json
# Basisfall: bestanden (nur Warnungen)
fall bestanden 0 "Vorprüfung bestanden" $P
# DNS
for f in a-falsch:PF_DNS_ZIEL_FALSCH a-zusatz:PF_DNS_ZIEL_FALSCH fehlt:PF_DNS_FEHLT aaaa-unerwuenscht:PF_DNS_AAAA_UNERWUENSCHT caa-fremd:PF_DNS_CAA; do
	aussen "sudo zone-setzen ${f%%:*}" >/dev/null
	fall "dns-${f%%:*}" 10 "${f#*:}" $P
done
aussen "sudo zone-setzen cname-ok" >/dev/null
fall dns-cname-ok 0 "Vorprüfung bestanden" $P
aussen "sudo zone-setzen standard" >/dev/null
if soll dnssec-bogus; then
# DNSSEC: falscher Vertrauensanker im Laborprofil (Kette ungültig)
innen "sed 's/IN DS [0-9]* 13 2 [0-9A-F]*/IN DS 11111 13 2 00112233445566778899AABBCCDDEEFF00112233445566778899AABBCCDDEEFF/' $P > /home/labor/testlabor-dnssec.json"
fall dnssec-bogus 10 PF_DNS_DNSSEC /home/labor/testlabor-dnssec.json
fi
if soll https-gesperrt; then
# Port 443 von außen gesperrt (Firewall vor dem Server)
aussen "sudo nft add table inet fwtest; sudo nft add chain inet fwtest out '{ type filter hook output priority 0; }'; sudo nft add rule inet fwtest out ip daddr 198.51.100.10 tcp dport 443 drop"
fall https-gesperrt 10 PF_HTTPS_443 $P
aussen "sudo nft delete table inet fwtest"
fi
if soll port25-gesperrt; then
# Port 25 ausgehend gesperrt: nur Warnung
aussen "sudo nft add table inet fwtest; sudo nft add chain inet fwtest in '{ type filter hook input priority 0; }'; sudo nft add rule inet fwtest in tcp dport 25 drop"
fall port25-gesperrt 0 PF_SMTP_AUSGEHEND $P
aussen "sudo nft delete table inet fwtest"
fi
# Zeit: NTS nicht erreichbar
if soll zeit-ohne-nts; then
# Die Injektionen auf dem Ziel nutzen iptables aus dem Standardabbild und
# entfernen ihre Regeln danach wieder (der Zustandsvergleich prüft das mit).
innen "sudo iptables -A OUTPUT -p tcp --dport 4460 -j REJECT; sudo iptables -A OUTPUT -p udp --dport 123 -j REJECT"
fall zeit-ohne-nts 10 PF_ZEIT_NTS $P
innen "sudo iptables -D OUTPUT -p tcp --dport 4460 -j REJECT; sudo iptables -D OUTPUT -p udp --dport 123 -j REJECT"
fi
if soll zeit-abweichung; then
# Zeit: Uhr falsch (5 Minuten vor)
innen "sudo timedatectl set-ntp false; sudo date -s '+300 seconds' >/dev/null"
fall zeit-abweichung 10 PF_ZEIT_ABWEICHUNG $P
innen "sudo date -s '-300 seconds' >/dev/null; sudo timedatectl set-ntp true"
# Resolver: kein DNS ins Internet
fi
# Autoritative Nameserver nicht erreichbar, nur der Resolver des Anbieters
# (QEMU: 10.0.2.3). Es gibt keinen Ausweichweg über den Anbieter (SPEC.md 6.1).
if soll resolver-ausfall; then
innen "sudo iptables -A OUTPUT -p udp --dport 53 -m addrtype ! --dst-type LOCAL ! -d 10.0.2.3 -j REJECT; sudo iptables -A OUTPUT -p tcp --dport 53 -m addrtype ! --dst-type LOCAL ! -d 10.0.2.3 -j REJECT"
fall resolver-ausfall 10 PF_DNS_RESOLVER $P
innen "sudo iptables -D OUTPUT -p udp --dport 53 -m addrtype ! --dst-type LOCAL ! -d 10.0.2.3 -j REJECT; sudo iptables -D OUTPUT -p tcp --dport 53 -m addrtype ! --dst-type LOCAL ! -d 10.0.2.3 -j REJECT"
fi
if soll werkzeug-fehlt; then
# Werkzeug fehlt
innen "sudo chmod -x /usr/bin/unshare"
fall werkzeug-fehlt 10 PF_TOOLS_FEHLEN $P
innen "sudo chmod +x /usr/bin/unshare"
fi
if soll wireguard-fehlt; then
# WireGuard-Modul gesperrt
innen "echo 'install wireguard /bin/false' | sudo tee /etc/modprobe.d/fwtest.conf >/dev/null; sudo modprobe -r wireguard 2>/dev/null; true"
fall wireguard-fehlt 10 PF_KERN_WIREGUARD $P
innen "sudo rm /etc/modprobe.d/fwtest.conf"
fi
if soll portkonflikt; then
# Fremder Dienst auf Port 443
innen "sudo systemd-run --unit fwtest-443 python3 -m http.server --bind 198.51.100.10 443 >/dev/null; sleep 1"
fall portkonflikt 10 PF_NET_PORTKONFLIKT $P
innen "sudo systemctl stop fwtest-443"
fi
if soll fremdquelle; then
# Fremde Paketquelle
innen "echo 'deb http://deb.debian.org/debian bookworm main' | sudo tee /etc/apt/sources.list.d/fwtest.list >/dev/null"
fall fremdquelle 10 PF_APT_FREMDQUELLE $P
innen "sudo rm /etc/apt/sources.list.d/fwtest.list"
fi
# Manipulierte Freigabe: Startskript verweigert den Start vor jeder Ausführung
manip() { # NAME BEFEHL ERWARTETER_TEXT
	soll "$1" || return 0
	innen "rm -rf /home/labor/freigabe-orig; cp -r /home/labor/freigabe /home/labor/freigabe-orig; $2"
	innen "cd /home/labor/freigabe && sudo sh familienwoelkchen-install.sh --nur-pruefen >/home/labor/fall-$1.log 2>&1; echo \$? > /home/labor/fall-$1.rc"
	r=$(innen "cat /home/labor/fall-$1.rc; grep -c '$3' /home/labor/fall-$1.log" | tr '\n' ' ')
	case $r in 0\ *|*\ 0\ ) echo "FEHLER  $1: $r"; fails=$((fails+1)) ;; *) echo "OK      $1: Start verweigert ($3)" ;; esac
	innen "rm -rf /home/labor/freigabe; mv /home/labor/freigabe-orig /home/labor/freigabe"
}
manip nutzlast-groesse "printf x >> /home/labor/freigabe/SPEC.md" "statt"
manip nutzlast-inhalt "sed -i '0,/a/s//b/' /home/labor/freigabe/SPEC.md" "stimmt nicht mit der Freigabe überein"
manip programm-inhalt "printf 'X' | dd of=/home/labor/freigabe/familienwoelkchen-v0.1-linux-amd64.tar.gz bs=1 seek=5000 conv=notrunc 2>/dev/null" "stimmt nicht mit der Freigabe überein"
echo "Fehler: $fails"
exit $fails
