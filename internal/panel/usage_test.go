// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"
)

// What each user moved since the count before goes to their customer's
// day and their server's; a user reset moved what they have now; a user
// counted the first time moved nothing yet; what is kept is read back.
func TestUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), UsageFile)
	u, err := openUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{usage: u, log: slog.New(slog.DiscardHandler)}
	day1 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)
	customers := []Customer{{ID: "c1", Name: "ali", Servers: []string{"A", "B"}}, {ID: "c2", Name: "sara", Servers: []string{"A"}}}
	count := func(now time.Time, a, b map[string]int64) {
		users := map[string]map[string]remoteUser{"A": {}, "B": {}}
		for n, v := range a {
			users["A"][n] = remoteUser{Name: n, Up: v / 2, Down: v - v/2}
		}
		for n, v := range b {
			users["B"][n] = remoteUser{Name: n, Down: v}
		}
		p.countUsage(users, customers, now)
	}
	count(day1, map[string]int64{"ali": 100, "sara": 50}, map[string]int64{"ali": 10})
	count(day1.Add(time.Hour), map[string]int64{"ali": 300, "sara": 80}, map[string]int64{"ali": 40})
	count(day2, map[string]int64{"ali": 20, "sara": 90}, map[string]int64{"ali": 40, "other": 7})     // ali reset on A
	count(day2.Add(time.Hour), map[string]int64{"ali": 25, "sara": 90}, map[string]int64{"other": 9}) // ali gone from B

	want := map[string][]int64{
		"c:c1": {230, 25}, // 200+30, then 20 (reset) + 5
		"c:c2": {30, 10},
		"s:A":  {230, 35}, // 200+30, then 20+10+5
		"s:B":  {30, 2},   // other counted from its first count
	}
	for key, w := range want {
		got := p.usage.days(key, 2, day2)
		if got[0].Bytes != w[0] || got[1].Bytes != w[1] || got[1].Day != "2026-12-11" {
			t.Errorf("%s: %+v, want %v", key, got, w)
		}
	}
	if err := p.usage.save(true); err != nil {
		t.Fatal(err)
	}
	again, err := openUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.days("c:c1", 3, day2); got[0].Bytes != 0 || got[1].Bytes != 230 || got[2].Bytes != 25 {
		t.Errorf("read back: %+v", got)
	}
	if moved := again.count("A", map[string]int64{"ali": 30}); moved["ali"] != 5 {
		t.Errorf("counted on after reading back: %v", moved)
	}
}
