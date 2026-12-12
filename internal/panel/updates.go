// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The panel and its servers are brought up to date from the page. Each is
// installed with a watcher (a systemd path unit) that runs its installer as
// root when asked: the program, which runs as its own user, writes the
// version into update-request beside its configuration, and the watcher
// writes how it went into update-result.json. The panel asks its servers
// through their API (POST /api/update), and itself through its own file.

const (
	updateRequestFile = "update-request"
	updateResultFile  = "update-result.json"
	updaterFile       = "updater"
	latestEvery       = 30 * time.Minute
)

// githubAPI is GitHub's API; tests put their own in its place.
var githubAPI = "https://api.github.com"

type updateResult struct {
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Version string    `json:"version,omitempty"`
	Log     string    `json:"log,omitempty"`
}

// updateOf is how one program stands.
type updateOf struct {
	ID      string        `json:"id,omitempty"`
	Name    string        `json:"name,omitempty"`
	Version string        `json:"version,omitempty"`
	Latest  string        `json:"latest,omitempty"`
	Newer   bool          `json:"newer"`
	Can     bool          `json:"can"`
	Asked   string        `json:"asked,omitempty"`
	Last    *updateResult `json:"last,omitempty"`
	Error   string        `json:"error,omitempty"`
}

type updatesView struct {
	Panel   updateOf   `json:"panel"`
	Servers []updateOf `json:"servers"`
}

// latest is what GitHub says is the newest release of a repository,
// asked again after latestEvery.
type latest struct {
	mu   sync.Mutex
	tags map[string]string
	at   map[string]time.Time
}

func (l *latest) of(ctx context.Context, repo string) string {
	l.mu.Lock()
	if l.tags == nil {
		l.tags, l.at = map[string]string{}, map[string]time.Time{}
	}
	if tag, ok := l.tags[repo]; ok && time.Since(l.at[repo]) < latestEvery {
		l.mu.Unlock()
		return tag
	}
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, githubAPI+"/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var r struct {
		Tag string `json:"tag_name"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&r) != nil || r.Tag == "" {
		return ""
	}
	l.mu.Lock()
	l.tags[repo], l.at[repo] = r.Tag, time.Now()
	l.mu.Unlock()
	return r.Tag
}

var semver = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)`)

// newer reports whether version a is newer than b.
func newer(a, b string) bool {
	x, y := semver.FindStringSubmatch(a), semver.FindStringSubmatch(b)
	if x == nil {
		return false
	}
	if y == nil {
		return true
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// versionOf takes the version out of what a program says of itself
// ("novra-server v0.27.0 (commit …)").
func versionOf(s string) string {
	if m := semver.FindString(s); m != "" {
		if !strings.HasPrefix(m, "v") {
			m = "v" + m
		}
		return m
	}
	return s
}

func (p *Panel) dir() string { return filepath.Dir(p.config.path) }

func (p *Panel) selfUpdate(ctx context.Context) updateOf {
	u := updateOf{Name: "NovraPanel", Version: versionOf(p.version), Latest: p.latest.of(ctx, "iprodev/NovraPanel")}
	u.Newer = newer(u.Latest, u.Version)
	if _, err := os.Stat(filepath.Join(p.dir(), updaterFile)); err == nil {
		u.Can = true
	}
	if raw, err := os.ReadFile(filepath.Join(p.dir(), updateRequestFile)); err == nil {
		u.Asked = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile(filepath.Join(p.dir(), updateResultFile)); err == nil {
		var r updateResult
		if json.Unmarshal(raw, &r) == nil {
			u.Last = &r
		}
	}
	return u
}

func (p *Panel) serverUpdate(ctx context.Context, sv Server, latest string) updateOf {
	u := updateOf{ID: sv.ID, Name: sv.Name, Latest: latest}
	rm := p.remote(sv)
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	raw, err := rm.Do(ctx, http.MethodGet, "/api/status", nil)
	if err != nil {
		u.Error = err.Error()
		return u
	}
	var st struct {
		Version string `json:"version"`
		Updater bool   `json:"updater"`
	}
	json.Unmarshal(raw, &st)
	u.Version, u.Can = versionOf(st.Version), st.Updater
	u.Newer = newer(u.Latest, u.Version)
	if u.Can {
		if raw, err := rm.Do(ctx, http.MethodGet, "/api/update", nil); err == nil {
			var v struct {
				Asked string        `json:"asked"`
				Last  *updateResult `json:"last"`
			}
			if json.Unmarshal(raw, &v) == nil {
				u.Asked, u.Last = v.Asked, v.Last
			}
		}
	}
	return u
}

func (p *Panel) updates(ctx context.Context) (updatesView, error) {
	list, err := p.store.List()
	if err != nil {
		return updatesView{}, err
	}
	v := updatesView{Panel: p.selfUpdate(ctx), Servers: make([]updateOf, len(list))}
	latest := p.latest.of(ctx, "iprodev/NovraServer")
	var wg sync.WaitGroup
	for i, sv := range list {
		wg.Go(func() { v.Servers[i] = p.serverUpdate(ctx, sv, latest) })
	}
	wg.Wait()
	return v, nil
}

func (p *Panel) getUpdates(w http.ResponseWriter, r *http.Request) {
	v, err := p.updates(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, "the servers cannot be read")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// askUpdates asks for the panel, a server, or everything that can be (the
// panel last, as it stops for a moment), to be brought up to date.
func (p *Panel) askUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	list, err := p.store.List()
	if err != nil {
		fail(w, http.StatusInternalServerError, "the servers cannot be read")
		return
	}
	asked := 0
	var problems []string
	for _, sv := range list {
		if req.Target != "all" && req.Target != sv.ID {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		_, err := p.remote(sv).Do(ctx, http.MethodPost, "/api/update", map[string]string{"version": "latest"})
		cancel()
		if err != nil {
			problems = append(problems, sv.Name+": "+err.Error())
			continue
		}
		asked++
	}
	if req.Target == "panel" || req.Target == "all" {
		if err := p.askSelfUpdate(); err != nil {
			problems = append(problems, "NovraPanel: "+err.Error())
		} else {
			asked++
		}
	}
	if asked == 0 && len(problems) == 0 {
		fail(w, http.StatusNotFound, "there is nothing of that name to bring up to date")
		return
	}
	if len(problems) > 0 && asked == 0 {
		fail(w, http.StatusConflict, strings.Join(problems, "; "))
		return
	}
	v, _ := p.updates(r.Context())
	writeJSON(w, http.StatusAccepted, v)
}

func (p *Panel) askSelfUpdate() error {
	if _, err := os.Stat(filepath.Join(p.dir(), updaterFile)); err != nil {
		return fmt.Errorf("this panel cannot be brought up to date from here: run its installer once more on its machine (NovraPanel v0.5.0 or later sets that up)")
	}
	path := filepath.Join(p.dir(), updateRequestFile)
	if err := os.WriteFile(path+".new", []byte("latest\n"), 0o640); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// WriteUpdateResult writes how an update went beside the configuration in
// dir, with the end of its log.
func WriteUpdateResult(dir string, ok bool, version, logFile string) error {
	r := updateResult{At: time.Now().UTC(), OK: ok, Version: version}
	if logFile != "" {
		if b, err := os.ReadFile(logFile); err == nil {
			if len(b) > 4000 {
				b = b[len(b)-4000:]
			}
			r.Log = string(b)
		}
	}
	raw, _ := json.MarshalIndent(r, "", "  ")
	path := filepath.Join(dir, updateResultFile)
	if err := os.WriteFile(path+".new", append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
