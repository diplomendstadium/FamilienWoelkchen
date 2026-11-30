#!/bin/sh
# S0-Nachweis Absenderkorrektur vor DKIM (Labor-VM). Je Fall eine Mail, dann Auswertung der Zustellung.
set -u
PW=Labor-Postfach-Passwort-2026; NEW=/srv/mail/labor.test/empfang/Maildir/new
sudo find $NEW -type f -delete 2>/dev/null
s(){ fall=$1; shift; swaks --silent 2 --server 127.0.0.1:587 --auth PLAIN --auth-user sammel@labor.test --auth-password $PW \
  --to empfang@labor.test --header "Subject: Fall $fall" "$@" >/dev/null 2>&1; echo "Fall $fall eingeliefert: rc=$?"; }
s 1 --from post@labor.test --header "From: Post <post@labor.test>" --header "In-Reply-To: <bestellung-4711@shop.example>" \
     --header "Sender: jemand@fremd.example" --header "DKIM-Signature: v=1; a=rsa-sha256; d=fremd.example; s=x; h=from; bh=AAAA; b=AAAA"
s 2 --from post@labor.test --header "From: post@labor.test" --header "In-Reply-To: <unbekannt@shop.example>"
s 3 --from anders@labor.test --header "From: anders@labor.test" --header "In-Reply-To: <bestellung-4711@shop.example>"
s 4 --from post@labor.test --header "From: post@labor.test" --header "References: <a@x.example> <bestellung-4711@shop.example>"
s 5 --from post@labor.test --header "From: post@labor.test" --header "References: <bestellung-4711@shop.example> <spaeter@x.example>"
sleep 3
for f in $(sudo ls -tr $NEW); do
  m=$NEW/$f; sudo cp $m /tmp/m.eml; sudo chmod 644 /tmp/m.eml
  printf '%s | Return-Path %s | From %s | Sender:%s fremdeDKIM:%s Received(Client 127.0.0.1):%s | %s\n' \
    "$(grep -m1 '^Subject:' /tmp/m.eml | cut -d' ' -f2-)" "$(grep -m1 '^Return-Path:' /tmp/m.eml | cut -d' ' -f2)" \
    "$(grep -m1 '^From:' /tmp/m.eml | cut -d' ' -f2-)" "$(grep -c '^Sender:' /tmp/m.eml)" "$(grep -c 'd=fremd.example' /tmp/m.eml)" \
    "$(grep -c 'with ESMTPS\?A ' /tmp/m.eml)" "$(python3 -I /usr/local/bin/dkim-pruefen.py /tmp/m.eml /etc/fw-milter/dkim.txt)"
done
