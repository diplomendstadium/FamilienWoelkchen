#!/bin/sh
# Labor-Mailstrecke: Postfix-Submission (587, SASL über Dovecot) -> Milter -> LMTP -> Dovecot.
set -eu
D=/etc/fw-milter; sudo mkdir -p $D
[ -f $D/dkim.pem ] || sudo openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out $D/dkim.pem
[ -f $D/geheim ] || sudo sh -c "head -c 32 /dev/urandom > $D/geheim"
pub=$(sudo openssl pkey -in $D/dkim.pem -pubout -outform DER | base64 -w0)
echo "v=DKIM1; k=rsa; p=$pub" | sudo tee $D/dkim.txt >/dev/null
# Zuordnung: Mail <bestellung-4711@shop.example> wurde an einkauf@labor.test zugestellt
h=$(sudo /usr/local/bin/fw-milter -hash '<bestellung-4711@shop.example>' -secret-file $D/geheim)
sudo tee $D/labor.json >/dev/null <<J
{"standard":"post@labor.test","postfach":"sammel@labor.test","domain":"labor.test","selector":"fw1",
 "key_file":"$D/dkim.pem","secret_file":"$D/geheim","zuordnung":{"$h":"einkauf@labor.test"}}
J
sudo tee /etc/systemd/system/fw-milter.service >/dev/null <<U
[Unit]
Description=FamilienWölkchen Labor-Milter
[Service]
ExecStart=/usr/local/bin/fw-milter -listen tcp:127.0.0.1:8891 -config $D/labor.json
DynamicUser=yes
LoadCredential=dkim.pem:$D/dkim.pem
U
# DynamicUser kann die root-Dateien nicht lesen; im Labor als root
sudo sed -i 's/^DynamicUser=yes/User=root/; /LoadCredential/d' /etc/systemd/system/fw-milter.service
sudo systemctl daemon-reload; sudo systemctl restart fw-milter
[ -f /etc/postfix/main.cf ] || sudo cp /usr/share/postfix/main.cf.debian /etc/postfix/main.cf
pc(){ sudo postconf -e "$@"; }
pc myhostname=mail.labor.test mydestination=localhost inet_interfaces=loopback-only inet_protocols=ipv4
pc virtual_mailbox_domains=labor.test virtual_transport=lmtp:unix:private/dovecot-lmtp
pc smtpd_sasl_type=dovecot smtpd_sasl_path=private/auth
pc milter_default_action=tempfail
sudo postconf -M submission/inet="submission inet n - y - - smtpd"
sudo postconf -P "submission/inet/smtpd_sasl_auth_enable=yes" "submission/inet/smtpd_tls_security_level=none" \
  "submission/inet/smtpd_client_restrictions=permit_sasl_authenticated,reject" \
  "submission/inet/smtpd_relay_restrictions=permit_sasl_authenticated,reject" \
  "submission/inet/smtpd_milters=inet:127.0.0.1:8891" "submission/inet/smtpd_sasl_security_options=noanonymous"
sudo systemctl restart postfix  # legt /var/spool/postfix/private an
# Dovecot: Postfächer, LMTP- und Auth-Socket für Postfix
pw=$(doveadm pw -s ARGON2ID -p Labor-Postfach-Passwort-2026)
printf 'sammel@labor.test:%s\nempfang@labor.test:%s\n' "$pw" "$pw" | sudo tee /etc/dovecot/fw-users >/dev/null
grep -q dovecot-lmtp /etc/dovecot/dovecot.conf || sudo tee -a /etc/dovecot/dovecot.conf >/dev/null <<C
service lmtp {
  unix_listener /var/spool/postfix/private/dovecot-lmtp {
    user = postfix
    group = postfix
    mode = 0600
  }
}
service auth {
  unix_listener /var/spool/postfix/private/auth {
    user = postfix
    group = postfix
    mode = 0600
  }
}
C
sudo systemctl restart dovecot
sudo systemctl restart postfix; sleep 1; ss -ltn | grep -E ":587|:8891"
# Eigene Received-Zeile der Submission (mit Client-Adresse) entfernen: der Milter sieht sie nicht,
# daher eigener cleanup-Dienst nur für Submission mit header_checks.
echo '/^Received: from .*[[:space:]]by mail\.labor\.test \(Postfix\) with ESMTPS?A / IGNORE' | sudo tee /etc/postfix/fw-submission-header-checks >/dev/null
sudo postconf -M subcleanup/unix="subcleanup unix n - y - 0 cleanup"
sudo postconf -P "subcleanup/unix/header_checks=regexp:/etc/postfix/fw-submission-header-checks" "submission/inet/cleanup_service_name=subcleanup"
sudo systemctl reload postfix
