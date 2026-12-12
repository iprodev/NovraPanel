// SPDX-License-Identifier: AGPL-3.0-or-later

// Command novra-panel serves NovraPanel: a web page from which the users of
// several Novra servers are managed, each through its management API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/iprodev/novrapanel/internal/panel"
	"github.com/iprodev/novrapanel/web"
)

// What this build is: set when it is built (the Makefile says how).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const usage = `usage:
  novra-panel
      at a terminal, the menu: the port, the secret path, who signs in, a
      certificate, the service
  novra-panel menu [-config FILE]
  novra-panel version
  novra-panel init [-config FILE] [-listen ADDR] [-path PATH|random] [-name NAME...] [-admin NAME]
                   [-password PASS] [-plain]
      write a first configuration: the page over HTTPS on -listen (:7443),
      under the secret path -path (none if not given), with a certificate
      of the panel's own for the names and addresses -name (this
      machine's, if none), and one who signs in, -admin (admin), with the
      password -password or one made at random, which it prints. With
      -plain the page is plain HTTP, on the loopback alone, for a proxy in
      front that adds TLS
  novra-panel info [-config FILE]
      where the page is, and who signs in
  novra-panel set [-port PORT] [-path PATH|random|/] [-admin NAME] [-password] [-config FILE]
      change the port, the secret path, the name, or make a new password
  novra-panel cert get NAME|IP [-challenge http|webroot|tls] [-webroot DIR] [-email E] [-config FILE]
  novra-panel cert list | renew [-force]
      a certificate from Let's Encrypt for the page, for its domain name or
      this machine's IP address (short-lived); the running panel renews it
  novra-panel run [-config FILE] [-v]
      serve the panel (/etc/novra-panel/config.json unless -config names
      another)
  novra-panel password [-config FILE]
      give the one who signs in a new password, and print it; whoever is
      signed in is signed out
  novra-panel add LINE [-name NAME] [-config FILE]
      add a server, by the line ` + "`novra-server panel`" + ` printed on it
  novra-panel servers [-config FILE]
      list the servers in the panel
