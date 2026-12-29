package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Isolate tests from MO_ settings inherited from the developer's shell.
func cleanEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "MO_") {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func writeConfig(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaultsAndExamples(t *testing.T) {
	cleanEnv(t)
	for _, path := range []string{"", "../../configs/server.yaml"} {
		cfg, err := LoadServer(path)
		if err != nil {
			t.Fatal(err)
		}
		if *cfg != DefaultServerConfig() {
			t.Errorf("unexpected server settings for %q", path)
		}
	}
	want := DefaultAgentConfig()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	want.Agent.Name = host
	for _, path := range []string{"", "../../configs/agent.yaml"} {
		cfg, err := LoadAgent(path)
		if err != nil {
			t.Fatal(err)
		}
		if *cfg != want {
			t.Errorf("unexpected agent settings for %q", path)
		}
	}
}

func TestServerPrecedence(t *testing.T) {
	cleanEnv(t)
	path := writeConfig(t, `server: {port: 0}
database: {password: secret, min_conns: 3}
log: {level: debug}`)
	t.Setenv("MO_SERVER_PORT", "9090")
	t.Setenv("MO_DATABASE_PASSWORD", "")
	cfg, err := LoadServer(path)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultServerConfig()
	want.Server.Port = 9090
	want.Database.MinConns = 3
	want.Log.Level = "debug"
	if *cfg != want {
		t.Fatal("wrong defaults < file < environment precedence")
	}
}

func TestServerEnv(t *testing.T) {
	cleanEnv(t)
	for k, v := range map[string]string{
		"MO_SERVER_HOST": "::1", "MO_SERVER_PORT": "65535",
		"MO_DATABASE_HOST": "db", "MO_DATABASE_PORT": "5433",
		"MO_DATABASE_USERNAME": "user", "MO_DATABASE_PASSWORD": "secret",
		"MO_DATABASE_DATABASE": "test", "MO_DATABASE_SSLMODE": "verify-full",
		"MO_DATABASE_MAX_CONNS": "50", "MO_DATABASE_MIN_CONNS": "0",
		"MO_DATABASE_MAX_CONN_LIFETIME":   "1s",
		"MO_DATABASE_MAX_CONN_IDLE_TIME":  "2s",
		"MO_DATABASE_HEALTH_CHECK_PERIOD": "3s",
		"MO_DATABASE_CONNECT_TIMEOUT":     "4s",
		"MO_LOG_LEVEL":                    "error", "MO_LOG_FORMAT": "json", "MO_LOG_OUTPUT": "stderr",
	} {
		t.Setenv(k, v)
	}
	cfg, err := LoadServer("")
	if err != nil {
		t.Fatal(err)
	}
	want := ServerConfig{
		Server: HTTPConfig{Host: "::1", Port: 65535, Mode: "release",
			ReadTimeout:       15 * time.Second,
			ReadHeaderTimeout: 5 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
			ShutdownTimeout:   10 * time.Second,
		},
		Database: DatabaseConfig{Host: "db", Port: 5433, Username: "user", Password: "secret", Database: "test", SSLMode: "verify-full", MaxConns: 50, MaxConnLifetime: 1 * time.Second, MaxConnIdleTime: 2 * time.Second, HealthCheckPeriod: 3 * time.Second, ConnectTimeout: 4 * time.Second},
		Log:      LogConfig{Level: "error", Format: "json", Output: "stderr"},
	}
	if *cfg != want {
		t.Fatal("environment settings not applied")
	}
}

func TestAgentEnv(t *testing.T) {
	cleanEnv(t)
	t.Setenv("MO_AGENT_NAME", "worker")
	t.Setenv("MO_SERVER_ADDRESS", "[::1]:8080")
	t.Setenv("MO_LOG_OUTPUT", "agent.log")
	cfg, err := LoadAgent(writeConfig(t, "agent: {name: old}"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.Name != "worker" || cfg.Server.Address != "[::1]:8080" || cfg.Log.Output != "agent.log" {
		t.Fatal("wrong agent settings")
	}
}

func TestLoadErrors(t *testing.T) {
	cleanEnv(t)
	if _, err := LoadServer(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, data := range []string{"", "server: [", "log: {levell: debug}", "{}\n---\n{}", "server: {port: 65536}", "database: {password: [secret]}", "database: {password: secret, max_conns: 0}"} {
		cfg, err := LoadServer(writeConfig(t, data))
		if err == nil || cfg != nil || strings.Contains(err.Error(), "secret") {
			t.Error("expected a safe load error")
		}
	}
	if _, err := LoadAgent(writeConfig(t, "database: {}")); err == nil {
		t.Error("accepted server-only field")
	}
	t.Setenv("MO_SERVER_PORT", "65536")
	t.Setenv("MO_DATABASE_MIN_CONNS", "invalid")
	_, err := LoadServer("")
	requireFields(t, err, "MO_SERVER_PORT", "MO_DATABASE_MIN_CONNS")
}

func requireFields(t *testing.T, err error, fields ...string) {
	t.Helper()
	for _, field := range fields {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("missing %s in %v", field, err)
		}
	}
}

func TestValidation(t *testing.T) {
	cfg := ServerConfig{Database: DatabaseConfig{MinConns: -1}}
	requireFields(t, cfg.Validate(), "server.host", "server.port", "database.host", "database.port", "database.username", "database.database", "database.sslmode", "database.max_conns", "database.min_conns", "log.level", "log.format", "log.output")
	cfg = DefaultServerConfig()
	cfg.Database.MinConns = cfg.Database.MaxConns + 1
	requireFields(t, cfg.Validate(), "database.min_conns")
	cleanEnv(t)
	for _, addr := range []string{":80", "server:0", "server:65536", "-invalid:80", "localhost", "999.0.0.1:80", "bad host:80"} {
		t.Setenv("MO_SERVER_ADDRESS", addr)
		_, err := LoadAgent("")
		requireFields(t, err, "server.address")
	}
	t.Setenv("MO_SERVER_ADDRESS", "mo-server.local:1")
	if _, err := LoadAgent(""); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseDurations(t *testing.T) {
	cleanEnv(t)
	path := writeConfig(t, "database: {max_conn_lifetime: 2h, max_conn_idle_time: 10m, health_check_period: 20s, connect_timeout: 250ms}")
	cfg, err := LoadServer(path)
	if err != nil {
		t.Fatal(err)
	}
	db := cfg.Database
	if db.MaxConnLifetime != 2*time.Hour || db.MaxConnIdleTime != 10*time.Minute || db.HealthCheckPeriod != 20*time.Second || db.ConnectTimeout != 250*time.Millisecond {
		t.Fatal("YAML durations not applied")
	}
	_, err = LoadServer(writeConfig(t, "database: {max_conn_lifetime: 0s, max_conn_idle_time: -1m, health_check_period: 0s, connect_timeout: -1s}"))
	requireFields(t, err, "database.max_conn_lifetime", "database.max_conn_idle_time", "database.health_check_period", "database.connect_timeout")
	t.Setenv("MO_DATABASE_CONNECT_TIMEOUT", "invalid")
	_, err = LoadServer(path)
	requireFields(t, err, "MO_DATABASE_CONNECT_TIMEOUT")
}

func TestHTTPSettings(t *testing.T) {
	cleanEnv(t)
	path := writeConfig(t, `server:
  mode: invalid
  read_timeout: -1s
  read_header_timeout: 0s
  write_timeout: 0s
  idle_timeout: 0s
  shutdown_timeout: 0s`)
	_, err := LoadServer(path)
	requireFields(t, err, "server.mode", "server.read_timeout", "server.read_header_timeout", "server.write_timeout", "server.idle_timeout", "server.shutdown_timeout")
	t.Setenv("MO_SERVER_MODE", "debug")
	t.Setenv("MO_SERVER_READ_TIMEOUT", "9s")
	t.Setenv("MO_SERVER_READ_HEADER_TIMEOUT", "2s")
	t.Setenv("MO_SERVER_WRITE_TIMEOUT", "4s")
	t.Setenv("MO_SERVER_IDLE_TIMEOUT", "3m")
	t.Setenv("MO_SERVER_SHUTDOWN_TIMEOUT", "8s")
	cfg, err := LoadServer(path)
	if err != nil {
		t.Fatal(err)
	}
	want := HTTPConfig{Host: "0.0.0.0", Port: 8080, Mode: "debug", ReadTimeout: 9 * time.Second, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 3 * time.Minute, ShutdownTimeout: 8 * time.Second}
	if cfg.Server != want {
		t.Fatalf("unexpected HTTP settings: %+v", cfg.Server)
	}
}
