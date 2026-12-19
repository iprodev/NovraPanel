#!/bin/sh
# SPDX-License-Identifier: LicenseRef-NovraPanel
#
# Installs NovraPanel as a service on a Linux machine, under systemd or
# OpenRC (Alpine), with its configuration and the one who signs in, and
# prints where the page is and the password. As root:
#
#   bash <(curl -Ls https://raw.githubusercontent.com/iprodev/NovraPanel/main/install.sh)
#
# At a terminal it asks a few questions, each with an answer in brackets
# that Enter takes: this machine's address, the page's port, its
# certificate, a Novra server here too, Fail2ban. Piped into a shell, or
# with -yes, it asks nothing and takes those answers:
#
#   curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
#
# The page gets a port and a secret path at random, a name and a password
# at random, a certificate from Let's Encrypt for this machine's address
# where port 80 lets it check (else the panel's own), novra-server on this
# machine too, in the panel at once, and Fail2ban against wrong passwords.
# What it needs and the machine lacks (curl, iproute2, ...) it installs
# with the machine's own package manager. A release other than the latest:
# its version after the command (v0.8.0). Afterwards, novra-panel alone
# opens a menu, and novra-panel start, stop, log, update, ... do the rest.
#
# Run again, it brings the program to the newest release and keeps the
# configuration, the password and the servers. `sh install.sh -help` says
# the rest.
#
# It changes nothing but its own: the program in /usr/local/bin, its files
# in /etc/novra-panel, a system user to run as, its service, and, with
# Fail2ban, a jail of its own. It opens no port in any firewall.
set -euf
LC_ALL=C
export LC_ALL

REPO=https://github.com/iprodev/NovraPanel
RAW=https://raw.githubusercontent.com/iprodev/NovraPanel/main/install.sh
BIN=/usr/local/bin/novra-panel
DIR=/etc/novra-panel
CONFIG=$DIR/config.json
UNIT=/etc/systemd/system/novra-panel.service
RC=/etc/init.d/novra-panel
LOG=/var/log/novra-panel.log
UPDATER=/usr/local/lib/novra-panel/update
WATCHER=/usr/local/lib/novra-panel/update-watch
UPDATER_PATH=/etc/systemd/system/novra-panel-update.path
UPDATER_SERVICE=/etc/systemd/system/novra-panel-update.service
UPDATER_RC=/etc/init.d/novra-panel-update
JAIL=/etc/fail2ban/jail.d/novra-panel.local
FILTER=/etc/fail2ban/filter.d/novra-panel.conf
SSHD_JAIL=/etc/fail2ban/jail.d/novra-panel-sshd.local
SERVER_INSTALL=https://github.com/iprodev/NovraServer/releases/latest/download/install.sh
SERVICE=novra-panel
RUNAS=novra-panel