`

// usageError is a command line that is not right: it is said why, and
// the usage after it.
type usageError struct{ why string }

func (e usageError) Error() string { return e.why }

func bad(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	err := dispatch(ctx, args, stdout, stderr)
	var ue usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ue):
		if ue.why != "" {
			fmt.Fprintln(stderr, "novra-panel:", ue.why)
		}
		fmt.Fprint(stderr, usage)
		return 2
	default:
		fmt.Fprintln(stderr, "novra-panel:", err)
		return 1
	}
}

func dispatch(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		// At a terminal, the menu; otherwise what the commands are.
		if terminal(os.Stdin) && terminal(os.Stdout) {
			return menuCmd(ctx, nil, os.Stdin, stdout, stderr)
		}
		return usageError{}
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "version":
		_, err := fmt.Fprintf(stdout, "novra-panel %s (commit %s, built %s)\n", version, commit, date)
		return err
	case "init":
		return initCmd(args, stdout)
	case "run":
		return runCmd(ctx, args, stderr)
	case "password":
		return passwordCmd(args, stdout)
	case "add":
		return addCmd(ctx, args, stdout)
	case "update-done":
		return updateDoneCmd(args)
	case "servers":
		return serversCmd(args, stdout)
	case "info":
		return infoCmd(args, stdout)
	case "set":
		return setCmd(args, stdout)
	case "cert":
		return certCmd(ctx, args, stdout, stderr)
	case "menu":
		return menuCmd(ctx, args, os.Stdin, stdout, stderr)
	case "help", "-h", "--help":
		_, err := fmt.Fprint(stdout, usage)
		return err
	}
	return bad("there is no command %q", cmd)
}

// names is a flag given more than once.
type names []string

func (n *names) String() string     { return strings.Join(*n, ",") }
func (n *names) Set(s string) error { *n = append(*n, s); return nil }

func flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse reads flags, which may come after the arguments as well as
// before, and returns the arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, bad("%v", err)
		}
		args = fs.Args()
		if len(args) == 0 {
			return rest, nil
		}
		rest = append(rest, args[0])
		args = args[1:]
	}
}

func initCmd(args []string, stdout io.Writer) error {
	fs := flags("init")
	config := fs.String("config", panel.DefaultFile, "")
	listen := fs.String("listen", "", "")
	admin := fs.String("admin", "admin", "")
	plain := fs.Bool("plain", false, "")
	base := fs.String("path", "", "")
	given := fs.String("password", "", "")
	var hosts names
	fs.Var(&hosts, "name", "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("init takes no arguments")
	}
	if _, err := os.Stat(*config); err == nil {
		return fmt.Errorf("%s is there already: init does not overwrite a configuration", *config)
	}
	if *listen == "" {
		*listen = panel.DefaultListen
		if *plain {
			*listen = "127.0.0.1:7080"
		}
	}
	password := *given
	if password == "" {
		password = panel.NewPassword()
	} else if len(password) < 10 {
		return bad("-password: 10 letters at least")
	}
	hash, err := panel.HashPassword(password)
	if err != nil {
		return err
	}
	c := &panel.Config{Listen: *listen, Admin: panel.Admin{Name: *admin, Hash: hash}, Servers: "servers.json"}
	switch strings.Trim(*base, "/") {
	case "":
	case "random":
		c.BasePath = panel.NewBasePath()
	default:
		c.BasePath = "/" + strings.Trim(*base, "/") + "/"
	}
	if !*plain {
		c.TLS = &panel.TLS{Cert: "panel.crt", Key: "panel.key"}
	}
	if err := c.Validate(); err != nil {
		return bad("%v", err)
	}
	dir := filepath.Dir(*config)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if len(hosts) == 0 {
		if a := ownAddress(); a != "" {
			hosts = append(hosts, a)
		}
	}
	fingerprint := ""
	if c.TLS != nil {
		cert, err := panel.EnsureCertificate(filepath.Join(dir, c.TLS.Cert), filepath.Join(dir, c.TLS.Key), append(hosts, "localhost", "127.0.0.1"))
		if err != nil {
			return err
		}
		fingerprint = panel.Fingerprint(cert)
	}
	if err := c.Write(*config); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s\n\n", *config)
	_, port, _ := net.SplitHostPort(c.Listen)
	scheme := "https"
	if c.TLS == nil {
		scheme = "http"
	}
	host := "THIS-MACHINE"
	if len(hosts) > 0 {
		host = hosts[0]
	}
	if c.TLS == nil {
		host, _, _ = net.SplitHostPort(c.Listen)
	}
	fmt.Fprintf(stdout, "address:  %s://%s%s\n", scheme, net.JoinHostPort(host, port), c.Base())
	fmt.Fprintf(stdout, "name:     %s\n", c.Admin.Name)
	fmt.Fprintf(stdout, "password: %s\n", password)
	if fingerprint != "" {
		fmt.Fprintf(stdout, "\nThe page's certificate is the panel's own, so the browser warns once.\nIts SHA-256 fingerprint, to compare with what the browser shows:\n  %s\n", fingerprint)
	}
	return nil
}

// ownAddress is this machine's address on the network it reaches the
// world by: what a browser elsewhere is likely to reach it at.
func ownAddress() string {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func runCmd(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flags("run")
	config := fs.String("config", panel.DefaultFile, "")
	verbose := fs.Bool("v", false, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("run takes no arguments")
	}
	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))
	p, err := panel.Open(*config, web.Files(), log)
	if err != nil {
		return err
	}
	p.SetVersion(version)
	return p.Run(ctx)
}

func passwordCmd(args []string, stdout io.Writer) error {
	fs := flags("password")
	config := fs.String("config", panel.DefaultFile, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("password takes no arguments")
	}
	c, err := panel.ReadConfig(*config)
	if err != nil {
		return err
	}
	password := panel.NewPassword()
	if c.Admin.Hash, err = panel.HashPassword(password); err != nil {
		return err
	}
	if err := c.Write(*config); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "name:     %s\npassword: %s\n", c.Admin.Name, password)
	return nil
}

func addCmd(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flags("add")
	config := fs.String("config", panel.DefaultFile, "")
	name := fs.String("name", "", "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return bad("add takes the line `novra-server panel` printed")
	}
	c, err := panel.ReadConfig(*config)
	if err != nil {
		return err
	}
	store, err := panel.OpenStore(serversFile(*config, c))
	if err != nil {
		return err
	}
	sv, err := panel.Check(ctx, rest[0], *name)
	if err != nil {
		return err
	}
	if sv, err = store.Add(sv); err != nil {
		return err
	}
	panel.Manage(ctx, sv, "this machine")
	fmt.Fprintf(stdout, "added %s (%s)\n", sv.Name, sv.Host)
	return nil
}

// updateDoneCmd writes how an update went, for the page: the watcher the
// installer sets up runs it, as root, when it is done.
func updateDoneCmd(args []string) error {
	fs := flags("update-done")
	config := fs.String("config", panel.DefaultFile, "")
	ok := fs.Bool("ok", false, "")
	ver := fs.String("version", "", "")
	logFile := fs.String("log", "", "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("update-done takes no arguments")
	}
	return panel.WriteUpdateResult(filepath.Dir(*config), *ok, *ver, *logFile)
}

func serversCmd(args []string, stdout io.Writer) error {
	fs := flags("servers")
	config := fs.String("config", panel.DefaultFile, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("servers takes no arguments")
	}
	c, err := panel.ReadConfig(*config)
	if err != nil {
		return err
	}
	store, err := panel.OpenStore(serversFile(*config, c))
	if err != nil {
		return err
	}
	list, err := store.List()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "no servers yet: add one with `novra-panel add LINE`, or on the page")
	}
	for _, sv := range list {
		fmt.Fprintf(stdout, "%-24s %s\n", sv.Name, sv.Host)
	}
	return nil
}

// serversFile is where the configuration at path keeps its servers.
func serversFile(path string, c *panel.Config) string {
	if filepath.IsAbs(c.Servers) {
		return c.Servers
	}
	return filepath.Join(filepath.Dir(path), c.Servers)
}
