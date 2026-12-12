# NovraPanel

[فارسی](README.fa.md)

A web page from which the users of several [Novra](https://github.com/iprodev/Novra)
servers are managed: whether each server answers, its figures, and its users,
who are added (their link and its QR code at once), given more days or
another quota, turned off and on, given a new link, and removed; and each
server's routing, which sites go through a proxy (LightWarp's WARP pool, say),
which nowhere, and which directly; and each server's ways in, added, moved
to another port, turned off and on, and taken away, which the server takes at
once. In Persian and English, made for a phone first.

It reaches each server through the server's own management API, over HTTPS,
trusting the one certificate the server named; the page never sees a
server's token.

## Setting it up

On a Linux machine with systemd, one line:

```sh
curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
```

It asks nothing. It sets the panel up on a free port with a secret path, a
name and a password; gets the page a certificate from Let's Encrypt for the
machine's IP address where it can (so the browser does not warn), its own
where it cannot; installs a Novra server on the same machine with its usual
ways (TLS, XHTTP, SSH, QUIC), already in the panel; and prints the page's
address, the name and password, and the ports to open. Open them in the
machine's firewall and at the provider: the installer says which, with the
commands, and opens none itself. `-no-server` leaves the server out;
`-advanced` asks the old questions (port, path, name, certificate) instead.

`install.sh -help` lists the options, which say the same without questions:
`-listen`, `-path`, `-admin`, `-le NAME|IP` (with `-webroot DIR` where port
80 has a website), `-name` for a name the page is reached by, `-add` to add a
server at once, `-no-server`, `-advanced`, `-yes`, and `-uninstall`.

Afterwards `novra-panel`, alone at a terminal, opens a menu: the address and
the name, a new port, path, name or password, a certificate from Let's
Encrypt, the servers, a restart, the log, an update, uninstalling.

## The page

Four places: *Customers*, *Servers*, *Resellers* and *Settings*, at the foot
of a phone's screen and down the side of a computer's; light by day, the
night's blue by night, as the device is set or as chosen.

*Customers* comes first, with who needs something done at its top: ended,
ending soon (three days or a tenth of the quota left), then the rest, and
those turned off; it can be searched and narrowed to those. A customer's page
starts with their link and its QR code, then their quota, days left and
devices at once, each changed with + and − one gigabyte, day or device at a
time (held down, faster), or typed; what changed is said at the foot and kept
at once with *Save*. A new customer starts from a plan (*Settings*, *Plans*:
1 month and 50 GB, and so on), changed the same way. On a computer the
customers are a table, with the one opened beside it.

A customer's page and a server's show what was used each day of the last 30
days, as bars; a day tapped says what it was. The panel counts it from what
the servers say at each count, so it begins when the panel does.

A server's page has three parts: its *Status* (the machine live, its
customers, the devices on it, what it moved each day, its version and its
update, and its users who are no customer yet), its *Ways*, and its
*Routing*.

*Which ways work where* (from *Servers*, or a server's *Status*): each time
the Novra app (0.36 or later) connects to a server (novra-server 0.28 or
later), it tells the server which of its ways it tried, which connected and
how soon, and why the others did not, with the mobile network it is on; the
server keeps the country it came from, never the address. The panel gathers
them every five minutes and shows them by country, mobile network (Hamrah-e
Aval, Irancell, …) and way, the ways that work best first, for the last day,
7 or 30 days. A customer's page has their own last ten, for helping them.
The app can be told not to send them.

The customer's own page (the address on *Their page*, which is also their
subscription) has the app's look: what they used and have left, until when,
what they used each day, and three steps to get connected: install Novra,
add the account, connect.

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
keep working; a reseller removed leaves their customers to the owner.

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
from their pages. Open each way's port on the server.

With NovraServer v0.26.0 or newer, a way's settings change any of them
(where clients reach it, its names, path, mode, target, decoy, fingerprint,
and the rest) and *Address for customers* sets one address, a domain or an
IPv6 address, for the links and, if you tick it, for every way. A server's
*Status* shows its machine live, as it is now: CPU, memory, disk, the network
in and out, and how long it has been up; and every device on it, whose, over
which ways and from where. A customer can be given a number of devices at
once: one more is refused.