usage() {
	cat << EOF
usage: install.sh [vX.Y.Z] [options]
       install.sh -uninstall [-purge]

Installs NovraPanel as a service (systemd, or OpenRC on Alpine), or brings
an installed one to the newest release (or to vX.Y.Z). The first time it
writes the configuration, $CONFIG: the page over HTTPS on a
free port at random under a secret path, a name and a password at random,
a certificate from Let's Encrypt for this machine's address where it can
check (else the panel's own), novra-server on this machine too, and
Fail2ban; it prints where the page is, the name and the password. At a
terminal, with none of the options that shape it, it asks first, with an
answer that Enter takes. Run again, it keeps the configuration, the
password and the servers. Afterwards: novra-panel, alone, opens a menu.
As root:

  bash <(curl -Ls $RAW)

  -listen ADDR      where the page answers (:PORT; a free port at random
                    if not given)
  -path PATH        the page's secret path (one at random if not given;
                    / for none)
  -admin NAME       the one who signs in (a name at random if not given)
  -le NAME|IP       a certificate from Let's Encrypt for the page, for a
                    domain that points here or this machine's address
                    (short-lived); proven on TCP port 80, or through a
                    website's files with -webroot; renewed by the panel
  -webroot DIR      with -le, where port 80 has a website: its directory
  -cert-file FILE   your own certificate for the page (PEM, with its chain)
  -cert-key FILE    with -cert-file, its key
  -own-cert         the panel's own certificate (the browser warns once),
                    without asking Let's Encrypt
  -name NAME        a name the page is reached by, for its certificate
                    (this machine's address if not given); may be given more
                    than once
  -add LINE         add a server, by the line \`novra-server panel\` printed
                    on it (in quotes)
  -version vX.Y.Z   the release to install (the latest if not given)
  -from URL         where the release's files are, if not on GitHub
  -binary FILE      install this file instead of fetching a release

  -no-server        no novra-server on this machine (the first time, it is
                    installed here too, and given to the panel)
  -no-fail2ban      no Fail2ban (the first time, it is installed and bans
                    an address after 5 wrong passwords, for an hour)
  -yes              ask nothing, at a terminal too
  -advanced         ask, where stdin is not a terminal

  -uninstall        remove the service and the program; the configuration
                    and the servers stay
  -purge            with -uninstall: remove those and the user as well

NOVRA_ADDRESS, if set, is this machine's address as the world reaches it
(found by itself if not).

$REPO
EOF
}

# paint sets the colours, where what is said goes to a terminal.
paint() {
	green='' yellow='' blue='' bold='' off=''
	if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != dumb ]; then
		esc=$(printf '\033')
		green="${esc}[32m" yellow="${esc}[33m" blue="${esc}[36m" bold="${esc}[1m" off="${esc}[0m"
	fi
}

say() { printf '%s\n' "$*"; }

fail() {
	printf 'install: %s\n' "$*" >&2
	exit 1
}

warn() { printf '%s%s%s\n' "${yellow:-}" "$*" "${off:-}"; }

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

# private says whether an IPv4 address is of a private network, which the
# world does not reach.
private() {
	case "$1" in
	10.* | 192.168.* | 172.1[6-9].* | 172.2[0-9].* | 172.3[01].* | 127.* | 169.254.* | \
		100.6[4-9].* | 100.[7-9][0-9].* | 100.1[01][0-9].* | 100.12[0-7].*) return 0 ;;
	esac
	return 1
}

# ipaddr says whether $1 is an IPv4 address.
ipaddr() {
	case "$1" in
	'' | *[!0-9.]* | .* | *. | *..*) return 1 ;;
	esac
	(
		IFS=.
		# shellcheck disable=SC2086 # split at the dots, on purpose
		set -- $1
		[ $# = 4 ] || exit 1
		for octet in "$@"; do
			[ "${#octet}" -le 3 ] && [ "$octet" -le 255 ] || exit 1
		done
	)
}

# find_address sets $address to where the world reaches this machine:
# NOVRA_ADDRESS if it is set; else the machine's own address on its way
# out, unless that is a private one (a cloud's network, behind its NAT);
# then what a service outside sees; else the machine's own after all.
find_address() {
	own=$(ip -4 route get 1.1.1.1 2> /dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n 1)
	address=${NOVRA_ADDRESS:-}
	if [ -n "$address" ]; then
		plain NOVRA_ADDRESS "$address"
		return
	fi
	if [ -n "$own" ] && ! private "$own"; then
		address=$own
		return
	fi
	for url in https://api4.ipify.org https://ipv4.icanhazip.com https://v4.ident.me https://ipv4.myexternalip.com/raw; do
		seen=$( (curl -4 -fsS --max-time 4 "$url" || wget -qO- -T 4 "$url") 2> /dev/null | tr -d ' \r\n') || seen=
		if ipaddr "$seen"; then
			address=$seen
			return
		fi
	done
	address=$own
}

# manager sets $init to the service manager this machine runs.
manager() {
	if command -v systemctl > /dev/null 2>&1 && [ -d /run/systemd/system ]; then
		init=systemd
	elif command -v openrc-run > /dev/null 2>&1 && command -v rc-service > /dev/null 2>&1; then
		init=openrc
	else
		fail "this machine runs neither systemd nor OpenRC; take the program from $REPO/releases and start it the way this system starts its services"
	fi
}

# prerequisites installs what this installer and the program need and the
# machine lacks, with the machine's own package manager: ss and ip, curl,
# the authorities' certificates, useradd; and Fail2ban where $1 asks for
# it, which is never a reason to stop.
prerequisites() {
	wanted=
	if ! command -v ss > /dev/null 2>&1 || ! command -v ip > /dev/null 2>&1; then wanted="$wanted iproute"; fi
	if ! command -v curl > /dev/null 2>&1 && ! command -v wget > /dev/null 2>&1; then wanted="$wanted curl"; fi
	cas=
	for f in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/ca-bundle.pem /etc/ssl/cert.pem; do
		[ ! -s "$f" ] || cas=yes
	done
	[ -n "$cas" ] || wanted="$wanted cas"
	command -v useradd > /dev/null 2>&1 || wanted="$wanted useradd"
	jailer=
	if [ "${1:-}" = fail2ban ] && ! command -v fail2ban-client > /dev/null 2>&1; then jailer=yes; fi
	[ -n "$wanted$jailer" ] || return 0

	if command -v apt-get > /dev/null 2>&1; then
		pm=apt
	elif command -v dnf > /dev/null 2>&1; then
		pm=dnf
	elif command -v yum > /dev/null 2>&1; then
		pm=yum
	elif command -v pacman > /dev/null 2>&1; then
		pm=pacman
	elif command -v zypper > /dev/null 2>&1; then
		pm=zypper
	elif command -v apk > /dev/null 2>&1; then
		pm=apk
	else
		[ -z "$wanted" ] || fail "this machine lacks$wanted, and no package manager known here (apt, dnf, yum, pacman, zypper, apk) can install it"
		warn "Fail2ban is not here, and no package manager known here can install it: the panel's own wait after wrong passwords is all there is."
		return 0
	fi
	packages=
	for want in $wanted; do
		case "$pm:$want" in
		dnf:iproute | yum:iproute) packages="$packages iproute" ;;
		*:iproute) packages="$packages iproute2" ;;
		*:curl) packages="$packages curl" ;;
		*:cas) packages="$packages ca-certificates" ;;
		apt:useradd) packages="$packages passwd" ;;
		dnf:useradd | yum:useradd) packages="$packages shadow-utils" ;;
		*:useradd) packages="$packages shadow" ;;
		esac
	done
	if [ -n "$packages" ]; then
		say "Installing what is needed and not here:$packages"
		# shellcheck disable=SC2086 # the packages are several arguments
		packages_install $packages || {
			tail -n 5 "$work/packages" >&2
			fail "these could not be installed:$packages; install them, and run this again"
		}
	fi
	if [ -n "$jailer" ]; then
		case "$pm" in
		apt) jail_packages="fail2ban python3-systemd" ;;
		dnf | yum)
			jail_packages="fail2ban-server python3-systemd"
			grep -qi fedora /etc/os-release 2> /dev/null || packages_install epel-release || true
			if [ "$init" = systemd ] && systemctl is-active --quiet firewalld 2> /dev/null; then
				jail_packages="$jail_packages fail2ban-firewalld"
			else
				jail_packages="$jail_packages iptables-nft"
			fi
			;;
		pacman) jail_packages="fail2ban python-systemd" ;;
		zypper) jail_packages="fail2ban python3-systemd" ;;
		apk) jail_packages="fail2ban iptables" ;;
		esac
		say "Installing Fail2ban..."
		# shellcheck disable=SC2086 # the packages are several arguments
		packages_install $jail_packages || warn "Fail2ban could not be installed: the panel's own wait after wrong passwords is all there is."
	fi
}

# packages_install installs packages with the package manager found, what
# it says kept in $work/packages.
packages_install() {
	case "$pm" in
	apt)
		[ -n "${apt_updated:-}" ] || { DEBIAN_FRONTEND=noninteractive apt-get update -q > "$work/packages" 2>&1 && apt_updated=yes; } || return 1
		DEBIAN_FRONTEND=noninteractive apt-get install -y -q "$@" >> "$work/packages" 2>&1
		;;
	dnf) dnf install -y -q "$@" > "$work/packages" 2>&1 ;;
	yum) yum install -y -q "$@" > "$work/packages" 2>&1 ;;
	pacman) pacman -Sy --noconfirm --needed "$@" > "$work/packages" 2>&1 ;;
	zypper) zypper --non-interactive -q install "$@" > "$work/packages" 2>&1 ;;
	apk) apk add --no-cache -q "$@" > "$work/packages" 2>&1 ;;
	esac
}

# The service, under systemd or OpenRC.
svc_restart() {
	if [ "$init" = systemd ]; then
		systemctl reset-failed "$SERVICE" > /dev/null 2>&1 || true
		systemctl restart "$SERVICE" || true
	else
		rc-service "$SERVICE" restart > /dev/null 2>&1 || true
	fi
}

svc_enable() {
	if [ "$init" = systemd ]; then
		systemctl daemon-reload
		systemctl enable "$SERVICE" > /dev/null 2>&1
	else
		rc-update add "$SERVICE" default > /dev/null 2>&1
	fi
}

svc_running() {
	if [ "$init" = systemd ]; then
		systemctl is-active --quiet "$SERVICE" 2> /dev/null
	else
		rc-service "$SERVICE" status > /dev/null 2>&1
	fi
}

# svc_steady says whether the service runs, a moment after it was started,
# and was not started again in the while.
svc_steady() {
	if [ "$init" = systemd ]; then
		sleep 2
		restarts=$(systemctl show -p NRestarts "$SERVICE" 2> /dev/null | sed 's/.*=//')
		systemctl is-active --quiet "$SERVICE" && [ "${restarts:-0}" = 0 ]
	else
		sleep 1
		pid_one=$(pgrep -f "^$BIN run" | head -n 1) || pid_one=
		sleep 2
		pid_two=$(pgrep -f "^$BIN run" | head -n 1) || pid_two=
		[ -n "$pid_one" ] && [ "$pid_one" = "$pid_two" ] && rc-service "$SERVICE" status > /dev/null 2>&1
	fi
}

svc_log() {
	if [ "$init" = systemd ]; then
		journalctl -u "$SERVICE" -n 20 --no-pager >&2 || true
	else
		tail -n 20 "$LOG" >&2 2> /dev/null || true
	fi
}

svc_off() {
	if [ "$init" = systemd ]; then
		systemctl disable --now "$SERVICE" > /dev/null 2>&1 || true
	else
		rc-service "$SERVICE" stop > /dev/null 2>&1 || true
		rc-update del "$SERVICE" default > /dev/null 2>&1 || true
	fi
}

uninstall() {
	if [ "$init" = systemd ]; then
		systemctl disable --now "$SERVICE" "$SERVICE-update.path" > /dev/null 2>&1 || true
	else
		for s in "$SERVICE" "$SERVICE-update"; do
			rc-service "$s" stop > /dev/null 2>&1 || true
			rc-update del "$s" default > /dev/null 2>&1 || true
		done
	fi
	rm -f "$UNIT" "$RC" "$BIN" "$BIN.new" "$UPDATER" "$WATCHER" "$UPDATER_PATH" "$UPDATER_SERVICE" "$UPDATER_RC" "$DIR/updater" "$DIR/update-request"
	if [ -e "$JAIL" ] || [ -e "$FILTER" ]; then
		rm -f "$JAIL" "$FILTER"
		fail2ban-client reload > /dev/null 2>&1 || true
	fi
	if [ "$init" = systemd ]; then
		systemctl daemon-reload
		systemctl reset-failed "$SERVICE" > /dev/null 2>&1 || true
	fi
	if [ -z "$1" ]; then
		say "NovraPanel is removed. Its configuration and servers are still in $DIR; -uninstall -purge removes them too."
		return
	fi
	rm -rf "$DIR" "$LOG"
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
		printf '%s%s%s [%s]: ' "$bold" "$1" "$off" "$2" > /dev/tty
	else
		printf '%s%s%s: ' "$bold" "$1" "$off" > /dev/tty
	fi
	answer=
	IFS= read -r answer < /dev/tty || answer=
	[ -n "$answer" ] || answer=$2
}

# agree QUESTION DEFAULT asks for yes or no; it is true for yes.
agree() {
	while :; do
		ask "$1 (y/n)" "$2"
		case "$answer" in
		y | Y | yes | Yes | YES) return 0 ;;
		n | N | no | No | NO) return 1 ;;
		esac
		say "y or n, please."
	done
}

# random_port sets $port to a free TCP port at random, from 10000 to 59999.
random_port() {
	tries=0
	while [ $tries -lt 200 ]; do
		port=$(($(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 50000 + 10000))
		if [ -z "$(listening "$port")" ]; then
			return
		fi
		tries=$((tries + 1))
	done
	fail "no free port was found on this machine"
}

# updater sets up what lets the page bring the panel up to date: the
# panel, which runs as its own user, writes "latest" into
# $DIR/update-request; a path unit (or, under OpenRC, a watcher) sees it
# and has root run this installer, and how it went is written beside the
# configuration for the page to read.
updater() {
	install -d -m 0755 "${UPDATER%/*}"
	cat > "$UPDATER.new" << 'EOF'
#!/bin/sh
# Brings NovraPanel to its newest release when its page asks, as root:
# written by its installer, run by novra-panel-update.
set -u
DIR=/etc/novra-panel
request=$DIR/update-request
[ -e "$request" ] || exit 0
rm -f "$request"
url=https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ok=
if { curl -fsSL "$url" -o "$work/install.sh" || wget -qO "$work/install.sh" "$url"; } > "$work/log" 2>&1; then
	sh "$work/install.sh" -yes < /dev/null > "$work/log" 2>&1 && ok=-ok
else
	echo "the installer could not be fetched from $url" >> "$work/log"
fi
now=$(/usr/local/bin/novra-panel version 2> /dev/null | cut -d' ' -f2)
# shellcheck disable=SC2086 # $ok is an option, or nothing
/usr/local/bin/novra-panel update-done -config "$DIR/config.json" $ok -version "${now:-}" -log "$work/log" 2> /dev/null || {
	if [ -n "$ok" ]; then went=true; else went=false; fi
	printf '{"at": "%s", "ok": %s, "version": "%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$went" "${now:-}" > "$DIR/update-result.json"
}
chown novra-panel:novra-panel "$DIR/update-result.json" 2> /dev/null || true
EOF
	chmod 0755 "$UPDATER.new"
	mv -f "$UPDATER.new" "$UPDATER"
	if [ "$init" = systemd ]; then
		cat > "$UPDATER_PATH" << EOF
[Unit]
Description=Bring NovraPanel up to date when its page asks

[Path]
PathExists=$DIR/update-request

[Install]
WantedBy=multi-user.target
EOF
		cat > "$UPDATER_SERVICE" << EOF
[Unit]
Description=Bring NovraPanel up to date
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=$UPDATER
TimeoutStartSec=15min
EOF
	else
		cat > "$WATCHER.new" << EOF
#!/bin/sh
# Waits for NovraPanel's page to ask for an update: written by its
# installer, run by the service novra-panel-update.
while :; do
	[ ! -e $DIR/update-request ] || $UPDATER
	sleep 5
done
EOF
		chmod 0755 "$WATCHER.new"
		mv -f "$WATCHER.new" "$WATCHER"
		cat > "$UPDATER_RC" << EOF
#!/sbin/openrc-run
# Brings NovraPanel up to date when its page asks: written by its installer.
name="novra-panel-update"
description="Bring NovraPanel up to date when its page asks"
command="$WATCHER"
supervisor="supervise-daemon"

depend() {
	need net
}
EOF
		chmod 0755 "$UPDATER_RC"
	fi
	: > "$DIR/updater"
	chown "$RUNAS:$RUNAS" "$DIR/updater"
}

# units writes the panel's service, for systemd or OpenRC.
units() {
	if [ "$init" = systemd ]; then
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
	else
		cat > "$RC" << EOF
#!/sbin/openrc-run
# NovraPanel: written by its installer.
name="NovraPanel"
description="NovraPanel"
command="$BIN"
command_args="run -config $CONFIG"
command_user="$RUNAS:$RUNAS"
supervisor="supervise-daemon"
respawn_delay=2
respawn_max=0
capabilities="^cap_net_bind_service"
output_log="$LOG"
error_log="$LOG"

depend() {
	need net
	after firewall
}

start_pre() {
	checkpath -f -o $RUNAS:$RUNAS -m 0640 "$LOG"
}
EOF
		chmod 0755 "$RC"
	fi
}

# jail sets Fail2ban up for the page: an address that gives 5 wrong
# passwords in 10 minutes is banned from the page's port for an hour.
jail() {
	command -v fail2ban-client > /dev/null 2>&1 || return 1
	install -d -m 0755 "${JAIL%/*}" "${FILTER%/*}"
	cat > "$FILTER" << 'EOF'
# NovraPanel's wrong passwords: written by its installer.
[Definition]
failregex = msg="a wrong name or password" from=<HOST>\s*$
ignoreregex =
journalmatch = _SYSTEMD_UNIT=novra-panel.service
EOF
	if [ "$init" = systemd ]; then
		backend="backend  = systemd"
	else
		backend="backend  = auto
logpath  = $LOG"
	fi
	cat > "$JAIL" << EOF
# NovraPanel's page: written by its installer. novra-panel set -port
# changes the port here too.
[novra-panel]
enabled  = true
filter   = novra-panel
$backend
port     = $1
maxretry = 5
findtime = 10m
bantime  = 1h
EOF
	if [ "$init" = systemd ]; then
		systemctl enable fail2ban > /dev/null 2>&1 || true
		systemctl restart fail2ban > /dev/null 2>&1 || true
		jailing && return 0
		# Debian 12, and others that keep no /var/log/auth.log, have
		# Fail2ban's sshd jail read that file, and Fail2ban does not start
		# without it: that jail is to read the journal.
		if [ ! -e /var/log/auth.log ] && [ ! -e "$SSHD_JAIL" ] &&
			journalctl -u fail2ban -n 20 --no-pager 2> /dev/null | grep -q 'any log file for sshd jail'; then
			cat > "$SSHD_JAIL" << 'EOF'
# Written by NovraPanel's installer: this machine keeps no /var/log/auth.log,
# which Fail2ban's sshd jail reads by default, and Fail2ban does not start
# without it. The jail reads the journal instead. It stays when NovraPanel
# is removed, for Fail2ban to go on starting.
[sshd]
backend = systemd
EOF
			systemctl restart fail2ban > /dev/null 2>&1 || true
			jailing && return 0
		fi
		return 1
	fi
	[ -e "$LOG" ] || install -m 0640 -o "$RUNAS" -g "$RUNAS" /dev/null "$LOG"
	rc-update add fail2ban default > /dev/null 2>&1 || true
	rc-service fail2ban restart > /dev/null 2>&1 || return 1
	jailing
}

# jailing waits for the panel's jail to run, for up to 10 seconds.
jailing() {
	tries=0
	while [ $tries -lt 10 ]; do
		fail2ban-client status "$SERVICE" > /dev/null 2>&1 && return 0
		sleep 1
		tries=$((tries + 1))
	done
	return 1
}

# line prints a line of the box: a label and what it is.
line() {
	printf '  %s%-13s%s %s\n' "$bold" "$1" "$off" "$2"
}

rule() {
	say "$green═══════════════════════════════════════════════════════$off"
}

# commands prints what novra-panel does, afterwards.
commands() {
	say "$blue┌───────────────────────────────────────────────────────────┐$off"
	for c in \
		"novra-panel|the menu" \
		"novra-panel start|start it" \
		"novra-panel stop|stop it" \
		"novra-panel restart|start it again" \
		"novra-panel status|how it is" \
		"novra-panel enable|start it with the machine" \
		"novra-panel disable|do not start it with the machine" \
		"novra-panel log|what it wrote last (-f: and next)" \
		"novra-panel info|where the page is, who signs in" \
		"novra-panel password|a new password" \
		"novra-panel update|the latest release" \
		"novra-panel uninstall|remove it"; do
		printf '%s│%s  %-22s %-34s%s│%s\n' "$blue" "$off" "${c%%|*}" "${c#*|}" "$blue" "$off"
	done
	say "$blue└───────────────────────────────────────────────────────────┘$off"
}

main() {
	paint
	advanced=
	noserver=
	nojail=
	listen=
	path=
	admin=
	le=
	webroot=
	certfile=
	certkey=
	owncert=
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
		-listen | -name | -add | -version | -from | -binary | -path | -admin | -le | -webroot | -cert-file | -cert-key)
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
			-cert-file) certfile=$2 ;;
			-cert-key) certkey=$2 ;;
			esac
			shift 2
			;;
		v[0-9]*)
			version=$1
			shift
			;;
		-uninstall)
			removing=yes
			shift
			;;
		-yes)
			yes=yes
			shift
			;;
		-advanced)
			advanced=yes
			shift
			;;
		-no-server)
			noserver=yes
			shift
			;;
		-no-fail2ban)
			nojail=yes
			shift
			;;
		-own-cert)
			owncert=yes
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
	plain "the address to listen on" "$listen"
	plain "the version" "$version"
	case "$version" in
	'' | v[0-9]*.[0-9]*.[0-9]*) ;;
	*) fail "a release is named like v0.8.0, not $version" ;;
	esac
	plain "the path" "$path"
	plain "the name" "$admin"
	plain "the name for Let's Encrypt" "$le"
	plain "the website's directory" "$webroot"
	plain "the certificate's file" "$certfile"
	plain "the key's file" "$certkey"
	[ -n "$le" ] || [ -z "$webroot" ] || fail "-webroot goes with -le"
	if [ -n "$certfile$certkey" ] && { [ -z "$certfile" ] || [ -z "$certkey" ]; }; then
		fail "-cert-file and -cert-key go together"
	fi
	[ -z "$le" ] || [ -z "$certfile$owncert" ] || fail "one certificate: -le, -cert-file or -own-cert"
	[ -z "$certfile" ] || [ -z "$owncert" ] || fail "one certificate: -le, -cert-file or -own-cert"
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
	[ "$(id -u)" = 0 ] || fail "run it as root: sudo -i, and then the same command again"
	manager

	if [ -n "$removing" ]; then
		uninstall "$purging"
		return
	fi

	work=$(mktemp -d)
	trap 'rm -rf "$work" "$BIN.new"' EXIT
	prerequisites

	# Where the world reaches this machine, the first time. At a terminal,
	# then, with nothing said that shapes it: a few questions, each with an
	# answer that Enter takes.
	address=
	[ -e "$CONFIG" ] || find_address
	asking=
	if [ -z "$yes" ] && [ ! -e "$CONFIG" ] && { [ -t 0 ] || [ -n "$advanced" ]; } &&
		[ -z "$listen$path$admin$le$certfile$owncert$names$add" ] && (: < /dev/tty) 2> /dev/null; then
		asking=yes
	fi
	if [ -n "$asking" ]; then
		say
		say "${green}Installing NovraPanel.$off A few questions; Enter takes what is in [brackets]."
		say
		while :; do
			ask "This machine's address, as the world reaches it" "$address"
			if ipaddr "$answer" || { [ -n "$answer" ] && plain "the address" "$answer"; }; then
				address=$answer
				break
			fi
			say "An IPv4 address (203.0.113.5) or the machine's domain name, please."
		done
		names=" -name $address"
		if agree "Choose the page's port yourself? (if not, one at random)" n; then
			while :; do
				ask "The page's port" ""
				case "$answer" in
				'' | *[!0-9]*) say "A number from 1 to 65535, please." ;;
				*)
					if [ "$answer" -lt 1 ] || [ "$answer" -gt 65535 ]; then
						say "A number from 1 to 65535, please."
					elif [ -n "$(listening "$answer")" ]; then
						say "Something already answers on port $answer here; another, please."
					else
						listen=:$answer
						break
					fi
					;;
				esac
			done
		fi
		say
		say "${bold}The page's certificate:$off"
		say "  1. Let's Encrypt, for a domain name (it must point to this machine)"
		say "  2. Let's Encrypt, for this machine's IP address (renewed every few days)"
		say "  3. Your own certificate files"
		say "  4. The panel's own (the browser warns once)"
		say "  ${blue}1 and 2 need TCP port 80 open to the world, for Let's Encrypt to check.$off"
		while :; do
			ask "Choose" 2
			case "$answer" in
			1)
				ask "The domain name, pointing to this machine" ""
				[ -n "$answer" ] || continue
				plain "the domain name" "$answer"
				le=$answer
				names="$names -name $answer"
				break
				;;
			2)
				if ! ipaddr "$address" || private "$address"; then
					say "Let's Encrypt cannot reach ${address:-this machine} by its address; another, please."
					continue
				fi
				le=$address
				break
				;;
			3)
				ask "The certificate's file, with its chain (PEM)" ""
				[ -f "$answer" ] || { say "There is no file ${answer:-by that name}."; continue; }
				certfile=$answer
				ask "Its key's file" ""
				[ -f "$answer" ] || { say "There is no file ${answer:-by that name}."; certfile=; continue; }
				certkey=$answer
				plain "the certificate's file" "$certfile"
				plain "the key's file" "$certkey"
				break
				;;
			4)
				owncert=yes
				break
				;;
			*) say "1, 2, 3 or 4, please." ;;
			esac
		done
		if [ -n "$le" ] && [ -n "$(listening 80)" ]; then
			ask "Port 80 has a website here; its directory, for Let's Encrypt's check" /var/www/html
			webroot=$answer
		fi
		say
		agree "Install novra-server on this machine too, managed by the panel?" y || noserver=yes
		agree "Ban addresses that give wrong passwords, with Fail2ban?" y || nojail=yes
		say
	fi
	[ -n "$names" ] || [ -z "$address" ] || names=" -name $address"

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
		nologin=$(command -v nologin 2> /dev/null) || nologin=/bin/false
		useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$nologin" "$RUNAS"
	fi
	install -d -m 0700 -o "$RUNAS" -g "$RUNAS" "$DIR"

	made=
	if [ ! -e "$CONFIG" ]; then
		# The page's port: one at random that is free, unless one is given.
		if [ -z "$listen" ]; then
			random_port
			listen=:$port
		else
			for at in $(listening "${listen##*:}" | awk '{ print $4 }'); do
				fail "something already answers on port ${listen##*:} here, at $at; give another with -listen"
			done
		fi
		if [ -z "$admin" ]; then
			admin=$(od -An -N5 -tx1 /dev/urandom | tr -d ' \n')
			admin=a$admin
		fi
		set -- init -config "$CONFIG" -listen "$listen" -path "${path:-random}" -admin "$admin"
		# shellcheck disable=SC2086 # the names are several arguments
		"$BIN.new" "$@" $names > "$work/init" 2> "$work/init-errors" || {
			cat "$work/init-errors" >&2
			fail "the configuration could not be written (what novra-panel said is above)"
		}
		made=yes
	elif [ -n "$listen$path$admin" ]; then
		say "The configuration $CONFIG is kept; -listen, -path, -admin and -name are used the first time only (novra-panel set changes them)."
	fi
	# Nothing said of the page's certificate, the first time: one from
	# Let's Encrypt for this machine's address, where port 80 is free and
	# the address is the world's, so that the browser does not warn; the
	# panel's own where Let's Encrypt cannot check.
	autole=
	if [ -n "$made" ] && [ -z "$asking$le$certfile$owncert$binary$from" ] && [ -n "$address" ] && [ -z "$(listening 80)" ] &&
		ipaddr "$address" && ! private "$address" && [ "$names" = " -name $address" ]; then
		autole=$address
	fi
	certsaid=
	if [ -n "$autole" ]; then
		say "Asking Let's Encrypt for a certificate for $autole, so that the browser does not warn"
		say "(it checks this machine on TCP port 80; up to a minute)..."
		if "$BIN.new" cert get "$autole" -config "$CONFIG" -challenge http > "$work/cert" 2> "$work/cert-errors"; then
			le=$autole
			certsaid="Let's Encrypt, for $autole (the panel renews it)"
		else
			rm -f "$work/cert"
			warn "Let's Encrypt could not check this machine on port 80 (open it at the provider for"
			warn "a certificate without a warning: novra-panel cert get $autole). The page has its own."
		fi
	fi
	# A certificate from Let's Encrypt for the page, proven on port 80.
	if [ -n "$le" ] && [ -z "$autole" ]; then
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
		if "$BIN.new" "$@" > "$work/cert" 2> "$work/cert-errors"; then
			certsaid="Let's Encrypt, for $le (the panel renews it)"
		elif [ -n "$asking" ]; then
			cat "$work/cert-errors" >&2
			rm -f "$work/cert"
			warn "Let's Encrypt gave no certificate for $le (what it said is above); the page has its own."
			warn "Try again later from the menu: novra-panel, then 5."
		else
			cat "$work/cert-errors" >&2
			fail "Let's Encrypt gave no certificate for $le (what it said is above); the panel is installed with its own"
		fi
	fi
	if [ -n "$certfile" ]; then
		"$BIN.new" cert files "$certfile" "$certkey" -config "$CONFIG" > "$work/cert" 2> "$work/cert-errors" || {
			cat "$work/cert-errors" >&2
			fail "the certificate files could not be used (what novra-panel said is above)"
		}
		certsaid="your own files (a copy: give them again when they are renewed)"
	fi
	if [ -n "$add" ]; then
		"$BIN.new" add "$add" -config "$CONFIG" > "$work/add" 2>&1 || {
			cat "$work/add" >&2
			fail "the server could not be added (what novra-panel said is above); the panel is not installed"
		}
	fi
	chown -R "$RUNAS:$RUNAS" "$DIR"

	was=
	if [ -e "$BIN" ] && { [ -e "$UNIT" ] || [ -e "$RC" ]; } && svc_running; then
		was=$("$BIN" version 2> /dev/null || echo "another novra-panel")
		cp -p "$BIN" "$work/was-program"
	fi
	mv -f "$BIN.new" "$BIN"
	units
	updater
	svc_enable || fail "the service could not be made to start with the machine"
	if [ "$init" = systemd ]; then
		systemctl enable --now "$SERVICE-update.path" > /dev/null 2>&1 ||
			warn "The watcher that lets the page bring the panel up to date could not be started."
	else
		rc-update add "$SERVICE-update" default > /dev/null 2>&1 || true
		# Not started again where it runs: it may be what runs this.
		rc-service "$SERVICE-update" status > /dev/null 2>&1 || rc-service "$SERVICE-update" start > /dev/null 2>&1 ||
			warn "The watcher that lets the page bring the panel up to date could not be started."
	fi
	svc_restart
	if ! svc_steady; then
		svc_log
		if [ -n "$was" ]; then
			install -m 0755 "$work/was-program" "$BIN.new"
			mv -f "$BIN.new" "$BIN"
			svc_restart
			fail "the new novra-panel did not stay up (what it said is above); the one that ran before is back"
		fi
		svc_off
		fail "novra-panel did not stay up; what it said is above"
	fi

	port=$(sed -n 's/^ *"listen": "[^"]*:\([0-9]*\)".*/\1/p' "$CONFIG" | head -n 1)

	# Fail2ban, the first time unless it is not wanted; on a later run, its
	# jail is kept up to date where there is one.
	jailed=
	if { [ -n "$made" ] && [ -z "$nojail" ]; } || [ -e "$JAIL" ]; then
		[ -e "$JAIL" ] || prerequisites fail2ban
		if jail "${port:-7443}"; then
			jailed=yes
		else
			warn "Fail2ban could not be set up: the panel's own wait after wrong passwords is all there is."
		fi
	fi

	# novra-server on this machine too, the first time, given to the panel.
	server=
	if [ -n "$made" ] && [ -z "$noserver$add" ]; then
		if [ -e /etc/novra-server/config.json ]; then
			server=there
		else
			say "Installing novra-server on this machine too..."
			if fetch "$SERVER_INSTALL" "$work/server-install.sh" &&
				sh "$work/server-install.sh" -panel-here -yes < /dev/null > "$work/server" 2> "$work/server-errors"; then
				server=installed
			else
				server=failed
			fi
		fi
	fi

	say
	say "$is"
	[ -z "$was" ] || say "It takes the place of: $was"
	say "It runs as the service $SERVICE ($init), from $CONFIG."
	[ ! -s "$work/add" ] || sed 's/^/It /' "$work/add"
	say
	if [ -n "$made" ]; then
		"$BIN" info -config "$CONFIG" > "$work/info" 2> /dev/null || true
		pageat=
		[ ! -s "$work/cert" ] || pageat=$(sed -n 's/^address: *//p' "$work/cert" | head -n 1)
		[ -n "$pageat" ] || pageat=$(sed -n 's/^address: *//p' "$work/init" | head -n 1)
		if [ -z "$certsaid" ]; then
			certsaid=$(sed -n 's/^certificate: *//p' "$work/info" | head -n 1)
		fi
		rule
		say "$green  NovraPanel is installed$off"
		rule
		line "Address:" "$pageat"
		line "Name:" "$(sed -n 's/^name: *//p' "$work/init" | head -n 1)"
		line "Password:" "$(sed -n 's/^password: *//p' "$work/init" | head -n 1)"
		line "Port:" "${port:-7443}"
		line "Secret path:" "$(printf '%s' "$pageat" | sed -n 's#^https*://[^/]*\(/.*\)$#\1#p')"
		[ -n "$certsaid" ] || certsaid="the panel's own"
		line "Certificate:" "$certsaid"
		if [ -n "$jailed" ]; then
			line "Fail2ban:" "on: 5 wrong passwords, banned for an hour"
		else
			line "Fail2ban:" "off"
		fi
		rule
		if grep -q 'fingerprint' "$work/init" && [ ! -s "$work/cert" ]; then
			say "The certificate is the panel's own, so the browser warns the first time; go on"
			say "past the warning. What the browser shows of it is to be this SHA-256 fingerprint:"
			sed -n '$p' "$work/init"
			say
		fi
		warn "Keep these: \`novra-panel info\` shows the address again, and \`novra-panel"
		warn "password\` makes a new password if it is lost."
	else
		say "The page is where it was, with the password it had; \`novra-panel password\`"
		say "makes a new one."
	fi
	say
	case "$server" in
	installed)
		say "novra-server is installed on this machine too, and is in the panel:"
		grep '^It answers' "$work/server" | sed 's/^/  /' || true
		say
		;;
	failed)
		warn "novra-server could not be installed on this machine (what it said is below);"
		warn "the panel is. Install it later with:"
		say "  curl -fsSL $SERVER_INSTALL | sudo sh -s -- -panel-here"
		sed 's/^/  /' "$work/server-errors" | tail -n 5
		say
		;;
	there)
		say "novra-server is on this machine already. To have the panel manage it:"
		say "  curl -fsSL $SERVER_INSTALL | sudo sh -s -- -panel-here"
		say
		;;
	esac
	ports="TCP port ${port:-7443} (the page)"
	if [ "$server" = installed ]; then
		more=$(sed -n 's/^1\. Open \(.*\) to this machine.*/\1/p' "$work/server" | head -n 1)
		[ -z "$more" ] || ports="$ports, $more"
	fi
	say "Open $ports to this machine: in its firewall if it has one, and at the provider."
	if command -v ufw > /dev/null 2>&1 && ufw status 2> /dev/null | grep -q '^Status: active'; then
		say "This machine's firewall is ufw:"
		say "  ufw allow ${port:-7443}/tcp"
		[ "$server" != installed ] || sed -n 's/^     \(ufw allow .*\)/  \1/p' "$work/server"
	elif [ "$init" = systemd ] && systemctl is-active --quiet firewalld 2> /dev/null; then
		say "This machine's firewall is firewalld:"
		say "  firewall-cmd --permanent --add-port=${port:-7443}/tcp"
		[ "$server" != installed ] || sed -n 's/^     \(firewall-cmd --permanent .*\)/  \1/p' "$work/server"
		say "  firewall-cmd --reload"
	fi
	say
	say "Then, in the page: Customers, Add customer; each has a page of their own with their"
	say "link. More servers: Servers, Add server, which gives one line to run on each."
	say
	commands
}

main "$@"
