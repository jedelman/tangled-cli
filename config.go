package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config holds all persistent state for tangled-cli.
type Config struct {
	// AT Protocol handle (e.g. "edelmanja.bsky.social")
	Handle string `json:"handle,omitempty"`
	// DID resolved from handle
	DID string `json:"did,omitempty"`
	// OAuth access token
	AccessToken string `json:"access_token,omitempty"`
	// OAuth refresh token
	RefreshToken string `json:"refresh_token,omitempty"`
	// PDS endpoint (e.g. "https://bsky.social")
	PDSEndpoint string `json:"pds_endpoint,omitempty"`
	// Tangled appview endpoint (override for self-hosted)
	AppViewEndpoint string `json:"appview_endpoint,omitempty"`
}

const defaultAppView = "https://tangled.org"

func (c *Config) AppView() string {
	if c.AppViewEndpoint != "" {
		return c.AppViewEndpoint
	}
	return defaultAppView
}

// Path returns the path to the config file.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tangled-cli", "config.json"), nil
}

// Load reads the config from disk. Returns an empty config if not found.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Save writes the config to disk.
func Save(cfg *Config) error {
	path, err := Path()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

// Clear removes the config file (logout).
func Clear() error {
	path, err := Path()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
