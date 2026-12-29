# NovraPanel

[فارسی](README.fa.md)

A web page from which the users of several [Novra](https://github.com/iprodev/Novra)
servers are managed: whether each server answers, its figures, and its users,
who are added (their links and QR codes at once), given more days or
another quota, turned off and on, given new links, and removed; and each
server's routing, which sites go through a proxy (LightWarp's WARP pool, say),
which nowhere, and which directly; and each server's ways in, added, moved
to another port, turned off and on, put in the order the apps try them (dragged by their dots), and taken away, which the server takes at
once. In English, Persian, Chinese, Russian, Turkish, Arabic and Sorani
Kurdish, made for a phone first.

It reaches each server through the server's own management API, over HTTPS,
trusting the one certificate the server named; the page never sees a
server's token.

## Setting it up

On a Linux machine (Ubuntu, Debian, Fedora, Rocky, Arch, openSUSE, or Alpine),
as root, one line:

```sh
bash <(curl -Ls https://raw.githubusercontent.com/iprodev/NovraPanel/main/install.sh)
```

A release other than the latest: its version after it (`... v0.8.0`). Not
root yet: `sudo -i` first, then the line.

It asks a few questions, each with an answer in brackets that Enter takes:

- this machine's address, as the world reaches it (found by itself, also
  behind a cloud's NAT);
- whether to choose the page's port (if not, a free one at random);
- the page's certificate: 1. Let's Encrypt for a domain name, 2. Let's
  Encrypt for this machine's IP address (the default), 3. your own
  certificate files, 4. the panel's own (the browser warns once). 1 and 2
  need TCP port 80 open to the world;
- whether to install a Novra server on the same machine too, managed by the
  panel at once (yes), with its usual ways (TLS, XHTTP, SSH, QUIC);
- whether to ban addresses that give wrong passwords with Fail2ban (yes: 5
  wrong passwords in 10 minutes, banned from the page's port for an hour).

What the machine lacks (curl, iproute2, useradd, Fail2ban) it installs with
the machine's own package manager (apt, dnf, yum, pacman, zypper, apk). It
runs the panel as a service of systemd, or of OpenRC on Alpine. At the end
it prints, in a box, the page's address, a name and a password made at
random, the port, the secret path and the certificate; then the ports to
open in the machine's firewall and at the provider (with the commands; it
opens none itself), and the commands below.

Piped into a shell it asks nothing and takes those answers, as from a
script or cloud-init:

```sh
curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
```

`install.sh -help` lists the options, which say the same without questions:
`-listen`, `-path`, `-admin`, `-le NAME|IP` (with `-webroot DIR` where port
80 has a website), `-cert-file FILE -cert-key FILE`, `-own-cert`, `-name`
for a name the page is reached by, `-add` to add a server at once,
`-no-server`, `-no-fail2ban`, `-yes`, and `-uninstall`. `NOVRA_ADDRESS` is
this machine's address, where it should not find it itself.

Afterwards `novra-panel`, alone at a terminal, opens a menu: the address and
the name, a new port, path, name or password, the certificate (Let's
Encrypt for a domain or the IP address, your own files, the panel's own),
the servers, start, stop, restart, status, the log, starting with the
machine or not, an update, uninstalling. The same as commands:

```
novra-panel start | stop | restart | status
novra-panel enable | disable           start it with the machine, or not
novra-panel log [-n LINES] [-f]        what it wrote last, and with -f next
novra-panel update [vX.Y.Z]            the latest release, or the one named
novra-panel uninstall [-purge]         remove it; -purge: its files too
```

## The page

Four places: *Customers*, *Servers*, *Resellers* and *Settings*, at the foot
of a phone's screen and down the side of a computer's; light by day, the
night's blue by night, as the device is set or as chosen.

*Customers* comes first, with who needs something done at its top: ended,
ending soon (three days or a tenth of the quota left), then the rest, and
those turned off; it can be searched and narrowed to those. A customer's page
starts with their subscription and its QR code (tapped, it opens large, to be
scanned from the screen or saved as a picture), then each of their servers with a
link and a QR code of its own, then their quota, days left and
devices at once, each changed with + and − one gigabyte, day or device at a
time (held down, faster), or typed; what changed is said at the foot and kept
at once with *Save*. A new customer starts from a plan (*Settings*, *Plans*:
1 month and 50 GB, and so on), changed the same way. On a computer the
customers are a table, with the one opened beside it. The list comes from
the panel 50 at a time (*Show more*), searched and narrowed there: with
thousands of customers the page is not sent them all.

*Add many* makes up to 1,000 customers alike at once, as 3x-ui's bulk add
does: the same plan, servers, note and owner, their names made one of its
five ways (random letters; random and a prefix; and a number from first to
last; and a postfix; or a prefix, a number and a postfix, as `shop1-a` to
`shop120-a`). A name the panel or a server has already is left out and
said. The addresses of their pages (each also their subscription) can then
be copied all at once, or saved as a table (CSV).

*Choose* picks customers in the list to change together, as 3x-ui does to
many clients: days or gigabytes more, on or off, their usage from nothing,
put on a server or taken off one, a tag added or taken away, or removed;
each is changed as a change of one would change them, a reseller's credit
and limits kept. Those ended can be removed all at once. Customers carry
tags (`vip`, `tehran`) the list is narrowed by, as it is by their end:
within 3, 7 or 30 days, or between two days. A customer's page says when
they were last online and when their subscription was last fetched, and by
what app and version (the Novra app says it); a device of theirs can be
turned away on every server from the list of those online, and let in again.

A customer's days may begin at their first connection (*Days begin at the
first connection*, for customers handed out later): the panel gives them
their end the first time it sees them use anything. Their usage may start
again from nothing on a cycle, as 3x-ui's periodic traffic reset: every
hour, day, week (on the weekday it was set) or month (on a day of it), at
midnight on the panel's clock; what they used is spent of their reseller's
credit, as a reset by hand is, and a cycle is the panel owner's to set.

