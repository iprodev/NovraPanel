// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/iprodev/novracore/certs"
)

// Panel serves the page and the API the page uses.
type Panel struct {
	config    *configFile
	store     *Store
	customers *Customers
	sync      syncState
	signIns   *signIns
	web       fs.FS
	log       *slog.Logger
	version   string

	// resellMu keeps one reseller's change at a time, so that two made
	// together do not both pass their credit.
	resellMu sync.Mutex
	usage    *usageBook
	reports  *reportBook

	mu      sync.Mutex
	remotes map[string]*remoteFor
	joins   joins
	latest  latest

	// cert is the page's certificate as it is now, where it has one.
	cert atomic.Pointer[func() *tls.Certificate]
}

// remoteFor is a server's client, kept while the server's line is the same.
type remoteFor struct {
	sv Server
	r  *Remote
}

// Open reads the panel's configuration at path. web is the page's files,
// with index.html at their top; logger may be nil.
func Open(path string, web fs.FS, logger *slog.Logger) (*Panel, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	cf := &configFile{path: path}
	c, err := cf.get()
	if err != nil {
		return nil, err
	}
	store, err := OpenStore(beside(path, c.Servers))
	if err != nil {
		return nil, err
	}
	customers, err := OpenCustomers(beside(path, c.CustomersFile()))
	if err != nil {
		return nil, err
	}
	// What was moved each day, and the reports, are for the charts and
	// the tables alone: a file that cannot be read is begun again.
	usage, err := openUsage(beside(path, UsageFile))
	if err != nil {
		logger.Warn("the usage kept cannot be read; it is counted again from now", "err", err)
	}
	reports, err := openReports(beside(path, ReportsFile))
	if err != nil {
		logger.Warn("the reports kept cannot be read; they are gathered again", "err", err)
	}
	return &Panel{config: cf, store: store, customers: customers, usage: usage, reports: reports, signIns: newSignIns(), web: web, log: logger, remotes: map[string]*remoteFor{}}, nil
}

// SetVersion tells the panel the version of the program it is.
func (p *Panel) SetVersion(v string) { p.version = v }

// Store is the panel's servers.
func (p *Panel) Store() *Store { return p.store }

// Customers is the panel's customers.
func (p *Panel) Customers() *Customers { return p.customers }

