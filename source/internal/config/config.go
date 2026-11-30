package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Feature is one switchable part of WinBox and its global shortcut.
type Feature struct {
	Enabled bool   `json:"enabled"`
	Key     string `json:"key"`
}

// Preferences is everything WinBox keeps between launches.
type Preferences struct {
	Startup        bool       `json:"startup"`
	Welcome        bool       `json:"welcome"`
	Magnifier      bool       `json:"magnifier"`
	AutoUpdate     bool       `json:"autoUpdate"`
	SkippedVersion string     `json:"skippedVersion"`
	LastCheck      int64      `json:"lastCheck"`
	Features       [2]Feature `json:"features"`
}

// DefaultFeatures are the shortcuts WinBox ships with.
var DefaultFeatures = [2]Feature{{Enabled: true, Key: "Alt+Space"}, {Enabled: true, Key: "Ctrl+Shift+F1"}}

// Load reads preferences, falling back to the defaults for a fresh install or
// an unreadable file.
func Load(path string) (Preferences, error) {
	defaults := Preferences{Features: DefaultFeatures, Magnifier: true, AutoUpdate: true}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	value := defaults
	if err := json.Unmarshal(data, &value); err != nil {
		return defaults, err
	}
	for i := range value.Features {
		if value.Features[i].Key == "" {
			value.Features[i].Key = defaults.Features[i].Key
		}
	}
	return value, nil
}

// Save writes preferences atomically, replacing the previous file.
func Save(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".winbox-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(append(data, 10))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// ChangeRegistration applies a new shortcut, saving it, and only releases the
// old one once both steps succeed.
func ChangeRegistration(oldKey, newKey string, register func(string) error, unregister func(string), save func() error) error {
	if newKey != "" && newKey != oldKey {
		if err := register(newKey); err != nil {
			return err
		}
	}
	if err := save(); err != nil {
		if newKey != "" && newKey != oldKey {
			unregister(newKey)
		}
		return err
	}
	if oldKey != "" && newKey != oldKey {
		unregister(oldKey)
	}
	return nil
}
