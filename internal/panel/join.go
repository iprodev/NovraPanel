// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// A server joins the panel by itself: Add server makes an address that can
// be used once, within an hour; the line the page shows runs the server's
// installer with it, and the installed server sends the panel its own
// line there. The panel reaches the server through it before it answers,
// so the installer can say at once whether it worked, and why not.

// joinFor is how long a join address may be used.
const joinFor = time.Hour

type joining struct {
	expires time.Time
	server  string // the server it added, once used
	name    string
	err     string // why the last try failed
}

type joins struct {
	mu sync.Mutex
	m  map[string]*joining
}

func (j *joins) make() (string, time.Time) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.m == nil {
		j.m = map[string]*joining{}
	}
	now := time.Now()
	for t, x := range j.m {
		if now.After(x.expires.Add(joinFor)) {
			delete(j.m, t)
		}
	}
	token := newToken()
	expires := now.Add(joinFor)
	j.m[token] = &joining{expires: expires}
	return token, expires
}

func (j *joins) get(token string) (joining, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	x, ok := j.m[token]
	if !ok {
		return joining{}, false
	}
	return *x, true
}

func (j *joins) set(token string, f func(*joining)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if x, ok := j.m[token]; ok {
		f(x)
	}
}

// joinView is a join address as the page has it.
type joinView struct {
	Token   string    `json:"token"`
	Path    string    `json:"path"`
	Pin     string    `json:"pin,omitempty"`
	Expires time.Time `json:"expires"`
	// Once used: the server it added; or why the last try failed.
	Server string `json:"server,omitempty"`
	Name   string `json:"name,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (p *Panel) newJoin(w http.ResponseWriter, r *http.Request) {
	sub, err := p.customers.EnsureSubPath()
	if err != nil {
		p.log.Error("the secret path cannot be made", "err", err)
		fail(w, http.StatusInternalServerError, "the secret path cannot be made")
		return
	}
	token, expires := p.joins.make()
	writeJSON(w, http.StatusCreated, joinView{Token: token, Path: "/" + sub + "/join/" + token, Pin: p.pin(), Expires: expires})
}

func (p *Panel) getJoin(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	x, ok := p.joins.get(token)
	if !ok {
		fail(w, http.StatusNotFound, "no such address")
		return
	}
	writeJSON(w, http.StatusOK, joinView{Token: token, Expires: x.expires, Server: x.server, Name: x.name, Error: x.err})
}

// joinHandler takes a server that sends its line to a join address.
func (p *Panel) joinHandler(w http.ResponseWriter, r *http.Request, token string) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	x, ok := p.joins.get(token)
	switch {
	case !ok:
		fail(w, http.StatusNotFound, "this address is not one the panel made: make another with Add server")
		return
	case x.server != "":
		fail(w, http.StatusGone, "this address was used already: make another with Add server")
		return
	case time.Now().After(x.expires):
		fail(w, http.StatusGone, "this address is more than an hour old: make another with Add server")
		return
	}
	var req struct {
		Line string `json:"line"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	failed := func(status int, msg string) {
		p.joins.set(token, func(j *joining) { j.err = msg })
		fail(w, status, msg)
	}
	sv, err := Check(r.Context(), req.Line, req.Name)
	if err != nil {
		var un *Unreachable
		if errors.As(err, &un) {
			host, port, _ := net.SplitHostPort(hostOfLine(req.Line))
			failed(http.StatusBadGateway, fmt.Sprintf("the panel could not reach this server's management API at %s: open TCP port %s to the panel's machine, in this server's firewall and at its provider, and run the line again (%v)", net.JoinHostPort(host, port), port, un.Err))
			return
		}
		failed(http.StatusBadRequest, err.Error())
		return
	}
	added, err := p.store.Add(sv)
	if errors.Is(err, ErrSameServer) {
		// The same server, installed again: its new token and pin.
		if list, lerr := p.store.List(); lerr == nil {
			for _, old := range list {
				if old.Host == sv.Host {
					added, err = p.store.Update(old.ID, sv.Host, sv.Token, sv.Pin)
					break
				}
			}
		}
	}
	if err != nil {
		failed(http.StatusConflict, err.Error())
		return
	}
	p.joins.set(token, func(j *joining) { j.server, j.name, j.err = added.ID, added.Name, "" })
	p.manage(r.Context(), added, r.Host)
	p.log.Info("a server joined", "server", added.Name, "host", added.Host)
	writeJSON(w, http.StatusOK, map[string]string{"id": added.ID, "name": added.Name})
}

// manage tells a server that this panel manages its users (servers of core
// v0.39.0 and later note it, and their command line says so).
func (p *Panel) manage(ctx context.Context, sv Server, at string) {
	if err := Manage(ctx, sv, at); err != nil {
		p.log.Debug("the server was not told the panel manages it", "server", sv.Name, "err", err)
	}
}

// claim tells the servers that do not know it yet (added before the panel
// said so) that the panel manages them, once as it starts.
func (p *Panel) claim(ctx context.Context) {
	list, err := p.store.List()
	if err != nil {
		return
	}
	for _, sv := range list {
		r := NewRemote(sv)
		c, cancel := context.WithTimeout(ctx, statusTimeout)
		raw, err := r.Do(c, http.MethodGet, "/api/status", nil)
		cancel()
		r.Close()
		if err != nil {
			continue
		}
		var st struct {
			Panel string `json:"panel"`
		}
		if json.Unmarshal(raw, &st) == nil && st.Panel == "" {
			p.manage(ctx, sv, "")
		}
	}
}

// Manage tells a server that the panel at at manages its users.
func Manage(ctx context.Context, sv Server, at string) error {
	name := "NovraPanel"
	if at != "" {
		name += " at " + at
	}
	r := NewRemote(sv)
	defer r.Close()
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	_, err := r.Do(ctx, http.MethodPut, "/api/panel", map[string]string{"panel": name})
	return err
}

// hostOfLine is where a line says the API is, or "".
func hostOfLine(line string) string {
	host, _, _, err := ParseLine(line)
	if err != nil {
		return strings.TrimSpace(line)
	}
	return host
}
