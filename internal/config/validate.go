package config

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
)

func (c *ServerConfig) Validate() error {
	return errors.Join(c.Server.Validate(), c.Database.Validate(), c.Log.Validate())
}

func (c *AgentConfig) Validate() error {
	host, port, err := net.SplitHostPort(c.Server.Address)
	n, parseErr := strconv.ParseUint(port, 10, 16)
	var addressErr error
	if err != nil || !validHost(host) || parseErr != nil || n == 0 {
		addressErr = errors.New("server.address must contain a valid host and port (1-65535)")
	}
	return errors.Join(addressErr, c.Log.Validate())
}

func (c *HTTPConfig) Validate() error {
	var errs []error
	if !validHost(c.Host) {
		errs = append(errs, errors.New("server.host must be an IP address or hostname"))
	}
	if c.Port == 0 {
		errs = append(errs, errors.New("server.port must be in 1-65535"))
	}
	switch c.Mode {
	case "release", "debug", "test":
	default:
		errs = append(errs, errors.New("server.mode must be release, debug or test"))
	}
	if c.ReadTimeout <= 0 {
		errs = append(errs, errors.New("server.read_timeout must be positive"))
	}
	if c.ReadHeaderTimeout <= 0 {
		errs = append(errs, errors.New("server.read_header_timeout must be positive"))
	}
	if c.WriteTimeout <= 0 {
		errs = append(errs, errors.New("server.write_timeout must be positive"))
	}
	if c.IdleTimeout <= 0 {
		errs = append(errs, errors.New("server.idle_timeout must be positive"))
	}
	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server.shutdown_timeout must be positive"))
	}
	return errors.Join(errs...)
}

var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 || strings.Trim(host, "0123456789.") == "" {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func (c *DatabaseConfig) Validate() error {
	var errs []error
	if strings.TrimSpace(c.Host) == "" {
		errs = append(errs, errors.New("database.host is required"))
	}
	if c.Port == 0 {
		errs = append(errs, errors.New("database.port must be in 1-65535"))
	}
	if strings.TrimSpace(c.Username) == "" {
		errs = append(errs, errors.New("database.username is required"))
	}
	if strings.TrimSpace(c.Database) == "" {
		errs = append(errs, errors.New("database.database is required"))
	}
	switch c.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		errs = append(errs, errors.New("database.sslmode must be disable, allow, prefer, require, verify-ca or verify-full"))
	}
	if c.MaxConns <= 0 {
		errs = append(errs, errors.New("database.max_conns must be positive"))
	}
	if c.MinConns < 0 || c.MinConns > c.MaxConns {
		errs = append(errs, errors.New("database.min_conns must be between 0 and database.max_conns"))
	}
	if c.MaxConnLifetime <= 0 {
		errs = append(errs, errors.New("database.max_conn_lifetime must be positive"))
	}
	if c.MaxConnIdleTime <= 0 {
		errs = append(errs, errors.New("database.max_conn_idle_time must be positive"))
	}
	if c.HealthCheckPeriod <= 0 {
		errs = append(errs, errors.New("database.health_check_period must be positive"))
	}
	if c.ConnectTimeout <= 0 {
		errs = append(errs, errors.New("database.connect_timeout must be positive"))
	}
	return errors.Join(errs...)
}

func (c *LogConfig) Validate() error {
	var errs []error
	switch c.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, errors.New("log.level must be debug, info, warn or error"))
	}
	if c.Format != "text" && c.Format != "json" {
		errs = append(errs, errors.New("log.format must be text or json"))
	}
	if strings.TrimSpace(c.Output) == "" || strings.ContainsRune(c.Output, 0) {
		errs = append(errs, errors.New("log.output must be stdout, stderr or a nonempty file path"))
	}
	return errors.Join(errs...)
}
