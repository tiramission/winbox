package winapi

import (
	"errors"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Windows 11 22H2 起，每个出现过的托盘图标在注册表里留一条设置记录。应用卸载
// 或移动后记录仍会残留，Explorer 把它们一直当作收纳区里的占位项。
var trayIconsKeyPath = `Control Panel\NotifyIconSettings`

// TrayIconEntry is one record under NotifyIconSettings.
type TrayIconEntry struct {
	// Key is the registry subkey name (a random id Windows assigns).
	Key string
	// Path is the recorded ExecutablePath of the tray icon's owner.
	Path string
	// Promoted marks icons allowed on the taskbar instead of the overflow.
	Promoted      bool
	PromotedKnown bool
	// Exists reports whether the recorded executable is still on disk.
	Exists bool
}

func (entry TrayIconEntry) RegistryPath() string {
	return `HKEY_CURRENT_USER\` + trayIconsKeyPath + `\` + entry.Key
}

// TrayIconEntries lists every record under NotifyIconSettings, stale ones
// last. An empty result with a nil error means the key exists but is empty;
// ErrNotExist means this Windows build has no such key at all.
func TrayIconEntries() ([]TrayIconEntry, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, trayIconsKeyPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return []TrayIconEntry{}, nil
		}
		return nil, err
	}
	defer key.Close()
	names, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}
	entries := make([]TrayIconEntry, 0, len(names))
	for _, name := range names {
		entry := TrayIconEntry{Key: name}
		sub, err := registry.OpenKey(registry.CURRENT_USER, trayIconsKeyPath+`\`+name, registry.QUERY_VALUE)
		if err == nil {
			path, _, _ := sub.GetStringValue("ExecutablePath")
			entry.Path = strings.TrimSpace(path)
			promoted, _, err := sub.GetIntegerValue("IsPromoted")
			entry.Promoted = promoted == 1
			entry.PromotedKnown = err == nil && promoted <= 1
			sub.Close()
		}
		entry.Exists = entry.Path != "" && func() bool {
			_, err := os.Stat(entry.Path)
			return err == nil
		}()
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Exists != entries[j].Exists {
			return entries[i].Exists // valid entries first
		}
		return baseName(entries[i].Path) < baseName(entries[j].Path)
	})
	return entries, nil
}

// DeleteTrayIconEntry removes one record. Windows keeps no subkeys under
// these entries, so a plain delete works.
func DeleteTrayIconEntry(key string) error {
	return registry.DeleteKey(registry.CURRENT_USER, trayIconsKeyPath+`\`+key)
}

func baseName(path string) string {
	trimmed := strings.TrimSuffix(strings.ReplaceAll(path, "/", "\\"), "\\")
	if index := strings.LastIndexByte(trimmed, '\\'); index >= 0 {
		trimmed = trimmed[index+1:]
	}
	return strings.ToLower(trimmed)
}
