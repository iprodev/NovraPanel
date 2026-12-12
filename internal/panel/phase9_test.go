// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/novracore/server"
)

// reachableServer is a server whose TLS way is where its links say, with
// its exit let into private addresses: a server the panel can try.
func reachableServer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	priv, _, _ := server.GenerateKey()
	os.WriteFile(filepath.Join(dir, "server.key"), []byte(server.FormatKey(priv)+"\n"), 0o600)
	hemn, _ := server.NewUser("hemn")
	at := "127.0.0.1:" + freePort(t)
	f := &server.File{
		Exit:     server.Exit{AllowPrivate: true},
		Inbounds: []server.Inbound{{Type: server.InboundTLS, Listen: at, Address: at, Name: "novra.test"}},
		Users:    []server.User{hemn},
		API:      &server.API{Listen: "127.0.0.1:" + freePort(t), Token: server.NewToken(), TLS: true},
		State:    "state.json",
	}
	path := filepath.Join(dir, "config.json")
	if err := f.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	s, err := server.Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	_, pin, err := server.APICertificate(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"token": {f.API.Token}, "pin": {pin}}
	line := (&url.URL{Scheme: LineScheme, Host: f.API.Listen, Path: "/", RawQuery: q.Encode()}).String()
	sv := Server{Host: f.API.Listen, Token: f.API.Token, Pin: pin}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r := NewRemote(sv)
		_, err := r.Do(context.Background(), http.MethodGet, "/api/status", nil)
		r.Close()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server does not answer: %v", err)
		}
	}
	return line
}

func echo(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return ln.Addr().String()
}

// A server joins by the address Add server made: once, and the panel
// tells it that it manages it; the panel tries its ways from outside;
// its own users become customers; and the whole is backed up and put
// back.
func TestJoinCheckAdoptBackup(t *testing.T) {
	defer func(was string) { checkOut = was }(checkOut)
	checkOut = echo(t)
	line := reachableServer(t)
	tp := newPanel(t)
	b := tp.browser(t)
	b.signIn()

	var j joinView
	if code := b.call("POST", "/api/join", nil, &j); code != http.StatusCreated || !strings.Contains(j.Path, "/join/") || j.Token == "" {
		t.Fatalf("a join address: %d %+v", code, j)
	}
	send := func(line string) (int, map[string]string) {
		var got map[string]string
		code := b.call("POST", j.Path, map[string]string{"line": line, "name": "Helsinki"}, &got)
		return code, got
	}
	// A line the panel cannot reach: said why, with the port.
	unreach := strings.Replace(line, "127.0.0.1:", "127.0.0.1:1", 1)
	host, _, _ := net.SplitHostPort(hostOfLine(unreach))
	_ = host
	if code, got := send(unreach); code != http.StatusBadGateway && code != http.StatusBadRequest {
		t.Fatalf("an unreachable server: %d %v", code, got)
	}
	code, got := send(line)
	if code != http.StatusOK || got["name"] != "Helsinki" || got["id"] == "" {
		t.Fatalf("joining: %d %v", code, got)
	}
	if code, _ := send(line); code != http.StatusGone {
		t.Errorf("an address used twice: %d", code)
	}
	if code := b.call("POST", strings.Replace(j.Path, j.Token, "nonsense", 1), map[string]string{"line": line}, nil); code != http.StatusNotFound {
		t.Errorf("an address the panel did not make: %d", code)
	}
	var used joinView
	if b.call("GET", "/api/join/"+j.Token, nil, &used); used.Server != got["id"] || used.Name != "Helsinki" {
		t.Errorf("the address, once used: %+v", used)
	}
	var sv serverView
	b.call("GET", "/api/servers/"+got["id"], nil, &sv)
	var st struct {
		Panel string `json:"panel"`
	}
	json.Unmarshal(sv.Status, &st)
	if !strings.HasPrefix(st.Panel, "NovraPanel at ") {
		t.Errorf("the server was not told the panel manages it: %s", sv.Status)
	}

	// The ways, tried from here.
	var c checkView
	if code := b.call("POST", "/api/servers/"+sv.ID+"/check", nil, &c); code != http.StatusOK || len(c.Ways) != 1 {
		t.Fatalf("the check: %d %+v", code, c)
	}
	if w := c.Ways[0]; !w.OK || !w.Out || w.Kind != "tls" || w.Proto != "tcp" || w.Port == "" || w.Problem != "" || !c.Local {
		t.Errorf("the TLS way: %+v (local %v)", w, c.Local)
	}
	// The panel's own user is no customer, and is not made one.
	var a adoptView
	if code := b.call("POST", "/api/servers/"+sv.ID+"/adopt", nil, &a); code != http.StatusOK || len(a.Adopted) != 1 || a.Adopted[0] != "hemn" {
		t.Fatalf("adopting: %d %+v", code, a)
	}
	var list []customerView
	b.call("GET", "/api/customers", nil, &list)
	if len(list) != 1 || list[0].Name != "hemn" || len(list[0].On) != 1 {
		t.Fatalf("the customers: %+v", list)
	}
	var u struct {
		Link string `json:"link"`
	}
	b.call("GET", "/api/servers/"+sv.ID+"/users/hemn", nil, &u)
	var one customerView
	b.call("GET", "/api/customers/"+list[0].ID, nil, &one)
	if k := userKeysOf(t, u.Link); len(k) == 0 || k[0] != userKeysOf(t, one.Link)[0] {
		t.Errorf("hemn's key changed when he was made a customer")
	}
	if b.call("POST", "/api/servers/"+sv.ID+"/adopt", nil, &a); len(a.Adopted) != 0 {
		t.Errorf("adopted twice: %+v", a)
	}

	// Backed up, a customer removed, put back.
	req, _ := http.NewRequest("GET", b.base+"/api/backup", nil)
	resp, err := b.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	backup, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "novra-panel-backup-") || !strings.Contains(string(backup), `"kind":"novra-panel-backup"`) {
		t.Fatalf("the backup: %s %s", resp.Header, backup)
	}
	b.call("DELETE", "/api/customers/"+list[0].ID, nil, nil)
	b.call("DELETE", "/api/servers/"+sv.ID, nil, nil)
	var restored map[string]int
	var bf any
	json.Unmarshal(backup, &bf)
	if code := b.call("POST", "/api/restore", bf, &restored); code != http.StatusOK || restored["servers"] != 1 || restored["customers"] != 1 {
		t.Fatalf("restoring: %d %v", code, restored)
	}
	b.call("GET", "/api/customers", nil, &list)
	if len(list) != 1 || list[0].Name != "hemn" {
		t.Errorf("after restoring: %+v", list)
	}
	if code := b.call("POST", "/api/restore", map[string]any{"kind": "something"}, nil); code != http.StatusBadRequest {
		t.Errorf("not a backup: %d", code)
	}
}

