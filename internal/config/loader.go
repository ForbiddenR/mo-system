package config

import (
	"errors"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v3"
)

// LoadServer merges defaults, an optional YAML file and MO_ environment variables.
func LoadServer(path string) (*ServerConfig, error) {
	cfg := DefaultServerConfig()
	if err := readYAML(path, &cfg); err != nil {
		return nil, err
	}
	if err := cfg.applyEnv(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("server configuration: %w", err)
	}
	return &cfg, nil
}

// LoadAgent uses the same precedence as LoadServer and resolves the node name.
func LoadAgent(path string) (*AgentConfig, error) {
	cfg := DefaultAgentConfig()
	if err := readYAML(path, &cfg); err != nil {
		return nil, err
	}
	cfg.applyEnv()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("agent configuration: %w", err)
	}
	name, err := cfg.Agent.EffectiveName()
	if err != nil {
		return nil, fmt.Errorf("agent.name: %w", err)
	}
	cfg.Agent.Name = name
	return &cfg, nil
}

func readYAML(path string, dst any) error {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	// Decoder errors may quote configuration values, including credentials.
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: empty YAML document", path)
		}
		return fmt.Errorf("%s: invalid YAML, unknown field or incompatible value", path)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("%s: expected a single YAML document", path)
	}
	return nil
}
