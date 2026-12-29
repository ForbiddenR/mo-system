package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.log")
	t.Setenv("MO_AGENT_NAME", "node-01")
	t.Setenv("MO_SERVER_ADDRESS", "offline.invalid:8080")
	t.Setenv("MO_LOG_LEVEL", "info")
	t.Setenv("MO_LOG_FORMAT", "json")
	t.Setenv("MO_LOG_OUTPUT", path)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, "../../configs/agent.yaml"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"starting agent", "agent started", "shutting down agent", "agent stopped"}
	if len(lines) != len(want) {
		t.Fatalf("got %d log entries, want %d", len(lines), len(want))
	}
	for i, line := range lines {
		var entry map[string]string
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["msg"] != want[i] || entry["node_name"] != "node-01" || entry["component"] != "agent" {
			t.Fatalf("unexpected lifecycle entry: %v", entry)
		}
		if i == 1 && entry["server_address"] != "offline.invalid:8080" {
			t.Error("missing server address")
		}
	}
}

func TestMissingConfig(t *testing.T) {
	err := run(t.Context(), filepath.Join(t.TempDir(), "missing.yaml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing configuration error, got %v", err)
	}
}
