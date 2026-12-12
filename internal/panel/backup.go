// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// A backup is the panel's servers (with the lines to reach them: tokens
// and pins) and its customers (with their keys), in one file, to move the
// panel to another machine or to keep. The page's own settings (where it
// answers, who signs in) are the machine's, and stay as they are. Whoever
// has the file manages the servers: it is kept like a password.

const backupKind = "novra-panel-backup"

type backupFile struct {
	Kind      string        `json:"kind"`
	Version   int           `json:"version"`
	At        time.Time     `json:"at"`
	Panel     string        `json:"panel,omitempty"`
	Servers   []Server      `json:"servers"`
	Customers customersFile `json:"customers"`
}

func (p *Panel) backup(w http.ResponseWriter, r *http.Request) {
	servers, err := p.store.List()
	if err != nil {
		fail(w, http.StatusInternalServerError, "the servers cannot be read")
		return
	}
	customers, err := p.customers.snapshot()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	b := backupFile{Kind: backupKind, Version: 1, At: time.Now().UTC().Truncate(time.Second), Panel: p.version, Servers: servers, Customers: customers}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="novra-panel-backup-%s.json"`, b.At.Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, b)
}

func (p *Panel) restore(w http.ResponseWriter, r *http.Request) {
	var b backupFile
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "this is not a backup of NovraPanel")
		return
	}
	if b.Kind != backupKind || b.Version != 1 {
		fail(w, http.StatusBadRequest, "this is not a backup of NovraPanel")
		return
	}
	ids := map[string]bool{}
	for _, sv := range b.Servers {
		if sv.ID == "" || sv.Host == "" || sv.Token == "" || len(sv.Pin) != 64 || ids[sv.ID] {
			fail(w, http.StatusBadRequest, "the backup's servers are not whole")
			return
		}
		ids[sv.ID] = true
	}
	resellers := map[string]bool{}
	for _, rs := range b.Customers.Resellers {
		if rs.ID == "" || rs.Name == "" || rs.Hash == "" || resellers[rs.ID] || rs.Credit < 0 {
			fail(w, http.StatusBadRequest, "the backup's resellers are not whole")
			return
		}
		resellers[rs.ID] = true
	}
	for _, cu := range b.Customers.Customers {
		if cu.Owner != "" && !resellers[cu.Owner] {
			fail(w, http.StatusBadRequest, "a customer in the backup is a reseller's it does not have")
			return
		}
		if cu.ID == "" || cu.Name == "" || len(cu.Key) != 64 || cu.Token == "" {
			fail(w, http.StatusBadRequest, "the backup's customers are not whole")
			return
		}
		for _, id := range cu.Servers {
			if !ids[id] {
				fail(w, http.StatusBadRequest, "a customer in the backup is on a server it does not have")
				return
			}
		}
	}
	if len(b.Customers.Plans) > maxPlans {
		fail(w, http.StatusBadRequest, "the backup's plans are not whole")
		return
	}
	for _, pl := range b.Customers.Plans {
		if pl.check() != nil {
			fail(w, http.StatusBadRequest, "the backup's plans are not whole")
			return
		}
	}
	if err := p.store.Replace(b.Servers); err != nil {
		fail(w, http.StatusInternalServerError, "the servers could not be written")
		return
	}
	if b.Customers.Customers == nil {
		b.Customers.Customers = []Customer{}
	}
	if err := p.customers.replace(b.Customers); err != nil {
		p.customersFailed(w, err)
		return
	}
	p.log.Info("a backup was restored", "servers", len(b.Servers), "customers", len(b.Customers.Customers))
	go p.syncCustomers(context.Background())
	writeJSON(w, http.StatusOK, map[string]int{"servers": len(b.Servers), "customers": len(b.Customers.Customers)})
}
