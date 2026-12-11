// SPDX-License-Identifier: AGPL-3.0-or-later

// Package panel is NovraPanel: a web page from which the users of several
// Novra servers are managed, through each server's management API.
package panel

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// DefaultFile is where the panel's configuration is unless told otherwise.
const DefaultFile = "/etc/novra-panel/config.json"

// DefaultListen is where the panel answers unless told otherwise.
const DefaultListen = ":7443"

// Config is the panel's configuration file.
type Config struct {
	// Listen is the address the page is served on.
	Listen string `json:"listen"`
	// TLS serves the page over HTTPS with the certificate in these files,
	// beside the configuration; a certificate of the panel's own is made
	// if they are not there. Without it the page is plain HTTP, which is
	// allowed on the loopback alone, behind a proxy that adds TLS.
	TLS *TLS `json:"tls,omitempty"`
	// Admin is who may sign in.
	Admin Admin `json:"admin"`
	// Servers is the file the servers are kept in, beside the
	// configuration unless it is a full path.
	Servers string `json:"servers"`
	// Customers is the file the customers are kept in, beside the
	// servers' unless given.
	Customers string `json:"customers,omitempty"`
	// BasePath is the page's secret path, "/a1b2c3d4e5f6/": the page and
	// its API answer under it alone, and anything else is not found, as
	// 3x-ui's webBasePath. "/" (or none) is the page at the root.
	BasePath string `json:"base_path,omitempty"`
}

// CustomersFile is the file the customers are kept in: beside the
// servers'.
func (c *Config) CustomersFile() string {
	if c.Customers != "" {
		return c.Customers
	}
	if dir := filepath.Dir(c.Servers); c.Servers != "" && dir != "." {
		return filepath.Join(dir, "customers.json")
	}
	return "customers.json"
}

// Base is the page's path, with a slash at each end.
func (c *Config) Base() string {
	b := strings.Trim(c.BasePath, "/")
	if b == "" {
		return "/"
	}
	return "/" + b + "/"
}

// NewBasePath makes a secret path for the page: twelve letters and digits.
func NewBasePath() string {
	const letters = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 12)
	rand.Read(b)
	for i, c := range b {
		b[i] = letters[int(c)%len(letters)]
	}
	return "/" + string(b) + "/"
}

// TLS names the page's certificate and key files.
type TLS struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

// Admin is the one who signs in: a name, and the bcrypt hash of the
// password.
type Admin struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}

// Validate says what is wrong with c, if anything.
func (c *Config) Validate() error {
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil || port == "" {
		return fmt.Errorf("listen: %q is not an address with a port", c.Listen)
	}
	if c.TLS == nil && !loopback(host) {
		return errors.New("listen: without tls the panel answers on the loopback alone (127.0.0.1), behind a proxy that adds TLS: a password is not sent in the clear")
	}
	if c.TLS != nil && (c.TLS.Cert == "" || c.TLS.Key == "") {
		return errors.New("tls: cert and key are needed")
	}
	if c.Admin.Name == "" || c.Admin.Hash == "" {
		return errors.New("admin: a name and a password hash are needed")
	}
	if _, err := bcrypt.Cost([]byte(c.Admin.Hash)); err != nil {
		return fmt.Errorf("admin: the hash is not bcrypt: %w", err)
	}
	if c.Servers == "" {
		return errors.New("servers: the file is needed")
	}
	if b := strings.Trim(c.BasePath, "/"); b != "" {
		for _, r := range b {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return fmt.Errorf("base_path: %q may hold letters, digits, - and _ alone", c.BasePath)
			}
		}
		if b == "api" || b == "assets" {
			return fmt.Errorf("base_path: %q is a name the page uses", c.BasePath)
		}
	}
	return nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ReadConfig reads and checks a configuration file.
func ReadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

// Write writes c to path, keeping the file's owner where it was there.
func (c *Config) Write(path string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(b, '\n'))
}

// beside resolves a file named in the configuration at path.
func beside(path, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(filepath.Dir(path), name)
}

// HashPassword is the bcrypt hash a password is kept as.
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// NewPassword makes a password to be read off a screen and typed on a
// phone: letters and digits that are not mistaken for one another, in
// four groups.
func NewPassword() string {
	const letters = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 16)
	rand.Read(b)
	var s strings.Builder
	for i, c := range b {
		if i > 0 && i%4 == 0 {
			s.WriteByte('-')
		}
		s.WriteByte(letters[int(c)%len(letters)])
	}
	return s.String()
}

// configFile is the configuration as it now is on disk, read again when
// it changes: the commands change it (a new password) beside a running
// panel.
type configFile struct {
	path string
	mu   sync.Mutex
	at   time.Time
	size int64
	c    *Config
}

func (f *configFile) get() (*Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fi, err := os.Stat(f.path)
	if err != nil {
		if f.c != nil {
			return f.c, nil
		}
		return nil, err
	}
	if f.c == nil || !fi.ModTime().Equal(f.at) || fi.Size() != f.size {
		c, err := ReadConfig(f.path)
		if err != nil {
			if f.c != nil {
				return f.c, nil // what it was, until the file is right again
			}
			return nil, err
		}
		f.c, f.at, f.size = c, fi.ModTime(), fi.Size()
	}
	return f.c, nil
}

// change applies fn to the configuration and writes it.
func (f *configFile) change(fn func(c *Config)) error {
	if _, err := f.get(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c := *f.c
	fn(&c)
	if err := c.Write(f.path); err != nil {
		return err
	}
	f.c = &c
	if fi, err := os.Stat(f.path); err == nil {
		f.at, f.size = fi.ModTime(), fi.Size()
	}
	return nil
}
