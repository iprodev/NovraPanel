// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A reseller signs in to the panel with a name and password of their own
// and sees only their own customers. They are given a credit of traffic
// and a number of customers at most: each customer they add takes their
// quota out of the credit, and what a customer did not use comes back
// when the customer is removed or their quota lowered; what they used
// stays spent, as when their usage is reset. A reseller's customers have
// a quota: no limit is the panel owner's alone to give.

// Reseller is one of the panel's resellers.
type Reseller struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Hash is their password's bcrypt hash.
	Hash string `json:"hash"`
	// Credit is how many bytes they may give their customers in all.
	Credit int64 `json:"credit"`
	// MaxCustomers is how many customers they may have at once; any
	// number if 0.
	MaxCustomers int `json:"max_customers,omitempty"`
	// Servers are the servers they may put customers on; every server
	// if none.
	Servers  []string `json:"servers,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	// Spent is what their customers used and is no longer counted in a
	// quota: of customers removed, and before their usage was reset.
	Spent int64     `json:"spent,omitempty"`
	Note  string    `json:"note,omitempty"`
	Added time.Time `json:"added"`
}

// ErrNoReseller is a reseller the panel does not have.
var ErrNoReseller = errors.New("no such reseller")

// errOverCredit is a change past a reseller's credit or customers.
type errOverCredit struct{ why string }

func (e errOverCredit) Error() string { return e.why }

// Resellers is every reseller, in the order they were added.
func (c *Customers) Resellers() ([]Reseller, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return nil, err
	}
	out := slices.Clone(c.file.Resellers)
	for i := range out {
		out[i].Servers = slices.Clone(out[i].Servers)
	}
	return out, nil
}

// Reseller is one reseller, by ID.
func (c *Customers) Reseller(id string) (Reseller, error) {
	list, err := c.Resellers()
	if err != nil {
		return Reseller{}, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return Reseller{}, ErrNoReseller
}

// ResellerNamed is the reseller who signs in as name.
func (c *Customers) ResellerNamed(name string) (Reseller, bool) {
	list, err := c.Resellers()
	if err != nil {
		return Reseller{}, false
	}
	for _, r := range list {
		if strings.EqualFold(r.Name, name) {
			return r, true
		}
	}
	return Reseller{}, false
}

// AddReseller keeps a new reseller, with an ID of their own.
func (c *Customers) AddReseller(r Reseller, admin string) (Reseller, error) {
	if !customerName.MatchString(r.Name) {
		return Reseller{}, badName{"a reseller's name is letters, digits and . _ - @, 64 at most"}
	}
	if strings.EqualFold(r.Name, admin) {
		return Reseller{}, badName{"that is the panel owner's name"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return Reseller{}, err
	}
	for _, o := range c.file.Resellers {
		if strings.EqualFold(o.Name, r.Name) {
			return Reseller{}, badName{"there is a reseller of that name already"}
		}
	}
	r.ID = randomHex(6)
	r.Added = time.Now().UTC().Truncate(time.Second)
	c.file.Resellers = append(c.file.Resellers, r)
	if err := c.saveLocked(); err != nil {
		c.file.Resellers = c.file.Resellers[:len(c.file.Resellers)-1]
		return Reseller{}, err
	}
	return r, nil
}

// ChangeReseller changes a reseller and keeps it.
func (c *Customers) ChangeReseller(id string, fn func(*Reseller) error) (Reseller, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return Reseller{}, err
	}
	for i := range c.file.Resellers {
		if c.file.Resellers[i].ID != id {
			continue
		}
		was := c.file.Resellers[i]
		was.Servers = slices.Clone(was.Servers)
		if err := fn(&c.file.Resellers[i]); err != nil {
			c.file.Resellers[i] = was
			return Reseller{}, err
		}
		if err := c.saveLocked(); err != nil {
			c.file.Resellers[i] = was
			return Reseller{}, err
		}
		out := c.file.Resellers[i]
		out.Servers = slices.Clone(out.Servers)
		return out, nil
	}
	return Reseller{}, ErrNoReseller
}

// RemoveReseller forgets a reseller; their customers become the panel
// owner's.
func (c *Customers) RemoveReseller(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return err
	}
	i := slices.IndexFunc(c.file.Resellers, func(r Reseller) bool { return r.ID == id })
	if i < 0 {
		return ErrNoReseller
	}
	was := c.file
	was.Resellers = slices.Clone(was.Resellers)
	was.Customers = cloneCustomers(was.Customers)
	c.file.Resellers = slices.Delete(c.file.Resellers, i, i+1)
	for j := range c.file.Customers {
		if c.file.Customers[j].Owner == id {
			c.file.Customers[j].Owner = ""
		}
	}
	if err := c.saveLocked(); err != nil {
		c.file = was
		return err
	}
	return nil
}

// mayUse reports whether the reseller may put customers on server id.
func (r Reseller) mayUse(id string) bool {
	return len(r.Servers) == 0 || slices.Contains(r.Servers, id)
}

// given is what a reseller has given of their credit: what was spent,
// and the quota of each customer of theirs (or what they used, where it
// is more), but except's.
func (p *Panel) given(r Reseller, list []Customer, except string) int64 {
	g := r.Spent
	for _, cu := range list {
		if cu.Owner != r.ID || cu.ID == except {
			continue
		}
		up, down := p.total(cu)
		g += max(cu.Quota, up+down)
	}
	return g
}

// spend adds what a reseller's customer used to what the reseller spent:
// when the customer is removed, or their usage reset.
func (p *Panel) spend(owner string, used int64) {
	if owner == "" || used <= 0 {
		return
	}
	if _, err := p.customers.ChangeReseller(owner, func(r *Reseller) error {
		r.Spent += used
		return nil
	}); err != nil && !errors.Is(err, ErrNoReseller) {
		p.log.Warn("what a reseller spent could not be kept", "err", err)
	}
}

// resellerView is a reseller as the page sees it: no hash.
type resellerView struct {
	Reseller
	Given     int64 `json:"given"`
	Used      int64 `json:"used"`
	Customers int   `json:"customers"`
}

func (p *Panel) resellerView(r Reseller, list []Customer) resellerView {
	v := resellerView{Reseller: r, Given: p.given(r, list, "")}
	v.Hash = ""
	for _, cu := range list {
		if cu.Owner == r.ID {
			v.Customers++
			up, down := p.total(cu)
			v.Used += up + down
		}
	}
	return v
}

// resellerRequest adds or changes a reseller: what is left out stays.
type resellerRequest struct {
	Name         *string   `json:"name,omitempty"`
	Password     *string   `json:"password,omitempty"`
	Credit       *string   `json:"credit,omitempty"`
	MaxCustomers *int      `json:"max_customers,omitempty"`
	Servers      *[]string `json:"servers,omitempty"`
	Disabled     *bool     `json:"disabled,omitempty"`
	Note         *string   `json:"note,omitempty"`
}

func (req resellerRequest) apply(r *Reseller, servers map[string]string) error {
	if req.Name != nil {
		r.Name = strings.TrimSpace(*req.Name)
	}
	if req.Password != nil {
		if utf8.RuneCountInString(*req.Password) < minPassword {
			return badName{fmt.Sprintf("a password is %d letters long at least", minPassword)}
		}
		h, err := HashPassword(*req.Password)
		if err != nil {
			return badName{err.Error()}
		}
		r.Hash = h
	}
	if req.Credit != nil {
		c, err := parseBytes(*req.Credit)
		if err != nil {
			return badName{err.Error()}
		}
		r.Credit = c
	}
	if req.MaxCustomers != nil {
		if *req.MaxCustomers < 0 || *req.MaxCustomers > 100000 {
			return badName{"customers at most is from 0 (any number) to 100000"}
		}
		r.MaxCustomers = *req.MaxCustomers
	}
	if req.Servers != nil {
		var list []string
		for _, id := range *req.Servers {
			if _, ok := servers[id]; !ok {
				return badName{fmt.Sprintf("there is no server %q", id)}
			}
			if !slices.Contains(list, id) {
				list = append(list, id)
			}
		}
		r.Servers = list
	}
	if req.Disabled != nil {
		r.Disabled = *req.Disabled
	}
	if req.Note != nil {
		r.Note = strings.TrimSpace(*req.Note)
	}
	return nil
}

func (p *Panel) listResellers(w http.ResponseWriter, r *http.Request) {
	list, err := p.customers.Resellers()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	customers, err := p.customers.List()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	out := make([]resellerView, 0, len(list))
	for _, rs := range list {
		out = append(out, p.resellerView(rs, customers))
	}
	writeJSON(w, http.StatusOK, out)
}

func (p *Panel) addReseller(w http.ResponseWriter, r *http.Request) {
	var req resellerRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.Password == nil || req.Name == nil {
		fail(w, http.StatusBadRequest, "a reseller needs a name and a password")
		return
	}
	var rs Reseller
	if err := req.apply(&rs, p.serverNames()); err != nil {
		p.customersFailed(w, err)
		return
	}
	c, _ := p.config.get()
	rs, err := p.customers.AddReseller(rs, c.Admin.Name)
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	p.log.Info("a reseller was added", "reseller", rs.Name)
	customers, _ := p.customers.List()
	writeJSON(w, http.StatusCreated, p.resellerView(rs, customers))
}

func (p *Panel) changeReseller(w http.ResponseWriter, r *http.Request) {
	var req resellerRequest
	if !readJSON(w, r, &req) {
		return
	}
	c, _ := p.config.get()
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if !customerName.MatchString(name) || strings.EqualFold(name, c.Admin.Name) {
			fail(w, http.StatusBadRequest, "a reseller's name is letters, digits and . _ - @, 64 at most, and not the owner's")
			return
		}
		if o, ok := p.customers.ResellerNamed(name); ok && o.ID != r.PathValue("id") {
			fail(w, http.StatusConflict, "there is a reseller of that name already")
			return
		}
	}
	names := p.serverNames()
	rs, err := p.customers.ChangeReseller(r.PathValue("id"), func(rs *Reseller) error { return req.apply(rs, names) })
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	p.log.Info("a reseller was changed", "reseller", rs.Name)
	customers, _ := p.customers.List()
	writeJSON(w, http.StatusOK, p.resellerView(rs, customers))
}

func (p *Panel) removeReseller(w http.ResponseWriter, r *http.Request) {
	rs, err := p.customers.Reseller(r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	if err := p.customers.RemoveReseller(rs.ID); err != nil {
		p.customersFailed(w, err)
		return
	}
	p.log.Info("a reseller was removed; their customers are the owner's", "reseller", rs.Name)
	w.WriteHeader(http.StatusNoContent)
}

// whoKey carries, in a request's context, who signed in: "" the panel's
// owner, else a reseller's ID.
type whoKey struct{}

// resellerOf is the reseller a request was made by; "" for the owner.
func resellerOf(r *http.Request) string {
	who, _ := r.Context().Value(whoKey{}).(string)
	return who
}

// signedInAs says who a request was made by: "" the owner, else a
// reseller's ID; false if nobody who may still sign in.
func (p *Panel) signedInAs(r *http.Request) (string, bool) {
	c, err := p.config.get()
	if err != nil {
		return "", false
	}
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return "", false
	}
	return p.signIns.check(ck.Value, func(who string) (string, bool) {
		if who == "" {
			return c.Admin.Hash, true
		}
		rs, err := p.customers.Reseller(who)
		if err != nil || rs.Disabled {
			return "", false
		}
		return rs.Hash, true
	})
}

// anyone lets the owner and resellers in, the context saying who.
func (p *Panel) anyone(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, ok := p.signedInAs(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "sign in first")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), whoKey{}, who)))
	}
}

// meView is who is signed in, as the page sees it.
type meView struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Role is "owner" or "reseller".
	Role string `json:"role"`
	// For a reseller: their credit, what of it they gave, their
	// customers and how many they may have, and the servers they may put
	// them on.
	Credit       int64        `json:"credit,omitempty"`
	Given        int64        `json:"given,omitempty"`
	Customers    int          `json:"customers,omitempty"`
	MaxCustomers int          `json:"max_customers,omitempty"`
	Servers      []serverName `json:"servers,omitempty"`
}

type serverName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (p *Panel) meOf(who string) (meView, error) {
	c, _ := p.config.get()
	if who == "" {
		return meView{Name: c.Admin.Name, Version: p.version, Role: "owner"}, nil
	}
	rs, err := p.customers.Reseller(who)
	if err != nil {
		return meView{}, err
	}
	list, err := p.customers.List()
	if err != nil {
		return meView{}, err
	}
	v := meView{Name: rs.Name, Version: p.version, Role: "reseller", Credit: rs.Credit, Given: p.given(rs, list, ""), MaxCustomers: rs.MaxCustomers, Servers: []serverName{}}
	for _, cu := range list {
		if cu.Owner == rs.ID {
			v.Customers++
		}
	}
	if servers, err := p.store.List(); err == nil {
		for _, sv := range servers {
			if rs.mayUse(sv.ID) {
				v.Servers = append(v.Servers, serverName{ID: sv.ID, Name: sv.Name})
			}
		}
	}
	return v, nil
}
