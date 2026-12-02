package winapi

import (
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Uninstall keys list every program Windows knows about, machine-wide and
// per user. Reading all three views matches what 应用与功能 shows.
const (
	uninstallMachine64 = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	uninstallMachine32 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`
	uninstallUser      = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
)

// InstalledApp is one entry of an Uninstall key.
type InstalledApp struct {
	// Key identifies the entry (its registry subkey name).
	Key          string
	RegistryPath string
	// Scope is where the entry was found: machine or user.
	Scope AppScope
	// Name is DisplayName; empty names (component entries) are skipped
	// by the reader, so this is always set.
	Name string
	// Version, Publisher and InstallLocation come straight from the
	// entry's values and may be empty.
	Version, Publisher, InstallLocation string
	// EstimateKB mirrors EstimatedSize, in KiB; 0 when unrecorded.
	EstimateKB uint64
	// DisplayIcon is the entry's icon reference with any ",index"
	// suffix stripped; often the owning executable and may be empty or
	// point at a missing file.
	DisplayIcon string
	// SystemComponent marks entries Windows hides from 应用与功能.
	SystemComponent bool
	// WindowsUpdate marks entries published through the Windows store
	// update channel (KB fixes and similar).
	WindowsUpdate bool
}

// AppScope separates machine installs from per-user ones.
type AppScope int

const (
	// ScopeMachine covers HKLM views (64-bit and WOW6432Node).
	ScopeMachine AppScope = iota
	// ScopeUser covers the HKCU view.
	ScopeUser
)

// InstalledApps reads the three Uninstall views. Duplicate keys across
// views are merged by their subkey name: the machine views win, matching
// what 控制面板 shows for shared entries. system-component and windows-update
// entries stay in the list; the caller decides how to present them.
func InstalledApps() ([]InstalledApp, error) {
	var apps []InstalledApp
	views := []struct {
		root  registry.Key
		hive  string
		path  string
		scope AppScope
	}{
		{registry.LOCAL_MACHINE, "HKEY_LOCAL_MACHINE", uninstallMachine64, ScopeMachine},
		{registry.LOCAL_MACHINE, "HKEY_LOCAL_MACHINE", uninstallMachine32, ScopeMachine},
		{registry.CURRENT_USER, "HKEY_CURRENT_USER", uninstallUser, ScopeUser},
	}
	seen := map[string]int{}
	for _, view := range views {
		key, err := registry.OpenKey(view.root, view.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue // a missing view (or hive) is not an error
		}
		names, err := key.ReadSubKeyNames(-1)
		key.Close()
		if err != nil {
			continue
		}
		for _, name := range names {
			path := view.path + `\` + name
			app, ok := readInstalledApp(view.root, path, name, view.scope)
			if !ok {
				continue
			}
			app.RegistryPath = view.hive + `\` + path
			if index, dup := seen[name]; dup {
				apps[index] = app
				continue
			}
			seen[name] = len(apps)
			apps = append(apps, app)
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps, nil
}

// readInstalledApp reads one entry. Entries without a DisplayName are
// component placeholders and skipped.
func readInstalledApp(root registry.Key, path, name string, scope AppScope) (InstalledApp, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return InstalledApp{}, false
	}
	defer key.Close()
	app := InstalledApp{Key: name, Scope: scope}
	display, _, _ := key.GetStringValue("DisplayName")
	app.Name = strings.TrimSpace(display)
	if app.Name == "" {
		return InstalledApp{}, false
	}
	app.Version, _, _ = key.GetStringValue("DisplayVersion")
	app.Publisher, _, _ = key.GetStringValue("Publisher")
	app.InstallLocation, _, _ = key.GetStringValue("InstallLocation")
	size, _, _ := key.GetIntegerValue("EstimatedSize")
	app.EstimateKB = size
	icon, _, _ := key.GetStringValue("DisplayIcon")
	app.DisplayIcon = strings.TrimSpace(strings.Split(icon, ",")[0])
	component, _, _ := key.GetIntegerValue("SystemComponent")
	app.SystemComponent = component == 1
	update, _, _ := key.GetIntegerValue("WindowsUpdate")
	app.WindowsUpdate = update == 1
	return app, true
}

// AppSizeText formats the estimated size, mirroring 应用与功能's rounding.
func AppSizeText(kb uint64) string {
	switch {
	case kb == 0:
		return ""
	case kb < 1024:
		return strconv.FormatUint(kb, 10) + " KB"
	default:
		return strconv.FormatUint((kb+512)/1024, 10) + " MB"
	}
}