A customer's page and a server's show what was used each day of the last 30
days, as bars; a day tapped says what it was. The panel counts it from what
the servers say at each count, so it begins when the panel does.

*Servers* lists each server with what needs looking at: ways that cannot
serve, ways that failed when last tried, a disk or memory nearly full, a
certificate near its end, a newer version; its processor, memory and speed
now; how many customers it has and how many are connected; and, for one that
does not answer, since when and why in a word (no answer in time, nothing on
the API's port, its token not taken, another certificate at its address).
The panel asks each server every half minute and the page shows what it
found, so a server that does not answer keeps nobody waiting. Over the list,
the servers answering, the devices connected and the speed of all of them;
the list can be searched, sorted (the owner's order, needing attention, most
connected, busiest) and grouped by a group the owner gives each server, else
by the country the server is in (novra-server 0.47 on says it). Servers are
put in order by dragging them by their dots (or with the arrow keys on the
dots), and customers' apps list their servers in that order. *Try every
server's ways* tries them all at once; the panel also tries each server's
ways by itself every few hours (or never), keeps what it found, and says on
Telegram when a way that worked stops working. Servers that are behind are
updated from the list together. Removing a server keeps what its customers
used on it, takes it off them, and can delete their users on it too, so that
their links to it stop working; the server is told no panel manages it.
Rules in a server's routing, plans, a way's other addresses, a WebRTC way's
relays and a reality way's spare sites are put in order by dragging too.

The panel asks servers from novra-server 0.47 on for their answers
compressed: a server's users, which the panel reads every half minute, are
about 2 MB for 10,000 users as they are, some tens of kB compressed. The
panel's own page and answers go to the browser compressed too.

A server's page has four parts: its *Status*, its *Ways*, its *Routing* and
its *Log*. *Status* is the machine, as 3x-ui's dashboard shows it: the
processor, the load, memory, speed (in bytes or bits a second), packets,
the disks' reads and writes, open connections and the devices online (in
all and by way), each live and charted over the last 2 or 10 minutes, hour,
6 or 24 hours, 2 or 7 days (the server keeps them: every two seconds for
half an hour, every minute for two days, every ten minutes for a week, on
its disk across restarts) with its average and peak; the disk; novra-server itself
(how long it has run, the memory and threads it uses, its log level, and
*Start again*, where systemd runs it); the machine's addresses (hidden
until shown); then its customers, the devices on it, what it moved each
day, its version and its update, and its users who are no customer yet.
*Log* is novra-server's last 5,000 lines as they come: by level, by words,
the addresses in them hidden until asked (so that a copy can be sent as it
is), *Copy all*, *Download*, and the level it is kept at, changed at once.
The panel's own log is in *Settings*, the same way. Both need novra-server
0.43 or later.

