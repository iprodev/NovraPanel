// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/novracore/server"
)

// userKeysOf are the user keys of a link's ways.
func userKeysOf(t *testing.T, link string) []string {
	t.Helper()
	p, err := readLink(link)
	if err != nil {
		t.Fatal(err)
	}
	var chains []struct {
		Session map[string]any `json:"session"`
	}
	json.Unmarshal(p["chains"], &chains)
	var keys []string
	for _, c := range chains {
		keys = append(keys, c.Session["user_key"].(string))
	}
	return keys
}

// A customer on two servers: one key on both, one link with the ways of
// both, the servers kept to the customer's quota, end and devices; their
// page, and their link as a subscription; a new key and a reset on both;
// a server taken away, and the customer removed.
func TestCustomers(t *testing.T) {
	lineA, _ := novraServer(t)
	lineB, _ := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	var a, bb serverView
	b.call("POST", "/api/servers", map[string]string{"line": lineA, "name": "A"}, &a)
	b.call("POST", "/api/servers", map[string]string{"line": lineB, "name": "B"}, &bb)

	// A name a server has already (hemn, made with it) is not taken.
	var fl failure
	if code := b.call("POST", "/api/customers", map[string]any{"name": "hemn"}, &fl); code != http.StatusConflict || !strings.Contains(fl.Error, "hemn") {
		t.Fatalf("a name a server has: %d %+v", code, fl)
	}
	if code := b.call("POST", "/api/customers", map[string]any{"name": "a b"}, &fl); code != http.StatusBadRequest {
		t.Fatalf("a name that is none: %d", code)
	}

	var cu customerView
	if code := b.call("POST", "/api/customers", map[string]any{"name": "ali", "quota": "10GB", "days": 30, "devices": 2}, &cu); code != http.StatusCreated {
		t.Fatalf("adding ali: %d %+v", code, cu)
	}
	if len(cu.On) != 2 || cu.Key != "" || cu.Quota != 10e9 || cu.Devices != 2 || cu.State != "active" || cu.Link == "" || !strings.HasPrefix(cu.Page, "/") {
		t.Fatalf("ali: %+v", cu)
	}
	keys := userKeysOf(t, cu.Link)
	if len(keys) < 2 {
		t.Fatalf("ali's link has %d ways", len(keys))
	}
	for _, k := range keys {
		if k != keys[0] {
			t.Fatal("ali's ways do not have one key")
		}
	}
	// On each server, ali is a user with the customer's quota, end and
	// devices.
	for _, sv := range []serverView{a, bb} {
		var u server.UserView
		if code := b.call("GET", "/api/servers/"+sv.ID+"/users/ali", nil, &u); code != http.StatusOK {
			t.Fatalf("ali on %s: %d", sv.Name, code)
		}
		if u.Quota != 10e9 || u.Devices != 2 || u.ExpiresAt.IsZero() {
			t.Errorf("ali on %s: %+v", sv.Name, u)
		}
		if k := userKeysOf(t, u.Link)[0]; k != keys[0] {
			t.Errorf("ali's key on %s is another", sv.Name)
		}
	}
	if code := b.call("POST", "/api/customers", map[string]any{"name": "ALI"}, &fl); code != http.StatusConflict {
		t.Errorf("the same name again: %d", code)
	}

	// Their page, in a browser; their link, to an app.
	page := func(accept string) (int, string, http.Header) {
		req, _ := http.NewRequest("GET", tp.srv.URL+cu.Page, nil)
		req.Header.Set("Accept", accept)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body), resp.Header
	}
	code, html, _ := page("text/html")
	if code != http.StatusOK || !strings.Contains(html, "ali") || !strings.Contains(html, "data:image/svg") || !strings.Contains(html, "novra://") {
		t.Fatalf("ali's page: %d\n%s", code, html)
	}
	code, text, h := page("*/*")
	if code != http.StatusOK || !strings.HasPrefix(text, "novra://") || !strings.Contains(h.Get("Subscription-Userinfo"), "total=10000000000") {
		t.Fatalf("ali's subscription: %d %q %v", code, text, h)
	}
	if code, _, _ := page("*/*"); code != http.StatusOK {
		t.Fatal("asked twice")
	}
	req, _ := http.NewRequest("GET", tp.srv.URL+strings.TrimSuffix(cu.Page, cu.Token)+"nottheone", nil)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Errorf("a page that is no one's: %v %v", resp.StatusCode, err)
	}

	// Changed: the servers follow.
	off := true
	if code := b.call("PATCH", "/api/customers/"+cu.ID, map[string]any{"quota": "20GB", "devices": 1, "disabled": off}, &cu); code != http.StatusOK || cu.State != "disabled" {
		t.Fatalf("changing ali: %d %+v", code, cu)
	}
	for _, sv := range []serverView{a, bb} {
		var u server.UserView
		b.call("GET", "/api/servers/"+sv.ID+"/users/ali", nil, &u)
		if u.Quota != 20e9 || u.Devices != 1 || !u.Disabled {
			t.Errorf("ali on %s after the change: %+v", sv.Name, u)
		}
	}
	if code := b.call("PATCH", "/api/customers/"+cu.ID, map[string]any{"name": "other"}, &fl); code != http.StatusBadRequest {
		t.Errorf("a new name: %d", code)
	}

	// A new key, on both servers, and a new page.
	pageWas := cu.Page
	if code := b.call("PATCH", "/api/customers/"+cu.ID, map[string]any{"new_key": true}, &cu); code != http.StatusOK {
		t.Fatalf("a new key: %d", code)
	}
	if k := userKeysOf(t, cu.Link); k[0] == keys[0] || k[0] != k[len(k)-1] {
		t.Errorf("the new key: %v (was %s)", k, keys[0])
	}
	if cu.Page == "" || cu.Page == pageWas {
		t.Errorf("the page after a new key: %q (was %q)", cu.Page, pageWas)
	}

	// B taken away: ali is no longer there.
	if code := b.call("PATCH", "/api/customers/"+cu.ID, map[string]any{"servers": []string{a.ID}}, &cu); code != http.StatusOK || len(cu.On) != 1 {
		t.Fatalf("B taken away: %d %+v", code, cu)
	}
	if code := b.call("GET", "/api/servers/"+bb.ID+"/users/ali", nil, nil); code != http.StatusNotFound {
		t.Errorf("ali is still on B: %d", code)
	}
	var list []customerView
	if code := b.call("GET", "/api/customers", nil, &list); code != http.StatusOK || len(list) != 1 || list[0].Name != "ali" {
		t.Fatalf("the customers: %d %+v", code, list)
	}

	// Removed.
	if code := b.call("DELETE", "/api/customers/"+cu.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("removing ali: %d", code)
	}
	if code := b.call("GET", "/api/servers/"+a.ID+"/users/ali", nil, nil); code != http.StatusNotFound {
		t.Errorf("ali is still on A: %d", code)
	}
	if code, _, _ := page("*/*"); code != http.StatusNotFound {
		t.Errorf("the page of a customer removed: %d", code)
	}
}

