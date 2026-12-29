#!/bin/sh
# Schlüsseltausch je Port, einmal mit hybridem, einmal mit nur klassischem Client
# (Infrastruktur-VM, nur Labor). Ausgabe je Port: PORT HYBRID KLASSISCH
Z=198.51.100.10
t() { p=$1; shift; timeout 15 openssl s_client -connect $Z:$p -servername "$@" </dev/null 2>&1 | sed -n 's/^Negotiated TLS1.3 group: //p; s/^Server Temp Key: \([^,]*\),.*/\1/p; s/^Peer Temp Key: \([^,]*\),.*/\1/p' | head -1; }
for z in "443 familie.test" "993 mail.familie.test" "465 mail.familie.test" "25 mail.familie.test -starttls smtp" "5222 xmpp.familie.test -starttls xmpp -xmpphost xmpp.familie.test" "5223 xmpp.familie.test"; do
	set -- $z
	echo "$1 $(t "$@") $(t "$@" -groups X25519)"
done
