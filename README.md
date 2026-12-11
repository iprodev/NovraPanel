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

On a Linux machine with systemd (the machine of one of the servers will do):

```sh
curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
```

At a terminal it asks, as 3x-ui's does: the page's port (7443, or a free one
where that is taken), its secret path (one at random if you give none), the
name and password to sign in with, and its certificate: the panel's own, or
one from Let's Encrypt for a domain that points to the machine or for the
machine's IP address, which the panel renews. Then it prints the page's
address, with its path: anywhere else the machine answers that there is
nothing. With the panel's own certificate the browser warns the first time;
the installer prints its fingerprint, to compare with what the browser
shows. Open the page's TCP port to the machine.

`install.sh -help` lists the options, which say the same without questions:
`-listen`, `-path`, `-admin`, `-le NAME|IP` (with `-webroot DIR` where port
80 has a website), `-name` for a name the page is reached by, `-add` to add a
server at once, `-yes`, and `-uninstall`.

Afterwards `novra-panel`, alone at a terminal, opens a menu: the address and
the name, a new port, path, name or password, a certificate from Let's
Encrypt, the servers, a restart, the log, an update, uninstalling.

## Adding a server

On each Novra server (NovraServer v0.22.0 or newer):

```sh
sudo novra-server panel -listen 8090
sudo systemctl restart novra-server
```

It prints one line, `novra-api://…`; in the page, *Add a server* and paste
it. Open TCP port 8090 on that server, to the panel's machine alone if you
can: the line holds the token that lets the panel change the server's users,
so keep it to yourself. A server installed with `install.sh -panel 8090`
prints the line at the end. If the server's API is moved or its token
changed, give the panel its new line (the server's menu, *Give a new line*).

A server can also be set up from the panel alone (NovraServer v0.25.0 or
newer): installed bare, with no way in and no user, it prints its line, and
the panel adds the rest:

```sh
curl -fsSL https://github.com/iprodev/NovraServer/releases/latest/download/install.sh |
  sudo sh -s -- -bare -panel 8090
```

A server's *Ways in* (NovraServer v0.25.0 or newer) lists each way with where
clients reach it, what it listens on, and whether it serves; one that cannot
listen says why. *Add a way* puts a new one (TLS, reality, XHTTP, QUIC, SSH, a
CDN's, DNS) on a free port, or on the one you give; a way's port is changed,
or it is turned off and on, or taken away, and the server takes it at once,
with no restart. Each change is in the users' links: give them theirs again
from their pages. Open each way's port on the server.

With NovraServer v0.26.0 or newer, *Edit* changes any of a way's settings
(where clients reach it, its names, path, mode, target, decoy, fingerprint,
and the rest) and *Where clients reach this server* sets one address, a domain
or an IPv6 address, for the links and, if you tick it, for every way. A
server's page shows its machine live, as it is now: CPU, memory, swap, disk,
load, the network in and out, connections, and how long it has been up. Each
user's row says how many of their devices are connected and over which ways,
and a user can be given a number of devices: one more is refused.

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
else goes. It is saved whole, and the server takes it at once.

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
