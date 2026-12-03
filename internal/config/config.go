package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	ServerURL    string `json:"server_url"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	Volume       int    `json:"volume"`
	Theme        string `json:"theme,omitempty"`
	CustomBG     string `json:"custom_bg,omitempty"`
	CustomAccent string `json:"custom_accent,omitempty"`

	// Feature toggles; nil means "default". Pointers so an absent key keeps
	// the default instead of turning the feature off.
	DiscordRPC   *bool `json:"discord_rpc,omitempty"`
	Scrobble     *bool `json:"scrobble,omitempty"`
	AutoUpdate   *bool `json:"auto_update,omitempty"`
	DiscordCover *bool `json:"discord_cover,omitempty"` // BETA, default off
}

// Bool resolves a tri-state config flag: nil -> def.
func Bool(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "evyr"), nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		// Migration: the app was called navidrome-tui before the rebrand;
		// fall back to the old location so users keep their settings.
		if lp, lerr := legacyPath(); lerr == nil {
			if ld, lerr2 := os.ReadFile(lp); lerr2 == nil {
				data, err = ld, nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// legacyPath is the config location used before the Evyr rebrand.
func legacyPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "navidrome-tui", "config.json"), nil
}

func Save(c *Config) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	p := filepath.Join(dir, "config.json")
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, "/rest")
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	return raw
}

func (c *Config) Validate() error {
	if c.ServerURL == "" || c.Username == "" || c.Password == "" {
		return errors.New("all fields are required")
	}
	if !strings.HasPrefix(c.ServerURL, "http://") && !strings.HasPrefix(c.ServerURL, "https://") {
		return errors.New("server URL must start with http:// or https://")
	}
	return nil
}
