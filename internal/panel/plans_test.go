// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"net/http"
	"testing"
)

// The plans a new customer starts with: the default ones, the panel's
// own once given, kept in a backup and put back with it, and none that
// cannot be.
func TestPlans(t *testing.T) {
	tp := newPanel(t)
	b := tp.browser(t)
	if code := b.call("GET", "/api/plans", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("not signed in: %d", code)
	}
	b.signIn()
	var plans []Plan
	if code := b.call("GET", "/api/plans", nil, &plans); code != http.StatusOK || len(plans) != len(defaultPlans) || plans[0] != defaultPlans[0] {
		t.Fatalf("the default plans: %d %+v", code, plans)
	}

	mine := []Plan{{Quota: 20e9, Days: 7, Devices: 1}, {Quota: 0, Days: 0, Devices: 0}}
	if code := b.call("PUT", "/api/plans", mine, &plans); code != http.StatusOK || len(plans) != 2 || plans[0] != mine[0] || plans[1] != mine[1] {
		t.Fatalf("plans given: %d %+v", code, plans)
	}
	plans = nil
	b.call("GET", "/api/plans", nil, &plans)
	if len(plans) != 2 || plans[0] != mine[0] {
		t.Fatalf("plans kept: %+v", plans)
	}

	var fl failure
	for _, bad := range [][]Plan{
		{{Quota: -1}},
		{{Days: 4000}},
		{{Devices: 101}},
		make([]Plan, maxPlans+1),
	} {
		if code := b.call("PUT", "/api/plans", bad, &fl); code != http.StatusBadRequest || fl.Error == "" {
			t.Errorf("plans %+v: %d %+v", bad, code, fl)
		}
	}
	b.call("GET", "/api/plans", nil, &plans)
	if len(plans) != 2 {
		t.Fatalf("a refused change changed the plans: %+v", plans)
	}

	// None at all is no plan, not the default ones.
	if code := b.call("PUT", "/api/plans", []Plan{}, &plans); code != http.StatusOK || len(plans) != 0 {
		t.Fatalf("no plans: %d %+v", code, plans)
	}
	b.call("PUT", "/api/plans", mine, nil)

	// A backup has them, and putting it back puts them back.
	var backup backupFile
	if code := b.call("GET", "/api/backup", nil, &backup); code != http.StatusOK || len(backup.Customers.Plans) != 2 {
		t.Fatalf("the backup's plans: %d %+v", code, backup.Customers.Plans)
	}
	b.call("PUT", "/api/plans", []Plan{{Quota: 1e9, Days: 1, Devices: 1}}, nil)
	var restored map[string]int
	if code := b.call("POST", "/api/restore", backup, &restored); code != http.StatusOK {
		t.Fatalf("restore: %d", code)
	}
	b.call("GET", "/api/plans", nil, &plans)
	if len(plans) != 2 || plans[0] != mine[0] {
		t.Fatalf("plans after the backup was put back: %+v", plans)
	}
	backup.Customers.Plans = []Plan{{Days: -1}}
	if code := b.call("POST", "/api/restore", backup, &fl); code != http.StatusBadRequest {
		t.Fatalf("a backup with a plan that cannot be: %d", code)
	}
}