// The versions of the panel and its servers against GitHub's newest, and
// updates asked for where the watcher is in place.
func TestUpdates(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name": "v9.0.0"}`)
	}))
	defer gh.Close()
	defer func(was string) { githubAPI = was }(githubAPI)
	githubAPI = gh.URL
	line, _ := novraServer(t)
	tp := newPanel(t)
	tp.SetVersion("v0.5.0")
	b := tp.browser(t)
	b.signIn()
	var sv serverView
	b.call("POST", "/api/servers", map[string]string{"line": line, "name": "A"}, &sv)

	var v updatesView
	if code := b.call("GET", "/api/updates", nil, &v); code != http.StatusOK {
		t.Fatal(code)
	}
	if v.Panel.Version != "v0.5.0" || v.Panel.Latest != "v9.0.0" || !v.Panel.Newer || v.Panel.Can || len(v.Servers) != 1 || v.Servers[0].Latest != "v9.0.0" || v.Servers[0].Can {
		t.Fatalf("the updates: %+v", v)
	}
	var fl failure
	if code := b.call("POST", "/api/updates", map[string]string{"target": "panel"}, &fl); code != http.StatusConflict || !strings.Contains(fl.Error, "installer once more") {
		t.Errorf("a panel with no watcher: %d %+v", code, fl)
	}
	dir := filepath.Dir(tp.path)
	os.WriteFile(filepath.Join(dir, updaterFile), nil, 0o644)
	if code := b.call("POST", "/api/updates", map[string]string{"target": "panel"}, &v); code != http.StatusAccepted || v.Panel.Asked != "latest" || !v.Panel.Can {
		t.Errorf("the panel asked: %d %+v", code, v.Panel)
	}
	if !newer("v0.10.0", "v0.9.9") || newer("v0.9.9", "v0.10.0") || newer("", "v1.0.0") || !newer("v1.0.0", "dev") {
		t.Error("newer")
	}
	if versionOf("novra-server v0.27.0 (commit x)") != "v0.27.0" {
		t.Error("versionOf")
	}
}
