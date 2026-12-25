package scan

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestContextCostCounting(t *testing.T) {
	dir := t.TempDir()
	tools := []json.RawMessage{tool("read_file", "Read a file."), tool("write_file", "Write a file with a longer description than read.")}
	cfg := writeConfig(t, dir, map[string]any{"s": helperServer(t, "", tools...)})
	rep, err := Run(t.Context(), Options{Paths: []string{cfg}, Timeout: 10 * time.Second, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Servers) != 1 {
		t.Fatalf("servers = %d", len(rep.Servers))
	}
	s := rep.Servers[0]
	if s.ContextBytes <= 0 {
		t.Fatalf("contextBytes = %d, want > 0", s.ContextBytes)
	}
	if s.EstimatedTokens != int(s.ContextBytes/4) {
		t.Fatalf("estimatedTokens = %d, want %d", s.EstimatedTokens, s.ContextBytes/4)
	}
	if rep.ContextCost == nil {
		t.Fatal("contextCost is nil")
	}
	if rep.ContextCost.Bytes != s.ContextBytes {
		t.Fatalf("contextCost.bytes = %d, want %d", rep.ContextCost.Bytes, s.ContextBytes)
	}
	if rep.ContextCost.EstimatedTokens != int(s.ContextBytes/4) {
		t.Fatalf("contextCost.estimatedTokens = %d, want %d", rep.ContextCost.EstimatedTokens, s.ContextBytes/4)
	}
	if rep.ContextCost.Tools != len(s.Tools) {
		t.Fatalf("contextCost.tools = %d, want %d", rep.ContextCost.Tools, len(s.Tools))
	}

	// Adding a tool with a longer description grows the bytes.
	dir2 := t.TempDir()
	tools2 := append([]json.RawMessage{}, tools...)
	tools2 = append(tools2, tool("long_tool", "A much longer description that should increase the tools/list size."))
	cfg2 := writeConfig(t, dir2, map[string]any{"s": helperServer(t, "", tools2...)})
	rep2, err := Run(t.Context(), Options{Paths: []string{cfg2}, Timeout: 10 * time.Second, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Servers[0].ContextBytes <= s.ContextBytes {
		t.Fatalf("bytes did not grow: %d <= %d", rep2.Servers[0].ContextBytes, s.ContextBytes)
	}
}

func TestContextCostLongestDescriptions(t *testing.T) {
	dir := t.TempDir()
	var tools []json.RawMessage
	for i := 1; i <= 6; i++ {
		tools = append(tools, tool("t"+strconv.Itoa(i), strings.Repeat("x", i)))
	}
	cfg := writeConfig(t, dir, map[string]any{"s": helperServer(t, "", tools...)})
	rep, err := Run(t.Context(), Options{Paths: []string{cfg}, Timeout: 10 * time.Second, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ld := rep.LongestDescriptions
	if len(ld) != 5 {
		t.Fatalf("len = %d, want 5", len(ld))
	}
	for i := 0; i+1 < len(ld); i++ {
		if ld[i].DescriptionBytes < ld[i+1].DescriptionBytes {
			t.Fatalf("not ordered: %+v", ld)
		}
	}
	if ld[0].Tool != "t6" || ld[0].Server != "s" {
		t.Fatalf("first = %+v", ld[0])
	}
}

func TestContextCostTextOutput(t *testing.T) {
	dir := t.TempDir()
	cfg := writeConfig(t, dir, map[string]any{"s": helperServer(t, "", tool("a", "A."))})
	rep, err := Run(t.Context(), Options{Paths: []string{cfg}, Timeout: 10 * time.Second, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	rep.WriteText(&buf, TextOptions{})
	out := buf.String()
	if !strings.Contains(out, "Context cost") {
		t.Fatalf("missing context cost section:\n%s", out)
	}
	ci := strings.Index(out, "Context cost")
	fi := strings.Index(out, "Servers")
	if ci < 0 || fi < 0 || ci > fi {
		t.Fatalf("context cost not before findings:\n%s", out)
	}
	// No block when there are zero servers.
	r2 := &Report{Configs: []ConfigFile{{Path: "c.json", Client: "test", Servers: 0}}}
	var buf2 bytes.Buffer
	r2.WriteText(&buf2, TextOptions{})
	if strings.Contains(buf2.String(), "Context cost") {
		t.Fatalf("block present with zero servers:\n%s", buf2.String())
	}
}

func TestContextCostJSONFields(t *testing.T) {
	dir := t.TempDir()
	cfg := writeConfig(t, dir, map[string]any{"s": helperServer(t, "", tool("a", "A."))})
	rep, err := Run(t.Context(), Options{Paths: []string{cfg}, Timeout: 10 * time.Second, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := rep.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	servers, _ := got["servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("servers = %v", servers)
	}
	srv, _ := servers[0].(map[string]any)
	cb := num(t, srv, "contextBytes")
	et := num(t, srv, "estimatedTokens")
	if cb <= 0 {
		t.Fatalf("server.contextBytes = %v", cb)
	}
	if et <= 0 {
		t.Fatalf("server.estimatedTokens = %v", et)
	}
	if int(et) != int(cb/4) {
		t.Fatalf("server tokens mismatch")
	}
	cc, _ := got["contextCost"].(map[string]any)
	ccBytes := num(t, cc, "bytes")
	if ccBytes != cb {
		t.Fatalf("contextCost.bytes = %v, want %v", ccBytes, cb)
	}
	ld, _ := got["longestDescriptions"].([]any)
	if len(ld) == 0 {
		t.Fatal("longestDescriptions empty")
	}
	for _, e := range ld {
		m, _ := e.(map[string]any)
		if len(m) != 3 {
			t.Fatalf("entry keys = %d, want 3: %v", len(m), m)
		}
		for _, k := range []string{"server", "tool", "descriptionBytes"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("missing key %s: %v", k, m)
			}
		}
	}
	summary, _ := got["summary"].(map[string]any)
	if _, ok := summary["contextBytes"]; ok {
		t.Fatal("summary has contextBytes")
	}
	if _, ok := summary["contextTokens"]; ok {
		t.Fatal("summary has contextTokens")
	}
}

func TestContextCostSARIFUnchanged(t *testing.T) {
	r := sampleReport()
	var buf bytes.Buffer
	if err := r.WriteSARIF(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "contextBytes") || strings.Contains(buf.String(), "contextCost") || strings.Contains(buf.String(), "longestDescriptions") {
		t.Fatalf("SARIF contains context cost fields:\n%s", buf.String())
	}
}

func num(t *testing.T, m map[string]any, key string) float64 {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing key %s", key)
	}
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("key %s is %T, want number", key, v)
	}
	return f
}
