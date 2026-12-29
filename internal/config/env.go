package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

func (c *ServerConfig) applyEnv() error {
	envString("MO_SERVER_HOST", &c.Server.Host)
	db := &c.Database
	envString("MO_DATABASE_HOST", &db.Host)
	envString("MO_DATABASE_USERNAME", &db.Username)
	envString("MO_DATABASE_PASSWORD", &db.Password)
	envString("MO_DATABASE_DATABASE", &db.Database)
	envString("MO_DATABASE_SSLMODE", &db.SSLMode)
	c.Log.applyEnv()
	return errors.Join(
		envPort("MO_SERVER_PORT", &c.Server.Port),
		envPort("MO_DATABASE_PORT", &db.Port),
		envInt32("MO_DATABASE_MAX_CONNS", &db.MaxConns),
		envInt32("MO_DATABASE_MIN_CONNS", &db.MinConns),
	)
}

func (c *AgentConfig) applyEnv() {
	envString("MO_AGENT_NAME", &c.Agent.Name)
	envString("MO_SERVER_ADDRESS", &c.Server.Address)
	c.Log.applyEnv()
}

func (c *LogConfig) applyEnv() {
	envString("MO_LOG_LEVEL", &c.Level)
	envString("MO_LOG_FORMAT", &c.Format)
	envString("MO_LOG_OUTPUT", &c.Output)
}

func envString(key string, dst *string) {
	if value, ok := os.LookupEnv(key); ok {
		*dst = value
	}
}

func envPort(key string, dst *uint16) error {
	value, ok := os.LookupEnv(key)
	if !ok {
		return nil
	}
	n, err := strconv.ParseUint(value, 10, 16)
	if err != nil {
		return fmt.Errorf("%s must be a decimal port number in 1-65535", key)
	}
	*dst = uint16(n)
	return nil
}

func envInt32(key string, dst *int32) error {
	value, ok := os.LookupEnv(key)
	if !ok {
		return nil
	}
	n, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return fmt.Errorf("%s must be a 32-bit decimal integer", key)
	}
	*dst = int32(n)
	return nil
}
