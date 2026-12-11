#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Installs NovraPanel as a service on a Linux machine that runs systemd,
# with its configuration and the one who signs in, and prints where the
# page is and the password.
#
#   curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
#
# At a terminal it asks, as 3x-ui does: the port, the page's secret path,
# the name and password of the one who signs in, and the certificate (the
# panel's own, or Let's Encrypt's for a domain or this machine's address).
# Afterwards, novra-panel alone opens a menu that changes them.
#
# Run again, it brings the program to the newest release and keeps the
# configuration, the password and the servers. `sh install.sh -help` says
# the rest.
#
# It changes nothing but its own: the program in /usr/local/bin, its files
# in /etc/novra-panel, a system user to run as, and one systemd unit. It
# opens no port in any firewall.
set -euf
LC_ALL=C
export LC_ALL

REPO=https://github.com/iprodev/NovraPanel
BIN=/usr/local/bin/novra-panel
DIR=/etc/novra-panel
CONFIG=$DIR/config.json
UNIT=/etc/systemd/system/novra-panel.service
SERVICE=novra-panel
RUNAS=novra-panel

usage() {
	cat << EOF
usage: install.sh [-listen ADDR] [-name NAME] [-add LINE] [options]
       install.sh -uninstall [-purge]

Installs NovraPanel as a systemd service, or brings an installed one to
the newest release. The first time it writes the configuration,
$CONFIG, with the page over HTTPS on port 7443 (or another
that is free) under a secret path, and a certificate of its own, and
prints where the page is and the password of the one who signs in. At a
terminal, with none of the options that shape it, it asks for them. Run
again, it keeps the configuration, the password and the servers.
Afterwards: novra-panel, alone, opens a menu.

  -listen ADDR      where the page answers (:7443, or a free port)
  -path PATH        the page's secret path (one at random if not given;
                    / for none)
  -admin NAME       the one who signs in (admin)
  -le NAME|IP       a certificate from Let's Encrypt for the page, for a
                    domain that points here or this machine's address
                    (short-lived); proven on TCP port 80, or through a
                    website's files with -webroot; renewed by the panel
  -webroot DIR      with -le, where port 80 has a website: its directory
  -yes              ask nothing, at a terminal too
  -name NAME        a name the page is reached by, for its certificate
                    (this machine's address if not given); may be given more
                    than once
  -add LINE         add a server, by the line \`novra-server panel\` printed
                    on it (in quotes)
  -version vX.Y.Z   the release to install (the latest if not given)
  -from URL         where the release's files are, if not on GitHub
  -binary FILE      install this file instead of fetching a release

  -uninstall        remove the service and the program; the configuration
                    and the servers stay
  -purge            with -uninstall: remove those and the user as well

$REPO
EOF
}

say() { printf '%s\n' "$*"; }

fail() {
	printf 'install: %s\n' "$*" >&2
	exit 1
}

# What goes onto a command line is kept to plain words.
plain() {
	case "$2" in
	*[!]A-Za-z0-9_.,:/[-]*) fail "$1 may hold only letters, digits and _ . , : / [ ] -, and this does not: $2" ;;
	esac
}

fetch() {
	if command -v curl > /dev/null 2>&1; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif command -v wget > /dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		fail "curl or wget is needed to fetch the program"
	fi
}

uninstall() {
	systemctl disable --now "$SERVICE" > /dev/null 2>&1 || true
	rm -f "$UNIT" "$BIN" "$BIN.new"
	systemctl daemon-reload
	systemctl reset-failed "$SERVICE" > /dev/null 2>&1 || true
	if [ -z "$1" ]; then
		say "NovraPanel is removed. Its configuration and servers are still in $DIR; -uninstall -purge removes them too."
		return
	fi
	rm -rf "$DIR"
	if [ "$(getent passwd "$RUNAS" | cut -d: -f6)" = /nonexistent ]; then
		userdel "$RUNAS" > /dev/null 2>&1 || true
	fi
	say "NovraPanel is removed, with its configuration, its servers and its user."
}

# listening PORT is what listens on a TCP port here, but the panel.
listening() {
	ss -H -ltnp "sport = :$1" 2> /dev/null | grep -v '"novra-panel"' || true
}

# ask QUESTION DEFAULT reads an answer from the terminal into $answer.
ask() {
	if [ -n "$2" ]; then
		printf '%s [%s]: ' "$1" "$2" > /dev/tty
	else
		printf '%s: ' "$1" > /dev/tty
	fi
	answer=
	IFS= read -r answer < /dev/tty || answer=
	[ -n "$answer" ] || answer=$2
}

main() {
	listen=
	path=
	admin=
	le=
	webroot=
	yes=
	names=
	add=
	version=
	from=
	binary=
	removing=
	purging=

	while [ $# -gt 0 ]; do
		case "$1" in
		-listen | -name | -add | -version | -from | -binary | -path | -admin | -le | -webroot)
			[ $# -ge 2 ] || fail "$1 needs a value"
			case "$1" in
			-listen) listen=$2 ;;
			-name)
				plain "a name" "$2"
				names="$names -name $2"
				;;
			-add) add=$2 ;;
			-version) version=$2 ;;
			-from) from=${2%/} ;;
			-binary) binary=$2 ;;
			-path) path=$2 ;;
			-admin) admin=$2 ;;
			-le) le=$2 ;;
			-webroot) webroot=$2 ;;
			esac
			shift 2
			;;
		-uninstall)
			removing=yes
			shift
			;;
		-yes)
			yes=yes
			shift
			;;
		-purge)
			purging=yes
			shift
			;;
		-h | -help | --help)
			usage
			exit 0
			;;
		*) fail "there is no option $1 (-help lists them)" ;;
		esac
	done
	# At a terminal, the first time, with nothing said: asked.
	password=
	if [ -z "$removing$yes$listen$path$admin$le$names$binary" ] && [ ! -e "$CONFIG" ] && [ -t 1 ] && [ "$(id -u)" = 0 ] &&
		(: < /dev/tty) 2> /dev/null; then
		address=$(ip -4 route get 1.1.1.1 2> /dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n 1)
		say "Installing NovraPanel. A few questions; Enter takes what is in brackets."
		say
		free=7443
		[ -z "$(listening 7443)" ] || free=$(($(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 40000 + 20000))
		ask "The page's port" "$free"
		listen=:$answer
		ask "Its secret path (none: one at random; / for none)" ""
		path=$answer
		ask "The name who signs in" admin
		admin=$answer
		ask "The password (none: one at random, 10 letters at least)" ""
		password=$answer
		ask "Its certificate: 1. the panel's own (the browser warns once)  2. Let's Encrypt for a domain  3. Let's Encrypt for ${address:-this machine}" 1
		case "$answer" in
		2)
			ask "The domain, pointing to this machine" ""
			le=$answer
			;;
		3) le=$address ;;
		esac
		if [ -n "$le" ] && [ -n "$(listening 80)" ]; then
			ask "Port 80 has a website here; its directory, for Let's Encrypt's check" /var/www/html
			webroot=$answer
		fi
		say
	fi
	plain "the address to listen on" "$listen"
	plain "the version" "$version"
	plain "the path" "$path"
	plain "the name" "$admin"
	plain "the name for Let's Encrypt" "$le"
	plain "the website's directory" "$webroot"
	case "$password" in
	*[!A-Za-z0-9_.,:@%+=-]*) fail "the password may hold only letters, digits and _ . , : @ % + = -" ;;
	esac
	[ -z "$password" ] || [ "${#password}" -ge 10 ] || fail "the password has 10 letters at least"
	[ -n "$le" ] || [ -z "$webroot" ] || fail "-webroot goes with -le"
	case "$add" in
	'' | novra-api://*) ;;
	*) fail "-add takes the line novra-server panel printed, which starts with novra-api://" ;;
	esac
	case "$add" in
	*[!]A-Za-z0-9_.,:/?=\&%[-]*) fail "the line given to -add has something that is not in such a line" ;;
	esac
	[ -z "$removing" ] || [ -z "$listen$names$add" ] || fail "-uninstall takes no other options but -purge"
	[ -n "$removing" ] || [ -z "$purging" ] || fail "-purge goes with -uninstall"

	[ "$(uname -s)" = Linux ] || fail "this installs on Linux; elsewhere, take the program from $REPO/releases and run it yourself"
	[ "$(id -u)" = 0 ] || fail "run it as root (sudo)"
	if ! command -v systemctl > /dev/null 2>&1 || ! [ -d /run/systemd/system ]; then
		fail "this machine does not run systemd; take the program from $REPO/releases and start it the way this system starts its services"
	fi

	if [ -n "$removing" ]; then
		uninstall "$purging"
		return
	fi

	work=$(mktemp -d)
	trap 'rm -rf "$work" "$BIN.new"' EXIT

	if [ -n "$binary" ]; then
		[ -f "$binary" ] || fail "there is no file $binary"
		cp "$binary" "$work/novra-panel"
	else
		case "$(uname -m)" in
		x86_64 | amd64) arch=amd64 ;;
		aarch64 | arm64) arch=arm64 ;;
		armv6l | armv7l | armv8l | arm) arch=arm ;;
		*) fail "no release is built for this kind of processor ($(uname -m)); build the program from $REPO and give it with -binary" ;;
		esac
		if [ -z "$from" ]; then
			if [ -n "$version" ]; then from=$REPO/releases/download/$version; else from=$REPO/releases/latest/download; fi
		fi
		file=novra-panel-linux-$arch
		say "Fetching $from/$file"
		fetch "$from/$file" "$work/novra-panel" || fail "the program could not be fetched from $from"
		fetch "$from/sha256sums.txt" "$work/sha256sums.txt" || fail "the checksums of the release could not be fetched from $from"
		want=$(sed -n "s/^\([0-9a-f]\{64\}\) [ *]$file\$/\1/p" "$work/sha256sums.txt" | head -n 1)
		got=$(sha256sum "$work/novra-panel" | cut -d' ' -f1)
		[ -n "$want" ] || fail "the checksums of the release do not name $file"
		[ "$want" = "$got" ] || fail "what was fetched is not what the checksums of the release name: $got, not $want"
	fi
	install -m 0755 "$work/novra-panel" "$BIN.new"
	is=$("$BIN.new" version) || fail "the program does not run on this machine"

	if ! id "$RUNAS" > /dev/null 2>&1; then
		useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin "$RUNAS"
	fi
	install -d -m 0700 -o "$RUNAS" -g "$RUNAS" "$DIR"

	made=
	if [ ! -e "$CONFIG" ]; then
		# The page's port: 7443 unless something else has it, and then
		# one that is free.
		if [ -z "$listen" ]; then
			listen=:7443
			if [ -n "$(listening 7443)" ]; then
				tries=0
				while [ $tries -lt 100 ]; do
					p=$(($(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 40000 + 20000))
					if [ -z "$(listening "$p")" ]; then
						listen=:$p
						say "TCP port 7443 is taken here: the page answers on port $p instead."
						break
					fi
					tries=$((tries + 1))
				done
			fi
		else
			for at in $(listening "${listen##*:}" | awk '{ print $4 }'); do
				fail "something already answers on port ${listen##*:} here, at $at; give another with -listen"
			done
		fi
		set -- init -config "$CONFIG" -listen "$listen" -path "${path:-random}"
		[ -z "$admin" ] || set -- "$@" -admin "$admin"
		[ -z "$password" ] || set -- "$@" -password "$password"
		# shellcheck disable=SC2086 # the names are several arguments
		"$BIN.new" "$@" $names > "$work/init" 2> "$work/init-errors" || {
			cat "$work/init-errors" >&2
			fail "the configuration could not be written (what novra-panel said is above)"
		}
		made=yes
	elif [ -n "$listen$names$path$admin" ]; then
		say "The configuration $CONFIG is kept; -listen, -path, -admin and -name are used the first time only (novra-panel set changes them)."
	fi
	# A certificate from Let's Encrypt for the page, proven on port 80.
	if [ -n "$le" ]; then
		set -- cert get "$le" -config "$CONFIG"
		if [ -n "$webroot" ]; then
			[ -d "$webroot" ] || fail "there is no directory $webroot"
			set -- "$@" -challenge webroot -webroot "$webroot"
		else
			for at in $(listening 80 | awk '{ print $4 }'); do
				fail "Let's Encrypt checks this machine on port 80, which something has here, at $at; give the directory of the website there with -webroot DIR"
			done
			set -- "$@" -challenge http
		fi
		say "Asking Let's Encrypt for a certificate for $le (TCP port 80 must be open to the world)..."
		"$BIN.new" "$@" > "$work/cert" 2> "$work/cert-errors" || {
			cat "$work/cert-errors" >&2
			fail "Let's Encrypt gave no certificate for $le (what it said is above); the panel is installed with its own"
		}
	fi
	if [ -n "$add" ]; then
		"$BIN.new" add "$add" -config "$CONFIG" > "$work/add" 2>&1 || {
			cat "$work/add" >&2
			fail "the server could not be added (what novra-panel said is above); the panel is not installed"
		}
	fi
	chown -R "$RUNAS:$RUNAS" "$DIR"

	was=
	if [ -e "$BIN" ] && [ -e "$UNIT" ] && systemctl is-active --quiet "$SERVICE"; then
		was=$("$BIN" version 2> /dev/null || echo "another novra-panel")
		cp -p "$BIN" "$work/was-program"
	fi
	mv -f "$BIN.new" "$BIN"
	cat > "$UNIT" << EOF
[Unit]
Description=NovraPanel
Documentation=$REPO
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
ExecStart=$BIN run -config $CONFIG
User=$RUNAS
Group=$RUNAS
Restart=always
RestartSec=2

# It may take a port below 1024 (443), and nothing else that needs root.
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true

# It writes its own directory (a new password, the servers added), and
# nothing else of the machine.
ProtectSystem=strict
ReadWritePaths=$DIR
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=true
RestrictRealtime=true
LockPersonality=true
MemoryDenyWriteExecute=true
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
EOF
	systemctl daemon-reload
	systemctl enable "$SERVICE" > /dev/null 2>&1 || fail "the service could not be made to start with the machine"
	systemctl reset-failed "$SERVICE" > /dev/null 2>&1 || true
	systemctl restart "$SERVICE" || true
	sleep 2
	again=$(systemctl show -p NRestarts "$SERVICE" 2> /dev/null | sed 's/.*=//')
	if ! systemctl is-active --quiet "$SERVICE" || [ "${again:-0}" != 0 ]; then
		journalctl -u "$SERVICE" -n 20 --no-pager >&2 || true
		if [ -n "$was" ]; then
			install -m 0755 "$work/was-program" "$BIN.new"
			mv -f "$BIN.new" "$BIN"
			systemctl reset-failed "$SERVICE" > /dev/null 2>&1 || true
			systemctl restart "$SERVICE" || true
			fail "the new novra-panel did not stay up (what it said is above); the one that ran before is back"
		fi
		systemctl disable --now "$SERVICE" > /dev/null 2>&1 || true
		fail "novra-panel did not stay up; what it said is above"
	fi

	port=$(sed -n 's/^ *"listen": "[^"]*:\([0-9]*\)".*/\1/p' "$CONFIG" | head -n 1)
	say
	say "$is"
	[ -z "$was" ] || say "It takes the place of: $was"
	say "It runs as the service $SERVICE, from $CONFIG."
	[ ! -s "$work/add" ] || sed 's/^/It /' "$work/add"
	say
	if [ -n "$made" ]; then
		say "Open the page, and sign in:"
		say
		sed -n 's/^\(address\|name\|password\):/  &/p' "$work/init"
		say
		if [ -s "$work/cert" ]; then
			say "The page has a certificate from Let's Encrypt for $le; the panel renews it:"
			sed -n 's/^\(address\):/  &/p' "$work/cert"
			say
		elif grep -q 'fingerprint' "$work/init"; then
			say "The page's certificate is the panel's own, so the browser warns the"
			say "first time; go on past the warning. What the browser shows of the"
			say "certificate is to be this SHA-256 fingerprint:"
			sed -n '$p' "$work/init"
			say
		fi
		say "Keep the address and the password: \`novra-panel\` shows them and changes"
		say "them, and \`novra-panel password\` makes a new one if it is lost."
	else
		say "The page is where it was, with the password it had; \`novra-panel password\`"
		say "makes a new one."
	fi
	say
	say "Open TCP port ${port:-7443} to this machine, in its firewall and at the provider."
	if command -v ufw > /dev/null 2>&1 && ufw status 2> /dev/null | grep -q '^Status: active'; then
		say "  ufw allow ${port:-7443}/tcp"
	elif systemctl is-active --quiet firewalld 2> /dev/null; then
		say "  firewall-cmd --permanent --add-port=${port:-7443}/tcp && firewall-cmd --reload"
	fi
	say
	say "The menu (port, path, password, certificate):  novra-panel"
	say
	say "To add a Novra server: on it, run"
	say "  sudo novra-server panel -listen 8090"
	say "  sudo systemctl restart novra-server"
	say "and paste the line it prints in the page (Add a server)."
}

main "$@"
