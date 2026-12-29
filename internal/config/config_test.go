package config

import (
	"os"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	server := DefaultServerConfig()
	agent := DefaultAgentConfig()
	log := LogConfig{Level: "info", Format: "text", Output: "stdout"}
	if server.Log != log || agent.Log != log {
		t.Fatal("unexpected default logging settings")
	}
	if server.Server != (HTTPConfig{Host: "0.0.0.0", Port: 8080, Mode: "release",
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ShutdownTimeout:   10 * time.Second,
	}) || agent.Server.Address != "127.0.0.1:8080" {
		t.Fatal("unexpected default endpoints")
	}
	want := DatabaseConfig{Host: "127.0.0.1", Port: 5432, Username: "postgres", Database: "mo_system", SSLMode: "disable", MaxConns: 20, MinConns: 2, MaxConnLifetime: time.Hour, MaxConnIdleTime: 30 * time.Minute, HealthCheckPeriod: time.Minute, ConnectTimeout: 5 * time.Second}
	if server.Database != want {
		t.Fatal("unexpected default database settings")
	}
}

func TestEffectiveName(t *testing.T) {
	node := DefaultAgentConfig().Agent
	if node.Name != "" {
		t.Fatal("default node name must be empty")
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if name, err := node.EffectiveName(); err != nil || name != host {
		t.Fatalf("default name = %q, %v; want %q", name, err, host)
	}
	node.Name = "node-01"
	if name, err := node.EffectiveName(); err != nil || name != node.Name {
		t.Fatalf("configured name = %q, %v; want %q", name, err, node.Name)
	}
}
