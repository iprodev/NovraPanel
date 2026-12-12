// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/iprodev/novracore/server"
)

const testPassword = "a-good-long-password"

// novraServer runs a real Novra server, its API over HTTPS as for a
// panel, and returns the line `novra-server panel` would print.
func novraServer(t *testing.T) (line string, f *server.File) {
	t.Helper()
	return novraServerIn(t, t.TempDir())
}

// novraServerIn is novraServer, with what the server keeps in dir: a
// test may put files there first.
func novraServerIn(t *testing.T, dir string) (line string, f *server.File) {
	t.Helper()
	priv, _, err := server.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.key"), []byte(server.FormatKey(priv)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hemn, err := server.NewUser("hemn")
	if err != nil {
		t.Fatal(err)
	}
	f = &server.File{
		Inbounds: []server.Inbound{{Type: server.InboundTLS, Listen: "127.0.0.1:" + freePort(t), Address: "203.0.113.7:443", Name: "novra.test"}},
		Users:    []server.User{hemn},
		API:      &server.API{Listen: "127.0.0.1:" + freePort(t), Token: server.NewToken(), TLS: true},
		State:    "state.json",
	}
	path := filepath.Join(dir, "config.json")
	if err := f.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	s, err := server.Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	_, pin, err := server.APICertificate(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"token": {f.API.Token}, "pin": {pin}}
	line = (&url.URL{Scheme: LineScheme, Host: f.API.Listen, Path: "/", RawQuery: q.Encode()}).String()
	// It answers before it is used.
	sv := Server{Host: f.API.Listen, Token: f.API.Token, Pin: pin}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r := NewRemote(sv)
		_, err := r.Do(context.Background(), http.MethodGet, "/api/status", nil)
		r.Close()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server does not answer: %v", err)
		}
	}
	return line, f
}

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// testPanel is a panel served for a test, and its configuration's path.
type testPanel struct {
	*Panel
	path string
	srv  *httptest.Server
}

func newPanel(t *testing.T) *testPanel {
	t.Helper()
	dir := t.TempDir()
	hash, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	c := &Config{Listen: "127.0.0.1:0", Admin: Admin{Name: "admin", Hash: hash}, Servers: "servers.json"}
	path := filepath.Join(dir, "config.json")
	if err := c.Write(path); err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>NovraPanel</title>")},
		"assets/app-1.js":  {Data: []byte("console.log(1)")},
		"assets/app-1.css": {Data: []byte("body{}")},
	}
	p, err := Open(path, web, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
	return &testPanel{Panel: p, path: path, srv: srv}
}

// browser is a page signed in or not, with its cookies.
type browser struct {
	t    *testing.T
	base string
	c    *http.Client
}

func (tp *testPanel) browser(t *testing.T) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: tp.srv.URL, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// call asks the panel as its page does, and decodes what it answered into
// out, if that is not nil.
func (b *browser) call(method, path string, body, out any) int {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		rd = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, b.base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Novra-Panel", "1")
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			b.t.Fatalf("%s %s: %d %s: %v", method, path, resp.StatusCode, data, err)
		}
	}
	return resp.StatusCode
}

func (b *browser) signIn() {
	b.t.Helper()
	if code := b.call("POST", "/api/login", map[string]string{"name": "admin", "password": testPassword}, nil); code != http.StatusOK {
		b.t.Fatalf("signing in: %d", code)
	}
}

type failure struct {
	Error string `json:"error"`
	Wait  int    `json:"wait"`
}