// Run serves the panel until ctx ends.
func (p *Panel) Run(ctx context.Context) error {
	c, err := p.config.get()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	over := "HTTP"
	if c.TLS != nil {
		certFile, keyFile := beside(p.config.path, c.TLS.Cert), beside(p.config.path, c.TLS.Key)
		if _, err := EnsureCertificate(certFile, keyFile, nil); err != nil {
			ln.Close()
			return fmt.Errorf("the page's certificate: %w", err)
		}
		// Read again as it changes: renewed by the panel, or by certbot.
		r, err := certs.NewReloader(certFile, keyFile)
		if err != nil {
			ln.Close()
			return fmt.Errorf("the page's certificate: %w", err)
		}
		ln = tls.NewListener(ln, &tls.Config{GetCertificate: r.GetCertificate, MinVersion: tls.VersionTLS12})
		over = "HTTPS, certificate " + Fingerprint(*r.Certificate())
		current := r.Certificate
		p.cert.Store(&current)
	}
	// Certificates the panel got from Let's Encrypt are renewed by it.
	if dir := filepath.Join(filepath.Dir(p.config.path), CertsDir); hasCertificates(dir) {
		go certs.Keep(ctx, dir, certs.Options{}, p.log.With("component", "certs"))
	}
	srv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(p.log.Handler(), slog.LevelDebug),
	}
	p.log.Info("NovraPanel", "listen", ln.Addr().String(), "path", c.Base(), "over", over, "version", p.version)
	go p.claim(ctx)
	go func() {
		// The customers' servers are kept in line with them, and what
		// they use is counted.
		t := time.NewTicker(syncEvery)
		defer t.Stop()
		p.syncCustomers(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				p.syncCustomers(ctx)
			}
		}
	}()
	go func() {
		// The servers' reports of how their ways did are gathered.
		t := time.NewTicker(reportsEvery)
		defer t.Stop()
		for {
			p.gatherReports(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(sctx)
	if err := p.usage.save(true); err != nil {
		p.log.Warn("usage could not be written", "err", err)
	}
	return nil
}

// Handler is the panel's page and API.
func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", p.login)
	mux.HandleFunc("POST /api/logout", p.logout)
	mux.HandleFunc("GET /api/me", p.anyone(p.me))
	mux.HandleFunc("POST /api/password", p.anyone(p.password))
	mux.HandleFunc("GET /api/servers", p.signedIn(p.listServers))
	mux.HandleFunc("POST /api/servers", p.signedIn(p.addServer))
	mux.HandleFunc("GET /api/servers/{id}", p.signedIn(p.serverStatus))
	mux.HandleFunc("PATCH /api/servers/{id}", p.signedIn(p.changeServer))
	mux.HandleFunc("DELETE /api/servers/{id}", p.signedIn(p.removeServer))
	mux.HandleFunc("GET /api/servers/{id}/users", p.signedIn(p.forward("/api/users", "")))
	mux.HandleFunc("POST /api/servers/{id}/users", p.signedIn(p.forward("/api/users", "")))
	mux.HandleFunc("GET /api/servers/{id}/users/{name}", p.signedIn(p.forward("/api/users/", "name")))
	mux.HandleFunc("PATCH /api/servers/{id}/users/{name}", p.signedIn(p.forward("/api/users/", "name")))
	mux.HandleFunc("DELETE /api/servers/{id}/users/{name}", p.signedIn(p.forward("/api/users/", "name")))
	mux.HandleFunc("GET /api/servers/{id}/routing", p.signedIn(p.forward("/api/routing", "")))
	mux.HandleFunc("PUT /api/servers/{id}/routing", p.signedIn(p.forward("/api/routing", "")))
	mux.HandleFunc("GET /api/servers/{id}/inbounds", p.signedIn(p.forward("/api/inbounds", "")))
	mux.HandleFunc("POST /api/servers/{id}/inbounds", p.signedIn(p.forward("/api/inbounds", "")))
	mux.HandleFunc("PATCH /api/servers/{id}/inbounds/{n}", p.signedIn(p.forward("/api/inbounds/", "n")))
	mux.HandleFunc("DELETE /api/servers/{id}/inbounds/{n}", p.signedIn(p.forward("/api/inbounds/", "n")))
	mux.HandleFunc("PUT /api/servers/{id}/address", p.signedIn(p.forward("/api/address", "")))
	mux.HandleFunc("GET /api/servers/{id}/system", p.signedIn(p.forward("/api/system", "")))
	mux.HandleFunc("POST /api/servers/{id}/check", p.signedIn(p.checkWays))
	mux.HandleFunc("POST /api/servers/{id}/adopt", p.signedIn(p.adopt))
	mux.HandleFunc("GET /api/updates", p.signedIn(p.getUpdates))
	mux.HandleFunc("POST /api/updates", p.signedIn(p.askUpdates))
	mux.HandleFunc("GET /api/backup", p.signedIn(p.backup))
	mux.HandleFunc("POST /api/restore", p.signedIn(p.restore))
	mux.HandleFunc("POST /api/join", p.signedIn(p.newJoin))
	mux.HandleFunc("GET /api/join/{token}", p.signedIn(p.getJoin))
	// What a reseller may do too, on their own customers alone (anyone);
	// everything else is the owner's alone (signedIn).
	mux.HandleFunc("GET /api/customers", p.anyone(p.listCustomers))
	mux.HandleFunc("POST /api/customers", p.anyone(p.addCustomer))
	mux.HandleFunc("GET /api/customers/{id}", p.anyone(p.getCustomer))
	mux.HandleFunc("PATCH /api/customers/{id}", p.anyone(p.changeCustomer))
	mux.HandleFunc("DELETE /api/customers/{id}", p.anyone(p.removeCustomer))
	mux.HandleFunc("GET /api/customers/{id}/usage", p.anyone(p.customerUsage))
	mux.HandleFunc("GET /api/customers/{id}/reports", p.anyone(p.customerReports))
	mux.HandleFunc("GET /api/plans", p.anyone(p.getPlans))
	mux.HandleFunc("PUT /api/plans", p.signedIn(p.setPlans))
	mux.HandleFunc("GET /api/resellers", p.signedIn(p.listResellers))
	mux.HandleFunc("POST /api/resellers", p.signedIn(p.addReseller))
	mux.HandleFunc("PATCH /api/resellers/{id}", p.signedIn(p.changeReseller))
	mux.HandleFunc("DELETE /api/resellers/{id}", p.signedIn(p.removeReseller))
	mux.HandleFunc("GET /api/servers/{id}/usage", p.signedIn(p.serverUsage))
	mux.HandleFunc("GET /api/reports", p.signedIn(p.getReports))
	mux.HandleFunc("GET /", p.page)
	return guard(p.customersPages(p.underBase(mux)))
}

// customersPages serves the customers' pages, under a secret path of
// their own, outside the page's.
func (p *Panel) customersPages(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub := p.customers.SubPath()
		if rest, ok := strings.CutPrefix(r.URL.Path, "/"+sub+"/"); ok && sub != "" && rest != "" {
			if token, ok := strings.CutPrefix(rest, "join/"); ok && token != "" && !strings.Contains(token, "/") {
				p.joinHandler(w, r, token)
				return
			}
			if !strings.Contains(rest, "/") {
				p.publicHandler(w, r, rest)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// underBase serves h under the page's secret path, read as the
// configuration now has it; anything else is not found, as on a machine
// with no panel. The path without its last slash is sent to it.
func (p *Panel) underBase(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "/"
		if c, err := p.config.get(); err == nil {
			base = c.Base()
		}
		if base == "/" {
			h.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == strings.TrimSuffix(base, "/") {
			http.Redirect(w, r, base, http.StatusMovedPermanently)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, base)
		if !ok {
			http.NotFound(w, r)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + rest
		r2.URL.RawPath = ""
		h.ServeHTTP(w, r2)
	})
}

// cookiePath is where the sign-in's cookie is sent: the page's path.
func (p *Panel) cookiePath() string {
	if c, err := p.config.get(); err == nil {
		return c.Base()
	}
	return "/"
}

// guard sets what every answer says about itself, and turns away a
// change asked for from another site.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; font-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// A form on another site cannot send JSON without asking
			// first, and the browser says where a request came from.
			if ct := r.Header.Get("Content-Type"); r.ContentLength != 0 && !strings.HasPrefix(ct, "application/json") {
				fail(w, http.StatusUnsupportedMediaType, "requests are JSON")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
					fail(w, http.StatusForbidden, "a request from another site")
					return
				}
			}
			if r.Header.Get("X-Novra-Panel") != "1" {
				fail(w, http.StatusForbidden, "a request not from the panel's page")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (p *Panel) page(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(w, http.StatusNotFound, "there is no such request")
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if f, err := p.web.Open(name); err == nil {
		st, err := f.Stat()
		f.Close()
		if err == nil && !st.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				// Their names change with what is in them.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeFileFS(w, r, p.web, name)
			return
		}
	}
	if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := fs.Stat(p.web, "index.html"); err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, unbuilt)
		return
	}
	http.ServeFileFS(w, r, p.web, "index.html")
}

// unbuilt is said where the program was built before its page was.
const unbuilt = `<!doctype html><html lang="en"><meta charset="utf-8"><title>NovraPanel</title>
<p>This NovraPanel was built without its page: run <code>make</code>, which builds the page first.</p></html>
`

// The sign-in.

// signedIn lets the panel's owner alone in: a reseller is turned away.
func (p *Panel) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, ok := p.signedInAs(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "sign in first")
			return
		}
		if who != "" {
			fail(w, http.StatusForbidden, "only the panel's owner may do that")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), whoKey{}, who)))
	}
}

