#!/bin/sh
# Nachweis der 2-GB-Auswahl (SPEC.md 20.2, T26) auf derselben Plattform: Der
# Kernel nutzt nur 2 GiB. Der kleinste amd64-Typ des Referenzanbieters hat 4 GB.
# Aufruf als root auf dem Testserver: zwei-gb.sh an|aus, danach Neustart und
# ein Update-Lauf des Installers, der das Profil neu bestimmt.
set -eu
f=/etc/default/grub.d/90-fw-zwei-gb.cfg
case ${1:-} in
an)
	mkdir -p /etc/default/grub.d
	echo 'GRUB_CMDLINE_LINUX_DEFAULT="$GRUB_CMDLINE_LINUX_DEFAULT mem=2G"' > "$f"
	;;
aus) rm -f "$f" ;;
*) echo "Aufruf: $0 an|aus" >&2; exit 2 ;;
esac
update-grub
echo "Jetzt neu starten: systemctl reboot"
