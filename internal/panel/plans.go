// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"fmt"
	"net/http"
	"slices"
)

// A plan is what a new customer starts with, picked on the page and then
// changed one gigabyte, one day or one device at a time: a quota in bytes
// (0, none), a number of days (0, no end) and of devices at once (0, any).
// The plans are kept with the customers, so that a backup has them.
type Plan struct {
	Quota   int64 `json:"quota"`
	Days    int   `json:"days"`
	Devices int   `json:"devices"`
}

// maxPlans is how many plans the page offers at most.
const maxPlans = 8

// defaultPlans are a panel's plans until it is given its own.
var defaultPlans = []Plan{
	{Quota: 50e9, Days: 30, Devices: 2},
	{Quota: 150e9, Days: 90, Devices: 2},
	{Quota: 0, Days: 30, Devices: 1},
}

func (pl Plan) check() error {
	switch {
	case pl.Quota < 0 || pl.Quota > 1e15:
		return fmt.Errorf("a plan's quota is from nothing (no limit) to 1 PB")
	case pl.Days < 0 || pl.Days > 3650:
		return fmt.Errorf("a plan's days are from 0 (no end) to 3650")
	case pl.Devices < 0 || pl.Devices > 100:
		return fmt.Errorf("a plan's devices are from 0 (any number) to 100")
	}
	return nil
}

// Plans are the panel's plans: its own, or the default ones.
func (c *Customers) Plans() ([]Plan, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return nil, err
	}
	if c.file.Plans == nil {
		return slices.Clone(defaultPlans), nil
	}
	return slices.Clone(c.file.Plans), nil
}

// SetPlans keeps plans as the panel's own; none at all is no plan.
func (c *Customers) SetPlans(plans []Plan) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return err
	}
	c.file.Plans = append([]Plan{}, plans...)
	return c.saveLocked()
}

func (p *Panel) getPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := p.customers.Plans()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	if resellerOf(r) != "" {
		// No limit is the owner's alone to give.
		plans = slices.DeleteFunc(plans, func(pl Plan) bool { return pl.Quota == 0 })
	}
	writeJSON(w, http.StatusOK, plans)
}

func (p *Panel) setPlans(w http.ResponseWriter, r *http.Request) {
	var plans []Plan
	if !readJSON(w, r, &plans) {
		return
	}
	if len(plans) > maxPlans {
		fail(w, http.StatusBadRequest, fmt.Sprintf("%d plans at most", maxPlans))
		return
	}
	for _, pl := range plans {
		if err := pl.check(); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := p.customers.SetPlans(plans); err != nil {
		p.customersFailed(w, err)
		return
	}
	p.getPlans(w, r)
}
