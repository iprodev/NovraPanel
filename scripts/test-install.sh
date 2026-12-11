#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# The installer, run for real on a machine that is there to try it (CI):
# the panel is installed, signed in to, installed again, given a new
# password, and removed. Run as root, with the program built in bin/.
# What check is given is run with eval, after the variables it names are
# set: single quotes are meant.
# shellcheck disable=SC2016,SC2034
set -eu

[ "$(id -u)" = 0 ] || { echo "run it as root" >&2; exit 1; }
[ ! -e /etc/novra-panel ] || { echo "/etc/novra-panel is here already: not a machine to try this on" >&2; exit 1; }
work=$(mktemp -d)
trap 'sh install.sh -uninstall -purge > /dev/null 2>&1 || true; rm -rf "$work"' EXIT

check() {
	if ! eval "$2"; then
		echo "FAILED: $1" >&2
		journalctl -u novra-panel -n 30 --no-pager >&2 || true
		exit 1
	fi
	echo "ok: $1"
}

page=https://127.0.0.1:7443
signin() {
	curl -sk -o "$work/me" -w '%{http_code}' -c "$work/cookies" -H 'Content-Type: application/json' -H 'X-Novra-Panel: 1' \
		--data "{\"name\":\"admin\",\"password\":\"$1\"}" "$page/api/login"
}

echo "— a first installation"
sh install.sh -binary bin/novra-panel -name 127.0.0.1 > "$work/out"
cat "$work/out"
password=$(sed -n 's/^ *password: //p' "$work/out")
check "it printed a password" '[ -n "$password" ]'
check "the service runs" 'systemctl is-active --quiet novra-panel'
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

echo "— removed"
sh install.sh -uninstall -purge
check "nothing is left" '[ ! -e /etc/novra-panel ] && [ ! -e /usr/local/bin/novra-panel ] && ! id novra-panel > /dev/null 2>&1'