func TestSignIn(t *testing.T) {
	tp := newPanel(t)
	b := tp.browser(t)
	if code := b.call("GET", "/api/servers", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("not signed in: %d", code)
	}
	b.signIn()
	var me struct{ Name string }
	if code := b.call("GET", "/api/me", nil, &me); code != http.StatusOK || me.Name != "admin" {
		t.Errorf("me: %d %+v", code, me)
	}
	// The cookie is the page's alone.
	u, _ := url.Parse(tp.srv.URL)
	for _, ck := range b.c.Jar.Cookies(u) {
		if ck.Name == cookieName && ck.Value == "" {
			t.Error("an empty cookie")
		}
	}
	if code := b.call("POST", "/api/logout", nil, nil); code != http.StatusNoContent {
		t.Errorf("logout: %d", code)
	}
	if code := b.call("GET", "/api/me", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("after logout: %d", code)
	}

	// Wrong passwords: past a few, the address waits, even with the right
	// one; and a wrong name is as wrong as a wrong password.
	other := tp.browser(t)
	var f failure
	if code := other.call("POST", "/api/login", map[string]string{"name": "root", "password": testPassword}, &f); code != http.StatusUnauthorized || f.Error == "" {
		t.Errorf("a wrong name: %d %+v", code, f)
	}
	for range failuresAllowed - 1 {
		other.call("POST", "/api/login", map[string]string{"name": "admin", "password": "wrong"}, nil)
	}
	f = failure{}
	if code := other.call("POST", "/api/login", map[string]string{"name": "admin", "password": testPassword}, &f); code != http.StatusTooManyRequests || f.Wait < 1 {
		t.Errorf("after %d wrong passwords: %d %+v", failuresAllowed, code, f)
	}
	// Time goes by.
	tp.signIns.mu.Lock()
	tp.signIns.now = func() time.Time { return time.Now().Add(time.Hour) }
	tp.signIns.mu.Unlock()
	other.signIn()
}

