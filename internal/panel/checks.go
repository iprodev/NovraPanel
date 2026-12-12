// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/iprodev/novracore/check"
)

// The panel tries a server's ways from where it runs, as a client would:
// with a user of its own on the server (checkUser), each way once, built
// and then out to the internet through it. For a way through Cloudflare it
// also asks Cloudflare for the name, which says in its error why it could
// not reach the server; for a way over DNS, whether the zone's name server
// is this server. What it finds is a word (problem) the page says in the
// user's language, with what to do.

// checkUser is the panel's own user on each server, for trying its ways:
// not a customer, left out of the page's lists.
const checkUser = "panel-check"

// checkOut is where a way is tried out to, through the server; tests put
// their own in its place ("": the check's own, 1.1.1.1:443).
var checkOut = ""

type wayCheck struct {
	check.Way
	Port    string `json:"port,omitempty"`
	Proto   string `json:"proto,omitempty"`
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type checkView struct {
	Ways []wayCheck `json:"ways"`
	// Local: the server is on the panel's machine, so the ways were tried
	// from inside it, which a firewall at the provider does not see.
	Local bool      `json:"local,omitempty"`
	At    time.Time `json:"at"`
}

func (p *Panel) checkWays(w http.ResponseWriter, r *http.Request) {
	sv, ok := p.server(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	rm := p.remote(sv)
	link, err := p.checkLink(ctx, rm)
	if err != nil {
		p.remoteFailed(w, err)
		return
	}
	link, err = oneChainEach(link)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	var status struct {
		Address string `json:"address"`
	}
	if raw, err := rm.Do(ctx, http.MethodGet, "/api/status", nil); err == nil {
		json.Unmarshal(raw, &status)
	}
	ways, err := check.Link(ctx, link, check.Options{Timeout: 12 * time.Second, Out: checkOut})
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	host, _, _ := net.SplitHostPort(sv.Host)
	v := checkView{Ways: make([]wayCheck, len(ways)), Local: isLoopbackHost(host), At: time.Now().UTC()}
	for i, way := range ways {
		c := wayCheck{Way: way, Problem: way.Reason}
		if _, port, err := net.SplitHostPort(way.Server); err == nil {
			c.Port, c.Proto = port, "tcp"
		}
		switch way.Kind {
		case "quic":
			c.Proto = "udp"
		case "dns":
			c.Port, c.Proto = "53", "udp"
		case "cdn":
			c.Port, c.Proto = "443", "tcp"
		}
		switch {
		case way.Kind == "cdn":
			if problem, detail := cdnProblem(ctx, way.Server, status.Address); problem != "" && (!way.OK || problem == "cdn_not_proxied") {
				c.Problem, c.Detail = problem, detail
			}
		case way.Kind == "dns" && !way.OK:
			if problem, detail := dnsProblem(ctx, way.Server, status.Address); problem != "" {
				c.Problem, c.Detail = problem, detail
			}
		}
		if way.OK && way.Out {
			c.Problem = ""
		}
		v.Ways[i] = c
	}
	writeJSON(w, http.StatusOK, v)
}

// checkLink is the link of the panel's own user on a server, made the
// first time.
func (p *Panel) checkLink(ctx context.Context, rm *Remote) (string, error) {
	var u struct {
		Link string `json:"link"`
	}
	raw, err := rm.Do(ctx, http.MethodGet, "/api/users/"+checkUser, nil)
	var re *RemoteError
	if errors.As(err, &re) && re.Status == http.StatusNotFound {
		raw, err = rm.Do(ctx, http.MethodPost, "/api/users", map[string]any{"name": checkUser, "note": "NovraPanel's own, for trying the ways"})
	}
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &u); err != nil || u.Link == "" {
		return "", errors.New("the server gave no link for the panel's own user: it has no way in")
	}
	return u.Link, nil
}

// oneChainEach keeps one chain of each way: the forms of a TLS handshake
// differ to a censor, not to a firewall.
func oneChainEach(link string) (string, error) {
	p, err := readLink(link)
	if err != nil {
		return "", err
	}
	var chains []map[string]json.RawMessage
	if err := json.Unmarshal(p["chains"], &chains); err != nil {
		return "", err
	}
	var seen []string
	var kept []map[string]json.RawMessage
	for _, c := range chains {
		var stage struct {
			Type   string `json:"type"`
			Server string `json:"server"`
			Host   string `json:"host"`
			Zone   string `json:"zone"`
		}
		json.Unmarshal(c["session"], &stage)
		if wire, ok := c["wire"]; ok {
			var z struct {
				Zone string `json:"zone"`
			}
			json.Unmarshal(wire, &z)
			stage.Zone = z.Zone
		}
		key := stage.Type + " " + stage.Server + " " + stage.Host + " " + stage.Zone
		if slices.Contains(seen, key) {
			continue
		}
		seen = append(seen, key)
		kept = append(kept, c)
	}
	raw, _ := json.Marshal(kept)
	p["chains"] = raw
	return writeLink(p)
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// cdnProblem asks for a name behind Cloudflare as a browser would, and
// reads what is wrong from the answer: Cloudflare names its own errors.
func cdnProblem(ctx context.Context, host, serverAddress string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return "cdn_no_record", host
	}
	for _, ip := range ips {
		if serverAddress != "" && ip.IP.String() == serverAddress {
			return "cdn_not_proxied", host
		}
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/", nil)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "cdn_unreachable", err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	cf := resp.Header.Get("CF-RAY") != "" || strings.EqualFold(resp.Header.Get("Server"), "cloudflare")
	switch {
	case !cf:
		return "cdn_not_cloudflare", resp.Header.Get("Server")
	case resp.StatusCode == 525:
		return "cdn_525", ""
	case resp.StatusCode == 526:
		return "cdn_526", ""
	case resp.StatusCode == 521:
		return "cdn_521", ""
	case resp.StatusCode == 522 || resp.StatusCode == 524:
		return "cdn_522", ""
	case resp.StatusCode == 523:
		return "cdn_523", ""
	case resp.StatusCode == 530 && strings.Contains(string(body), "1016"):
		return "cdn_1016", ""
	case resp.StatusCode >= 500:
		return "cdn_other", resp.Status
	}
	// The server's own page or the decoy answered through Cloudflare: the
	// way's trouble is elsewhere (WebSockets off at Cloudflare, say).
	return "cdn_websocket", ""
}

// dnsProblem says whether the zone of a way over DNS is handed to this
// server.
func dnsProblem(ctx context.Context, zone, serverAddress string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ns, err := net.DefaultResolver.LookupNS(ctx, zone)
	if err != nil || len(ns) == 0 {
		return "dns_no_ns", zone
	}
	if serverAddress == "" || net.ParseIP(serverAddress) == nil {
		return "", ""
	}
	var got []string
	for _, n := range ns {
		ips, _ := net.DefaultResolver.LookupIPAddr(ctx, strings.TrimSuffix(n.Host, "."))
		for _, ip := range ips {
			if ip.IP.String() == serverAddress {
				return "", ""
			}
			got = append(got, ip.IP.String())
		}
	}
	return "dns_ns_elsewhere", strings.Join(got, ", ")
}
