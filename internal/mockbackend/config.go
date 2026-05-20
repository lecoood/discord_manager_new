package mockbackend

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Listen             string        `json:"listen"`
	ShutdownTimeoutSec int           `json:"shutdown_timeout_sec"`
	Auth               AuthConfig    `json:"auth"`
	TokenTTLSec        int           `json:"token_ttl_sec"`
	Storage            StorageConfig `json:"storage"`
	Logging            LoggingConfig `json:"logging"`

	ConfigPath string `json:"-"`
	BaseDir    string `json:"-"`
}

type AuthConfig struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type StorageConfig struct {
	Root string `json:"root"`
}

type LoggingConfig struct {
	Directory string `json:"directory"`
	Debug     bool   `json:"debug"`
}

func LoadConfig(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path %s: %w", path, err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", absPath, err)
	}

	cfg := &Config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", absPath, err)
	}

	cfg.ConfigPath = absPath
	cfg.BaseDir = inferBaseDir(absPath)
	cfg.ApplyDefaults()
	cfg.resolvePaths()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) ApplyDefaults() {
	if strings.TrimSpace(c.Listen) == "" {
		c.Listen = "127.0.0.1:18080"
	}
	if c.ShutdownTimeoutSec == 0 {
		c.ShutdownTimeoutSec = 10
	}
	if c.TokenTTLSec == 0 {
		c.TokenTTLSec = 86400
	}
	if strings.TrimSpace(c.Storage.Root) == "" {
		c.Storage.Root = filepath.Join("data", "mock_backend")
	}
	if strings.TrimSpace(c.Logging.Directory) == "" {
		c.Logging.Directory = filepath.Join("logs", "mock_backend")
	}
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.Listen) == "" {
		return errors.New("listen is required")
	}
	if strings.TrimSpace(c.Auth.Username) == "" {
		return errors.New("auth.username is required")
	}
	if strings.TrimSpace(c.Auth.Password) == "" {
		return errors.New("auth.password is required")
	}
	if c.TokenTTLSec < 1 {
		return errors.New("token_ttl_sec must be >= 1")
	}
	if c.ShutdownTimeoutSec < 1 {
		return errors.New("shutdown_timeout_sec must be >= 1")
	}
	if strings.TrimSpace(c.Storage.Root) == "" {
		return errors.New("storage.root is required")
	}
	if strings.TrimSpace(c.Logging.Directory) == "" {
		return errors.New("logging.directory is required")
	}
	return nil
}

func (c *Config) TokenTTL() time.Duration {
	return time.Duration(c.TokenTTLSec) * time.Second
}

func (c *Config) ShutdownTimeout() time.Duration {
	return time.Duration(c.ShutdownTimeoutSec) * time.Second
}

func (c *Config) resolvePaths() {
	c.Storage.Root = c.resolvePath(c.Storage.Root)
	c.Logging.Directory = c.resolvePath(c.Logging.Directory)
}

func (c *Config) resolvePath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	baseDir := c.BaseDir
	if strings.TrimSpace(baseDir) == "" {
		if cwd, err := os.Getwd(); err == nil {
			baseDir = cwd
		}
	}
	if strings.TrimSpace(baseDir) == "" {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(baseDir, path))
}

func inferBaseDir(configPath string) string {
	configDir := filepath.Dir(configPath)
	if strings.EqualFold(filepath.Base(configDir), "configs") {
		return filepath.Dir(configDir)
	}
	return configDir
}
