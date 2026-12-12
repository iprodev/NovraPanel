// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"net/http"
	"strings"
	"testing"
)

// A reseller signs in with their own name, sees and changes their own
// customers alone, within their credit, their number of customers and
// their servers; what their customers did not use comes back, what they
// used stays spent; turned off, they are out; removed, their customers are
// the owner's.
func TestResellers(t *testing.T) {
	lineA, _ := novraServer(t)
	lineB, _ := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	var a, bb serverView
	b.call("POST", "/api/servers", map[string]string{"line": lineA, "name": "A"}, &a)
	b.call("POST", "/api/servers", map[string]string{"line": lineB, "name": "B"}, &bb)

	var fl failure
	if code := b.call("POST", "/api/resellers", map[string]any{"name": "admin", "password": "rez-long-password"}, &fl); code != http.StatusBadRequest {
		t.Errorf("a reseller with the owner's name: %d %+v", code, fl)
	}
	var rv resellerView
	if code := b.call("POST", "/api/resellers", map[string]any{"name": "rez", "password": "rez-long-password", "credit": "20GB", "max_customers": 2, "servers": []string{a.ID}}, &rv); code != http.StatusCreated {
		t.Fatalf("adding a reseller: %d %+v", code, rv)
	}
	if rv.Hash != "" || rv.Credit != 20e9 || rv.MaxCustomers != 2 {
		t.Fatalf("the reseller: %+v", rv)
	}

	r := tp.browser(t)
	var me meView
	if code := r.call("POST", "/api/login", map[string]string{"name": "rez", "password": "rez-long-password"}, &me); code != http.StatusOK {
		t.Fatalf("the reseller signing in: %d", code)
	}
	if me.Role != "reseller" || me.Credit != 20e9 || len(me.Servers) != 1 || me.Servers[0].ID != a.ID {
		t.Fatalf("the reseller is: %+v", me)
	}
	// What is the owner's alone.
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/servers"}, {"GET", "/api/servers/" + a.ID}, {"GET", "/api/servers/" + a.ID + "/users"},
		{"GET", "/api/resellers"}, {"PUT", "/api/plans"}, {"GET", "/api/backup"}, {"POST", "/api/restore"},
		{"GET", "/api/updates"}, {"POST", "/api/join"}, {"GET", "/api/reports"}, {"GET", "/api/servers/" + a.ID + "/usage"},
	} {
		if code := r.call(c.method, c.path, map[string]any{}, nil); code != http.StatusForbidden {
			t.Errorf("a reseller, %s %s: %d", c.method, c.path, code)
		}
	}
	var plans []Plan
	r.call("GET", "/api/plans", nil, &plans)
	for _, pl := range plans {
		if pl.Quota == 0 {
			t.Errorf("a reseller is offered a plan with no limit: %+v", plans)
		}
	}

	var c1, c2 customerView
	if code := r.call("POST", "/api/customers", map[string]any{"name": "c1", "quota": "15GB", "days": 30}, &c1); code != http.StatusCreated {
		t.Fatalf("the reseller adding c1: %d", code)
	}
	if len(c1.Servers) != 1 || c1.Servers[0] != a.ID || c1.Owner != rv.ID {
		t.Fatalf("c1: %+v", c1.Customer)
	}
	for _, c := range []struct {
		why  string
		body map[string]any
		code int
	}{
		{"past the credit", map[string]any{"name": "c2", "quota": "10GB"}, http.StatusForbidden},
		{"no limit", map[string]any{"name": "c2"}, http.StatusForbidden},
		{"on a server not theirs", map[string]any{"name": "c2", "quota": "5GB", "servers": []string{bb.ID}}, http.StatusForbidden},
		{"for another", map[string]any{"name": "c2", "quota": "5GB", "owner": ""}, http.StatusForbidden},
	} {
		if code := r.call("POST", "/api/customers", c.body, &fl); code != c.code {
			t.Errorf("%s: %d %+v", c.why, code, fl)
		}
	}
	if code := r.call("POST", "/api/customers", map[string]any{"name": "c2", "quota": "5GB"}, &c2); code != http.StatusCreated {
		t.Fatalf("c2: %d", code)
	}
	if code := r.call("POST", "/api/customers", map[string]any{"name": "c3", "quota": "1GB"}, &fl); code != http.StatusForbidden || !strings.Contains(fl.Error, "2 customers") {
		t.Errorf("past the customers: %d %+v", code, fl)
	}

	// The owner's own customer is not the reseller's to see.
	var own customerView
	if code := b.call("POST", "/api/customers", map[string]any{"name": "own"}, &own); code != http.StatusCreated {
		t.Fatalf("the owner's customer: %d", code)
	}
	var list []customerView
	r.call("GET", "/api/customers", nil, &list)
	if len(list) != 2 {
		t.Errorf("the reseller sees %d customers", len(list))
	}
	for _, c := range []struct{ method, path string }{{"GET", "/api/customers/" + own.ID}, {"PATCH", "/api/customers/" + own.ID}, {"DELETE", "/api/customers/" + own.ID}, {"GET", "/api/customers/" + own.ID + "/usage"}} {
		if code := r.call(c.method, c.path, map[string]any{"note": "x"}, nil); code != http.StatusNotFound {
			t.Errorf("the reseller, %s the owner's customer: %d", c.method, code)
		}
	}
	b.call("GET", "/api/customers", nil, &list)
	for _, c := range list {
		if c.ID == c1.ID && c.OwnerName != "rez" {
			t.Errorf("the owner sees c1 as %q's", c.OwnerName)
		}
	}

	// Changes within the credit, and past it.
	if code := r.call("PATCH", "/api/customers/"+c1.ID, map[string]any{"quota": "10GB"}, nil); code != http.StatusOK {
		t.Errorf("lowering c1: %d", code)
	}
	if code := r.call("PATCH", "/api/customers/"+c2.ID, map[string]any{"quota": "10GB"}, nil); code != http.StatusOK {
		t.Errorf("raising c2 to the credit: %d", code)
	}
	if code := r.call("PATCH", "/api/customers/"+c2.ID, map[string]any{"quota": "11GB"}, &fl); code != http.StatusForbidden {
		t.Errorf("raising c2 past the credit: %d", code)
	}
	if code := r.call("PATCH", "/api/customers/"+c2.ID, map[string]any{"quota": "0"}, nil); code != http.StatusForbidden {
		t.Errorf("c2 with no limit: %d", code)
	}

	// c2 used 3 GB: their quota is no less, and removed, what they used
	// stays spent.
	tp.sync.put(c2.ID, a.ID, seen{user: remoteUser{Name: "c2", Up: 1e9, Down: 2e9}, ok: true})
	if code := r.call("PATCH", "/api/customers/"+c2.ID, map[string]any{"quota": "2GB"}, &fl); code != http.StatusForbidden {
		t.Errorf("a quota below what was used: %d", code)
	}
	tp.sync.put(c2.ID, a.ID, seen{user: remoteUser{Name: "c2", Up: 1e9, Down: 2e9}, ok: true})
	if code := r.call("DELETE", "/api/customers/"+c2.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("removing c2: %d", code)
	}
	r.call("GET", "/api/me", nil, &me)
	if me.Given != 13e9 || me.Customers != 1 {
		t.Errorf("after c2 went, the reseller gave %d, has %d customers", me.Given, me.Customers)
	}
	var rs []resellerView
	b.call("GET", "/api/resellers", nil, &rs)
	if len(rs) != 1 || rs[0].Spent != 3e9 || rs[0].Customers != 1 || rs[0].Given != 13e9 {
		t.Errorf("the owner sees: %+v", rs)
	}

	// The reseller's own password.
	if code := r.call("POST", "/api/password", map[string]string{"old": "rez-long-password", "new": "rez-new-long-password"}, nil); code != http.StatusNoContent {
		t.Errorf("the reseller's password: %d", code)
	}
	if code := r.call("GET", "/api/me", nil, nil); code != http.StatusOK {
		t.Errorf("after their new password: %d", code)
	}

	// Turned off, they are out at once, and cannot sign in.
	if code := b.call("PATCH", "/api/resellers/"+rv.ID, map[string]any{"disabled": true}, nil); code != http.StatusOK {
		t.Fatalf("turning the reseller off: %d", code)
	}
	if code := r.call("GET", "/api/customers", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("a reseller turned off: %d", code)
	}
	if code := r.call("POST", "/api/login", map[string]string{"name": "rez", "password": "rez-new-long-password"}, nil); code != http.StatusUnauthorized {
		t.Errorf("a reseller turned off signing in: %d", code)
	}

	// Removed, their customers are the owner's.
	if code := b.call("DELETE", "/api/resellers/"+rv.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("removing the reseller: %d", code)
	}
	var got customerView
	b.call("GET", "/api/customers/"+c1.ID, nil, &got)
	if got.Owner != "" || got.OwnerName != "" {
		t.Errorf("c1 after the reseller went: %+v", got.Customer)
	}
}