func (p *Panel) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	addr := clientAddr(r)
	if wait := p.signIns.waitFor(addr); wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
		failWith(w, http.StatusTooManyRequests, "too many wrong passwords: try again later", map[string]any{"wait": int(wait.Seconds()) + 1})
		return
	}
	c, err := p.config.get()
	if err != nil {
		fail(w, http.StatusInternalServerError, "the configuration cannot be read")
		return
	}
	who, hash := "", c.Admin.Hash
	ok := passwordOK(c.Admin, req.Name, req.Password)
	if !ok && !strings.EqualFold(req.Name, c.Admin.Name) {
		if rs, found := p.customers.ResellerNamed(req.Name); found && !rs.Disabled {
			ok = passwordOK(Admin{Name: rs.Name, Hash: rs.Hash}, rs.Name, req.Password)
			who, hash = rs.ID, rs.Hash
		}
	}
	if !ok {
		p.signIns.fail(addr)
		p.log.Warn("a wrong name or password", "from", addr)
		fail(w, http.StatusUnauthorized, "the name or the password is wrong")
		return
	}
	token := p.signIns.succeed(addr, who, hash)
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: p.cookiePath(), HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife.Seconds()),
	})
	me, err := p.meOf(who)
	if err != nil {
		fail(w, http.StatusInternalServerError, "who signed in cannot be read")
		return
	}
	p.log.Info("signed in", "from", addr, "role", me.Role)
	writeJSON(w, http.StatusOK, me)
}