// What is left of a customer's quota is shared by the servers they are
// on: each may let them use what they used there and what is left in all.
func TestQuotaShared(t *testing.T) {
	p := &Panel{}
	cu := Customer{ID: "c", Quota: 1000, Servers: []string{"a", "b"}, Before: 100}
	p.sync.put("c", "a", seen{user: remoteUser{Up: 200, Down: 100}, ok: true})
	p.sync.put("c", "b", seen{user: remoteUser{Up: 100, Down: 100}, ok: true})
	// Used 100 + 300 + 200 = 600: 400 left.
	if q := p.wantOn(cu, 300); q != 700 {
		t.Errorf("on a: %d, want 700", q)
	}
	if q := p.wantOn(cu, 200); q != 600 {
		t.Errorf("on b: %d, want 600", q)
	}
	p.sync.put("c", "b", seen{user: remoteUser{Up: 700}, ok: true})
	if q := p.wantOn(cu, 300); q != 300 {
		t.Errorf("on a with all used: %d, want 300", q)
	}
	p.sync.put("c", "a", seen{ok: true})
	p.sync.put("c", "b", seen{user: remoteUser{Up: 900}, ok: true})
	if q := p.wantOn(cu, 0); q != 1 {
		t.Errorf("nothing used there, nothing left: %d, want 1", q)
	}
	if q := p.wantOn(Customer{ID: "x"}, 500); q != 0 {
		t.Errorf("no quota: %d", q)
	}
	for _, c := range []struct {
		has, want, quota int64
		off              bool
	}{{0, 100, 1000, true}, {700, 600, 1000, true}, {600, 605, 1000, false}, {600, 620, 1000, true}} {
		if quotaOff(c.has, c.want, c.quota) != c.off {
			t.Errorf("quotaOff(%d, %d, %d)", c.has, c.want, c.quota)
		}
	}
}

func TestParseBytes(t *testing.T) {
	for in, want := range map[string]int64{"": 0, "50GB": 50e9, "1.5TB": 1.5e12, "10 MB": 10e6, "1GiB": 1 << 30, "123": 123} {
		if got, err := parseBytes(in); err != nil || got != want {
			t.Errorf("%q: %d %v, want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"x", "5 apples", "-1GB"} {
		if _, err := parseBytes(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// A certificate of the panel's own is pinned; none, nothing.
func TestPin(t *testing.T) {
	p := &Panel{}
	if p.pin() != "" {
		t.Error("a pin with no certificate")
	}
	certPEM, keyPEM, err := MakeCertificate([]string{"203.0.113.7"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	get := func() *tls.Certificate { return &c }
	p.cert.Store(&get)
	sum := sha256.Sum256(c.Certificate[0])
	if got := p.pin(); got != hex.EncodeToString(sum[:]) {
		t.Errorf("the pin: %q", got)
	}
}
