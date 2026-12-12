// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// A server that had users before the panel came has users that are not
// the panel's customers. adopt makes each of them a customer on that
// server, with the same key (so the links they have go on working), quota,
// end, devices and note: from then on the panel keeps them, as it keeps
// the rest.

type adoptView struct {
	Adopted []string          `json:"adopted"`
	Skipped map[string]string `json:"skipped,omitempty"`
}

func (p *Panel) adopt(w http.ResponseWriter, r *http.Request) {
	sv, ok := p.server(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rm := p.remote(sv)
	raw, err := rm.Do(ctx, http.MethodGet, "/api/users", nil)
	if err != nil {
		p.remoteFailed(w, err)
		return
	}
	var users []struct {
		remoteUser
		Note string `json:"note"`
	}
	if err := json.Unmarshal(raw, &users); err != nil {
		fail(w, http.StatusBadGateway, "the server's users could not be read")
		return
	}
	list, err := p.customers.List()
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	theirs := map[string]bool{}
	for _, cu := range list {
		for _, id := range cu.Servers {
			if id == sv.ID {
				theirs[strings.ToLower(cu.Name)] = true
			}
		}
	}
	v := adoptView{Adopted: []string{}, Skipped: map[string]string{}}
	for _, u := range users {
		if u.Name == checkUser || u.Name == "keyless" || theirs[strings.ToLower(u.Name)] {
			continue
		}
		raw, err := rm.Do(ctx, http.MethodGet, "/api/users/"+u.Name+"/link", nil)
		var l struct {
			Link string `json:"link"`
		}
		if err != nil || json.Unmarshal(raw, &l) != nil {
			v.Skipped[u.Name] = "its link could not be had"
			continue
		}
		key, err := userKeyOf(l.Link)
		if err != nil {
			v.Skipped[u.Name] = err.Error()
			continue
		}
		cu := Customer{Name: u.Name, Key: key, Quota: u.Quota, Expires: u.Expires, Devices: u.Devices, Disabled: u.Disabled, Note: u.Note, Servers: []string{sv.ID}}
		if _, err := p.customers.Add(cu); err != nil {
			if errors.Is(err, ErrSameCustomer) {
				v.Skipped[u.Name] = "a customer of that name is on other servers"
			} else {
				v.Skipped[u.Name] = err.Error()
			}
			continue
		}
		v.Adopted = append(v.Adopted, u.Name)
	}
	if len(v.Adopted) > 0 {
		p.log.Info("a server's users were made customers", "server", sv.Name, "customers", strings.Join(v.Adopted, ", "))
		go p.syncCustomers(context.Background())
	}
	writeJSON(w, http.StatusOK, v)
}

// userKeyOf is the user's key a link holds.
func userKeyOf(link string) (string, error) {
	p, err := readLink(link)
	if err != nil {
		return "", err
	}
	var chains []struct {
		Session json.RawMessage `json:"session"`
	}
	json.Unmarshal(p["chains"], &chains)
	for _, c := range chains {
		var s struct {
			UserKey string `json:"user_key"`
		}
		if json.Unmarshal(c.Session, &s) == nil && s.UserKey != "" {
			if b, err := hex.DecodeString(s.UserKey); err == nil && len(b) == 32 {
				return s.UserKey, nil
			}
			return "", errors.New("its link holds a key the panel does not read")
		}
	}
	return "", errors.New("its link holds no user key")
}