func (p *Panel) logout(w http.ResponseWriter, r *http.Request) {
	if ck, err := r.Cookie(cookieName); err == nil {
		p.signIns.end(ck.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: p.cookiePath(), HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (p *Panel) me(w http.ResponseWriter, r *http.Request) {
	me, err := p.meOf(resellerOf(r))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

// minPassword is how short a password may be.
const minPassword = 10

func (p *Panel) password(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	addr := clientAddr(r)
	if wait := p.signIns.waitFor(addr); wait > 0 {
		failWith(w, http.StatusTooManyRequests, "too many wrong passwords: try again later", map[string]any{"wait": int(wait.Seconds()) + 1})
		return
	}
	c, _ := p.config.get()
	who := resellerOf(r)
	now := c.Admin
	if who != "" {
		rs, err := p.customers.Reseller(who)
		if err != nil {
			p.customersFailed(w, err)
			return
		}
		now = Admin{Name: rs.Name, Hash: rs.Hash}
	}
	if !passwordOK(now, now.Name, req.Old) {
		p.signIns.fail(addr)
		fail(w, http.StatusForbidden, "the password now is not that")
		return
	}
	if utf8.RuneCountInString(req.New) < minPassword {
		fail(w, http.StatusBadRequest, fmt.Sprintf("a password is %d letters long at least", minPassword))
		return
	}
	hash, err := HashPassword(req.New)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if who == "" {
		err = p.config.change(func(c *Config) { c.Admin.Hash = hash })
	} else {
		_, err = p.customers.ChangeReseller(who, func(rs *Reseller) error { rs.Hash = hash; return nil })
	}
	if err != nil {
		p.log.Error("the new password could not be kept", "err", err)
		fail(w, http.StatusInternalServerError, "the new password could not be kept")
		return
	}
	// This sign-in goes on under the new password; every other ends.
	token := p.signIns.succeed(addr, who, hash)
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: p.cookiePath(), HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife.Seconds()),
	})
	p.log.Info("the password was changed", "from", addr)
	w.WriteHeader(http.StatusNoContent)
}

// The servers.

// serverView is a server as the page sees it: never its token.
type serverView struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Host   string          `json:"host"`
	Added  time.Time       `json:"added"`
	Status json.RawMessage `json:"status,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func view(sv Server) serverView {
	return serverView{ID: sv.ID, Name: sv.Name, Host: sv.Host, Added: sv.Added}
}

// remote is the client for sv, kept while its line is the same.
func (p *Panel) remote(sv Server) *Remote {
	p.mu.Lock()
	defer p.mu.Unlock()
	if rf := p.remotes[sv.ID]; rf != nil {
		if rf.sv == sv {
			return rf.r
		}
		rf.r.Close()
	}
	r := NewRemote(sv)
	p.remotes[sv.ID] = &remoteFor{sv: sv, r: r}
	return r
}

func (p *Panel) forget(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if rf := p.remotes[id]; rf != nil {
		rf.r.Close()
		delete(p.remotes, id)
	}
}

// statusTimeout bounds asking each server how it is, for the list.
const statusTimeout = 8 * time.Second

func (p *Panel) withStatus(ctx context.Context, sv Server) serverView {
	v := view(sv)
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	st, err := p.remote(sv).Do(ctx, http.MethodGet, "/api/status", nil)
	if err != nil {
		v.Error = err.Error()
	} else {
		v.Status = st
	}
	return v
}

func (p *Panel) listServers(w http.ResponseWriter, r *http.Request) {
	list, err := p.store.List()
	if err != nil {
		p.log.Error("the servers cannot be read", "err", err)
		fail(w, http.StatusInternalServerError, "the servers cannot be read")
		return
	}
	views := make([]serverView, len(list))
	var wg sync.WaitGroup
	for i, sv := range list {
		wg.Go(func() { views[i] = p.withStatus(r.Context(), sv) })
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, views)
}

func (p *Panel) serverStatus(w http.ResponseWriter, r *http.Request) {
	sv, ok := p.server(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, p.withStatus(r.Context(), sv))
}

// Check asks the server in line whether it answers as the line says, and
// returns it as the panel would keep it.
func Check(ctx context.Context, line, name string) (Server, error) {
	host, token, pin, err := ParseLine(line)
	if err != nil {
		return Server{}, err
	}
	sv := Server{Name: name, Host: host, Token: token, Pin: pin}
	if strings.TrimSpace(sv.Name) == "" {
		sv.Name, _, _ = net.SplitHostPort(host)
	}
	r := NewRemote(sv)
	defer r.Close()
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	if _, err := r.Do(ctx, http.MethodGet, "/api/status", nil); err != nil {
		return Server{}, err
	}
	return sv, nil
}

func (p *Panel) addServer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Line string `json:"line"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	sv, err := Check(r.Context(), req.Line, req.Name)
	if err != nil {
		p.remoteFailed(w, err)
		return
	}
	sv, err = p.store.Add(sv)
	if err != nil {
		p.storeFailed(w, err)
		return
	}
	p.manage(r.Context(), sv, r.Host)
	p.log.Info("a server was added", "server", sv.Name, "host", sv.Host)
	writeJSON(w, http.StatusCreated, p.withStatus(r.Context(), sv))
}

