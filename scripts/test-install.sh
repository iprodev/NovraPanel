#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# The installer, run for real on a machine that is there to try it (CI):
# the panel is installed, signed in to, installed again, given a new
# password, given a real Novra server (the newest release) by its line,
# made to add a user to it, and removed. Run as root, with the program built in bin/.
# What check is given is run with eval, after the variables it names are
# set: single quotes are meant.
# shellcheck disable=SC2016,SC2034
set -eu

[ "$(id -u)" = 0 ] || { echo "run it as root" >&2; exit 1; }
[ ! -e /etc/novra-panel ] || { echo "/etc/novra-panel is here already: not a machine to try this on" >&2; exit 1; }
work=$(mktemp -d)
cleanup() {
	[ ! -e "$work/server-install.sh" ] || sh "$work/server-install.sh" -uninstall -purge > /dev/null 2>&1 || true
	sh install.sh -uninstall -purge > /dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

check() {
	if ! eval "$2"; then
		echo "FAILED: $1" >&2
		journalctl -u novra-panel -n 30 --no-pager >&2 || true
		exit 1
	fi
	echo "ok: $1"
}

page=
signin() {
	curl -sk -o "$work/me" -w '%{http_code}' -c "$work/cookies" -H 'Content-Type: application/json' -H 'X-Novra-Panel: 1' \
		--data "{\"name\":\"admin\",\"password\":\"$1\"}" "$page/api/login"
}

echo "— a first installation"
sh install.sh -binary bin/novra-panel -name 127.0.0.1 -no-server > "$work/out"
cat "$work/out"
password=$(sed -n 's/^ *password: //p' "$work/out")
page=$(sed -n 's/^ *address: *//p' "$work/out" | head -n 1)
page=${page%/}
check "it printed a password" '[ -n "$password" ]'
check "the page is under a secret path" 'case "$page" in https://127.0.0.1:7443/?*) true ;; *) false ;; esac'
check "elsewhere there is nothing" '[ "$(curl -sk -o /dev/null -w "%{http_code}" https://127.0.0.1:7443/)" = 404 ] && [ "$(curl -sk -o /dev/null -w "%{http_code}" https://127.0.0.1:7443/api/me)" = 404 ]'
check "info says where it is" 'novra-panel info | grep -q ":7443/${page#https://*/}/"'
check "the service runs" 'systemctl is-active --quiet novra-panel'
check "the watcher for updates runs" 'systemctl is-active --quiet novra-panel-update.path && [ -e /etc/novra-panel/updater ]'
check "it runs as its own user" '[ "$(ps -o user= -p "$(systemctl show -p MainPID --value novra-panel)")" = novra-panel ]'
check "its files are its own" '[ "$(stat -c %U:%a /etc/novra-panel/config.json)" = novra-panel:600 ] && [ "$(stat -c %U:%a /etc/novra-panel/panel.key)" = novra-panel:600 ]'
check "the page is served" 'curl -sk "$page/" | grep -q "id=\"root\""'
fp=$(grep -oE '([0-9A-F]{2}:){31}[0-9A-F]{2}' "$work/out" | head -n 1)
seen=$(echo | openssl s_client -connect 127.0.0.1:7443 2> /dev/null | openssl x509 -noout -fingerprint -sha256 | sed 's/.*=//')
check "the certificate is the one it named" '[ -n "$fp" ] && [ "$fp" = "$seen" ]'
check "a wrong password is refused" '[ "$(signin wrong-password)" = 401 ]'
check "the password signs in" '[ "$(signin "$password")" = 200 ]'
check "signed in, the servers are listed" '[ "$(curl -sk -b "$work/cookies" "$page/api/servers")" = "[]" ]'
check "without the page header, a change is refused" '[ "$(curl -sk -o /dev/null -w "%{http_code}" -b "$work/cookies" -H "Content-Type: application/json" --data "{}" "$page/api/servers")" = 403 ]'

echo "— a second run"
sh install.sh -binary bin/novra-panel > "$work/out2"
cat "$work/out2"
check "it kept the configuration" 'grep -q "where it was" "$work/out2"'
check "the service runs again" 'systemctl is-active --quiet novra-panel'
sleep 1
check "the password still signs in" '[ "$(signin "$password")" = 200 ]'

echo "— a new password"
novra-panel password -config /etc/novra-panel/config.json > "$work/pw"
new=$(sed -n 's/^password: //p' "$work/pw")
check "the file keeps its owner" '[ "$(stat -c %U /etc/novra-panel/config.json)" = novra-panel ]'
check "the old password no longer signs in" '[ "$(signin "$password")" = 401 ]'
check "the new one does" '[ "$(signin "$new")" = 200 ]'

echo "— a Novra server, added by its line"
# The newest release of NovraServer, installed as its own installer does,
# with its API for the panel; the panel is given its line.
server=https://github.com/iprodev/NovraServer/releases/latest/download
curl -fsSL --retry 3 -o "$work/server-install.sh" "$server/install.sh"
sh "$work/server-install.sh" -panel 8090 -user hemn > "$work/server-out"
line=$(grep -oE 'novra-api://[^ ]+' "$work/server-out" | head -n 1)
check "the server printed a line for the panel" '[ -n "$line" ]'
sh install.sh -binary bin/novra-panel -add "$line" > "$work/out3"
cat "$work/out3"
check "the panel added it" 'grep -q "added" "$work/out3"'
check "signed in again" '[ "$(signin "$new")" = 200 ]'
curl -sk -b "$work/cookies" "$page/api/servers" > "$work/servers"
cat "$work/servers"; echo
check "the server answers the panel" 'grep -q "\"users\":1" "$work/servers" && ! grep -q "\"error\"" "$work/servers"'
id=$(sed -n 's/.*"id":"\([0-9a-f]*\)".*/\1/p' "$work/servers" | head -n 1)
code=$(curl -sk -o "$work/user" -w '%{http_code}' -b "$work/cookies" -H 'Content-Type: application/json' -H 'X-Novra-Panel: 1' \
	--data '{"name":"ali","quota":"10GB","days":30}' "$page/api/servers/$id/users")
cat "$work/user"; echo
check "a user is added through the panel, with a link" '[ "$code" = 201 ] && grep -q "\"link\":\"novra://" "$work/user"'
check "the server has the user" 'novra-server user list | grep -q "^ali "'
code=$(curl -sk -o "$work/routing" -w '%{http_code}' -b "$work/cookies" -X PUT -H 'Content-Type: application/json' -H 'X-Novra-Panel: 1' \
	--data '{"outbounds":[{"tag":"lightwarp","type":"socks5","servers":["127.0.0.1:1080"]}],"rules":[{"domain_suffix":["openai.com"],"outbound":"lightwarp"}]}' \
	"$page/api/servers/$id/routing")
cat "$work/routing"; echo
check "the routing is changed through the panel" '[ "$code" = 200 ] && novra-server routing show | grep -q "openai.com -> lightwarp"'
sh "$work/server-install.sh" -uninstall -purge > /dev/null

echo "— a server that joins by the line Add server gives"
signin "$new" > /dev/null
curl -sk -b "$work/cookies" -X POST -H 'X-Novra-Panel: 1' "$page/api/join" > "$work/join"
cat "$work/join"; echo
jpath=$(sed -n 's/.*"path":"\([^"]*\)".*/\1/p' "$work/join")
jpin=$(sed -n 's/.*"pin":"\([0-9a-f]*\)".*/\1/p' "$work/join")
jtoken=$(sed -n 's/.*"token":"\([^"]*\)".*/\1/p' "$work/join")
check "Add server made an address" '[ -n "$jpath" ] && [ -n "$jpin" ]'
sh "$work/server-install.sh" -join "https://127.0.0.1:7443$jpath#pin=$jpin" > "$work/server-out" 2>&1 || true
cat "$work/server-out"
check "the server says it is in the panel" 'grep -q "This server is in the panel now" "$work/server-out"'
curl -sk -b "$work/cookies" "$page/api/join/$jtoken" > "$work/joined"
check "the panel says the address was used" 'grep -q "\"server\":\"" "$work/joined"'
check "the server made no user of its own" '! novra-server user list | grep -q "^user1 "'
check "the server knows the panel manages it" 'grep -q "\"panel\": \"NovraPanel at " /etc/novra-server/config.json'
sh "$work/server-install.sh" -uninstall -purge > /dev/null

echo "— the one command: the panel, and a server on the same machine"
sh install.sh -uninstall -purge > /dev/null
sh install.sh -binary bin/novra-panel > "$work/one"
cat "$work/one"
password=$(sed -n 's/^ *password: //p' "$work/one")
page=$(sed -n 's/^ *address: *//p' "$work/one" | head -n 1)
page=${page%/}
check "it says the server is installed and in the panel" 'grep -q "novra-server is installed on this machine too, and is in the panel" "$work/one"'
check "it says every port to open, the page's and the server's" 'grep -q "^Open TCP port [0-9]* (the page), TCP port" "$work/one"'
check "the server runs" 'systemctl is-active --quiet novra-server'
check "the server's API stays on the loopback" 'novra-server api | grep -q "^127.0.0.1:"'
check "the server made no user of its own" '! novra-server user list | grep -q "^user1 "'
check "signed in" '[ "$(signin "$password")" = 200 ]'
curl -sk -b "$work/cookies" "$page/api/servers" > "$work/servers"
cat "$work/servers"; echo
check "the panel has the server, which answers" 'grep -q "\"host\":\"127.0.0.1:" "$work/servers" && ! grep -q "\"error\"" "$work/servers"'
id=$(sed -n 's/.*"id":"\([0-9a-f]*\)".*/\1/p' "$work/servers" | head -n 1)
code=$(curl -sk -o "$work/customer" -w '%{http_code}' -b "$work/cookies" -H 'Content-Type: application/json' -H 'X-Novra-Panel: 1' \
	--data '{"name":"ali","quota":"10GB","days":30}' "$page/api/customers")
cat "$work/customer"; echo
check "a customer is added on it" '[ "$code" = 201 ] && grep -q "\"link\":\"novra://" "$work/customer"'
code=$(curl -sk -o "$work/check" -w '%{http_code}' -b "$work/cookies" -X POST -H 'X-Novra-Panel: 1' "$page/api/servers/$id/check")
cat "$work/check"; echo
check "its ways are tried from the panel" '[ "$code" = 200 ] && grep -q "\"kind\":\"tls\"" "$work/check"'
curl -sk -b "$work/cookies" "$page/api/updates" > "$work/updates"
cat "$work/updates"; echo
check "the updates say the panel and the server can be brought up to date" 'grep -q "\"panel\":{[^}]*\"can\":true" "$work/updates" && grep -q "\"servers\":\[{[^]]*\"can\":true" "$work/updates"'
sh "$work/server-install.sh" -uninstall -purge > /dev/null

echo "— removed"
sh install.sh -uninstall -purge
check "nothing is left" '[ ! -e /etc/novra-panel ] && [ ! -e /usr/local/bin/novra-panel ] && ! id novra-panel > /dev/null 2>&1'
