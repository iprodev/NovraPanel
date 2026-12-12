// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// A customer is one person the panel serves, on as many of its servers as
// they are given: one key on all of them, so one link reaches them all;
// one quota, one end and one number of devices, what they use on every
// server counted together. On each server the customer is a user of the
// same name, whose quota the panel keeps to what is left of the
// customer's, so that the servers turn them away when it is used up.

// Customer is one of the panel's customers.
type Customer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Key is the customer's private key, in hexadecimal, the same on
	// every server.
	Key string `json:"key"`
	// Quota is how many bytes they may move in all, on every server
	// together; any number if 0.
	Quota int64 `json:"quota,omitempty"`
	// Expires is when their access ends, as servers take it: a date, or
	// a time; never if empty.
	Expires  string `json:"expires,omitempty"`
	Devices  int    `json:"devices,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	Note     string `json:"note,omitempty"`
	// Servers are the IDs of the servers they are on.
	Servers []string `json:"servers"`
	// Token names their page, and their subscription.
	Token string    `json:"token"`
	Added time.Time `json:"added"`
	// Before is what they used on servers they are no longer on.
	Before int64 `json:"before,omitempty"`
	// Owner is the reseller whose customer they are; "" the panel
	// owner's.
	Owner string `json:"owner,omitempty"`
}

// ErrNoCustomer is a customer the panel does not have.
var ErrNoCustomer = errors.New("no such customer")

// ErrSameCustomer is a name another customer has.
var ErrSameCustomer = errors.New("there is a customer of that name already")

// customerName is what a user's name may be on a server.
var customerName = regexp.MustCompile(`^[\p{L}\p{N}._@-]{1,64}$`)

// Customers keeps the customers in a file, read again when it changes,
// with the secret path their pages are under.
type Customers struct {
	path string
	mu   sync.Mutex
	at   time.Time
	size int64
	file customersFile
}

type customersFile struct {
	// SubPath is the secret path the customers' pages are under: a page
	// is at /SubPath/TOKEN. It is not the page's own secret path, which
	// customers are not given.
	SubPath   string     `json:"sub_path"`
	Customers []Customer `json:"customers"`
	// Plans are what new customers start with; none (nil), the default
	// ones.
	Plans []Plan `json:"plans,omitempty"`
	// Resellers sign in with their own names and keep customers of
	// their own.
	Resellers []Reseller `json:"resellers,omitempty"`
}

// OpenCustomers opens the file of customers at path; a file that is not
// there is a panel with none, whose file is written (by the running
// panel, so that it is the panel's) when the first is added.
func OpenCustomers(path string) (*Customers, error) {
	c := &Customers{path: path}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Customers) loadLocked() error {
	fi, err := os.Stat(c.path)
	if errors.Is(err, os.ErrNotExist) {
		c.at, c.size = time.Time{}, 0
		return nil
	}
	if err != nil {
		return err
	}
	if !c.at.IsZero() && fi.ModTime().Equal(c.at) && fi.Size() == c.size {
		return nil
	}
	b, err := os.ReadFile(c.path)
	if err != nil {
		return err
	}
	var f customersFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("%s: %w", c.path, err)
	}
	c.file, c.at, c.size = f, fi.ModTime(), fi.Size()
	return nil
}

func (c *Customers) saveLocked() error {
	if c.file.Customers == nil {
		c.file.Customers = []Customer{}
	}
	b, err := json.MarshalIndent(c.file, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(c.path, append(b, '\n')); err != nil {
		return err
	}
	if fi, err := os.Stat(c.path); err == nil {
		c.at, c.size = fi.ModTime(), fi.Size()
	}
	return nil
}

// SubPath is the secret path the customers' pages are under, without
// slashes.
func (c *Customers) SubPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
	return c.file.SubPath
}

// List is every customer, in the order they were added.
func (c *Customers) List() ([]Customer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return nil, err
	}
	return cloneCustomers(c.file.Customers), nil
}

func cloneCustomers(list []Customer) []Customer {
	out := slices.Clone(list)
	for i := range out {
		out[i].Servers = slices.Clone(out[i].Servers)
	}
	return out
}

// Get is one customer, by ID.
func (c *Customers) Get(id string) (Customer, error) {
	return c.find(func(cu Customer) bool { return cu.ID == id })
}

// ByToken is the customer whose page token is.
func (c *Customers) ByToken(token string) (Customer, error) {
	if token == "" {
		return Customer{}, ErrNoCustomer
	}
	return c.find(func(cu Customer) bool { return cu.Token == token })
}

func (c *Customers) find(match func(Customer) bool) (Customer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return Customer{}, err
	}
	for _, cu := range c.file.Customers {
		if match(cu) {
			cu.Servers = slices.Clone(cu.Servers)
			return cu, nil
		}
	}
	return Customer{}, ErrNoCustomer
}

// Add keeps a new customer, with an ID, a key and a page token of their
// own.
func (c *Customers) Add(cu Customer) (Customer, error) {
	if !customerName.MatchString(cu.Name) || cu.Name == "keyless" {
		return Customer{}, badName{"a customer's name is letters, digits and . _ - @, 64 at most"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return Customer{}, err
	}
	for _, o := range c.file.Customers {
		if strings.EqualFold(o.Name, cu.Name) {
			return Customer{}, ErrSameCustomer
		}
	}
	if c.file.SubPath == "" {
		c.file.SubPath = strings.Trim(NewBasePath(), "/")
	}
	cu.ID = randomHex(6)
	if cu.Key == "" {
		cu.Key = randomHex(32)
	}
	cu.Token = newToken()
	cu.Added = time.Now().UTC().Truncate(time.Second)
	if cu.Servers == nil {
		cu.Servers = []string{}
	}
	c.file.Customers = append(c.file.Customers, cu)
	if err := c.saveLocked(); err != nil {
		c.file.Customers = c.file.Customers[:len(c.file.Customers)-1]
		return Customer{}, err
	}
	return cu, nil
}

// Change changes a customer and keeps it.
func (c *Customers) Change(id string, fn func(*Customer) error) (Customer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return Customer{}, err
	}
	for i := range c.file.Customers {
		if c.file.Customers[i].ID != id {
			continue
		}
		was := c.file.Customers[i]
		was.Servers = slices.Clone(was.Servers)
		if err := fn(&c.file.Customers[i]); err != nil {
			c.file.Customers[i] = was
			return Customer{}, err
		}
		if err := c.saveLocked(); err != nil {
			c.file.Customers[i] = was
			return Customer{}, err
		}
		out := c.file.Customers[i]
		out.Servers = slices.Clone(out.Servers)
		return out, nil
	}
	return Customer{}, ErrNoCustomer
}

// Remove forgets a customer.
func (c *Customers) Remove(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return err
	}
	i := slices.IndexFunc(c.file.Customers, func(cu Customer) bool { return cu.ID == id })
	if i < 0 {
		return ErrNoCustomer
	}
	was := cloneCustomers(c.file.Customers)
	c.file.Customers = slices.Delete(c.file.Customers, i, i+1)
	if err := c.saveLocked(); err != nil {
		c.file.Customers = was
		return err
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// newToken names a customer's page: long enough not to be guessed.
func newToken() string {
	b := make([]byte, 18)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// EnsureSubPath makes the secret path the customers' pages and the join
// addresses are under, where there is none yet, and returns it.
func (c *Customers) EnsureSubPath() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return "", err
	}
	if c.file.SubPath == "" {
		c.file.SubPath = strings.Trim(NewBasePath(), "/")
		if err := c.saveLocked(); err != nil {
			return "", err
		}
	}
	return c.file.SubPath, nil
}

// snapshot is the customers' file as it is, for a backup.
func (c *Customers) snapshot() (customersFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return customersFile{}, err
	}
	f := c.file
	f.Customers = cloneCustomers(f.Customers)
	return f, nil
}

// replace puts a backup's customers in the place of every customer.
func (c *Customers) replace(f customersFile) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.file = f
	return c.saveLocked()
}
