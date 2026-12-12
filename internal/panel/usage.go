// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What customers and servers moved each day is kept for the charts: at
// each count the panel takes what each user on a server moved since the
// count before (a user whose usage went down was reset, and moved what
// they have now) and adds it to the day, for the user's customer and for
// the server. Days are UTC days.

// UsageFile is the name of the file usage is kept in, beside the panel's
// configuration.
const UsageFile = "usage.json"

// keepDays is how many days of usage are kept.
const keepDays = 90

// usageSaveEvery is how often usage that changed is written.
const usageSaveEvery = 2 * time.Minute

// usageBook keeps how much each customer and each server moved a day.
type usageBook struct {
	path  string
	mu    sync.Mutex
	f     usageFile
	dirty bool
	saved time.Time
}

type usageFile struct {
	// Days are bytes moved each day, the oldest first, by what moved
	// them: "c:ID" a customer, "s:ID" a server.
	Days map[string][]dayBytes `json:"days"`
	// Last is each user's total when last counted, by "u:SERVER/NAME".
	Last map[string]int64 `json:"last"`
}

// dayBytes is what was moved on a day.
type dayBytes struct {
	Day   string `json:"day"`
	Bytes int64  `json:"bytes"`
}

// openUsage reads the usage kept at path; a file that is not there, or
// cannot be read, is a book with nothing in it yet.
func openUsage(path string) (*usageBook, error) {
	u := &usageBook{path: path, f: usageFile{Days: map[string][]dayBytes{}, Last: map[string]int64{}}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return u, nil
	}
	if err != nil {
		return u, err
	}
	var f usageFile
	if err := json.Unmarshal(b, &f); err != nil {
		return u, err
	}
	if f.Days != nil {
		u.f.Days = f.Days
	}
	if f.Last != nil {
		u.f.Last = f.Last
	}
	return u, nil
}

// count takes what the users of one server have moved in all, by name,
// and returns what each moved since the count before; a user not counted
// before moved nothing yet. Users no longer there are forgotten.
func (u *usageBook) count(server string, totals map[string]int64) map[string]int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	prefix := "u:" + server + "/"
	moved := make(map[string]int64, len(totals))
	for name, total := range totals {
		key := prefix + name
		last, seen := u.f.Last[key]
		if !seen || last != total {
			u.f.Last[key] = total
			u.dirty = true
		}
		switch {
		case !seen:
		case total >= last:
			moved[name] = total - last
		default:
			moved[name] = total // reset since
		}
	}
	for key := range u.f.Last {
		if name, ok := strings.CutPrefix(key, prefix); ok {
			if _, there := totals[name]; !there {
				delete(u.f.Last, key)
				u.dirty = true
			}
		}
	}
	return moved
}

// add adds bytes to what key moved on the day of now.
func (u *usageBook) add(key string, bytes int64, now time.Time) {
	if bytes <= 0 {
		return
	}
	day := now.UTC().Format(time.DateOnly)
	u.mu.Lock()
	defer u.mu.Unlock()
	days := u.f.Days[key]
	if n := len(days); n > 0 && days[n-1].Day == day {
		days[n-1].Bytes += bytes
	} else {
		days = append(days, dayBytes{Day: day, Bytes: bytes})
	}
	if over := len(days) - keepDays; over > 0 {
		days = append(days[:0:0], days[over:]...)
	}
	u.f.Days[key] = days
	u.dirty = true
}

// days is what key moved on each of the n days to now's, the oldest
// first, a day with nothing moved included.
func (u *usageBook) days(key string, n int, now time.Time) []dayBytes {
	u.mu.Lock()
	byDay := map[string]int64{}
	for _, d := range u.f.Days[key] {
		byDay[d.Day] = d.Bytes
	}
	u.mu.Unlock()
	out := make([]dayBytes, n)
	today := now.UTC()
	for i := range n {
		day := today.AddDate(0, 0, i-n+1).Format(time.DateOnly)
		out[i] = dayBytes{Day: day, Bytes: byDay[day]}
	}
	return out
}

// forget forgets what key moved.
func (u *usageBook) forget(key string) {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.f.Days[key]; ok {
		delete(u.f.Days, key)
		u.dirty = true
	}
}

// save writes the book if it changed, at most every usageSaveEvery unless
// now is true.
func (u *usageBook) save(now bool) error {
	u.mu.Lock()
	if !u.dirty || (!now && time.Since(u.saved) < usageSaveEvery) {
		u.mu.Unlock()
		return nil
	}
	b, err := json.Marshal(u.f)
	u.dirty, u.saved = false, time.Now()
	u.mu.Unlock()
	if err != nil {
		return err
	}
	return writeAtomic(u.path, append(b, '\n'))
}

// countUsage adds to the days what each customer and server moved since
// the count before, from what the servers that answered said of their
// users.
func (p *Panel) countUsage(users map[string]map[string]remoteUser, customers []Customer, now time.Time) {
	moved := map[string]map[string]int64{}
	for id, list := range users {
		totals := make(map[string]int64, len(list))
		for name, ru := range list {
			totals[name] = ru.Up + ru.Down
		}
		m := p.usage.count(id, totals)
		moved[id] = m
		var all int64
		for _, b := range m {
			all += b
		}
		p.usage.add("s:"+id, all, now)
	}
	for _, cu := range customers {
		var b int64
		for _, id := range cu.Servers {
			b += moved[id][cu.Name]
		}
		p.usage.add("c:"+cu.ID, b, now)
	}
	if err := p.usage.save(false); err != nil {
		p.log.Warn("usage could not be written", "err", err)
	}
}

// usageDays is how many days a usage chart asks for: 30, or as many as
// it says, up to keepDays.
func usageDays(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || n <= 0 {
		return 30
	}
	return min(n, keepDays)
}

// usageView is what was moved each day, and in all those days.
type usageView struct {
	Days  []dayBytes `json:"days"`
	Total int64      `json:"total"`
}

func usageOf(days []dayBytes) usageView {
	v := usageView{Days: days}
	for _, d := range days {
		v.Total += d.Bytes
	}
	return v
}

func (p *Panel) customerUsage(w http.ResponseWriter, r *http.Request) {
	cu, err := p.ownCustomer(r, r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usageOf(p.usage.days("c:"+cu.ID, usageDays(r), time.Now())))
}

func (p *Panel) serverUsage(w http.ResponseWriter, r *http.Request) {
	sv, err := p.store.Get(r.PathValue("id"))
	if err != nil {
		p.storeFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usageOf(p.usage.days("s:"+sv.ID, usageDays(r), time.Now())))
}
