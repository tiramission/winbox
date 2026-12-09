package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultAppRefreshSeconds = 24 * 60 * 60

// AppRefreshChoices are the launcher index refresh intervals exposed in settings.
var AppRefreshChoices = []int{10, 30, 60, 5 * 60, 15 * 60, 30 * 60, 60 * 60, 6 * 60 * 60, 12 * 60 * 60, 24 * 60 * 60}

// NormalizeAppRefreshSeconds returns a supported interval or the default.
func NormalizeAppRefreshSeconds(seconds int) int {
	for _, choice := range AppRefreshChoices {
		if seconds == choice {
			return seconds
		}
	}
	return DefaultAppRefreshSeconds
}

// AppRefreshLabel formats a supported interval for settings.
func AppRefreshLabel(seconds int) string {
	seconds = NormalizeAppRefreshSeconds(seconds)
	switch {
	case seconds < 60:
		return fmt.Sprintf("%d 秒", seconds)
	case seconds < 60*60:
		return fmt.Sprintf("%d 分钟", seconds/60)
	default:
		return fmt.Sprintf("%d 小时", seconds/(60*60))
	}
}

// Feature is one switchable part of WinBox and its global shortcut.
type Feature struct {
	Enabled bool   `json:"enabled"`
	Key     string `json:"key"`
}

const WindowsTerminalHotkeyID = "windows-terminal"
const CloseWindowHotkeyID = "close-window"
const PinImageHotkeyID = "pin-image"
const WindowsSearchHotkeyID = "windows-search"

func IsNativeCommandHotkey(id string) bool {
	return id == CloseWindowHotkeyID || id == PinImageHotkeyID || id == WindowsSearchHotkeyID
}

// CommandHotkey launches a configured program or shell command globally.
type CommandHotkey struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Key     string `json:"key"`
	Command string `json:"command"`
	Enabled bool   `json:"enabled"`
}

// DefaultCommandHotkeys returns the built-in global shortcuts.
func DefaultCommandHotkeys() []CommandHotkey {
	return []CommandHotkey{{
		ID: WindowsTerminalHotkeyID, Name: "Windows 终端", Key: "Ctrl+T",
		Command: "wt -w 0 -F", Enabled: true,
	}, {
		ID: CloseWindowHotkeyID, Name: "关闭当前窗口", Key: "Alt+Q", Enabled: true,
	}, {
		ID: PinImageHotkeyID, Name: "贴图", Key: "F2", Enabled: true,
	}, {
		ID: WindowsSearchHotkeyID, Name: "打开 Windows 搜索", Key: "Ctrl+Space", Enabled: true,
	}}
}

// NormalizeCommandHotkeys keeps built-in shortcuts available on
// upgrades while preserving user choices and custom entries.
func NormalizeCommandHotkeys(hotkeys []CommandHotkey) []CommandHotkey {
	present := make(map[string]bool, len(hotkeys))
	for _, hotkey := range hotkeys {
		present[hotkey.ID] = true
	}
	for _, entry := range DefaultCommandHotkeys() {
		if !present[entry.ID] {
			hotkeys = append(hotkeys, entry)
		}
	}
	return hotkeys
}

// SearchOptions picks which launcher sources are indexed and how many results
// the window shows.
type SearchOptions struct {
	StartMenu bool `json:"startMenu"`
	Desktop   bool `json:"desktop"`
	UWP       bool `json:"uwp"`
	URL       bool `json:"url"`
	Path      bool `json:"path"`
	History   bool `json:"history"`
	Limit     int  `json:"limit"`
}

// DefaultSearch enables the default sources and shows eight results.
var DefaultSearch = SearchOptions{StartMenu: true, UWP: true, URL: true, Path: true, History: true, Limit: 8}

// LimitChoices are the result counts the settings offer.
var LimitChoices = []int{5, 8, 12}

// EverythingOptions keeps the downloaded file search support and how its
// results appear in the launcher. Everything never outlives WinBox, so there is
// no setting for keeping it running.
type EverythingOptions struct {
	Enabled     bool   `json:"enabled"`
	External    string `json:"external,omitempty"`
	Limit       int    `json:"limit"`
	AllowSyntax bool   `json:"allowSyntax,omitempty"`
}

