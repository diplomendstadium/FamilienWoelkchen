#!/bin/sh
# S0-Härtungsstand für die Labor-VM: Außenkontakte, Föderation, Mail, Papierkorb/Versionen.
set -u
sc(){ occ config:system:set "$@" >/dev/null; }
ac(){ occ config:app:set "$@" >/dev/null; }
sc has_internet_connection --value=false --type=boolean
sc appstoreenabled --value=false --type=boolean
sc updatechecker --value=false --type=boolean
sc reference_opengraph --value=false --type=boolean
sc lookup_server --value=""
sc knowledgebaseenabled --value=false --type=boolean
sc lost_password_link --value=disabled
sc auth.storeCryptedPassword --value=false --type=boolean
for a in nextcloud_announcements weather_status updatenotification survey_client federation \
         sharebymail files_trashbin files_versions firstrunwizard support app_api recommendations; do
  occ app:disable "$a" >/dev/null 2>&1 && echo "deaktiviert: $a"
done
for k in outgoing_server2server_share_enabled incoming_server2server_share_enabled \
         outgoing_server2server_group_share_enabled incoming_server2server_group_share_enabled \
         lookupServerEnabled lookupServerUploadEnabled; do ac files_sharing $k --value=no; done
ac core shareapi_enforce_links_password --value=yes
ac core shareapi_default_expire_date --value=yes
ac core shareapi_enforce_expire_date --value=yes
ac core shareapi_expire_after_n_days --value=14
ac activity enable_email --value=no