*Which ways work where* (from *Servers*, or a server's *Status*): each time
the Novra app (0.36 or later) connects to a server (novra-server 0.28 or
later), it tells the server which of its ways it tried, which connected and
how soon, and why the others did not, with the mobile network it is on; the
server keeps the country it came from, never the address. The panel gathers
them every five minutes and shows them by country, mobile network (Hamrah-e
Aval, Irancell, …) and way, the ways that work best first, for the last day,
7 or 30 days. Where the app is on no mobile network (on Wi-Fi, at home), its
reports are shown by the provider of the network it came from (TCI,
Shatel, …), which the servers find in a free list of networks. A
customer's page has their own last ten, for helping them. The app can be
told not to send them. The servers also tell each app, once connected,
which ways worked for others on its network, and the app tries those first.

A customer on several servers is one customer on all of them: the panel
tells each server, every half minute, what the customer used on the others
and which of their devices are connected there, so that their quota and
their devices at once count on all their servers together (each server
from novra-server 0.29 on; a server page says so where one is older).

The customer's own page (the address on *Their page*, which is also their
subscription) has the app's look: what they used and have left, until when,
what they used each day, and three steps to get connected: install Novra,
add the account, connect. It speaks the customer's language, as their
browser asks, of the seven, English where none of them. The panel keeps a
copy of the Novra app for Android (checked against its release's checksums
and its signature), so that the page installs it from the panel itself
where GitHub is blocked.

A server's *Routing* has ready-made rules (ads, Iran's sites, malware and
phishing, AI sites and Netflix through LightWarp), balancers with the
observatory that tells them how the proxies do, a tester that says where
a site goes and by which rule, and *Copy this routing to other servers*.
Its lists of sites and addresses (`geosite:`, `geoip:`, `ext:`) are
Novra's own, Iran's from Chocolate4U (github.com/Chocolate4U/Iran-v2ray-rules)
with one tap, or from addresses of one's own: the server downloads them,
checks them, renews them every day (or as set) and takes them in without a
restart. LightWarp (github.com/iprodev/LightWarp), a pool of Cloudflare WARP
tunnels on the server's own machine, is installed from there, its tunnels
checked and given new addresses, by hand or every few hours.

A way can be reached at more addresses or names than its own (*More ways
to reach it*, 3x-ui's hosts): a second IP, another domain on the CDN, clean
addresses; each that is on is one more chain in the links. A reality way's
real site is checked every 10 minutes; sites fit to stand behind it are
found among well-known ones or in the server's own network, and with spares
given the way moves to one by itself when its own stops answering three
times in a row, keeping its old names so the links people have go on
working. A way can be copied to other servers.

The subscription settings take a name, an icon, a support link and an
announcement, which the Novra app and the customer's page show (Support-Url
and Announce, as other apps read them too), the panel's and each reseller's
own; and how often one address may open customers' pages and subscriptions a
minute. The icon can be any picture the browser opens, SVG too, of any size up
to 5 MB: the browser itself makes it a PNG of 192 by 192 pixels and at most
100 KB, and only that reaches the panel. A subscription's answer only names it
(`Novra-Icon`, the first 32 digits of its SHA-256), and the picture is at the
subscription's address with `/icon` at the end: apps (Novra v0.92.0 or newer)
fetch it once, and again when it is another.

## Admins

The one who set the panel up is its *super admin* (`owner` in the API, and
*the owner* on this page): they may do everything. Others can be let in as
admins (*Settings*, *Admins*), each with a name and password of their own, who
do on every server and with every customer what the super admin turned on for
them, and nothing else. A new admin may do nothing. A reseller is another
thing: they have customers and a credit of their own, and see nothing of the
rest.

| Turned on | They may |
|---|---|
| `customers.view` | see the customers: the list, their links, use and reports, and the history of each |
| `customers.edit` | add customers and change them, one or many together: renew, turn on and off, reset their use, give a new link, put them on servers |
| `customers.delete` | remove customers, one or many together |
| `resellers.view` | see the resellers, with their credit, limits and number of customers |
| `resellers.edit` | add resellers, change and remove them, and give a customer to one; it comes with all of the customers' |
| `servers.view` | see the servers: how each is, its ways, its routing, the reports; and try the ways |
| `servers.logs` | read the logs of the servers and of the panel, and set their level. **Customers' names are in the logs** |
| `servers.edit` | change ways, routing, limits, the ways' certificates and the CDN's settings; restart a server and bring it up to date. **They can change where every customer's internet goes** |
| `servers.add` | add servers and remove them, and give one its new line; it comes with `servers.edit` |
| `settings` | change the plans, and the subscriptions' settings |
| `history` | see everyone's changes; without it, only their own |

Who may change a thing may see it too. Someone who answers customers needs the
first three; someone who looks after the machines, `servers.view`,
`servers.logs` and `servers.edit`; someone who is to see everything and change
nothing, those that end in `view`, and `history`.

The page shows an admin what is theirs, but it is the panel that holds them to
it, on the page, through the API, over MCP and in Telegram alike: what they may
not do is answered with 403 and the permission it wants (`needs`). A permission
turned on or off holds from their very next request, and they stay signed in.
Passwords of proxies, credentials of relays and the addresses of webhooks are
shown only to those who may change servers, and to no token but one for
everything; others read `(hidden)` there.

