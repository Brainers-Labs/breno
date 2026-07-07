package manifest

type PluginCapabilities struct {
	Tools     []string `json:"tools,omitempty"`
	Prompts   []string `json:"prompts,omitempty"`
	Resources []string `json:"resources,omitempty"`
	Workflows []string `json:"workflows,omitempty"`
	Agents    []string `json:"agents,omitempty"`
}

type PluginRequires struct {
	Brainers string `json:"brainers"`
	MCP      string `json:"mcp,omitempty"`
}

type PluginManifest struct {
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	Description  string             `json:"description,omitempty"`
	Executable   string             `json:"executable"`
	Capabilities PluginCapabilities `json:"capabilities"`
	Permissions  []string           `json:"permissions,omitempty"`
	Requires     PluginRequires     `json:"requires"`
	Signature    string             `json:"signature,omitempty"`
	Checksum     string             `json:"checksum,omitempty"`
}
