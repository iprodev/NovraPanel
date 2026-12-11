// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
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