An admin turned off is out at once: of the page, their tokens, MCP and the bot.
Removing one takes their tokens and Telegram away too, and leaves what they did
in the history. The super admin gives an admin who forgot theirs a new
password, or turns their second step off, on that admin's page; a super admin
who forgot their own runs `novra-panel password` on the panel's machine.

Always the super admin's alone: the admins, the licence key, backups and
putting one back, the panel's own certificate, bringing the panel itself up to
date, the Telegram bot, and tokens that may do everything. There is one super
admin, and at most 50 admins.

## Resellers

A reseller signs in to the same page with a name and password of their own
and sees *Customers* and *Settings* alone, with their own customers alone.
The owner gives each a credit of traffic (in GB) and a number of customers
at most, and the servers they may use (every one, if none is chosen). Each
customer a reseller adds takes their quota from the credit; what a customer
did not use comes back when they are removed or their quota lowered, and
what they used stays spent, as when their usage is reset. A reseller's
customers have a quota: no limit is the owner's to give, and no plan without
one is offered them. The owner sees every customer with whose they are,
can narrow the list to one reseller's, and can give a customer to a reseller
or take it back; a reseller turned off cannot sign in, and their customers
keep working; a reseller removed leaves their customers to the owner. A
customer given to a reseller counts against their credit at once.

## History

Every change made on the panel is kept: when, by whom, and from what to
what: customers added, changed, reset, given a new link or removed,
resellers, servers, ways, routing, plans, passwords and restores
(*Settings*, *History*; a customer's, a reseller's and an admin's own on their
page). The owner sees all of it, and an admin who may (`history`); another
admin, what they did; a reseller, what they did and what was done to their
customers.

## Signing in

The owner, each admin and each reseller can add a second step to their
sign-in: the 6-digit code of an authenticator app (Google Authenticator, Aegis,
2FAS). `novra-panel password` on the panel's machine sets a new password and
turns the owner's off, for one who lost their phone; the owner turns an
admin's or a reseller's off from their page. To move it to another phone, or
turn it off, a code of the app it is on now is asked for.

Programs (a shop, a bot, a dashboard) use the API with a token
(`Authorization: Bearer npt_…`, *Settings*, *API tokens*), shown once when
made; the panel keeps only its hash. The owner's tokens act as the owner,
within their scope: read, customers, or all (all but the admins, tokens,
passwords and the second step). Each admin and each reseller makes their own,
up to five, read or customers. An admin's token acts as that admin, and may never do more
than they may at that moment; a reseller's acts as that reseller, sees their
customers alone, and is held to their credit, number of customers, servers,
devices and days. The owner sees every one's tokens and can take any away;
those of an admin or a reseller stop while they are turned off and go when
they are removed. The history says which token made a change. A sale by a shop
or bot:

```sh
curl -H "Authorization: Bearer npt_…" -H "Content-Type: application/json" \
  -d '{"name":"ali","quota":"50GB","days":30}' https://PANEL/PATH/api/customers
```

