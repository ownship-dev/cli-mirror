// Package config stores credentials (global, 0600) and the per-directory project link.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Credentials hold the API token and, from browser login, a session token.
type Credentials struct {
	API     string `json:"api"`
	Web     string `json:"web"`
	Token   string `json:"token"`
	Session string `json:"session,omitempty"`
}

// Link binds the current working directory to a project.
type Link struct {
	ProjectID string `json:"projectId"`
}

const linkFile = ".ownship.json"

func credentialsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ownship", "credentials"), nil
}

func LoadCredentials() (*Credentials, error) {
	path, err := credentialsPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("not logged in — run `ownship login` first")
		}
		return nil, err
	}
	var c Credentials
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// RemoveCredentials logs out locally; the token stays valid until revoked in the dashboard.
func RemoveCredentials() error {
	path, err := credentialsPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// SaveCredentials writes with owner-only permissions.
func SaveCredentials(c *Credentials) error {
	path, err := credentialsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func LoadLink() (*Link, error) {
	data, err := os.ReadFile(linkFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("no linked project — run `ownship link <project>` here")
		}
		return nil, err
	}
	var l Link
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func SaveLink(l *Link) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(linkFile, data, 0o644)
}
