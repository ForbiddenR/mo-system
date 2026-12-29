// Package config defines configuration types and defaults for Server and Agent.
package config

type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
	Output string `yaml:"output"`
}

func defaultLogConfig() LogConfig {
	return LogConfig{Level: "info", Format: "text", Output: "stdout"}
}