The answer is the customer, with `link` (for the app) and `page` (their
page under the panel's address). `PATCH /api/customers/ID` with
`{"add_days":30}` or `{"quota":"100GB"}` renews; `GET /api/customers?q=ali&page=1`
finds; `GET /api/plans` gives the plans.

## AI (MCP)

The panel speaks MCP (the Model Context Protocol), so an AI client can see
and work on it: at `https://PANEL/PATH/mcp`, with an API
token. A token made in *Settings*, *API tokens* shows its address for an AI,
`https://PANEL/PATH/mcp/npt_…`, which holds the token: add that as a custom
connector in an AI app that cannot set a header (the panel must then be
reachable from the internet with a certificate browsers trust, such as
its own from Let's Encrypt). A client that can set one is given the
address without the token, as a server of the HTTP kind, and the header
`Authorization: Bearer npt_…`.

The AI can do what the token may, through the panel's own API, so the
token's scope, an admin's permissions and a reseller's limits hold and the
history names the token. Its tools: `overview`; `list_servers`, `server_details`,
`diagnose_server` (what is wrong with a server: not answering and why, what
needs attention, ways not serving or failing their check, the newest
warnings in its log and the panel's), `server_logs`, `panel_logs` (by level
and text; addresses hidden unless asked), `set_log_level`,
`machine_history`, `check_ways`, `connection_reports`; `list_customers`,
`customer_details`, `add_customer`, `change_customer`, `remove_customer`;
`list_resellers`, `history`; and `api_routes` with `call_api`, which reach
any part of the API (ways, routing, limits, restart, update, plans,
settings). A token gets the tools it may use: one that may only read, those
that read; an admin's, those of what they may do; a reseller's, those about
their customers. Tools that change or remove are marked so, for the client to
ask first.

## Telegram alerts

*Settings*, *Telegram alerts*: the owner makes a bot with @BotFather and
gives the panel its token; then each one, the owner, every admin and every
reseller, links their own Telegram with one tap and is told there, in the page's
language, what needs their attention: a server that stops answering for
three minutes and comes back, a customer near the end of their time or
quota (three days, or a tenth of it, left) and at it, a reseller's credit
nine-tenths given, a server's disk nine-tenths full, a new version. Each is
told once; the owner can turn each kind off, and have each day's backup
sent to them as a file. An admin who may see the servers is told of those; a
reseller, of their own customers and credit alone.

The bot answers too. The owner, admins and resellers ask it of their servers
and customers and change them from it, with the page's rules: `/status`,
`/find NAME`, `/days NAME N`, `/gb NAME N`, `/on NAME`, `/off NAME`,
`/new NAME GB DAYS`, `/link NAME`. Customers link their Telegram from their
own page (*Follow your account in Telegram*) and ask it what is left
(`/usage`) and for their links (`/link`, one for each server, copied by a
tap on it), and are told when their time or
volume nears its end; the owner can turn that off.

## Adding a server

In the page, *Add a server* gives one line. Run it, as root, on a fresh
machine: it installs a Novra server with its usual ways and hands it to the
panel, where it shows by itself. The line works once, within an hour, and
holds a secret: give it to no one. The new machine must reach the page at the
address it was opened at, over HTTPS.

A server installed before (NovraServer v0.22.0 or newer) is added by its line:

```sh
sudo novra-server panel -listen 8090
sudo systemctl restart novra-server
```

It prints one line, `novra-api://…`; in the page, *Add a server*, *By its
line*, and paste it. Open TCP port 8090 on that server, to the panel's machine
alone if you can: the line holds the token that lets the panel change the
server's users, so keep it to yourself. If the server's API is moved or its
token changed, give the panel its new line (the server's menu, *Give a new
line*).

A server the panel manages knows it (NovraServer v0.27.0 or newer): changing
its users by hand there says so, since the panel sets its customers back. Users
a server had before it came to the panel are shown on its page, with *Make
them customers*: each becomes a customer with the same key, so their links go
on working.

A server can also be set up from the panel alone (NovraServer v0.25.0 or
newer): installed bare, with no way in and no user, it prints its line, and
the panel adds the rest:

```sh
curl -fsSL https://github.com/iprodev/NovraServer/releases/latest/download/install.sh |
  sudo sh -s -- -bare -panel 8090
```

A server's *Ways* (NovraServer v0.25.0 or newer) are one line each, turned on
and off there, saying whether it serves (one that cannot listen says why) and
how the last try went; a tap gives where clients reach it, what it listens
on, its port, its settings, and taking it away. *Add a way* puts a new one (TLS, reality, XHTTP, QUIC, SSH, a
CDN's, DNS) on a free port, or on the one you give; a way's port is changed,
or it is turned off and on, or taken away, and the server takes it at once,
with no restart. Each change is in the users' links: give them theirs again
from their pages. Open each way's port on the server. An SSH way's says too how
many connections of bots that guess its password were turned away in the last
24 hours, and to how many addresses it is closed now (NovraServer v0.67.0 or
newer).

With NovraServer v0.26.0 or newer, a way's settings change any of them
(where clients reach it, its names, path, mode, target, decoy, fingerprint,
and the rest) and *Address for customers* sets one address, a domain or an
IPv6 address, for the links and, if you tick it, for every way. A server's
*Status* shows its machine live, as it is now: CPU, memory, disk, the network
in and out, and how long it has been up; and every device on it, whose, over
which ways and from where. A customer can be given a number of devices at
once: one more is refused.

With NovraServer v0.39.0 or newer, an XHTTP way over TLS can offer HTTP/3
as well (*Over HTTP/3 as well*, when it is added or in its settings): QUIC
on the same port over UDP, which is to be opened too. The panel names an
XHTTP way by the HTTP it is reached over, as the app does: XHTTP (HTTP/2),
XHTTP (HTTP/2 + HTTP/3), and XHTTP (HTTP) for the one without TLS. Under *Over
HTTP/3 as well* you choose what is sent first there, as for a QUIC way below:
nothing, a STUN request or a DNS query (NovraServer v0.66.0 or newer; apps on core
v0.84.0 know STUN there, on v0.88.0 DNS). Each one chosen goes in the link as a way
of its own, at least one is, and the reports have a row for each; what you leave as
it was is STUN and nothing.

A QUIC way can send something first to each port before QUIC (NovraServer
v0.50.0 or newer, apps on core v0.66.0): nothing, a STUN request as a video
call begins, or a DNS query, for a filter that tells a flow by its first
packets. Each one chosen goes in the link as a way of its own; the app tries
them together and keeps the first that connects, and the reports show each
apart. A way's ports that follow one another are shown as a range. From
those apps on, the reports also say, for each way, how long each step of
connecting took (the name looked up, the connection, the handshake, ready)
and, of the tries that failed, after which step they stopped.

What goes first there can also be written by you, as text (NovraServer v0.73.0 or
newer, apps on core v0.98.0): *Settings › First packets over UDP*, for everyone, or for a
mobile network, a provider or a country alone. The language is that of Xray (noise of
type `exp`) and AmneziaWG (`I1` to `I5`), such as `<b 0d0a0d0a><t><r 24>`, and what is wrong
in a text is said as it is typed. Every server has it at once and the apps as they next
connect; they try it by themselves on the QUIC ways and on XHTTP over HTTP/3, after the
other ways, and the reports say by its name whether each was answered. On a network that
nothing is written for, these ways are not there. A user can write their own in the app.

A way through a CDN has two forms for a network that stops
connections by the name they show (NovraServer v0.61.0 or newer, apps on core
v0.83.0; an XHTTP way through a CDN, over HTTP/2, from v0.62.0 and v0.84.0 on):
*Behind another name*, where the network sees a known site's name
first, in a message that does not reach the server (from Android and Linux), and
*With an urgent byte in the name*; and from NovraServer v0.64.0 and core v0.86.0 on
three more, the first message in two pieces. An app tries them only where a
connection that
showed its own name was cut, or stopped after its first packets, and keeps what
gets through on each network. A TLS way, and an XHTTP way straight to the server,
have the same from NovraServer v0.65.0 and core v0.87.0 on; one that has no name,
those that are not about it. *Settings › CDN and TLS ways* says with what: the
names that are shown, clean addresses of the CDN, how far the other name goes to
the CDN (to the server itself the app measures it),
and which forms are used, in what order; for everyone, and for a mobile network,
a provider or a country alone. Every server has it at once, and the apps as they
next connect, or fetch their subscription. What a user sets in their own app goes
before it, and it turns no way on or off that a user turned.
*Which ways work where* says, under *Behind another name*, which names were
shown on each network and how often each got through, was cut or stopped, or had
no answer (NovraServer v0.62.0 or newer, apps on core v0.84.0): the names to
give that network here.

A DNS way asks the server itself too, on port 53 over UDP and TCP, beside the
resolvers (NovraServer v0.66.0 or newer, apps on core v0.88.0): it stays where the
resolvers are closed or ban, and is many times as fast where that port is open. The
links say where the server is; nothing is to be done for it, but with a server that is
reached through a CDN alone it is off, so that its address is not given away. *Ask the
server itself too*, in the way's settings, turns it on or off. The queries do not go
under your domain but under names of well-known sites, which are in *Settings › CDN and
TLS ways*, for everyone or for one network; and the reports have a row of its own for it,
*straight to the server*, which says on which networks it is open.

With NovraServer v0.49.0 or newer, *Cover sites*, at the top of a server's
ways, are what whoever reaches its TLS, CDN or XHTTP ways without a key (a
browser, a filter's scanner) sees: other web sites, up to 20, fetched by the
server and shown as its own, their addresses made the server's; with none,
a page of the server's own, the same on every Novra server. Which one is
shown is an option: each name the server is reached by keeps one, each name
goes to the next every few days (not all at once), or each visitor gets one
for an hour. The sheet says whether each site answers and where it leads,
and copies the sites to other servers. Show only sites that are yours or
that you may show: a famous brand, a bank or a shop shown on your name can
get it marked as fraud by browsers and the server suspended by its host.

With NovraServer v0.38.0 or newer, a way over TLS has its *Certificate*: the
server's own (the default, its key pinned in the links), one from Let's
Encrypt for a name or for the server's IP address (renewed by the server),
your own files (pasted, or chosen), or the panel's own where an authority
signed it, which the panel gives the way again each time it is renewed. A
certificate an authority signed for what the apps check is not pinned: the
apps check it as a browser does. The sheet says how to get one; for an
address's certificate, leave a TLS way's name (SNI) empty, so that no name
is sent.

With NovraServer v0.48.0 or newer, a certificate can also be files already
on the server, by their paths (such as certbot's
`/etc/letsencrypt/live/NAME/fullchain.pem` and `privkey.pem`): the server
reads them again as they are renewed. It runs as its own user, which must
be able to read them; where it cannot, the panel says the `setfacl` line
that lets it. A way reached through a CDN (a CDN way, or XHTTP with a CDN
name) shows its certificate too: none, where the CDN speaks plain HTTP to
it (Cloudflare's SSL *Flexible*), or one of the server's (*Full*; *Full
(strict)* only with one an authority signed for the CDN name), and the
sheet says which Cloudflare needs. The panel's own certificate can be files
on its machine by their paths as well.

*Customers* are the people you sell to, each on one server or several. A
customer has a link to each server they are on, which holds its ways, one
quota, one end and one number of devices, and what they use on all their
servers is counted together: on each server they may use what they have used
there and what is left of the whole, checked every 30 seconds. A customer
taken off a server keeps what they used there.

A new customer is put on every server there is, or on those chosen. A server
added later does not reach the customers there already by itself: *Turn on
for every customer*, on its page, puts them all on it at once (offered at
the page's top while no one is on it). Their volume, end and other servers
stay as they are, those turned off stay off, and a customer whose reseller
may not use the server is left as they are, and said.

Each customer has their own page, at an address of its own outside the
panel's secret path (shown on their sheet): their use, what is left, their end,
their devices, the address as a QR code, and for each of their servers its
name, its link, to copy or to add to the app, and its QR code, in their
language. It adds to the Novra app in two ways: the subscription, with all
the servers, or the link of one of them. The
address put in the Novra app is a subscription: the app fetches the links from
it again, so changes to the servers reach it with nothing to send. It gives
the app a link for each of the customer's servers, named as the panel names
the server, which the app shows together, as a group with the customer's
name, so that one can be chosen, or the best found by pinging them.

A server that does not answer stays in it, and on the page, in the bot and in
the API, with the link it gave last: the panel keeps the link of each customer
on each server, and asks for them again when a server's ways change. So a
server that is off for a while is not lost from the app, which deletes those
its subscription does not give any more, and with them what its user chose of
their ways. One that the customer was taken off, or that was taken out of the
panel, leaves at once. After a new key no link with the one before is given,
and a server that was off then is told the new key as soon as it answers.

A link that is copied or scanned, here, in the panel or from the bot, is a
short one: the same ways in about half the characters, so that its QR code is
read easily. Apps before v0.79.0 cannot read it; the subscription and the
page's buttons that add to the app give links that every app reads. The one link of
all a customer's servers, which panels before v0.46.0 gave, goes on working in
the apps that have it, and is given no more.

*Settings*, *Subscriptions* names the group (the customer's name unless
said), says how often apps fetch it again (every 6 hours unless said), and
whether apps and customers' pages show the volume left and the days left
(both unless said); a customer's page in the panel can say otherwise for
them alone (*What is left, in the app*). What is hidden is not told to the
app either: the servers (NovraServer v0.35.0 or newer) keep it from it.

The panel's news and help are on Telegram: the channel
[t.me/NovraApp](https://t.me/NovraApp) and the group
[t.me/NovraSupport](https://t.me/NovraSupport).

A server's *Routing* (NovraServer v0.23.0 or newer) has its proxies, SOCKS5
or HTTP, each with one address or several used in turn; its rules, which
send sites (a domain and the names under it, or a list such as
`geosite:netflix`), addresses (or `geoip:ir`), ports or a network to a proxy,
directly, or nowhere, the first that fits deciding; and where everything
else goes. From NovraServer v0.71.0 on, a rule asks also what an Xray rule can:
which customers, by which way in, from which addresses, with which HTTP
headers; it can have a name, which the server's log says when the rule fits,
and a webhook that is told of it. *Balancers* choose a proxy for each
connection: at random, in turn, the one that answers soonest, or the
steadiest; *Proxy checks (Observatory)* tries the proxies all the time for them, plain or in
bursts, and the page shows which answers, in how long, and which does not.
That is the simple routing; the advanced is the routing itself, as
JSON, and takes the routing of an Xray configuration as it is, but for its
outbounds. Either is saved whole, the server checks it, and takes it at once.

## Trying the ways

On a server's *Ways*, *Try from here* tries each of its ways from the panel's machine as a
client would, through to the internet, and says for each that fails what is
wrong and what to do: a port a firewall closes, nothing listening, a
certificate or name that is not the way's, a DNS record that is missing; for a
CDN way, a name not proxied at Cloudflare, an SSL mode that does not fit
(525, 526), an origin port Cloudflare cannot reach, WebSockets off; for a DNS
way, an NS record that is missing or points elsewhere: on each way's line. A server on the panel's
own machine is tried from inside it, which a firewall at the provider does not
stop: try it from a phone too. The ways of scrambled TCP and scrambled QUIC are
tried as the apps from v0.92.0 on speak them: of a server before v0.79.0 they are
said not to answer until it is brought up to date.

## Updates

*Settings*, *Updates* shows the panel and each server (NovraServer v0.27.0 or
newer) with their versions and the newest releases, and updates any of them,
or everything, from there: each machine fetches its release, checks it and
restarts, with no SSH. A machine set up before needs its installer run once
more, and then it can be updated from the page.

## Backup

*Settings*, *Backup* downloads one file with the servers (and the keys to
reach them), the customers (and theirs), the plans, the resellers and the
subscription settings with their icons, to keep or to move the panel to
another machine, where *Restore from a file* puts it in place. Keep it like a
password. The super admin and the admins are not in it: a panel on another
machine has a super admin of its own, who makes the admins again. The panel
also makes one every day by itself, in `backups/` beside
its configuration, and keeps the last 14, each downloaded from the same
place.

## Commands

```
novra-panel                             the menu, at a terminal
novra-panel init [-config FILE] [-listen ADDR] [-path PATH|random] [-name NAME...] [-admin NAME]
                 [-password PASS] [-plain]
novra-panel run [-config FILE] [-v]
novra-panel info                        where the page is, and who signs in
novra-panel set [-port P] [-path PATH|random|/] [-admin NAME] [-password]
novra-panel cert get NAME|IP [-challenge http|webroot|tls] [-webroot DIR]
novra-panel cert list | renew [-force]
novra-panel cert files CERT KEY         your own certificate (copied beside the configuration)
novra-panel cert own [NAME...]          the panel's own certificate again
novra-panel password [-config FILE]     a new password, printed; every sign-in ends
novra-panel add LINE [-name NAME]       add a server by its line
novra-panel servers                     the servers in the panel
novra-panel start | stop | restart | status | enable | disable
novra-panel log [-n LINES] [-f]
novra-panel update [vX.Y.Z]
novra-panel uninstall [-purge] [-yes]
```

The configuration is `/etc/novra-panel/config.json`: where the page answers,
its secret path (`base_path`), its certificate (`panel.crt`, `panel.key`, or
one from Let's Encrypt in `certs/`, read again as it is renewed, and removed
once the page is served with another), the super admin and the admins (a bcrypt
hash of each password, and what each may do), and the file the servers are kept
in (`servers.json`); the
customers, resellers, plans and what was used
each day are in a database beside it, `panel.db` (SQLite), in which each
change writes what changed alone. A panel that kept them in
`customers.json` and `usage.json` moves them in when it first starts, and
leaves those files beside it as `customers.json.moved` and
`usage.json.moved`. With `-plain` the page is plain HTTP on the loopback, for a
proxy in front of it that adds TLS; a password is never sent in the clear on
another address.

## What it guards

- Signing in: wrong passwords from one address make it wait, longer each
  time; a sign-in lasts a week unused, and a new password ends every other.
  A reseller reaches what is about their own customers alone, and an admin what
  was turned on for them; everything else answers 403. What each request wants
  stands in one table (`internal/panel/routes.go`); one that wants nothing that
  is said there is the super admin's alone.
- Behind Cloudflare, an address is the visitor's own, as Cloudflare says it
  (`CF-Connecting-IP`, believed from Cloudflare's addresses alone): one
  visitor's wrong passwords make no one else wait. Fail2ban works in the
  machine's firewall, so it does not stop who comes through Cloudflare; it
  never bans Cloudflare itself.
- Changes are JSON, from the page's own origin, with the page's header; the
  cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` over HTTPS.
- The page loads nothing from elsewhere (its typeface is in it), under a
  strict Content-Security-Policy.
- A customer's page shows that one customer alone, to whoever has its
  address (a long random one); give a customer a new link and it changes.

## Licence key

A panel works free and unlimited for 14 days. Then it needs a licence from
[novragate.com](https://novragate.com), bought once for a number of servers,
with updates for good.

- *Settings*, *Licence* shows the trial's days left or the licence, takes the
  key (`NOVRA-XXXXX-XXXXX-XXXXX-XXXXX`, in your account at novragate.com) and
  takes it off again, to move the licence to another panel. A licence can move
  twice in 30 days.
- The panel asks novragate.com once a day. If it cannot reach it, it goes on
  for 7 days from the last answer.
- When the trial is over and there is no licence, or the 7 days are past, the
  panel is locked: only signing in, putting in a key and downloading a backup
  are left. Customers' pages and subscription links answer that the service
  is paused; the servers themselves keep running.
- With a licence, adding a server past its number is refused.

## Licence

NovraPanel is not open source, and its source is not published; this
repository holds its releases and its installer. They are used under the
[licence agreement](https://novragate.com/en/terms): a 14-day free trial,
then a licence from [novragate.com](https://novragate.com/en). Copyright (c)
2026 Hemin Chawroka Yekshava, all rights reserved. Versions up to v0.29.2
were published under AGPL-3.0-or-later. The licences of the third-party
software in it, the typeface Vazirmatn (SIL Open Font License 1.1) among
it, are printed by `novra-panel notices`.
