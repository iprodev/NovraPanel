# NovraPanel

[فارسی](README.fa.md)

A web page from which the users of several [Novra](https://github.com/iprodev/Novra)
servers are managed: whether each server answers, its figures, and its users,
who are added (their link and its QR code at once), given more days or
another quota, turned off and on, given a new link, and removed. In Persian
and English, made for a phone first.

It reaches each server through the server's own management API, over HTTPS,
trusting the one certificate the server named; the page never sees a
server's token.

## Setting it up

On a Linux machine with systemd (the machine of one of the servers will do):

```sh
curl -fsSL https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh | sudo sh
```

It prints the page's address, the name to sign in with, and the password.
The page has a certificate of its own, so the browser warns the first time;
the installer prints its fingerprint, to compare with what the browser
shows. Open TCP port 7443 to the machine.

`install.sh -help` lists the options: `-listen` for another address, `-name`
for a name the page is reached by, `-add` to add a server at once, and
`-uninstall`.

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

## Commands

```
novra-panel init [-config FILE] [-listen ADDR] [-name NAME...] [-admin NAME] [-plain]
novra-panel run [-config FILE] [-v]
novra-panel password [-config FILE]     a new password, printed; every sign-in ends
novra-panel add LINE [-name NAME]       add a server by its line
novra-panel servers                     the servers in the panel
```

The configuration is `/etc/novra-panel/config.json`: where the page answers,
its certificate (`panel.crt`, `panel.key`), the one who signs in (a bcrypt
hash of the password), and the file the servers are kept in
(`servers.json`). With `-plain` the page is plain HTTP on the loopback, for a
proxy in front of it that adds TLS; a password is never sent in the clear on
another address.

## What it guards

- Signing in: wrong passwords from one address make it wait, longer each
  time; a sign-in lasts a week unused, and a new password ends every other.
- Changes are JSON, from the page's own origin, with the page's header; the
  cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` over HTTPS.
- The page loads nothing from elsewhere (its typeface is in it), under a
  strict Content-Security-Policy.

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
