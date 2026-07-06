package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

type TelemetryConfig struct {
	Enabled bool `mapstructure:"enabled" yaml:"enabled" json:"enabled"`
}

type Profile struct {
	APIURL       string          `mapstructure:"api_url" yaml:"api_url" json:"api_url"`
	Organization string          `mapstructure:"organization" yaml:"organization" json:"organization"`
	Auth         string          `mapstructure:"auth" yaml:"auth" json:"auth"` // "keychain" or "file"
	Output       string          `mapstructure:"output" yaml:"output" json:"output"`
	Telemetry    TelemetryConfig `mapstructure:"telemetry" yaml:"telemetry" json:"telemetry"`
}

type FileConfig struct {
	Version        int                `mapstructure:"version" yaml:"version" json:"version"`
	DefaultProfile string             `mapstructure:"default_profile" yaml:"default_profile" json:"default_profile"`
	Profiles       map[string]Profile `mapstructure:"profiles" yaml:"profiles" json:"profiles"`
}

type Manager struct {
	v      *viper.Viper
	cfgDir string
}

func NewManager(customPath string) (*Manager, error) {
	v := viper.New()
	var cfgDir string

	if customPath != "" {
		v.SetConfigFile(customPath)
		cfgDir = filepath.Dir(customPath)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home dir: %w", err)
		}
		cfgDir = filepath.Join(home, ".brainers")
		v.AddConfigPath(cfgDir)
		v.SetConfigName("config")
		v.SetConfigType("yaml")
	}

	// Create directory if not exists
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config dir: %w", err)
	}

	return &Manager{v: v, cfgDir: cfgDir}, nil
}

func (m *Manager) Load() (*FileConfig, error) {
	if err := m.v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok || os.IsNotExist(err) {
			// Create a default config if it doesn't exist
			defaultCfg := &FileConfig{
				Version:        1,
				DefaultProfile: "local",
				Profiles: map[string]Profile{
					"local": {
						APIURL:       "http://localhost:8080/api/v1",
						Organization: "default-org",
						Auth:         "keychain",
						Output:       "table",
						Telemetry: TelemetryConfig{
							Enabled: false,
						},
					},
				},
			}
			m.v.Set("version", defaultCfg.Version)
			m.v.Set("default_profile", defaultCfg.DefaultProfile)
			m.v.Set("profiles", defaultCfg.Profiles)
			if errWrite := m.Save(); errWrite != nil {
				return nil, errWrite
			}
		} else {
			return nil, fmt.Errorf("failed to read config: %w", err)
		}
	}

	var fc FileConfig
	if err := m.v.Unmarshal(&fc); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &fc, nil
}

func (m *Manager) Get(key string) interface{} {
	return m.v.Get(key)
}

func (m *Manager) Set(key string, val interface{}) error {
	m.v.Set(key, val)
	return nil
}

func (m *Manager) Save() error {
	cfgFile := m.v.ConfigFileUsed()
	if cfgFile == "" {
		cfgFile = filepath.Join(m.cfgDir, "config.yaml")
		m.v.SetConfigFile(cfgFile)
	}
	return m.v.WriteConfigAs(cfgFile)
}

func (m *Manager) ConfigDir() string {
	return m.cfgDir
}
