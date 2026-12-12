// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// remoteUser is a user as a server's API shows it.
type remoteUser struct {
	Name      string         `json:"name"`
	Quota     int64          `json:"quota"`
	Up        int64          `json:"up"`
	Down      int64          `json:"down"`
	Used      int64          `json:"used"`
	Expires   string         `json:"expires,omitempty"`
	ExpiresAt time.Time      `json:"expires_at,omitzero"`
	Disabled  bool           `json:"disabled"`
	Devices   int            `json:"devices,omitempty"`
	Online    []remoteOnline `json:"online,omitempty"`
	State     string         `json:"state"`
	Link      string         `json:"link,omitempty"`
}

type remoteOnline struct {
	Device string    `json:"device"`
	Ways   []string  `json:"ways"`
	From   []string  `json:"from,omitempty"`
	Since  time.Time `json:"since"`
}

// seen is what the panel last knew of a customer on a server.
type seen struct {
	user remoteUser
	ok   bool // the server had the user
	err  string
	at   time.Time
}

// syncEvery is how often the panel brings its customers' servers in line
// with them, and counts what they used.
const syncEvery = 30 * time.Second

// sync is the customers' state on their servers.
type syncState struct {
	mu    sync.Mutex
	runMu sync.Mutex // one sync at a time
	last  time.Time
	// seen, by customer ID and server ID.
	seen map[string]map[string]seen
}

func (st *syncState) get(customer, server string) (seen, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.seen[customer][server]
	return s, ok
}

func (st *syncState) put(customer, server string, s seen) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.seen == nil {
		st.seen = map[string]map[string]seen{}
	}
	if st.seen[customer] == nil {
		st.seen[customer] = map[string]seen{}
	}
	st.seen[customer][server] = s
}

func (st *syncState) forget(customer, server string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.seen[customer], server)
}

// total is what a customer has used on every server, as last known.
func (p *Panel) total(cu Customer) (up, down int64) {
	up = cu.Before
	for _, id := range cu.Servers {
		if s, ok := p.sync.get(cu.ID, id); ok && s.ok {
			up += s.user.Up
			down += s.user.Down
		}
	}
	return up, down
}

// wantOn is the user a customer is on one server: their quota there what
// they used there and what is left of the customer's in all.
func (p *Panel) wantOn(cu Customer, usedThere int64) (quota int64) {
	if cu.Quota <= 0 {
		return 0
	}
	up, down := p.total(cu)
	left := max(cu.Quota-up-down, 0)
	quota = usedThere + left
	if quota == 0 {
		quota = 1 // nothing left and nothing used: 0 would be no limit
	}
	return quota
}

// syncCustomers brings every customer's servers in line with them: the
// user there made where it is not, and given the customer's end, devices,
// state and what is left of their quota; and counts what each used.
func (p *Panel) syncCustomers(ctx context.Context) {
	p.sync.runMu.Lock()
	defer p.sync.runMu.Unlock()
	customers, err := p.customers.List()
	if err != nil {
		p.log.Error("the customers cannot be read", "err", err)
		return
	}
	servers, err := p.store.List()
	if err != nil {
		return
	}
	byID := map[string]Server{}
	for _, sv := range servers {
		byID[sv.ID] = sv
	}
	// Every server a customer is on, asked once.
	users := map[string]map[string]remoteUser{}
	errs := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for id := range byID {
		if !slices.ContainsFunc(customers, func(c Customer) bool { return slices.Contains(c.Servers, id) }) {
			continue
		}
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, statusTimeout)
			defer cancel()
			raw, err := p.remote(byID[id]).Do(cctx, http.MethodGet, "/api/users", nil)
			var list []remoteUser
			if err == nil {
				err = json.Unmarshal(raw, &list)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs[id] = err.Error()
				return
			}
			m := map[string]remoteUser{}
			for _, u := range list {
				m[u.Name] = u
			}
			users[id] = m
		})
	}
	wg.Wait()
	now := time.Now()
	p.countUsage(users, customers, now)
	for _, cu := range customers {
		for _, id := range cu.Servers {
			if _, ok := byID[id]; !ok {
				continue
			}
			if e, failed := errs[id]; failed {
				old, _ := p.sync.get(cu.ID, id)
				old.err = e
				p.sync.put(cu.ID, id, old)
				continue
			}
			u, ok := users[id][cu.Name]
			p.sync.put(cu.ID, id, seen{user: u, ok: ok, at: now})
		}
		for _, id := range cu.Servers {
			sv, known := byID[id]
			if !known {
				continue
			}
			if _, failed := errs[id]; failed {
				continue
			}
			if err := p.bringInLine(ctx, sv, cu, users[id][cu.Name]); err != nil {
				s, _ := p.sync.get(cu.ID, id)
				s.err = err.Error()
				p.sync.put(cu.ID, id, s)
			}
		}
	}
	p.sync.mu.Lock()
	p.sync.last = now
	p.sync.mu.Unlock()
}

