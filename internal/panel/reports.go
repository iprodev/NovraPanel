// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Each time the Novra app connects, it tells the server how the server's
// ways did: which it tried, which connected and how soon, why the others
// did not, and the mobile network it is on. The server keeps them with
// the country the app came from, not its address. The panel gathers them
// from its servers and shows which ways work where: by country, mobile
// network and way.

// ReportsFile is the name of the file reports are kept in, beside the
// panel's configuration.
const ReportsFile = "reports.json"

const (
	// reportsEvery is how often the servers are asked for new reports.
	reportsEvery = 5 * time.Minute
	// keepReportsFor is how long reports are kept, maxReports how many.
	keepReportsFor = 60 * 24 * time.Hour
	maxReports     = 50000
)

// panelReport is a report as the panel keeps it: with its server.
type panelReport struct {
	Server   string      `json:"server"`
	Time     time.Time   `json:"time"`
	User     string      `json:"user,omitempty"`
	Country  string      `json:"country,omitempty"`
	Engine   string      `json:"engine,omitempty"`
	OS       string      `json:"os,omitempty"`
	Operator string      `json:"operator,omitempty"`
	Tries    []reportTry `json:"tries"`
}

// reportTry is one way an app tried.
type reportTry struct {
	Way  string `json:"way"`
	Form string `json:"form,omitempty"`
	Port int    `json:"port,omitempty"`
	OK   bool   `json:"ok,omitempty"`
	MS   int    `json:"ms,omitempty"`
	Why  string `json:"why,omitempty"`
}

// reportBook keeps the reports gathered, and how far each server's were.
type reportBook struct {
	path string
	mu   sync.Mutex
	f    reportsFile
	// without are the servers that keep no reports: older than reports.
	without map[string]bool
	// asked is when the servers were last asked.
	asked time.Time
}

type reportsFile struct {
	Reports []panelReport `json:"reports"`
	// Since is, by server, the time of the newest report gathered.
	Since map[string]time.Time `json:"since"`
}

func openReports(path string) (*reportBook, error) {
	rb := &reportBook{path: path, f: reportsFile{Since: map[string]time.Time{}}, without: map[string]bool{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return rb, nil
	}
	if err != nil {
		return rb, err
	}
	var f reportsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return rb, err
	}
	rb.f.Reports = f.Reports
	if f.Since != nil {
		rb.f.Since = f.Since
	}
	return rb, nil
}

// take adds a server's new reports, and drops what is too old or too
// many.
func (rb *reportBook) take(server string, list []panelReport, now time.Time) {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	delete(rb.without, server)
	since := rb.f.Since[server]
	for _, r := range list {
		if !r.Time.After(since) {
			continue
		}
		r.Server = server
		rb.f.Reports = append(rb.f.Reports, r)
		if r.Time.After(rb.f.Since[server]) {
			rb.f.Since[server] = r.Time
		}
	}
	old := now.Add(-keepReportsFor)
	rb.f.Reports = slices.DeleteFunc(rb.f.Reports, func(r panelReport) bool { return r.Time.Before(old) })
	if over := len(rb.f.Reports) - maxReports; over > 0 {
		rb.f.Reports = append(rb.f.Reports[:0:0], rb.f.Reports[over:]...)
	}
}

func (rb *reportBook) save() error {
	rb.mu.Lock()
	b, err := json.Marshal(rb.f)
	rb.mu.Unlock()
	if err != nil {
		return err
	}
	return writeAtomic(rb.path, append(b, '\n'))
}

// forget forgets a server's reports, for a server the panel no longer
// has.
func (rb *reportBook) forget(server string) {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.f.Reports = slices.DeleteFunc(rb.f.Reports, func(r panelReport) bool { return r.Server == server })
	delete(rb.f.Since, server)
	delete(rb.without, server)
}

// all returns the reports that match, the oldest first.
func (rb *reportBook) all(match func(panelReport) bool) []panelReport {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	var out []panelReport
	for _, r := range rb.f.Reports {
		if match(r) {
			out = append(out, r)
		}
	}
	return out
}