func (p *Panel) changeServer(w http.ResponseWriter, r *http.Request) {
	sv, ok := p.server(w, r)
	if !ok {
		return
	}
	var req struct {
		Name *string `json:"name"`
		Line *string `json:"line"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var err error
	if req.Line != nil {
		var checked Server
		if checked, err = Check(r.Context(), *req.Line, sv.Name); err != nil {
			p.remoteFailed(w, err)
			return
		}
		if sv, err = p.store.Update(sv.ID, checked.Host, checked.Token, checked.Pin); err != nil {
			p.storeFailed(w, err)
			return
		}
	}
	if req.Name != nil {
		if sv, err = p.store.Rename(sv.ID, *req.Name); err != nil {
			p.storeFailed(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, p.withStatus(r.Context(), sv))
}

func (p *Panel) removeServer(w http.ResponseWriter, r *http.Request) {
	sv, ok := p.server(w, r)
	if !ok {
		return
	}
	if err := p.store.Remove(sv.ID); err != nil {
		p.storeFailed(w, err)
		return
	}
	p.forget(sv.ID)
	p.usage.forget("s:" + sv.ID)
	p.log.Info("a server was removed from the panel", "server", sv.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (p *Panel) server(w http.ResponseWriter, r *http.Request) (Server, bool) {
	sv, err := p.store.Get(r.PathValue("id"))
	if err != nil {
		p.storeFailed(w, err)
		return Server{}, false
	}
	return sv, true
}

// forward passes a request about users on to the server, and its answer
// back: the page never has the server's token.
func (p *Panel) forward(base, param string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sv, ok := p.server(w, r)
		if !ok {
			return
		}
		target := base
		if param != "" {
			target += url.PathEscape(r.PathValue(param))
		}
		var body any
		if r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut {
			var raw json.RawMessage
			if !readJSON(w, r, &raw) {
				return
			}
			body = raw
		}
		out, err := p.remote(sv).Do(r.Context(), r.Method, target, body)
		if err != nil {
			p.remoteFailed(w, err)
			return
		}
		if r.Method != http.MethodGet {
			switch {
			case base == "/api/routing":
				p.log.Info("the routing was changed", "server", sv.Name)
			case strings.HasPrefix(base, "/api/inbounds"):
				p.log.Info("a way in was changed", "server", sv.Name, "how", r.Method, "way", r.PathValue(param))
			case base == "/api/address":
				p.log.Info("the server's address was changed", "server", sv.Name)
			default:
				p.log.Info("a user was changed", "server", sv.Name, "how", r.Method, "user", r.PathValue(param))
			}
		}
		switch {
		case out == nil:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost:
			writeRaw(w, http.StatusCreated, out)
		default:
			writeRaw(w, http.StatusOK, out)
		}
	}
}

func (p *Panel) remoteFailed(w http.ResponseWriter, err error) {
	var re *RemoteError
	var un *Unreachable
	switch {
	case errors.As(err, &re):
		status := re.Status
		if status == http.StatusUnauthorized || status >= 500 {
			status = http.StatusBadGateway
		}
		failWith(w, status, re.Message, map[string]any{"from": "server"})
	case errors.As(err, &un):
		failWith(w, http.StatusBadGateway, un.Error(), map[string]any{"from": "server"})
	default:
		fail(w, http.StatusBadRequest, err.Error())
	}
}

func (p *Panel) storeFailed(w http.ResponseWriter, err error) {
	var bad badName
	switch {
	case errors.Is(err, ErrNoServer):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrSameServer):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		p.log.Error("the servers cannot be kept", "err", err)
		fail(w, http.StatusInternalServerError, "the servers cannot be kept")
	}
}

// JSON in and out.

// maxBody bounds what a request may carry.
const maxBody = 64 << 10

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	if err := dec.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "the request is not JSON the panel can read")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeRaw(w, status, b)
}

func writeRaw(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

func fail(w http.ResponseWriter, status int, msg string) {
	failWith(w, status, msg, nil)
}

func failWith(w http.ResponseWriter, status int, msg string, more map[string]any) {
	body := map[string]any{"error": msg}
	for k, v := range more {
		body[k] = v
	}
	writeJSON(w, status, body)
}