// bringInLine makes the customer's user on sv as it should be: made if it
// is not there; changed where it differs.
func (p *Panel) bringInLine(ctx context.Context, sv Server, cu Customer, u remoteUser) error {
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	quota := p.wantOn(cu, u.Up+u.Down)
	if u.Name == "" {
		req := map[string]any{"name": cu.Name, "key": cu.Key, "quota": quota, "expires": cu.Expires, "devices": cu.Devices, "note": "NovraPanel"}
		raw, err := p.remote(sv).Do(ctx, http.MethodPost, "/api/users", req)
		if err != nil {
			return err
		}
		var made remoteUser
		json.Unmarshal(raw, &made)
		if cu.Disabled {
			if _, err := p.remote(sv).Do(ctx, http.MethodPatch, "/api/users/"+url.PathEscape(cu.Name), map[string]any{"disabled": true}); err != nil {
				return err
			}
			made.Disabled = true
		}
		p.sync.put(cu.ID, sv.ID, seen{user: made, ok: true, at: time.Now()})
		return nil
	}
	change := map[string]any{}
	if u.Quota != quota && quotaOff(u.Quota, quota, cu.Quota) {
		change["quota"] = quota
	}
	if u.Expires != cu.Expires {
		change["expires"] = cu.Expires
	}
	if u.Devices != cu.Devices {
		change["devices"] = cu.Devices
	}
	if u.Disabled != cu.Disabled {
		change["disabled"] = cu.Disabled
	}
	if len(change) == 0 {
		return nil
	}
	raw, err := p.remote(sv).Do(ctx, http.MethodPatch, "/api/users/"+url.PathEscape(cu.Name), change)
	if err != nil {
		return err
	}
	var now remoteUser
	if json.Unmarshal(raw, &now) == nil && now.Name != "" {
		p.sync.put(cu.ID, sv.ID, seen{user: now, ok: true, at: time.Now()})
	}
	return nil
}

// quotaOff reports whether a server's quota for a customer is far enough
// from what it should be to be changed: always where little is left, else
// by a hundredth of the customer's quota, so that servers in use together
// are not written to at every count.
func quotaOff(has, want, quota int64) bool {
	if has == 0 || want <= has {
		return true // none yet, or less is left than the server lets
	}
	return want-has >= max(quota/100, 1)
}

// customerView is a customer as the page sees it.
type customerView struct {
	Customer
	Up    int64  `json:"up"`
	Down  int64  `json:"down"`
	Used  int64  `json:"used"`
	State string `json:"state"`
	// ExpiresAt is the moment Expires means.
	ExpiresAt time.Time        `json:"expires_at,omitzero"`
	On        []customerServer `json:"on"`
	Online    []customerOnline `json:"online,omitempty"`
	// Page is the path of their page, under the panel's address.
	Page string `json:"page"`
	// Pin, where the page's certificate is its own, is its SHA-256, for
	// the page's address to carry (#pin=) so that the app trusts it.
	Pin  string `json:"pin,omitempty"`
	Link string `json:"link,omitempty"`
	// OwnerName is the name of the reseller whose customer they are.
	OwnerName string `json:"owner_name,omitempty"`
}

type customerServer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Used  int64  `json:"used"`
	State string `json:"state,omitempty"`
	Error string `json:"error,omitempty"`
}

type customerOnline struct {
	Server string `json:"server"`
	remoteOnline
}

