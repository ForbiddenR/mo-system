package config

import "time"

type ServerConfig struct {
	Server   HTTPConfig     `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Log      LogConfig      `yaml:"log"`
}

type HTTPConfig struct {
	Host string `yaml:"host"`
	Port uint16 `yaml:"port"`
}

type DatabaseConfig struct {
	Host              string        `yaml:"host"`
	Port              uint16        `yaml:"port"`
	Username          string        `yaml:"username"`
	Password          string        `yaml:"password"`
	Database          string        `yaml:"database"`
	SSLMode           string        `yaml:"sslmode"`
	MaxConns          int32         `yaml:"max_conns"`
	MinConns          int32         `yaml:"min_conns"`
	MaxConnLifetime   time.Duration `yaml:"max_conn_lifetime"`
	MaxConnIdleTime   time.Duration `yaml:"max_conn_idle_time"`
	HealthCheckPeriod time.Duration `yaml:"health_check_period"`
	ConnectTimeout    time.Duration `yaml:"connect_timeout"`
}

// DefaultServerConfig returns development defaults for a local PostgreSQL instance.
func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		Server: HTTPConfig{Host: "0.0.0.0", Port: 8080},
		Database: DatabaseConfig{
			Host:              "127.0.0.1",
			Port:              5432,
			Username:          "postgres",
			Database:          "mo_system",
			SSLMode:           "disable",
			MaxConns:          20,
			MinConns:          2,
			MaxConnLifetime:   time.Hour,
			MaxConnIdleTime:   30 * time.Minute,
			HealthCheckPeriod: time.Minute,
			ConnectTimeout:    5 * time.Second,
		},
		Log: defaultLogConfig(),
	}
}