// DefaultEverything leaves file search off until the user installs and starts
// WinBox's own Everything.
var DefaultEverything = EverythingOptions{Limit: 5}

// FileLimitChoices are the file result counts the settings offer.
var FileLimitChoices = []int{3, 5, 8}

// Preferences is everything WinBox keeps between launches.
type Preferences struct {
	Startup               bool              `json:"startup"`
	Welcome               bool              `json:"welcome"`
	Magnifier             bool              `json:"magnifier"`
	DisableSmartSelection bool              `json:"disableSmartSelection,omitempty"`
	AutoUpdate            bool              `json:"autoUpdate"`
	HideShortcutHints     bool              `json:"hideShortcutHints,omitempty"`
	HideResultDetails     bool              `json:"hideResultDetails,omitempty"`
	AnnotateColor         int               `json:"annotateColor"`
	AnnotateStroke        int               `json:"annotateStroke"`
	PinKeepZoom           bool              `json:"pinKeepZoom,omitempty"`
	SkippedVersion        string            `json:"skippedVersion"`
	LastCheck             int64             `json:"lastCheck"`
	Search                SearchOptions     `json:"search"`
	Everything            EverythingOptions `json:"everything"`
	AppRefreshSeconds     int               `json:"appRefreshSeconds"`
	AppRefreshHours       int               `json:"appRefreshHours,omitempty"` // Legacy setting, migrated by Load.
	Features              [2]Feature        `json:"features"`
	CommandHotkeys        []CommandHotkey   `json:"commandHotkeys"`
}

// DefaultFeatures are the shortcuts WinBox ships with.
var DefaultFeatures = [2]Feature{{Enabled: true, Key: "Alt+Space"}, {Enabled: true, Key: "F1"}}

// Load reads preferences, falling back to the defaults for a fresh install or
// an unreadable file.
func Load(path string) (Preferences, error) {
	defaults := Preferences{Features: DefaultFeatures, Magnifier: true, AutoUpdate: true, Search: DefaultSearch, Everything: DefaultEverything, AppRefreshSeconds: DefaultAppRefreshSeconds, CommandHotkeys: DefaultCommandHotkeys()}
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
	var stored struct {
		AppRefreshSeconds *int `json:"appRefreshSeconds"`
		AppRefreshHours   *int `json:"appRefreshHours"`
	}
	_ = json.Unmarshal(data, &stored)
	// A file written before search sources existed has no search block, so the
	// defaults above survive the unmarshal. Only a bad count needs repair.
	value.NormalizeSearch()
	value.NormalizeEverything()
	if value.AnnotateColor < 0 || value.AnnotateColor > 3 {
		value.AnnotateColor = 0
	}
	if value.AnnotateStroke < 0 || value.AnnotateStroke > 2 {
		value.AnnotateStroke = 1
	}
	if stored.AppRefreshSeconds == nil && stored.AppRefreshHours != nil {
		value.AppRefreshSeconds = *stored.AppRefreshHours * 60 * 60
	}
	value.AppRefreshSeconds = NormalizeAppRefreshSeconds(value.AppRefreshSeconds)
	value.AppRefreshHours = 0
	value.CommandHotkeys = NormalizeCommandHotkeys(value.CommandHotkeys)
	for i := range value.Features {
		if value.Features[i].Key == "" {
			value.Features[i].Key = defaults.Features[i].Key
		}
	}
	// Upgrade installations still using the previously shipped default.
	if value.Features[1].Key == "Ctrl+Shift+F1" {
		value.Features[1].Key = defaults.Features[1].Key
	}
	return value, nil
}

// NormalizeSearch repairs a result count that is not one of the choices.
func (p *Preferences) NormalizeSearch() {
	for _, limit := range LimitChoices {
		if p.Search.Limit == limit {
			return
		}
	}
	p.Search.Limit = DefaultSearch.Limit
}

// NormalizeEverything repairs a file result count that is not one of the
// choices.
func (p *Preferences) NormalizeEverything() {
	for _, limit := range FileLimitChoices {
		if p.Everything.Limit == limit {
			return
		}
	}
	p.Everything.Limit = DefaultEverything.Limit
}

// SearchEnabled reports whether at least one launcher source is on.
func (p Preferences) SearchEnabled() bool {
	s := p.Search
	return s.StartMenu || s.Desktop || s.UWP || s.URL || s.Path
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
