// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iprodev/novrapanel/internal/panel"
)

func execute(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	status := run(context.Background(), args, &out, &errOut)
	return status, out.String(), errOut.String()
}

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "etc", "config.json")
	status, out, stderr := execute("init", "-config", config, "-name", "panel.example.com", "-admin", "hemn")
	if status != 0 {
		t.Fatalf("init: %d %s", status, stderr)
	}
	for _, want := range []string{"address:  https://panel.example.com:7443/", "name:     hemn", "password: ", "fingerprint"} {
		if !strings.Contains(out, want) {
			t.Errorf("init does not say %q:\n%s", want, out)
		}
	}
	c, err := panel.ReadConfig(config)
	if err != nil || c.TLS == nil || c.Listen != ":7443" || c.Admin.Name != "hemn" {
		t.Fatalf("the configuration: %+v %v", c, err)
	}
	for _, f := range []string{"config.json", "panel.crt", "panel.key"} {
		if info, err := os.Stat(filepath.Join(dir, "etc", f)); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", f, err)
		}
	}
	if status, _, stderr := execute("init", "-config", config); status != 1 || !strings.Contains(stderr, "does not overwrite") {
		t.Errorf("init again: %d %s", status, stderr)
	}
	hash := c.Admin.Hash
	if status, out, _ := execute("password", "-config", config); status != 0 || !strings.Contains(out, "password: ") {
		t.Errorf("password: %d %s", status, out)
	}
	if c, _ := panel.ReadConfig(config); c.Admin.Hash == hash {
		t.Error("the password did not change")
	}
	if status, out, _ := execute("servers", "-config", config); status != 0 || !strings.Contains(out, "no servers yet") {
		t.Errorf("servers: %d %s", status, out)
	}
	if status, _, stderr := execute("add", "novra://not-a-line", "-config", config); status != 1 || !strings.Contains(stderr, "novra-api://") {
		t.Errorf("add a bad line: %d %s", status, stderr)
	}
	if status, _, stderr := execute("add", "-config", config); status != 2 {
		t.Errorf("add nothing: %d %s", status, stderr)
	}

	// Plain HTTP: on the loopback alone.
	plain := filepath.Join(dir, "plain", "config.json")
	if status, out, stderr := execute("init", "-config", plain, "-plain"); status != 0 || !strings.Contains(out, "http://127.0.0.1:7080/") {
		t.Errorf("init -plain: %d %s %s", status, out, stderr)
	}
	if status, _, stderr := execute("init", "-config", filepath.Join(dir, "open", "config.json"), "-plain", "-listen", ":7080"); status != 2 || !strings.Contains(stderr, "loopback") {
		t.Errorf("init -plain on every address: %d %s", status, stderr)
	}
}

func TestUsage(t *testing.T) {
	if status, _, stderr := execute(); status != 2 || !strings.Contains(stderr, "usage:") {
		t.Errorf("nothing: %d %s", status, stderr)
	}
	if status, _, stderr := execute("fly"); status != 2 || !strings.Contains(stderr, `no command "fly"`) {
		t.Errorf("a command that is not one: %d %s", status, stderr)
	}
	if status, out, _ := execute("version"); status != 0 || !strings.HasPrefix(out, "novra-panel dev") {
		t.Errorf("version: %d %s", status, out)
	}
}

// A secret path, a password given, and what set and info change and say;
// the menu does the same by number.
func TestSetAndMenu(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	status, out, stderr := execute("init", "-config", config, "-name", "203.0.113.9", "-path", "random", "-password", "a-long-password", "-listen", ":0")
	if status != 0 {
		t.Fatalf("init: %d %s", status, stderr)
	}
	c, _ := panel.ReadConfig(config)
	if len(c.BasePath) != 14 || !strings.Contains(out, "https://203.0.113.9:0"+c.BasePath) || !strings.Contains(out, "password: a-long-password") {
		t.Errorf("init with a path: %q\n%s", c.BasePath, out)
	}
	if status, _, _ := execute("init", "-config", filepath.Join(t.TempDir(), "c.json"), "-password", "short"); status != 2 {
		t.Error("a short password")
	}
	port := freePort(0)
	if status, out, stderr := execute("set", "-config", config, "-port", fmt.Sprint(port), "-path", "mine", "-admin", "hemn"); status != 0 || !strings.Contains(out, fmt.Sprintf(":%d/mine/", port)) {
		t.Fatalf("set: %d %s %s", status, out, stderr)
	}
	if c, _ := panel.ReadConfig(config); c.Listen != fmt.Sprintf(":%d", port) || c.BasePath != "/mine/" || c.Admin.Name != "hemn" {
		t.Errorf("after set: %+v", c)
	}
	if status, _, _ := execute("set", "-config", config); status != 2 {
		t.Error("set with nothing to change")
	}
	if status, out, _ := execute("info", "-config", config); status != 0 || !strings.Contains(out, "name:     hemn") || !strings.Contains(out, "the panel's own") {
		t.Errorf("info: %d %s", status, out)
	}

	input := "2\n/\n3\nali\n6\n42\n0\n"
	var o, e bytes.Buffer
	m := &menu{ctx: context.Background(), in: bufio.NewReader(strings.NewReader(input)), out: &o, errOut: &e, config: config,
		system: func(string, ...string) error { return nil }}
	if err := m.run(); err != nil {
		t.Fatal(err)
	}
	if c, _ := panel.ReadConfig(config); c.BasePath != "" || c.Admin.Name != "ali" {
		t.Errorf("after the menu: %+v\n%s\n%s", c, o.String(), e.String())
	}
	if !strings.Contains(o.String(), "Give a number from the list.") || !strings.Contains(o.String(), "no servers yet") {
		t.Errorf("the menu said:\n%s", o.String())
	}
}
