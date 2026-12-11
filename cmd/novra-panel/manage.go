// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/novracore/certs"
	"github.com/iprodev/novrapanel/internal/panel"
)

// installURL is where the installer of the latest release is.
const installURL = "https://github.com/iprodev/NovraPanel/releases/latest/download/install.sh"

const restartNote = "Restart the panel for it to take this: systemctl restart novra-panel"

// infoCmd says where the panel is, and who signs in.
func infoCmd(args []string, stdout io.Writer) error {
	fs := flags("info")
	config := fs.String("config", panel.DefaultFile, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("info takes no arguments")
	}
	c, err := panel.ReadConfig(*config)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "address:  %s\n", pageAddress(c, *config))
	fmt.Fprintf(stdout, "name:     %s\n", c.Admin.Name)
	if c.TLS != nil {
		fmt.Fprintf(stdout, "certificate: %s\n", certificateKind(c, *config))
	}
	return nil
}

// pageAddress is where a browser reaches the page.
func pageAddress(c *panel.Config, config string) string {
	host, port, _ := net.SplitHostPort(c.Listen)
	scheme := "https"
	if c.TLS == nil {
		scheme = "http"
	} else if leaf := certName(c, config); leaf != "" {
		host = leaf
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		if a := ownAddress(); a != "" {
			host = a
		} else {
			host = "THIS-MACHINE"
		}
	}
	return fmt.Sprintf("%s://%s%s", scheme, net.JoinHostPort(host, port), c.Base())
}

// certName is the name a certificate from Let's Encrypt is for, if the
// page has one.
func certName(c *panel.Config, config string) string {
	if c.TLS == nil {
		return ""
	}
	dir := filepath.Join(filepath.Dir(config), panel.CertsDir)
	list, _ := certs.List(dir)
	for _, cert := range list {
		if cert.CertFile == c.TLS.Cert || cert.CertFile == filepath.Join(filepath.Dir(config), c.TLS.Cert) {
			return cert.Name
		}
	}
	return ""
}

func certificateKind(c *panel.Config, config string) string {
	if name := certName(c, config); name != "" {
		return "from Let's Encrypt, for " + name
	}
	return "the panel's own (the browser warns once)"
}

// setCmd changes the panel's port, path, or who signs in.
func setCmd(args []string, stdout io.Writer) error {
	fs := flags("set")
	config := fs.String("config", panel.DefaultFile, "")
	port := fs.Int("port", 0, "")
	path := fs.String("path", "", "")
	admin := fs.String("admin", "", "")
	newPassword := fs.Bool("password", false, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("set takes no arguments")
	}
	c, err := panel.ReadConfig(*config)
	if err != nil {
		return err
	}
	changed := []string{}
	if *port != 0 {
		host, old, _ := net.SplitHostPort(c.Listen)
		if strconv.Itoa(*port) != old {
			if *port < 1 || *port > 65535 {
				return bad("%d is not a port", *port)
			}
			if !portFree(net.JoinHostPort(host, strconv.Itoa(*port))) {
				return fmt.Errorf("TCP port %d is taken on this machine", *port)
			}
			c.Listen = net.JoinHostPort(host, strconv.Itoa(*port))
			changed = append(changed, "the port")
		}
	}
	switch *path {
	case "":
	case "random":
		c.BasePath = panel.NewBasePath()
		changed = append(changed, "the path")
	default:
		c.BasePath = "/" + strings.Trim(*path, "/") + "/"
		if c.BasePath == "//" {
			c.BasePath = ""
		}
		changed = append(changed, "the path")
	}
	if *admin != "" {
		c.Admin.Name = *admin
		changed = append(changed, "the name")
	}
	password := ""
	if *newPassword {
		password = panel.NewPassword()
		if c.Admin.Hash, err = panel.HashPassword(password); err != nil {
			return err
		}
		changed = append(changed, "the password")
	}
	if len(changed) == 0 {
		return bad("say what to change: -port, -path (or -path random), -admin, -password")
	}
	if err := c.Write(*config); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "address:  %s\nname:     %s\n", pageAddress(c, *config), c.Admin.Name)
	if password != "" {
		fmt.Fprintf(stdout, "password: %s\n", password)
	}
	if strings.Contains(strings.Join(changed, ","), "port") {
		fmt.Fprintln(stdout, restartNote)
	}
	return nil
}

