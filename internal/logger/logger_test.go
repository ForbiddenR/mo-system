package logger

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ForbiddenR/mo-system/internal/config"
)

func TestHandlers(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		t.Run(format, func(t *testing.T) {
			var buf bytes.Buffer
			h := newHandler(&buf, format, slog.LevelInfo).WithAttrs([]slog.Attr{
				slog.String("component", "scheduler"), slog.String("access_token", "hidden"),
			})
			ts := time.Date(2026, 12, 29, 18, 0, 0, 123456789, time.FixedZone("UTC+8", 8*3600))
			r := slog.NewRecord(ts, slog.LevelInfo, "scheduled", 0)
			r.Add("node_id", "node01", "database.password", "hidden",
				"cfg", config.DatabaseConfig{Password: "hidden"},
				slog.Group("request", "Authorization", "hidden", "id", 5),
				slog.Group("secret", "value", "hidden"))
			if err := h.Handle(t.Context(), r); err != nil {
				t.Fatal(err)
			}
			line := buf.String()
			if strings.Contains(line, "hidden") || strings.Contains(line, "source") {
				t.Fatal("sensitive value or source included")
			}
			const wantTime = "2026-12-29T10:00:00.123Z"
			if format == "text" {
				for _, part := range []string{"time=" + wantTime, "level=INFO", "msg=scheduled", "component=scheduler", "node_id=node01", "request.id=5"} {
					if !strings.Contains(line, part) {
						t.Errorf("missing %q", part)
					}
				}
				return
			}
			var fields map[string]any
			if err := json.Unmarshal(buf.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"time": wantTime, "level": "INFO", "msg": "scheduled", "component": "scheduler", "node_id": "node01"} {
				if fields[key] != want {
					t.Errorf("%s = %v, want %s", key, fields[key], want)
				}
			}
			if req, ok := fields["request"].(map[string]any); !ok || req["id"] != float64(5) {
				t.Error("missing request.id")
			}
		})
	}
}

func TestStandardStreamsAndLevels(t *testing.T) {
	for name, stream := range map[string]*os.File{"stdout": os.Stdout, "stderr": os.Stderr} {
		out, closer, err := openOutput(name)
		if err != nil {
			t.Fatal(err)
		}
		if out != stream {
			t.Fatalf("wrong stream for %s", name)
		}
		if _, ok := closer.(nopCloser); !ok {
			t.Fatalf("unexpected closer for %s", name)
		}
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for level, min := range map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError} {
		log, closer, err := New(config.LogConfig{Level: level, Format: "text", Output: "stdout"})
		if err != nil {
			t.Fatal(err)
		}
		if !log.Enabled(t.Context(), min) || log.Enabled(t.Context(), min-1) {
			t.Errorf("wrong threshold for %s", level)
		}
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAppendAndClose(t *testing.T) {
	cfg := config.LogConfig{Level: "warn", Format: "json", Output: filepath.Join(t.TempDir(), "nested", "mo.log")}
	for _, msg := range []string{"first", "second"} {
		log, closer, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		log.Info("filtered")
		log.With("component", "agent").Warn(msg)
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := closer.(*os.File).Stat(); !errors.Is(err, os.ErrClosed) {
			t.Fatal("file still open")
		}
	}
	data, err := os.ReadFile(cfg.Output)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines", len(lines))
	}
	for i, msg := range []string{"first", "second"} {
		var row map[string]string
		if err := json.Unmarshal([]byte(lines[i]), &row); err != nil {
			t.Fatal(err)
		}
		if row["msg"] != msg || row["component"] != "agent" {
			t.Errorf("unexpected record %v", row)
		}
	}
}

func TestNewErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []config.LogConfig{
		{Level: "invalid", Format: "text", Output: "stdout"},
		{Level: "info", Format: "text", Output: dir},
		{Level: "info", Format: "text", Output: filepath.Join(file, "child")},
	} {
		if log, closer, err := New(cfg); err == nil || log != nil || closer != nil {
			t.Fatal("expected initialization failure")
		}
	}
}