// gatherReports asks every server for the reports it has had since it
// was asked last, and keeps them.
func (p *Panel) gatherReports(ctx context.Context) {
	servers, err := p.store.List()
	if err != nil {
		return
	}
	now := time.Now()
	var wg sync.WaitGroup
	for _, sv := range servers {
		wg.Go(func() {
			p.reports.mu.Lock()
			since := p.reports.f.Since[sv.ID]
			p.reports.mu.Unlock()
			cctx, cancel := context.WithTimeout(ctx, statusTimeout)
			defer cancel()
			path := "/api/reports"
			if !since.IsZero() {
				path += "?since=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
			}
			raw, err := p.remote(sv).Do(cctx, http.MethodGet, path, nil)
			var re *RemoteError
			if errors.As(err, &re) && re.Status == http.StatusNotFound {
				p.reports.mu.Lock()
				p.reports.without[sv.ID] = true
				p.reports.mu.Unlock()
				return
			}
			if err != nil {
				p.log.Debug("a server's reports could not be gathered", "server", sv.Name, "err", err)
				return
			}
			var got struct {
				Reports []panelReport `json:"reports"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				return
			}
			p.reports.take(sv.ID, got.Reports, now)
		})
	}
	wg.Wait()
	// Reports of servers the panel no longer has go.
	known := map[string]bool{}
	for _, sv := range servers {
		known[sv.ID] = true
	}
	p.reports.mu.Lock()
	var gone []string
	for id := range p.reports.f.Since {
		if !known[id] {
			gone = append(gone, id)
		}
	}
	p.reports.asked = now
	p.reports.mu.Unlock()
	for _, id := range gone {
		p.reports.forget(id)
	}
	if err := p.reports.save(); err != nil {
		p.log.Warn("the reports could not be written", "err", err)
	}
}

// operatorNames are the names of mobile networks, by their country and
// network codes, where a code alone says little.
var operatorNames = map[string]string{
	"432-11": "Hamrah-e Aval (MCI)", "432-35": "Irancell", "432-20": "RighTel", "432-32": "Taliya", "432-70": "TCI", "432-93": "Iraphone",
	"418-05": "Asiacell", "418-20": "Zain Iraq", "418-30": "Zain Iraq", "418-40": "Korek", "418-45": "Mobitel",
	"460-00": "China Mobile", "460-02": "China Mobile", "460-07": "China Mobile", "460-08": "China Mobile",
	"460-01": "China Unicom", "460-06": "China Unicom", "460-09": "China Unicom",
	"460-03": "China Telecom", "460-05": "China Telecom", "460-11": "China Telecom", "460-15": "China Broadnet",
	"250-01": "MTS", "250-02": "MegaFon", "250-99": "Beeline", "250-20": "Tele2", "250-11": "Yota",
	"286-01": "Turkcell", "286-02": "Vodafone TR", "286-03": "Türk Telekom",
	"434-04": "Beeline UZ", "434-05": "Ucell", "434-07": "UMS", "438-01": "MTS TM", "438-02": "TM Cell",
	"412-01": "AWCC", "412-20": "Roshan", "412-40": "MTN AF", "412-50": "Etisalat AF",
	"417-01": "Syriatel", "417-02": "MTN Syria", "414-01": "MPT", "414-06": "Telenor MM", "414-09": "Mytel",
	"257-01": "A1 BY", "257-02": "MTS BY", "257-04": "life:)", "602-01": "Orange EG", "602-02": "Vodafone EG", "602-03": "Etisalat EG",
	"420-01": "STC", "420-03": "Mobily", "420-04": "Zain SA", "424-02": "Etisalat UAE", "424-03": "du",
	"452-01": "MobiFone", "452-02": "VinaPhone", "452-04": "Viettel", "510-10": "Telkomsel",
	"470-01": "Grameenphone", "470-02": "Robi", "470-03": "Banglalink", "410-01": "Jazz", "410-06": "Telenor PK", "410-04": "Zong",
	"404-10": "Airtel", "405-857": "Jio", "639-02": "Safaricom", "621-20": "Airtel NG", "621-30": "MTN NG",
}

// reportGroup is how one way did on one country's network.
type reportGroup struct {
	Country      string         `json:"country,omitempty"`
	Operator     string         `json:"operator,omitempty"`
	OperatorName string         `json:"operator_name,omitempty"`
	Way          string         `json:"way"`
	Form         string         `json:"form,omitempty"`
	Port         int            `json:"port,omitempty"`
	OK           int            `json:"ok"`
	Failed       int            `json:"failed"`
	MS           int            `json:"ms,omitempty"` // the middle time of those that connected
	Why          map[string]int `json:"why,omitempty"`
	Last         time.Time      `json:"last"`
	times        []int
}

// reportsView is the reports of some days, gathered by country, mobile
// network and way.
type reportsView struct {
	From      time.Time        `json:"from"`
	Total     int              `json:"total"`
	Asked     time.Time        `json:"asked,omitzero"`
	Countries []countryCount   `json:"countries"`
	Groups    []*reportGroup   `json:"groups"`
	Servers   []serverReported `json:"servers"`
}

type countryCount struct {
	Country string `json:"country"`
	Reports int    `json:"reports"`
}

type serverReported struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Reports int    `json:"reports"`
	// Keeps is false for a server too old to keep reports.
	Keeps bool `json:"keeps"`
}

func (p *Panel) getReports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days, err := strconv.Atoi(q.Get("days"))
	if err != nil || days <= 0 {
		days = 7
	}
	days = min(days, int(keepReportsFor/(24*time.Hour)))
	server, country := q.Get("server"), strings.ToUpper(q.Get("country"))
	from := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	list := p.reports.all(func(rp panelReport) bool {
		return rp.Time.After(from) && (server == "" || rp.Server == server)
	})
	v := reportsView{From: from.UTC().Truncate(time.Second), Countries: []countryCount{}, Groups: []*reportGroup{}, Servers: []serverReported{}}
	p.reports.mu.Lock()
	v.Asked = p.reports.asked
	without := cloneSet(p.reports.without)
	p.reports.mu.Unlock()

	byCountry := map[string]int{}
	byServer := map[string]int{}
	groups := map[string]*reportGroup{}
	for _, rp := range list {
		byCountry[rp.Country]++
		byServer[rp.Server]++
		if country != "" && rp.Country != country {
			continue
		}
		v.Total++
		for _, t := range rp.Tries {
			key := strings.Join([]string{rp.Country, rp.Operator, t.Way, t.Form, strconv.Itoa(t.Port)}, "|")
			g := groups[key]
			if g == nil {
				g = &reportGroup{Country: rp.Country, Operator: rp.Operator, OperatorName: operatorNames[rp.Operator], Way: t.Way, Form: t.Form, Port: t.Port}
				groups[key] = g
				v.Groups = append(v.Groups, g)
			}
			if t.OK {
				g.OK++
				g.times = append(g.times, t.MS)
			} else {
				g.Failed++
				if g.Why == nil {
					g.Why = map[string]int{}
				}
				g.Why[cmp.Or(t.Why, "other")]++
			}
			if rp.Time.After(g.Last) {
				g.Last = rp.Time
			}
		}
	}
	if country == "" {
		v.Total = len(list)
	}
	for _, g := range v.Groups {
		if len(g.times) > 0 {
			slices.Sort(g.times)
			g.MS = g.times[len(g.times)/2]
		}
	}
	reports := map[string]int{} // by country, for the order of countries
	for _, rp := range list {
		reports[rp.Country]++
	}
	slices.SortFunc(v.Groups, func(a, b *reportGroup) int {
		// The countries most reports came from first, one not known last;
		// in each, its mobile networks first, then the others.
		if a.Country != b.Country {
			if (a.Country == "") != (b.Country == "") {
				return cmp.Compare(boolInt(a.Country == ""), boolInt(b.Country == ""))
			}
			if c := cmp.Compare(reports[b.Country], reports[a.Country]); c != 0 {
				return c
			}
			return cmp.Compare(a.Country, b.Country)
		}
		if a.Operator != b.Operator {
			if (a.Operator == "") != (b.Operator == "") {
				return cmp.Compare(boolInt(a.Operator == ""), boolInt(b.Operator == ""))
			}
			return cmp.Compare(a.Operator, b.Operator)
		}
		// The ways that work best first.
		ra, rb := float64(a.OK)/float64(a.OK+a.Failed), float64(b.OK)/float64(b.OK+b.Failed)
		if c := cmp.Compare(rb, ra); c != 0 {
			return c
		}
		return cmp.Compare(a.MS, b.MS)
	})
	for c, n := range byCountry {
		v.Countries = append(v.Countries, countryCount{Country: c, Reports: n})
	}
	slices.SortFunc(v.Countries, func(a, b countryCount) int {
		return cmp.Or(cmp.Compare(b.Reports, a.Reports), cmp.Compare(a.Country, b.Country))
	})
	if servers, err := p.store.List(); err == nil {
		for _, sv := range servers {
			v.Servers = append(v.Servers, serverReported{ID: sv.ID, Name: sv.Name, Reports: byServer[sv.ID], Keeps: !without[sv.ID]})
		}
	}
	writeJSON(w, http.StatusOK, v)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func cloneSet(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// customerReport is one of a customer's reports, with its server's name.
type customerReport struct {
	panelReport
	ServerName   string `json:"server_name,omitempty"`
	OperatorName string `json:"operator_name,omitempty"`
}

// customerReports are a customer's last reports, the newest first: how
// their app connected, for helping them.
func (p *Panel) customerReports(w http.ResponseWriter, r *http.Request) {
	cu, err := p.ownCustomer(r, r.PathValue("id"))
	if err != nil {
		p.customersFailed(w, err)
		return
	}
	list := p.reports.all(func(rp panelReport) bool { return rp.User == cu.Name && slices.Contains(cu.Servers, rp.Server) })
	names := p.serverNames()
	out := []customerReport{}
	for i := len(list) - 1; i >= 0 && len(out) < 10; i-- {
		out = append(out, customerReport{panelReport: list[i], ServerName: names[list[i].Server], OperatorName: operatorNames[list[i].Operator]})
	}
	writeJSON(w, http.StatusOK, out)
}