// certCmd gets a certificate from Let's Encrypt for the page, for a name or
// for this machine's address, and lists and renews them.
func certCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return bad("cert get, list or renew")
	}
	sub, args := args[0], args[1:]
	fs := flags("cert " + sub)
	config := fs.String("config", panel.DefaultFile, "")
	dir := func() string { return filepath.Join(filepath.Dir(*config), panel.CertsDir) }
	switch sub {
	case "get":
		email := fs.String("email", "", "")
		challenge := fs.String("challenge", "", "")
		webroot := fs.String("webroot", "", "")
		staging := fs.Bool("staging", false, "")
		ca := fs.String("ca", "", "")
		rest, err := parse(fs, args)
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return bad("cert get takes the name or IP address the certificate is for")
		}
		r := certs.Request{Name: rest[0], Email: *email, Challenge: *challenge, Webroot: *webroot, CA: *ca}
		if *staging {
			r.CA = certs.LetsEncryptStaging
		}
		if err := r.Check(); err != nil {
			return bad("%v", err)
		}
		if *challenge == "" && !portFree(r.HTTPAddr) && portFree(r.TLSAddr) {
			r.Challenge = certs.TLS
		}
		c, err := panel.ReadConfig(*config)
		if err != nil {
			return err
		}
		fmt.Fprintf(stderr, "Asking Let's Encrypt for a certificate for %s...\n", r.Name)
		gctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		cert, err := certs.Obtain(gctx, dir(), r, certs.Options{})
		if err != nil {
			return err
		}
		ownTree(dir(), *config)
		c.TLS = &panel.TLS{Cert: cert.CertFile, Key: cert.KeyFile}
		if err := c.Write(*config); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "The page has a certificate from Let's Encrypt for %s, until %s; the panel renews it.\naddress:  %s\n%s\n",
			cert.Name, cert.NotAfter.Local().Format("2006-01-02"), pageAddress(c, *config), restartNote)
		return nil
	case "list":
		if rest, err := parse(fs, args); err != nil {
			return err
		} else if len(rest) > 0 {
			return bad("cert list takes no arguments")
		}
		list, err := certs.List(dir())
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Fprintln(stdout, "No certificates from Let's Encrypt: novra-panel cert get NAME gets one.")
		}
		for _, c := range list {
			fmt.Fprintf(stdout, "%-30s until %s\n", c.Name, c.NotAfter.Local().Format("2006-01-02 15:04"))
		}
		return nil
	case "renew":
		force := fs.Bool("force", false, "")
		if _, err := parse(fs, args); err != nil {
			return err
		}
		o := certs.Options{}
		if *force {
			o.Now = func() time.Time { return time.Now().Add(100 * 365 * 24 * time.Hour) }
		}
		renewed, err := certs.RenewDue(ctx, dir(), o)
		for _, c := range renewed {
			fmt.Fprintf(stdout, "renewed %s\n", c.Name)
		}
		ownTree(dir(), *config)
		return err
	}
	return bad("there is no command cert %s", sub)
}

// ownTree gives what is under dir the owner of the configuration, so that
// the panel, which runs as that user, renews it.
func ownTree(dir, config string) {
	filepath.Walk(dir, func(path string, _ os.FileInfo, err error) error {
		if err == nil {
			panel.SameOwner(path, config)
		}
		return nil
	})
}