func TestGuard(t *testing.T) {
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	post := func(header map[string]string, body string) int {
		req, _ := http.NewRequest("POST", tp.srv.URL+"/api/servers", strings.NewReader(body))
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := b.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(map[string]string{"Content-Type": "application/x-www-form-urlencoded", "X-Novra-Panel": "1"}, "line=x"); code != http.StatusUnsupportedMediaType {
		t.Errorf("a form: %d", code)
	}
	if code := post(map[string]string{"Content-Type": "application/json"}, "{}"); code != http.StatusForbidden {
		t.Errorf("without the page's header: %d", code)
	}
	if code := post(map[string]string{"Content-Type": "application/json", "X-Novra-Panel": "1", "Origin": "https://evil.example"}, "{}"); code != http.StatusForbidden {
		t.Errorf("from another site: %d", code)
	}
	resp, err := http.Get(tp.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("the page's headers: %v", resp.Header)
	}
}

func TestPage(t *testing.T) {
	tp := newPanel(t)
	get := func(path string) (int, string, string) {
		resp, err := http.Get(tp.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data), resp.Header.Get("Cache-Control")
	}
	for _, path := range []string{"/", "/servers/abc", "/index.html"} {
		if code, body, _ := get(path); code != http.StatusOK || !strings.Contains(body, "NovraPanel") {
			t.Errorf("%s: %d %q", path, code, body)
		}
	}
	if code, _, cache := get("/assets/app-1.js"); code != http.StatusOK || !strings.Contains(cache, "immutable") {
		t.Errorf("an asset: %d %q", code, cache)
	}
	if code, _, _ := get("/assets/gone.js"); code != http.StatusNotFound {
		t.Errorf("an asset that is not there: %d", code)
	}
	if code, body, _ := get("/api/nothing"); code != http.StatusNotFound || !strings.Contains(body, "error") {
		t.Errorf("an API path that is not there: %d %s", code, body)
	}
}

// The panel, with real servers: added by their lines, their users
// listed, added, changed and removed through it.
func TestServersAndUsers(t *testing.T) {
	line, f := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()

	var list []serverView
	if code := b.call("GET", "/api/servers", nil, &list); code != http.StatusOK || len(list) != 0 {
		t.Fatalf("no servers yet: %d %+v", code, list)
	}
	var sv serverView
	var fl failure
	if code := b.call("POST", "/api/servers", map[string]string{"line": "novra://nope"}, &fl); code != http.StatusBadRequest || fl.Error == "" {
		t.Errorf("a line that is not one: %d %+v", code, fl)
	}
	lu, _ := url.Parse(line)
	q := lu.Query()
	q.Set("pin", strings.Repeat("ab", 32))
	lu.RawQuery = q.Encode()
	wrong := lu.String()
	fl = failure{}
	if code := b.call("POST", "/api/servers", map[string]string{"line": wrong}, &fl); code != http.StatusBadGateway || !strings.Contains(fl.Error, "certificate") {
		t.Errorf("another pin: %d %+v", code, fl)
	}
	if code := b.call("POST", "/api/servers", map[string]string{"line": line, "name": "  Frankfurt  one "}, &sv); code != http.StatusCreated {
		t.Fatalf("adding: %d", code)
	}
	if sv.Name != "Frankfurt one" || sv.Host != f.API.Listen || sv.Error != "" || len(sv.Status) == 0 {
		t.Errorf("the server added: %+v", sv)
	}
	var st server.StatusView
	json.Unmarshal(sv.Status, &st)
	if st.Users != 1 {
		t.Errorf("its status: %+v", st)
	}
	raw := map[string]any{}
	b.call("GET", "/api/servers", nil, &[]any{&raw})
	if _, has := raw["token"]; has || strings.Contains(fmt.Sprint(raw), f.API.Token) {
		t.Error("the page is given the server's token")
	}
	if code := b.call("POST", "/api/servers", map[string]string{"line": line}, nil); code != http.StatusConflict {
		t.Errorf("the same server again: %d", code)
	}
	if code := b.call("PATCH", "/api/servers/"+sv.ID, map[string]string{"name": "Berlin"}, &sv); code != http.StatusOK || sv.Name != "Berlin" {
		t.Errorf("renaming: %d %+v", code, sv)
	}
	if code := b.call("PATCH", "/api/servers/"+sv.ID, map[string]string{"name": " "}, nil); code != http.StatusBadRequest {
		t.Errorf("an empty name: %d", code)
	}

	base := "/api/servers/" + sv.ID + "/users"
	var users []server.UserView
	if code := b.call("GET", base, nil, &users); code != http.StatusOK || len(users) != 1 || users[0].Name != "hemn" {
		t.Fatalf("the users: %d %+v", code, users)
	}
	var u server.UserView
	if code := b.call("POST", base, map[string]any{"name": "ali", "quota": "20GB", "days": 30, "note": "from the panel"}, &u); code != http.StatusCreated {
		t.Fatalf("adding a user: %d", code)
	}
	if u.Name != "ali" || u.Quota != 20e9 || !strings.HasPrefix(u.Link, "novra://") || u.Note != "from the panel" {
		t.Errorf("the user added: %+v", u)
	}
	if code := b.call("POST", base, map[string]any{"name": "ali"}, &fl); code != http.StatusConflict {
		t.Errorf("the same user again: %d %+v", code, fl)
	}
	if code := b.call("POST", base, map[string]any{"name": "no spaces"}, &fl); code != http.StatusBadRequest {
		t.Errorf("a bad name: %d", code)
	}
	link := u.Link
	if code := b.call("PATCH", base+"/ali", map[string]any{"disabled": true, "add_days": 10, "new_key": true}, &u); code != http.StatusOK || u.State != "disabled" || u.Link == link {
		t.Errorf("changing a user: %d %+v", code, u)
	}
	if code := b.call("GET", base+"/ali", nil, &u); code != http.StatusOK || u.State != "disabled" {
		t.Errorf("a user: %d %+v", code, u)
	}
	if code := b.call("DELETE", base+"/ali", nil, nil); code != http.StatusNoContent {
		t.Errorf("removing a user: %d", code)
	}
	if code := b.call("GET", base+"/ali", nil, &fl); code != http.StatusNotFound {
		t.Errorf("a user removed: %d %+v", code, fl)
	}
	if code := b.call("GET", "/api/servers/nope/users", nil, nil); code != http.StatusNotFound {
		t.Errorf("a server the panel does not have: %d", code)
	}

	// A server that has gone is said to be so, and the rest still listed.
	line2, _ := novraServer(t)
	var sv2 serverView
	if code := b.call("POST", "/api/servers", map[string]string{"line": line2}, &sv2); code != http.StatusCreated || sv2.Name != "127.0.0.1" {
		t.Fatalf("a second server: %d %+v", code, sv2)
	}
	if code := b.call("PATCH", "/api/servers/"+sv2.ID, map[string]string{"line": strings.Replace(line2, sv2.Host, "127.0.0.1:"+freePort(t), 1)}, &fl); code != http.StatusBadGateway {
		t.Errorf("a new line for a server not there: %d %+v", code, fl)
	}
	stored, _ := tp.store.Get(sv2.ID)
	tp.store.Update(sv2.ID, "127.0.0.1:"+freePort(t), stored.Token, stored.Pin)
	list = nil
	if code := b.call("GET", "/api/servers", nil, &list); code != http.StatusOK || len(list) != 2 || list[0].Error != "" || list[1].Error == "" {
		t.Errorf("one server gone: %d %+v", code, list)
	}
	if code := b.call("PATCH", "/api/servers/"+sv2.ID, map[string]string{"line": line2}, &sv2); code != http.StatusOK || sv2.Error != "" {
		t.Errorf("its line given again: %d %+v", code, sv2)
	}
	if code := b.call("DELETE", "/api/servers/"+sv2.ID, nil, nil); code != http.StatusNoContent {
		t.Errorf("removing a server: %d", code)
	}

	// A server added by the command, beside the running panel, is seen.
	other, err := OpenStore(filepath.Join(filepath.Dir(tp.path), "servers.json"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(context.Background(), line2, "added by hand")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond) // a file's time is not finer everywhere
	if _, err := other.Add(checked); err != nil {
		t.Fatal(err)
	}
	list = nil
	if b.call("GET", "/api/servers", nil, &list); len(list) != 2 || list[1].Name != "added by hand" {
		t.Errorf("a server added beside the panel: %+v", list)
	}
}

func TestPassword(t *testing.T) {
	tp := newPanel(t)
	b, other := tp.browser(t), tp.browser(t)
	b.signIn()
	other.signIn()
	if code := b.call("POST", "/api/password", map[string]string{"old": "wrong", "new": "another-long-password"}, nil); code != http.StatusForbidden {
		t.Errorf("with a wrong password: %d", code)
	}
	if code := b.call("POST", "/api/password", map[string]string{"old": testPassword, "new": "short"}, nil); code != http.StatusBadRequest {
		t.Errorf("a short password: %d", code)
	}
	if code := b.call("POST", "/api/password", map[string]string{"old": testPassword, "new": "another-long-password"}, nil); code != http.StatusNoContent {
		t.Fatalf("changing it: %d", code)
	}
	if code := b.call("GET", "/api/me", nil, nil); code != http.StatusOK {
		t.Errorf("the one who changed it: %d", code)
	}
	if code := other.call("GET", "/api/me", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("another sign-in, after the password changed: %d", code)
	}
	if code := other.call("POST", "/api/login", map[string]string{"name": "admin", "password": "another-long-password"}, nil); code != http.StatusOK {
		t.Errorf("the new password: %d", code)
	}

	// The command's new password, beside the running panel, ends every
	// sign-in.
	c, err := ReadConfig(tp.path)
	if err != nil {
		t.Fatal(err)
	}
	c.Admin.Hash, _ = HashPassword("from-the-command")
	time.Sleep(10 * time.Millisecond)
	if err := c.Write(tp.path); err != nil {
		t.Fatal(err)
	}
	if code := b.call("GET", "/api/me", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("after the command's new password: %d", code)
	}
}

func TestParseLine(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	token := strings.Repeat("c", 48)
	good := "novra-api://203.0.113.7:8090/?pin=" + pin + "&token=" + token
	if host, tk, p, err := ParseLine("  " + good + "\n"); err != nil || host != "203.0.113.7:8090" || tk != token || p != pin {
		t.Errorf("%q: %s %s %s %v", good, host, tk, p, err)
	}
	if host, _, _, err := ParseLine("novra-api://[2001:db8::1]:8090/?pin=" + pin + "&token=" + token); err != nil || host != "[2001:db8::1]:8090" {
		t.Errorf("IPv6: %s %v", host, err)
	}
	for _, bad := range []string{
		"https://203.0.113.7:8090/?pin=" + pin + "&token=" + token,
		"novra-api://203.0.113.7/?pin=" + pin + "&token=" + token,
		"novra-api://203.0.113.7:99999/?pin=" + pin + "&token=" + token,
		"novra-api://203.0.113.7:8090/?pin=" + pin,
		"novra-api://203.0.113.7:8090/?pin=abc&token=" + token,
		"novra://x",
	} {
		if _, _, _, err := ParseLine(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestConfig(t *testing.T) {
	hash, _ := HashPassword(testPassword)
	for _, c := range []struct {
		c  Config
		ok bool
	}{
		{Config{Listen: ":7443", TLS: &TLS{"a", "b"}, Admin: Admin{"admin", hash}, Servers: "s.json"}, true},
		{Config{Listen: "127.0.0.1:7080", Admin: Admin{"admin", hash}, Servers: "s.json"}, true},
		{Config{Listen: ":7080", Admin: Admin{"admin", hash}, Servers: "s.json"}, false},
		{Config{Listen: "7443", TLS: &TLS{"a", "b"}, Admin: Admin{"admin", hash}, Servers: "s.json"}, false},
		{Config{Listen: ":7443", TLS: &TLS{"a", "b"}, Admin: Admin{"admin", "plain"}, Servers: "s.json"}, false},
		{Config{Listen: ":7443", TLS: &TLS{"a", "b"}, Admin: Admin{"", hash}, Servers: "s.json"}, false},
	} {
		if err := c.c.Validate(); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.c, err)
		}
	}
	if p := NewPassword(); len(p) != 19 || strings.Count(p, "-") != 3 {
		t.Errorf("a new password: %q", p)
	}
}

// Under a secret path the page and its API answer there alone; elsewhere
// is not found, as on a machine with no panel. The path changes while the
// panel runs.
func TestBasePath(t *testing.T) {
	tp := newPanel(t)
	if err := tp.config.change(func(c *Config) { c.BasePath = "/s3cr3tpath/" }); err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := c.Get(tp.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data) + resp.Header.Get("Location")
	}
	for path, want := range map[string]int{
		"/": 404, "/index.html": 404, "/api/me": 404, "/assets/app-1.js": 404, "/other/": 404,
		"/s3cr3tpath/": 200, "/s3cr3tpath/assets/app-1.js": 200, "/s3cr3tpath": 301,
	} {
		if code, body := get(path); code != want {
			t.Errorf("%s: %d, want %d (%s)", path, code, want, body)
		}
	}
	if _, body := get("/"); strings.Contains(body, "NovraPanel") {
		t.Error("the root names the panel")
	}
	b := tp.browser(t)
	b.base += "/s3cr3tpath"
	b.signIn()
	var me struct{ Name string }
	if code := b.call("GET", "/api/me", nil, &me); code != http.StatusOK || me.Name != "admin" {
		t.Errorf("signed in under the path: %d %+v", code, me)
	}
	u, _ := url.Parse(tp.srv.URL + "/s3cr3tpath/")
	for _, ck := range b.c.Jar.Cookies(u) {
		if ck.Name == cookieName && ck.Path != "" && ck.Path != "/s3cr3tpath/" {
			t.Errorf("the cookie's path: %q", ck.Path)
		}
	}
	for _, bad := range []string{"/api/", "/a b/", "/x/y/"} {
		c := &Config{Listen: "127.0.0.1:1", Admin: Admin{Name: "a", Hash: "$2a$10$abcdefghijklmnopqrstuuJ8y2v7c2n2X0eS0fVcwXg7tq1cEo3y"}, Servers: "s.json", BasePath: bad}
		if err := c.Validate(); err == nil {
			t.Errorf("the path %q was taken", bad)
		}
	}
}

// A server's routing, read and changed through the panel.
func TestRoutingThroughThePanel(t *testing.T) {
	line, _ := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	var sv serverView
	if code := b.call("POST", "/api/servers", map[string]string{"line": line}, &sv); code != http.StatusCreated {
		t.Fatalf("adding: %d", code)
	}
	var r server.Routing
	if code := b.call("GET", "/api/servers/"+sv.ID+"/routing", nil, &r); code != http.StatusOK || len(r.Rules) != 0 {
		t.Fatalf("the routing: %d %+v", code, r)
	}
	want := server.Routing{
		Outbounds: []server.Outbound{{Tag: "lightwarp", Type: server.OutboundSOCKS5, Servers: []string{"127.0.0.1:1080"}}},
		Rules:     []server.RoutingRule{{DomainSuffix: []string{"openai.com"}, Outbound: "lightwarp"}},
		Default:   server.OutboundDirect,
	}
	if code := b.call("PUT", "/api/servers/"+sv.ID+"/routing", want, &r); code != http.StatusOK || len(r.Rules) != 1 || r.Outbounds[0].Tag != "lightwarp" {
		t.Fatalf("changing it: %d %+v", code, r)
	}
	var fl failure
	if code := b.call("PUT", "/api/servers/"+sv.ID+"/routing", server.Routing{Default: "nowhere"}, &fl); code < 400 || !strings.Contains(fl.Error, "nowhere") {
		t.Errorf("a routing the server refuses: %d %+v", code, fl)
	}
}

// A server's ways in, added, turned off, moved and taken away through
// the panel; the server takes each at once.
func TestWaysThroughThePanel(t *testing.T) {
	line, _ := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	var sv serverView
	if code := b.call("POST", "/api/servers", map[string]string{"line": line}, &sv); code != http.StatusCreated {
		t.Fatalf("adding: %d", code)
	}
	base := "/api/servers/" + sv.ID + "/inbounds"
	var ways []server.WayView
	if code := b.call("GET", base, nil, &ways); code != http.StatusOK || len(ways) != 1 || ways[0].State != "serving" {
		t.Fatalf("the ways: %d %+v", code, ways)
	}
	var w server.WayView
	if code := b.call("POST", base, server.WaySpec{Type: "ssh"}, &w); code != http.StatusCreated || w.N != 2 || w.State != "serving" {
		t.Fatalf("adding a way: %d %+v", code, w)
	}
	off := true
	if code := b.call("PATCH", base+"/2", server.ChangeWayRequest{Disabled: &off}, &w); code != http.StatusOK || w.State != "off" {
		t.Fatalf("turning it off: %d %+v", code, w)
	}
	port, _ := strconv.Atoi(freePort(t))
	if code := b.call("PATCH", base+"/2", server.ChangeWayRequest{Port: port}, &w); code != http.StatusOK || w.Port != port {
		t.Fatalf("moving it: %d %+v", code, w)
	}
	var fl failure
	if code := b.call("POST", base, server.WaySpec{Type: "pigeon"}, &fl); code != http.StatusBadRequest || !strings.Contains(fl.Error, "pigeon") {
		t.Errorf("a way the server refuses: %d %+v", code, fl)
	}
	if code := b.call("DELETE", base+"/2", nil, nil); code != http.StatusNoContent {
		t.Fatalf("taking it away: %d", code)
	}
	if code := b.call("DELETE", base+"/9", nil, &fl); code != http.StatusNotFound {
		t.Errorf("taking away a way that is not there: %d %+v", code, fl)
	}
	var st server.StatusView
	if code := b.call("PUT", "/api/servers/"+sv.ID+"/address", map[string]string{"address": "203.0.113.9"}, &st); code != http.StatusOK || st.Address != "203.0.113.9" {
		t.Errorf("the address: %d %+v", code, st)
	}
	if code := b.call("GET", base, nil, &ways); code != http.StatusOK || len(ways) != 1 {
		t.Errorf("the ways after: %d %+v", code, ways)
	}
}