func (p *Panel) customerView(cu Customer, names map[string]string) customerView {
	v := customerView{Customer: cu, Page: "/" + p.customers.SubPath() + "/" + cu.Token, Pin: p.pin()}
	v.Key = "" // the page is not given it
	v.Up, v.Down = p.total(cu)
	v.Used = v.Up + v.Down
	for _, id := range cu.Servers {
		on := customerServer{ID: id, Name: names[id]}
		if s, ok := p.sync.get(cu.ID, id); ok {
			on.Used, on.State, on.Error = s.user.Used, s.user.State, s.err
			if s.ok {
				for _, o := range s.user.Online {
					v.Online = append(v.Online, customerOnline{Server: names[id], remoteOnline: o})
				}
				if v.ExpiresAt.IsZero() {
					v.ExpiresAt = s.user.ExpiresAt
				}
			}
		}
		v.On = append(v.On, on)
	}
	if v.ExpiresAt.IsZero() && cu.Expires != "" {
		if t, err := parseExpires(cu.Expires); err == nil {
			v.ExpiresAt = t
		}
	}
	switch {
	case cu.Disabled:
		v.State = "disabled"
	case !v.ExpiresAt.IsZero() && !time.Now().Before(v.ExpiresAt):
		v.State = "expired"
	case cu.Quota > 0 && v.Used >= cu.Quota:
		v.State = "used up"
	default:
		v.State = "active"
	}
	return v
}

// parseExpires reads an end as servers take it: a date, the end of that
// day (UTC), or a time.
func parseExpires(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, err
	}
	return d.Add(24*time.Hour - time.Second), nil
}

func (p *Panel) serverNames() map[string]string {
	names := map[string]string{}
	if list, err := p.store.List(); err == nil {
		for _, sv := range list {
			names[sv.ID] = sv.Name
		}
	}
	return names
}

// fresh syncs if the last sync is older than a few seconds, for a page
// that asks.
func (p *Panel) fresh(ctx context.Context) {
	p.sync.mu.Lock()
	old := time.Since(p.sync.last) > 5*time.Second
	p.sync.mu.Unlock()
	if old {
		p.syncCustomers(ctx)
	}
}