func portFree(addr string) bool {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// freePort is the first of the ports that is free here, or one at random
// above 20000.
func freePort(ports ...int) int {
	for _, p := range ports {
		if p > 0 && portFree(":"+strconv.Itoa(p)) {
			return p
		}
	}
	for range 200 {
		if p := 20000 + rand.IntN(40000); portFree(":" + strconv.Itoa(p)) {
			return p
		}
	}
	return 0
}

// terminal reports whether f is a terminal.
func terminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// menu is the panel's menu, as people who manage a machine from a phone's
// terminal like it.
type menu struct {
	ctx         context.Context
	in          *bufio.Reader
	out, errOut io.Writer
	config      string
	systemd     bool
	done        bool
	system      func(name string, args ...string) error
}

func menuCmd(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flags("menu")
	config := fs.String("config", panel.DefaultFile, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return bad("menu takes no arguments")
	}
	if _, err := os.Stat(*config); err != nil {
		return fmt.Errorf("%s: %w (install the panel first: curl -fsSL %s | sudo sh)", *config, err, installURL)
	}
	_, err := exec.LookPath("systemctl")
	m := &menu{ctx: ctx, in: bufio.NewReader(stdin), out: stdout, errOut: stderr, config: *config, systemd: err == nil,
		system: func(name string, args ...string) error {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
			return cmd.Run()
		}}
	return m.run()
}

func (m *menu) ask(question, def string) string {
	if def != "" {
		fmt.Fprintf(m.out, "%s [%s]: ", question, def)
	} else {
		fmt.Fprintf(m.out, "%s: ", question)
	}
	line, err := m.in.ReadString('\n')
	if err != nil && line == "" {
		m.done = true
		fmt.Fprintln(m.out)
		return ""
	}
	if line = strings.TrimSpace(line); line == "" {
		return def
	}
	return line
}

func (m *menu) yes(question string) bool {
	a := strings.ToLower(m.ask(question+" (y/n)", "n"))
	return a == "y" || a == "yes"
}

func (m *menu) do(args ...string) {
	args = append(args, "-config", m.config)
	if err := dispatch(m.ctx, args, m.out, m.errOut); err != nil {
		fmt.Fprintln(m.errOut, "novra-panel:", err)
	}
}

func (m *menu) restart() {
	if m.systemd && m.yes("Restart the panel now?") {
		if err := m.system("systemctl", "restart", "novra-panel"); err != nil {
			fmt.Fprintln(m.errOut, "systemctl:", err)
		}
	}
}

func (m *menu) run() error {
	for !m.done {
		fmt.Fprintf(m.out, "\nnovra-panel %s\n", version)
		m.do("info")
		fmt.Fprintln(m.out, `
  1. Change the port
  2. Change the secret path (a new one at random, or yours)
  3. Change the name who signs in
  4. A new password
  5. A certificate from Let's Encrypt (for a domain name, or this machine's address)
  6. The servers in the panel
  7. Restart the panel
  8. Its last log lines
  9. Update to the latest release
 10. Uninstall
  0. Leave`)
		switch m.ask("Choose", "") {
		case "1":
			if p := m.ask("The new port", strconv.Itoa(freePort(2053, 8443, 9443))); p != "" {
				m.do("set", "-port", p)
				m.restart()
			}
		case "2":
			if p := m.ask("The new path (letters and digits; random for one at random; / for none)", "random"); p != "" {
				m.do("set", "-path", p)
			}
		case "3":
			if n := m.ask("The new name", ""); n != "" {
				m.do("set", "-admin", n)
			}
		case "4":
			if m.yes("Make a new password? Whoever is signed in is signed out") {
				m.do("set", "-password")
			}
		case "5":
			name := m.ask("For which domain name or address (the domain must point here)", ownAddress())
			if name == "" {
				continue
			}
			args := []string{"cert", "get", name}
			switch m.ask("Proven by: 1. HTTP on port 80 (it must be free)  2. TLS on port 443 (free)  3. a website on port 80 (its directory)", "1") {
			case "2":
				args = append(args, "-challenge", "tls")
			case "3":
				args = append(args, "-challenge", "webroot", "-webroot", m.ask("The website's directory", "/var/www/html"))
			default:
				args = append(args, "-challenge", "http")
			}
			m.do(args...)
			m.restart()
		case "6":
			m.do("servers")
		case "7":
			if m.systemd {
				m.system("systemctl", "restart", "novra-panel")
			}
		case "8":
			m.system("journalctl", "-u", "novra-panel", "-n", "40", "--no-pager")
		case "9":
			m.system("sh", "-c", "curl -fsSL "+installURL+" | sh")
		case "10":
			if m.yes("Uninstall the panel?") {
				m.system("sh", "-c", "curl -fsSL "+installURL+" | sh -s -- -uninstall")
				return nil
			}
		case "0", "q", "exit":
			return nil
		case "":
		default:
			fmt.Fprintln(m.out, "Give a number from the list.")
		}
	}
	return nil
}
