package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFlagValidConfig(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "mcpx.yaml")
	writeConfig(t, path, "listen: 127.0.0.1:0\nservers:\n  - name: a\n    url: http://127.0.0.1:1/mcp\n  - name: b\n    url: http://127.0.0.1:2/mcp\n")

	cmd := exec.Command(exe, "-validate", "-c", path) //nolint:gosec
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("validate failed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "config ok") {
		t.Errorf("stdout %q missing %q", stdout.String(), "config ok")
	}
}

func TestValidateFlagInvalidConfig(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "mcpx.yaml")
	writeConfig(t, path, "listen: 127.0.0.1:0\nservers:\n  - name: a\n    url: http://127.0.0.1:1/mcp\nfoo_bar: 1\n")

	cmd := exec.Command(exe, "-validate", "-c", path) //nolint:gosec
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err == nil {
		t.Fatalf("expected failure, got success\nstdout=%s\nstderr=%s", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "foo_bar") {
		t.Errorf("stderr %q missing error about foo_bar", stderr.String())
	}
}