*Customers* are the people you sell to, each on one server or several. A
customer has one link that holds every way of every server they are on, one
quota, one end and one number of devices, and what they use on all their
servers is counted together: on each server they may use what they have used
there and what is left of the whole, checked every 30 seconds. A customer
taken off a server keeps what they used there.

Each customer has their own page, at an address of its own outside the
panel's secret path (shown on their sheet): their use, what is left, their end,
their devices, their link and its QR code, in Persian or English. The same
address put in the Novra app is a subscription: the app fetches the link from
it again, so changes to the servers reach it with nothing to send.

A server's *Routing* (NovraServer v0.23.0 or newer) has its proxies, SOCKS5
or HTTP, each with one address or several used in turn; its rules, which
send sites (a domain and the names under it, or a list such as
`geosite:netflix`), addresses (or `geoip:ir`), ports or a network to a proxy,
directly, or nowhere, the first that fits deciding; and where everything
else goes. That is the simple routing; the advanced is the routing itself, as
JSON. Either is saved whole, the server checks it, and takes it at once.

## Trying the ways

On a server's *Ways*, *Try from here* tries each of its ways from the panel's machine as a
client would, through to the internet, and says for each that fails what is
wrong and what to do: a port a firewall closes, nothing listening, a
certificate or name that is not the way's, a DNS record that is missing; for a
CDN way, a name not proxied at Cloudflare, an SSL mode that does not fit
(525, 526), an origin port Cloudflare cannot reach, WebSockets off; for a DNS
way, an NS record that is missing or points elsewhere: on each way's line. A server on the panel's
own machine is tried from inside it, which a firewall at the provider does not
stop: try it from a phone too.

## Updates

*Settings*, *Updates* shows the panel and each server (NovraServer v0.27.0 or
newer) with their versions and the newest releases, and updates any of them,
or everything, from there: each machine fetches its release, checks it and
restarts, with no SSH. A machine set up before needs its installer run once
more, and then it can be updated from the page.

## Backup

*Settings*, *Backup* downloads one file with the servers (and the keys to
reach them), the customers (and theirs), the plans and the resellers, to keep or to move the panel to
another machine, where *Restore from a file* puts it in place. Keep it like a
password.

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
novra-panel password [-config FILE]     a new password, printed; every sign-in ends
novra-panel add LINE [-name NAME]       add a server by its line
novra-panel servers                     the servers in the panel
```

The configuration is `/etc/novra-panel/config.json`: where the page answers,
its secret path (`base_path`), its certificate (`panel.crt`, `panel.key`, or
one from Let's Encrypt in `certs/`, read again as it is renewed), the one who
signs in (a bcrypt hash of the password), and the file the servers are kept
in (`servers.json`); the customers are in `customers.json` beside it. With `-plain` the page is plain HTTP on the loopback, for a
proxy in front of it that adds TLS; a password is never sent in the clear on
another address.

## What it guards

- Signing in: wrong passwords from one address make it wait, longer each
  time; a sign-in lasts a week unused, and a new password ends every other.
  A reseller reaches what is about their own customers alone; everything
  else answers them 403.
- Changes are JSON, from the page's own origin, with the page's header; the
  cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` over HTTPS.
- The page loads nothing from elsewhere (its typeface is in it), under a
  strict Content-Security-Policy.
- A customer's page shows that one customer alone, to whoever has its
  address (a long random one); give a customer a new link and it changes.

## Building

Go 1.26 and Node 20.19 or newer:

```sh
make        # the page (web/), then the program, into bin/novra-panel
make check  # formatting, vet, tests, the page's types, licences
```

The tests run real Novra servers, from the core's module.

## Licence

AGPL-3.0-or-later. The typeface, Vazirmatn, is under the SIL Open Font
License 1.1.
