package v1

// ContainerSpec optionally overrides the image defaults.
type ContainerSpec struct {
	Command    []string          `json:"command,omitempty" yaml:"command,omitempty"`
	Args       []string          `json:"args,omitempty" yaml:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty" yaml:"env,omitempty"`
	WorkingDir string            `json:"workingDir,omitempty" yaml:"workingDir,omitempty"`
	User       string            `json:"user,omitempty" yaml:"user,omitempty"`
}
