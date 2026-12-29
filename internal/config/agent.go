package config

import "os"

type AgentConfig struct {
	Agent  NodeConfig           `yaml:"agent"`
	Server ServerEndpointConfig `yaml:"server"`
	Log    LogConfig            `yaml:"log"`
}

type NodeConfig struct {
	Name string `yaml:"name"`
}

// EffectiveName falls back to the host name when no node name is configured.
func (n NodeConfig) EffectiveName() (string, error) {
	if n.Name != "" {
		return n.Name, nil
	}
	return os.Hostname()
}

type ServerEndpointConfig struct {
	Address string `yaml:"address"`
}

func DefaultAgentConfig() AgentConfig {
	return AgentConfig{
		Server: ServerEndpointConfig{Address: "127.0.0.1:8080"},
		Log:    defaultLogConfig(),
	}
}
