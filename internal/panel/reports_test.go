// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iprodev/novracore/server"
)

// Reports are gathered by country, mobile network and way, the ways that
// work best first; a customer's own are theirs to see.
func TestReportsView(t *testing.T) {
	lineA, _ := novraServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()
	var a serverView
	b.call("POST", "/api/servers", map[string]string{"line": lineA, "name": "A"}, &a)
	var ali customerView
	if code := b.call("POST", "/api/customers", map[string]any{"name": "ali", "quota": "10GB"}, &ali); code != http.StatusCreated {
		t.Fatalf("ali: %d", code)
	}

	now := time.Now().UTC().Truncate(time.Second)
	tls := func(ok bool, ms int, why string) reportTry {
		return reportTry{Way: "tls", Form: "whole", Port: 443, OK: ok, MS: ms, Why: why}
	}
	reality := func(ok bool, ms int, why string) reportTry {
		return reportTry{Way: "reality", Port: 443, OK: ok, MS: ms, Why: why}
	}
	tp.reports.take(a.ID, []panelReport{
		{Time: now.Add(-3 * time.Hour), User: "ali", Country: "IR", Operator: "432-11", Tries: []reportTry{reality(false, 0, "timeout"), tls(true, 900, "")}},
		{Time: now.Add(-2 * time.Hour), User: "ali", Country: "IR", Operator: "432-11", Tries: []reportTry{reality(false, 0, "reset"), tls(true, 500, "")}},
		{Time: now.Add(-1 * time.Hour), User: "sara", Country: "IR", Operator: "432-35", Tries: []reportTry{reality(true, 300, "")}},
		{Time: now.Add(-30 * time.Minute), User: "x", Country: "CN", Tries: []reportTry{tls(false, 0, "tls")}},
		{Time: now.Add(-10 * 24 * time.Hour), User: "old", Country: "IR", Operator: "432-11", Tries: []reportTry{tls(false, 0, "timeout")}},
	}, time.Now())
	// Asked again, what was had already is not taken twice.
	tp.reports.take(a.ID, []panelReport{{Time: now.Add(-2 * time.Hour), User: "ali", Country: "IR", Tries: []reportTry{tls(true, 1, "")}}}, time.Now())

	var v reportsView
	if code := b.call("GET", "/api/reports?days=7", nil, &v); code != http.StatusOK {
		t.Fatalf("reports: %d", code)
	}
	if v.Total != 4 || len(v.Countries) != 2 || v.Countries[0].Country != "IR" || v.Countries[0].Reports != 3 {
		t.Fatalf("reports: total %d, countries %+v", v.Total, v.Countries)
	}
	var mci []*reportGroup
	for _, g := range v.Groups {
		if g.Country == "IR" && g.Operator == "432-11" {
			mci = append(mci, g)
		}
	}
	if len(mci) != 2 || mci[0].Way != "tls" || mci[0].OK != 2 || mci[0].MS != 900 || mci[0].OperatorName == "" ||
		mci[1].Way != "reality" || mci[1].Failed != 2 || mci[1].Why["timeout"] != 1 || mci[1].Why["reset"] != 1 {
		for _, g := range mci {
			t.Logf("%+v", *g)
		}
		t.Fatal("Hamrah-e Aval's ways")
	}
	if len(v.Servers) != 1 || v.Servers[0].Reports != 4 || !v.Servers[0].Keeps {
		t.Errorf("servers: %+v", v.Servers)
	}
	b.call("GET", "/api/reports?days=7&country=cn", nil, &v)
	if v.Total != 1 || len(v.Groups) != 1 || v.Groups[0].Why["tls"] != 1 {
		t.Errorf("China alone: %d, %+v", v.Total, v.Groups)
	}

	var mine []customerReport
	if code := b.call("GET", "/api/customers/"+ali.ID+"/reports", nil, &mine); code != http.StatusOK || len(mine) != 2 || !mine[0].Time.After(mine[1].Time) || mine[0].ServerName != "A" {
		t.Errorf("ali's reports: %d %+v", code, mine)
	}
}

// The panel gathers a server's reports, and asks after that for the new
// ones alone.
func TestReportsGathered(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	kept := []map[string]any{
		{"time": now.Add(-2 * time.Minute), "user": "ali", "country": "IR", "operator": "432-35", "tries": []map[string]any{{"way": "tls", "port": 443, "ok": true, "ms": 700}}},
		{"time": now.Add(-time.Minute), "user": "sara", "country": "IR", "tries": []map[string]any{{"way": "reality", "port": 443, "why": "timeout"}}},
	}
	b, _ := json.Marshal(kept)
	if err := os.WriteFile(filepath.Join(dir, server.ReportsFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	line, _ := novraServerIn(t, dir)
	tp := newPanel(t)
	br := tp.browser(t)
	br.signIn()
	var a serverView
	br.call("POST", "/api/servers", map[string]string{"line": line, "name": "A"}, &a)
	tp.gatherReports(context.Background())
	tp.gatherReports(context.Background())
	var v reportsView
	br.call("GET", "/api/reports?days=1", nil, &v)
	if v.Total != 2 || len(v.Groups) != 2 || v.Asked.IsZero() || len(v.Servers) != 1 || !v.Servers[0].Keeps {
		t.Fatalf("gathered: total %d, groups %d, servers %+v", v.Total, len(v.Groups), v.Servers)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(tp.path), ReportsFile)); err != nil {
		t.Errorf("the reports are not kept: %v", err)
	}
}