func (p *Panel) listCustomers(w http.ResponseWriter, r *http.Request) {
	p.fresh(r.Context())
	list, err := p.customers.List()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	who := resellerOf(r)
	names := p.serverNames()
	owners := p.resellerNames()
	views := make([]customerView, 0, len(list))
	for _, cu := range list {
		if who != "" && cu.Owner != who {
			continue
		}
		v := p.customerView(cu, names)
		if who == "" {
			v.OwnerName = owners[cu.Owner]
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, views)
}

// resellerNames are the resellers' names, by ID.
func (p *Panel) resellerNames() map[string]string {
	names := map[string]string{}
	if list, err := p.customers.Resellers(); err == nil {
		for _, rs := range list {
			names[rs.ID] = rs.Name
		}
	}
	return names
}

// ownCustomer is the customer id, if the one who asked may see them: the
// owner sees every customer, a reseller their own.
func (p *Panel) ownCustomer(r *http.Request, id string) (Customer, error) {
	cu, err := p.customers.Get(id)
	if err != nil {
		return Customer{}, err
	}
	if who := resellerOf(r); who != "" && cu.Owner != who {
		return Customer{}, ErrNoCustomer
	}
	return cu, nil
}

// mayAdd checks a reseller may have one customer more with quota bytes,
// on the servers given: past their credit or their number of customers,
// or on a server not theirs, they may not.
func (p *Panel) mayAdd(rs Reseller, quota int64, servers []string) error {
	if quota <= 0 {
		return errOverCredit{"a reseller's customer has a quota: no limit is the owner's to give"}
	}
	for _, id := range servers {
		if !rs.mayUse(id) {
			return errOverCredit{"that server is not one you may put customers on"}
		}
	}
	list, err := p.customers.List()
	if err != nil {
		return err
	}
	if rs.MaxCustomers > 0 {
		n := 0
		for _, cu := range list {
			if cu.Owner == rs.ID {
				n++
			}
		}
		if n >= rs.MaxCustomers {
			return errOverCredit{fmt.Sprintf("you have the %d customers you may have", rs.MaxCustomers)}
		}
	}
	if left := rs.Credit - p.given(rs, list, ""); quota > left {
		return errOverCredit{fmt.Sprintf("that is more than is left of your credit: %s", amount(max(left, 0), false))}
	}
	return nil
}

// mayChange checks a reseller may make their customer was into now: a
// quota, no less than they used, within the credit, on servers of theirs.
func (p *Panel) mayChange(rs Reseller, was, now Customer) error {
	for _, id := range now.Servers {
		if !slices.Contains(was.Servers, id) && !rs.mayUse(id) {
			return errOverCredit{"that server is not one you may put customers on"}
		}
	}
	if now.Quota == was.Quota {
		return nil
	}
	up, down := p.total(was)
	used := up + down
	if now.Quota <= 0 {
		return errOverCredit{"a reseller's customer has a quota: no limit is the owner's to give"}
	}
	if now.Quota < used {
		return errOverCredit{fmt.Sprintf("they used %s already: the quota is no less", amount(used, false))}
	}
	list, err := p.customers.List()
	if err != nil {
		return err
	}
	if left := rs.Credit - p.given(rs, list, was.ID); max(now.Quota, used) > left {
		return errOverCredit{fmt.Sprintf("that is more than is left of your credit: %s", amount(max(left-max(was.Quota, used), 0), false))}
	}
	return nil
}

// customerRequest adds or changes a customer: what is left out stays.
type customerRequest struct {
	Name     *string   `json:"name,omitempty"`
	Quota    *string   `json:"quota,omitempty"`
	Days     int       `json:"days,omitempty"`
	AddDays  int       `json:"add_days,omitempty"`
	Expires  *string   `json:"expires,omitempty"`
	Devices  *int      `json:"devices,omitempty"`
	Disabled *bool     `json:"disabled,omitempty"`
	Note     *string   `json:"note,omitempty"`
	Servers  *[]string `json:"servers,omitempty"`
	Reset    bool      `json:"reset,omitempty"`
	NewKey   bool      `json:"new_key,omitempty"`
	// Owner gives the customer to a reseller, by ID, or back to the
	// owner (""); the panel's owner alone may.
	Owner *string `json:"owner,omitempty"`
}

// apply sets what the request says on cu.
func (req customerRequest) apply(cu *Customer, servers map[string]string) error {
	if req.Quota != nil {
		q, err := parseBytes(*req.Quota)
		if err != nil {
			return badName{err.Error()}
		}
		cu.Quota = q
	}
	if req.Days < 0 || req.AddDays < 0 {
		return badName{"days below zero"}
	}
	if req.Days > 0 {
		cu.Expires = time.Now().UTC().Add(time.Duration(req.Days) * 24 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	}
	if req.Expires != nil {
		e := strings.TrimSpace(*req.Expires)
		if e != "" {
			if _, err := parseExpires(e); err != nil {
				return badName{"the end is a date (2027-01-31) or a time"}
			}
		}
		cu.Expires = e
	}
	if req.AddDays > 0 {
		from := time.Now().UTC()
		if t, err := parseExpires(cu.Expires); err == nil && t.After(from) {
			from = t
		}
		cu.Expires = from.Add(time.Duration(req.AddDays) * 24 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	}
	if req.Devices != nil {
		if *req.Devices < 0 {
			return badName{"devices below zero"}
		}
		cu.Devices = *req.Devices
	}
	if req.Disabled != nil {
		cu.Disabled = *req.Disabled
	}
	if req.Note != nil {
		cu.Note = strings.TrimSpace(*req.Note)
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
		if len(list) == 0 {
			return badName{"a customer is on one server at least"}
		}
		cu.Servers = list
	}
	return nil
}

func (p *Panel) addCustomer(w http.ResponseWriter, r *http.Request) {
	var req customerRequest
	if !readJSON(w, r, &req) {
		return
	}
	names := p.serverNames()
	who := resellerOf(r)
	var rs Reseller
	if who != "" {
		var err error
		if rs, err = p.customers.Reseller(who); err != nil {
			p.customersFailed(w, err)
			return
		}
		if req.Owner != nil {
			fail(w, http.StatusForbidden, "only the panel's owner may give a customer to a reseller")
			return
		}
	}
	var cu Customer
	if req.Name != nil {
		cu.Name = strings.TrimSpace(*req.Name)
	}
	if req.Servers == nil {
		all := make([]string, 0, len(names))
		if list, err := p.store.List(); err == nil {
			for _, sv := range list {
				if who == "" || rs.mayUse(sv.ID) {
					all = append(all, sv.ID)
				}
			}
		}
		req.Servers = &all
	}
	if err := req.apply(&cu, names); err != nil {
		p.customersFailed(w, err)
		return
	}
	cu.Owner = who
	if req.Owner != nil && *req.Owner != "" {
		if _, err := p.customers.Reseller(*req.Owner); err != nil {
			p.customersFailed(w, err)
			return
		}
		cu.Owner = *req.Owner
	}
	if who != "" {
		if err := p.mayAdd(rs, cu.Quota, cu.Servers); err != nil {
			p.customersFailed(w, err)
			return
		}
	}
	// Each server is asked first whether it has a user of that name: one
	// the panel did not make is not taken over.
	for _, id := range cu.Servers {
		sv, err := p.store.Get(id)
		if err != nil {
			p.storeFailed(w, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		_, err = p.remote(sv).Do(ctx, http.MethodGet, "/api/users/"+url.PathEscape(cu.Name), nil)
		cancel()
		var re *RemoteError
		switch {
		case err == nil:
			fail(w, http.StatusConflict, fmt.Sprintf("%s has a user named %s already: give the customer another name", sv.Name, cu.Name))
			return
		case errors.As(err, &re) && re.Status == http.StatusNotFound:
		default:
			p.remoteFailed(w, fmt.Errorf("%s: %w", sv.Name, err))
			return
		}
	}
	if who != "" {
		// Checked again, at once with the adding: two added together do
		// not both pass.
		p.resellMu.Lock()
		err := p.mayAdd(rs, cu.Quota, cu.Servers)
		if err == nil {
			cu, err = p.customers.Add(cu)
		}
		p.resellMu.Unlock()
		if err != nil {
			p.customersFailed(w, err)
			return
		}
	} else {
		var err error
		if cu, err = p.customers.Add(cu); err != nil {
			p.customersFailed(w, err)
			return
		}
	}
	p.log.Info("a customer was added", "customer", cu.Name, "servers", len(cu.Servers))
	p.syncCustomers(r.Context())
	p.writeCustomer(w, r, cu, http.StatusCreated)
}

func (p *Panel) getCustomer(w http.ResponseWriter, r *http.Request) {
	cu, err := p.ownCustomer(r, r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	p.fresh(r.Context())
	p.writeCustomer(w, r, cu, http.StatusOK)
}

// writeCustomer answers with a customer and their link.
func (p *Panel) writeCustomer(w http.ResponseWriter, r *http.Request, cu Customer, status int) {
	v := p.customerView(cu, p.serverNames())
	if link, err := p.customerLink(r.Context(), cu); err == nil {
		v.Link = link
	}
	if resellerOf(r) == "" {
		v.OwnerName = p.resellerNames()[cu.Owner]
	}
	writeJSON(w, status, v)
}

// customerLink is the customer's one link: the ways of every server they
// are on.
func (p *Panel) customerLink(ctx context.Context, cu Customer) (string, error) {
	links := make([]string, len(cu.Servers))
	var wg sync.WaitGroup
	for i, id := range cu.Servers {
		sv, err := p.store.Get(id)
		if err != nil {
			continue
		}
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, statusTimeout)
			defer cancel()
			raw, err := p.remote(sv).Do(cctx, http.MethodGet, "/api/users/"+url.PathEscape(cu.Name)+"/link", nil)
			if err != nil {
				return
			}
			var l struct {
				Link string `json:"link"`
			}
			if json.Unmarshal(raw, &l) == nil {
				links[i] = l.Link
			}
		})
	}
	wg.Wait()
	var got []string
	for _, l := range links {
		if l != "" {
			got = append(got, l)
		}
	}
	return joinLinks("novra-"+cu.ID, cu.Name, got)
}

func (p *Panel) changeCustomer(w http.ResponseWriter, r *http.Request) {
	var req customerRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.Name != nil {
		fail(w, http.StatusBadRequest, "a customer's name stays: it is their name on every server")
		return
	}
	if req.Reset && req.NewKey {
		fail(w, http.StatusBadRequest, "one at a time: reset or new_key")
		return
	}
	names := p.serverNames()
	before, err := p.ownCustomer(r, r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	who := resellerOf(r)
	if req.Owner != nil {
		if who != "" {
			fail(w, http.StatusForbidden, "only the panel's owner may give a customer to a reseller")
			return
		}
		if *req.Owner != "" {
			if _, err := p.customers.Reseller(*req.Owner); err != nil {
				p.customersFailed(w, err)
				return
			}
		}
	}
	if who != "" {
		rs, err := p.customers.Reseller(who)
		if err != nil {
			p.customersFailed(w, err)
			return
		}
		next := before
		next.Servers = slices.Clone(before.Servers)
		if err := req.apply(&next, names); err != nil {
			p.customersFailed(w, err)
			return
		}
		// One reseller's change at a time, so that two together do not
		// both pass.
		p.resellMu.Lock()
		defer p.resellMu.Unlock()
		if err := p.mayChange(rs, before, next); err != nil {
			p.customersFailed(w, err)
			return
		}
	}
	upBefore, downBefore := p.total(before)
	if req.Servers != nil {
		// Servers newly given: none may have a user of that name.
		for _, id := range *req.Servers {
			if slices.Contains(before.Servers, id) {
				continue
			}
			sv, err := p.store.Get(id)
			if err != nil {
				p.storeFailed(w, err)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
			_, err = p.remote(sv).Do(ctx, http.MethodGet, "/api/users/"+url.PathEscape(before.Name), nil)
			cancel()
			var re *RemoteError
			if err == nil {
				fail(w, http.StatusConflict, fmt.Sprintf("%s has a user named %s already", sv.Name, before.Name))
				return
			} else if !errors.As(err, &re) || re.Status != http.StatusNotFound {
				p.remoteFailed(w, fmt.Errorf("%s: %w", sv.Name, err))
				return
			}
		}
	}
	var gone []string
	cu, err := p.customers.Change(before.ID, func(cu *Customer) error {
		was := slices.Clone(cu.Servers)
		if err := req.apply(cu, names); err != nil {
			return err
		}
		for _, id := range was {
			if !slices.Contains(cu.Servers, id) {
				gone = append(gone, id)
				// What they used there still counts.
				if s, ok := p.sync.get(cu.ID, id); ok && s.ok {
					cu.Before += s.user.Up + s.user.Down
				}
			}
		}
		if req.Reset {
			cu.Before = 0
		}
		if req.Owner != nil {
			cu.Owner = *req.Owner
		}
		if req.NewKey {
			// A link given away is usually given away with its page:
			// both change.
			cu.Key = randomHex(32)
			cu.Token = newToken()
		}
		return nil
	})
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	// What the servers are told at once; the rest is brought in line
	// by the sync.
	for _, id := range gone {
		if sv, err := p.store.Get(id); err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
			p.remote(sv).Do(ctx, http.MethodDelete, "/api/users/"+url.PathEscape(cu.Name), nil)
			cancel()
		}
		p.sync.forget(cu.ID, id)
	}
	if req.Reset {
		// What they used is spent of their reseller's credit.
		p.spend(cu.Owner, upBefore+downBefore)
	}
	if req.Reset || req.NewKey {
		body := map[string]any{"reset": true}
		if req.NewKey {
			body = map[string]any{"key": cu.Key}
		}
		for _, id := range cu.Servers {
			sv, err := p.store.Get(id)
			if err != nil {
				continue
			}
			ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
			_, err = p.remote(sv).Do(ctx, http.MethodPatch, "/api/users/"+url.PathEscape(cu.Name), body)
			cancel()
			if err != nil {
				p.log.Warn("a customer could not be changed on a server", "customer", cu.Name, "server", sv.Name, "err", err)
			}
		}
	}
	p.log.Info("a customer was changed", "customer", cu.Name)
	p.syncCustomers(r.Context())
	p.writeCustomer(w, r, cu, http.StatusOK)
}

func (p *Panel) removeCustomer(w http.ResponseWriter, r *http.Request) {
	cu, err := p.ownCustomer(r, r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	for _, id := range cu.Servers {
		sv, err := p.store.Get(id)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		_, err = p.remote(sv).Do(ctx, http.MethodDelete, "/api/users/"+url.PathEscape(cu.Name), nil)
		cancel()
		var re *RemoteError
		if err != nil && !(errors.As(err, &re) && re.Status == http.StatusNotFound) {
			p.remoteFailed(w, fmt.Errorf("%s: %w", sv.Name, err))
			return
		}
	}
	up, down := p.total(cu)
	if err := p.customers.Remove(cu.ID); err != nil {
		p.customersFailed(w, err)
		return
	}
	// What they used stays spent of their reseller's credit; the rest of
	// their quota comes back.
	p.spend(cu.Owner, up+down)
	p.usage.forget("c:" + cu.ID)
	p.log.Info("a customer was removed", "customer", cu.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (p *Panel) customersFailed(w http.ResponseWriter, err error) {
	var bad badName
	var over errOverCredit
	switch {
	case errors.Is(err, ErrNoCustomer), errors.Is(err, ErrNoReseller):
		fail(w, http.StatusNotFound, err.Error())
	case errors.As(err, &over):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrSameCustomer):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		p.log.Error("the customers cannot be kept", "err", err)
		fail(w, http.StatusInternalServerError, "the customers cannot be kept")
	}
}
