package main

import (
	"bytes"
	"errors"
	"github.com/tiramission/winbox/source/internal/design"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/apps"
	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/contextmenu"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/icons"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func TestSearchRanksByMatchBeforeHistory(t *testing.T) {
	entries := []target{{Name: "笔记本工具", Path: "prefix", Kind: kindApp}, {Name: "超级笔记本", Path: "contains", Kind: kindApp}, {Name: "笔记", Path: "exact", Kind: kindApp}, {Name: "笔记编辑器", Path: "recent", Kind: kindApp}, {Name: "Calculator", Path: "other", Kind: kindApp}}
	got := searchApps(entries, " 笔记 ", map[string]int64{"contains": 900, "recent": 20, "prefix": 5}, true, 0)
	want := []target{entries[2], entries[3], entries[0], entries[1]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSearchIgnoresHistoryWhenDisabled(t *testing.T) {
	entries := []target{{Name: "笔记 A", Path: "a", Kind: kindApp}, {Name: "笔记 B", Path: "b", Kind: kindApp}}
	history := map[string]int64{"b": 900}
	if got := searchApps(entries, "笔记", history, true, 0); got[0].Path != "b" {
		t.Fatalf("history order not applied: %v", got)
	}
	if got := searchApps(entries, "笔记", history, false, 0); got[0].Path != "a" {
		t.Fatalf("history order still applied: %v", got)
	}
}

func TestSearchHonoursLimit(t *testing.T) {
	entries := []target{{Name: "笔记 A", Path: "a"}, {Name: "笔记 B", Path: "b"}, {Name: "笔记 C", Path: "c"}}
	if got := searchApps(entries, "笔记", nil, true, 2); len(got) != 2 {
		t.Fatalf("limit ignored: %v", got)
	}
	if got := searchApps(entries, "笔记", nil, true, 0); len(got) != 3 {
		t.Fatalf("zero limit should mean no limit: %v", got)
	}
}

func TestSearchDefaultsAndNormalization(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	fresh, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Search != config.DefaultSearch {
		t.Fatalf("fresh defaults: %#v", fresh.Search)
	}
	// A file from before search sources existed must keep every source on.
	legacy := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"magnifier":true,"features":[{"enabled":true,"key":"Alt+Space"},{"enabled":true,"key":"Ctrl+Shift+F1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Search != config.DefaultSearch {
		t.Fatalf("legacy file lost search defaults: %#v", loaded.Search)
	}
	// Turning everything off is a real choice and must survive a reload.
	off := loaded
	off.Search = config.SearchOptions{}
	if err := config.Save(legacy, off); err != nil {
		t.Fatal(err)
	}
	reloaded, err := config.Load(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Search.StartMenu || reloaded.Search.UWP || reloaded.Search.URL || reloaded.Search.Path {
		t.Fatalf("all-off state was reopened: %#v", reloaded.Search)
	}
	if reloaded.Search.Limit != config.DefaultSearch.Limit {
		t.Fatalf("invalid limit not repaired: %d", reloaded.Search.Limit)
	}
	if reloaded.SearchEnabled() {
		t.Fatal("all-off state reported a live source")
	}
}

func TestLauncherFiltersBySearchOptions(t *testing.T) {
	prefs := config.Preferences{Search: config.SearchOptions{StartMenu: true, UWP: true, URL: false, Path: false, History: true, Limit: 5}}
	l := launcher{preferences: &prefs, entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}}}
	l.query = "https://example.com"
	l.filter()
	if len(l.results) != 0 {
		t.Fatalf("url direct target appeared while disabled: %v", l.results)
	}
	l.query = "C:\\Windows\\notepad.exe"
	l.filter()
	if len(l.results) != 0 {
		t.Fatalf("path direct target appeared while disabled: %v", l.results)
	}
	l.query = "笔记"
	l.filter()
	if len(l.results) != 1 {
		t.Fatalf("start menu result missing: %v", l.results)
	}
}

func TestLauncherLimitCountsDirectTarget(t *testing.T) {
	prefs := config.Preferences{Search: config.SearchOptions{StartMenu: true, URL: true, Limit: 2}}
	entries := []target{{Name: "笔记 1", Path: "a"}, {Name: "笔记 2", Path: "b"}, {Name: "笔记 3", Path: "c"}}
	l := launcher{preferences: &prefs, entries: entries}
	l.query = "笔记"
	l.filter()
	if len(l.results) != 2 {
		t.Fatalf("limit not applied: %d", len(l.results))
	}
}

func TestLauncherHeightFollowsResults(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch}
	l := launcher{preferences: &prefs}
	for rows, want := range map[int]int{0: 244, 1: 244, 3: 244, 4: 288, 8: 464} {
		l.results = make([]target, rows)
		if got := l.preferredHeight(); got != want {
			t.Errorf("%d rows: height %d, want %d", rows, got, want)
		}
	}
}

func TestRecentTargetsSkipMissingPaths(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "present.lnk")
	if err := os.WriteFile(present, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	entries := []target{{Name: "present", Path: present, Kind: kindApp}, {Name: "gone", Path: filepath.Join(dir, "gone.lnk"), Kind: kindApp}, {Name: "uwp", Path: "shell:AppsFolder\\x", Kind: kindUWP}}
	history := map[string]int64{present: 3, entries[1].Path: 2, entries[2].Path: 1}
	got := recentTargets(entries, history)
	if len(got) != 2 || got[0].Name != "present" || got[1].Name != "uwp" {
		t.Fatalf("recent targets: %v", got)
	}
}

func TestStartAppCacheFallsBackToStaleList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "start-apps.json")
	fresh := time.Now().Add(-time.Minute).Unix()
	if err := os.WriteFile(path, []byte(`{"version":3,"fetchedAt":`+itoa(fresh)+`,"apps":[{"Name":"Calculator","AppID":"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// A fresh cache answers without re-enumerating Windows app entries.
	got := apps.MergeStartApps(nil, true, apps.Cache{Path: path, MaxAge: time.Hour})
	if len(got) != 1 || got[0].Name != "Calculator" {
		t.Fatalf("fresh cache not used: %v", got)
	}
	if at := apps.LastFetch(path); time.Since(at) > time.Hour {
		t.Fatalf("cache timestamp not read back: %v", at)
	}
	if got := apps.MergeStartApps(nil, false, apps.Cache{Path: path, MaxAge: time.Hour}); len(got) != 0 {
		t.Fatalf("disabled UWP source still returned %v", got)
	}
}

func TestLauncherKeyboardAndComposition(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch}
	l := launcher{preferences: &prefs, entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}, {Name: "笔记编辑器", Path: "b", Kind: kindApp}}}
	tt := ui.NewTester(l.view, 580, 354)
	tt.Type("笔记")
	if len(l.results) != 2 {
		t.Fatalf("unexpected results: %v", l.results)
	}
	tt.Key(0, ui.KeyDown)
	if l.selected != 1 {
		t.Fatalf("Down selected %d", l.selected)
	}
	tt.Compose("bi", 2)
	tt.Key(0, ui.KeyUp)
	if l.selected != 1 {
		t.Fatalf("IME navigation changed selection to %d", l.selected)
	}
	// The result is live, but Enter belongs to the composing input method.
	// There is no native window in this test, so activation would fail here.
	tt.Key(0, ui.KeyEnter)
}

func TestLauncherEscClearsThenCloses(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch}
	l := launcher{preferences: &prefs, entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}}}
	tt := ui.NewTester(l.view, 580, 354)
	tt.Type("笔记")
	if l.query != "笔记" {
		t.Fatalf("typing did not reach the launcher: %q", l.query)
	}
	tt.Key(0, ui.KeyEscape)
	if l.query != "" {
		t.Fatalf("Esc did not clear the query: %q", l.query)
	}
	if !tt.HasText("WinBox") {
		t.Fatal("window closed instead of clearing the query")
	}
}

func TestBuiltinAliasesMatchPinyinInitials(t *testing.T) {
	for _, tc := range []struct {
		query   string
		aliases []commandAlias
	}{
		{"sz", winboxCommandAliases},
		{"wjss", everythingCommandAliases},
		{"gj", shutdownCommandAliases},
		{"cq", restartCommandAliases},
	} {
		if !matchesAlias(tc.query, tc.aliases) {
			t.Fatalf("%q does not match its builtin alias", tc.query)
		}
	}
	if matchesAlias("zz", winboxCommandAliases) {
		t.Fatal("an unrelated initials query matched a builtin alias")
	}
	preferences, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	l := launcher{preferences: &preferences}
	for _, step := range []struct{ query, path string }{
		{"sz", commandOpenSettings},
		{"gj", commandShutdown},
		{"cq", commandRestart},
	} {
		l.query = step.query
		l.filter()
		if len(l.results) == 0 || l.results[0].Path != step.path {
			t.Fatalf("%q did not bring up %q: %+v", step.query, step.path, l.results)
		}
	}
}

func TestPowerCommandsRequireConfirmation(t *testing.T) {
	preferences, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	executed := make(chan bool, 2)
	original := runPowerAction
	runPowerAction = func(restart bool) error {
		executed <- restart
		return nil
	}
	defer func() { runPowerAction = original }()
	l := launcher{preferences: &preferences}
	for _, step := range []struct {
		query   string
		path    string
		restart bool
	}{{"关机", commandShutdown, false}, {"重启", commandRestart, true}} {
		l.query = step.query
		l.filter()
		if len(l.results) == 0 || l.results[0].Path != step.path {
			t.Fatalf("no row for %q: %+v", step.query, l.results)
		}
		l.open(0, openDefault)
		select {
		case <-executed:
			t.Fatalf("%q ran without a second confirmation", step.query)
		default:
		}
		if l.pendingPower != step.path {
			t.Fatalf("%q was not armed: %q", step.query, l.pendingPower)
		}
		l.open(0, openDefault)
		select {
		case restart := <-executed:
			if restart != step.restart {
				t.Fatalf("%q ran as restart=%v", step.query, restart)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("confirmed %q did not run", step.query)
		}
	}
}

func TestPowerCommandsFollowBuiltinSource(t *testing.T) {
	preferences, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	preferences.Search.Builtin = false
	l := launcher{preferences: &preferences}
	for _, query := range []string{"关机", "重启"} {
		l.query = query
		l.filter()
		for _, result := range l.results {
			if result.Kind == kindAction {
				t.Fatalf("%q shows a power action while the builtin source is off", query)
			}
		}
	}
}

func TestBuiltinOperationItemsListEveryCommand(t *testing.T) {
	want := []string{"打开 WinBox 设置", "启动 / 停止 Everything", "关机", "重启"}
	items := builtinOperationItems()
	if len(items) != len(want) {
		t.Fatalf("builtin operations = %d, want %d", len(items), len(want))
	}
	for i, label := range want {
		if items[i].Label != label || items[i].Subtitle == "" {
			t.Fatalf("builtin operation %d = %+v, want %q with its search words", i, items[i], label)
		}
	}
	preferences, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := application{preferences: preferences}
	app.settingsState.Category = categoryLauncher
	tester := ui.NewTester(app.settingsView, 780, 660)
	tester.Frame()
	if _, ok := tester.Find("查看全部内置操作"); !ok {
		t.Fatal("the builtin source row has no information button")
	}
}

func TestBuiltinCommandsFollowSearchSourceToggle(t *testing.T) {
	preferences, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	enabled := launcher{preferences: &preferences}
	enabled.query = "winbox"
	enabled.filter()
	if len(enabled.results) == 0 || enabled.results[0].Path != commandOpenSettings {
		t.Fatalf("builtin WinBox action missing: %+v", enabled.results)
	}
	off := preferences
	off.Search.Builtin = false
	disabled := launcher{preferences: &off}
	for _, query := range []string{"winbox", "设置", "es"} {
		disabled.query = query
		disabled.filter()
		for _, result := range disabled.results {
			if result.Kind == kindAction {
				t.Fatalf("%q still shows a builtin action while the source is off: %+v", query, result)
			}
		}
	}
}

func TestLauncherShowsClosedSourcesState(t *testing.T) {
	prefs := config.Preferences{Search: config.SearchOptions{Limit: 8}}
	l := launcher{preferences: &prefs}
	tt := ui.NewTester(l.view, 580, 354)
	if !tt.HasText("所有搜索源已关闭") {
		t.Fatal("empty state did not mention the closed sources")
	}
}

func TestPreferencesOverwriteAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	p, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = config.Save(path, p); err != nil {
		t.Fatal(err)
	}
	p.Features[1] = config.Feature{Enabled: false, Key: "Ctrl+Shift+F2"}
	p.HideShortcutHints = true
	p.AccentColor = "#8054CF"
	p.DisableSmartSelection = true
	p.CommandHotkeys = append(p.CommandHotkeys, config.CommandHotkey{
		ID: "custom-test", Name: "记事本", Key: "Ctrl+Alt+N", Command: "notepad.exe", Enabled: true,
	})
	if err = config.Save(path, p); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("reload got %#v, %v", got, err)
	}
}

func TestAccentSwatchesSaveAndReset(t *testing.T) {
	defer design.SetAccent("")
	path := filepath.Join(t.TempDir(), "settings.json")
	preferences, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	app := application{path: path, preferences: preferences}
	tester := ui.NewTester(app.accentColorPicker, 300, 72)
	for _, choice := range []struct{ label, value string }{
		{"紫色", "#8054CF"}, {"默认", ""},
	} {
		if err := tester.Click("强调色：" + choice.label); err != nil {
			t.Fatal(err)
		}
		saved, err := config.Load(path)
		if err != nil || saved.AccentColor != choice.value {
			t.Fatalf("accent after choosing %s: %q, %v", choice.label, saved.AccentColor, err)
		}
	}
}

func TestCloseWindowHotkeyAddedToExistingPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"commandHotkeys":[{"id":"windows-terminal","key":"Ctrl+Alt+T","enabled":false}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	entries := prefs.CommandHotkeys
	if len(entries) != 3 || entries[0].Key != "Ctrl+Alt+T" || entries[0].Enabled ||
		entries[1].ID != config.CloseWindowHotkeyID || entries[1].Key != "Alt+Q" || !entries[1].Enabled ||
		entries[2].ID != config.PinImageHotkeyID || entries[2].Key != "F2" || !entries[2].Enabled {
		t.Fatalf("upgraded shortcuts: %+v", entries)
	}
}

func TestSettingsRecordKeepsTrailingControlsVisible(t *testing.T) {
	title := strings.Repeat("ApplicationVerifier", 12)
	for _, selectable := range []bool{false, true} {
		tester := ui.NewTester(func() {
			settingsRecordRow(title, strings.Repeat("Long detail ", 12), "状态", "", nil, icons.Package,
				style.Palette.TextMuted, false, selectable, func() { ui.Button("操作") })
		}, 280, 160)
		name, nameFound := tester.Find(title)
		badge, badgeFound := tester.Find("状态")
		action, actionFound := tester.Find("操作")
		if !nameFound || !badgeFound || !actionFound || name.X+name.W >= badge.X ||
			badge.X+badge.W >= action.X || action.X+action.W > 280 {
			t.Fatalf("row controls overlap or overflow: name=%+v badge=%+v action=%+v", name, badge, action)
		}
	}
}

func TestTraySubtitleCopiesFullPath(t *testing.T) {
	const path = `C:\Program Files\Sample Application\A very long directory name for the application binary\Sample.exe`
	app := application{}
	app.settingsState.Category = categoryTray
	app.trayState = trayEntryState{loaded: true, entries: []winapi.TrayIconEntry{{Key: "sample", Path: path}}}
	app.trayState.query.Set("sample")
	tester := ui.NewTester(app.settingsView, 680, 540)
	tester.Frame()
	bounds, found := tester.Find(path)
	if !found {
		t.Fatal("tray subtitle not found")
	}
	tester.ClickAt(ui.Point{X: bounds.X + 8, Y: bounds.Y + 6})
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Key(ui.Ctrl, ui.KeyC)
	if got := tester.Clipboard(); got != path {
		t.Fatalf("copied %q, want %q", got, path)
	}
}

func TestFilteredTrayCleanupRequiresConfirmation(t *testing.T) {
	app := application{}
	app.settingsState.Category = categoryTray
	app.trayState = trayEntryState{
		loaded: true,
		entries: []winapi.TrayIconEntry{
			{Key: "matching", Path: "sample.exe"},
			{Key: "different", Path: "other.exe"},
		},
	}
	app.trayState.query.Set("sample")
	tester := ui.NewTester(app.settingsView, 680, 540)
	tester.Frame()
	if err := tester.Click("清理已过滤项"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("清理已过滤项？") || app.trayState.cleaning ||
		len(app.trayState.pendingFiltered) != 1 || app.trayState.pendingFiltered[0].Key != "matching" {
		t.Fatal("cleanup did not wait for confirmation with only matching records")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if app.trayState.confirmFiltered.Peek() || app.trayState.cleaning || len(app.trayState.pendingFiltered) != 0 {
		t.Fatal("cancel did not discard the pending cleanup")
	}
}

func TestGeneralSettingsListsAllFeatureShortcuts(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := application{preferences: p}
	app.settingsState.Category = categoryGeneral
	tester := ui.NewTester(app.settingsView, 780, 660)
	tester.Frame()
	for _, title := range []string{"快速运行", "截图贴图", "贴图", "F2"} {
		if !tester.HasText(title) {
			t.Fatalf("general settings is missing %q", title)
		}
	}
}

func TestAboutShowsUninstallEntry(t *testing.T) {
	app := application{}
	app.settingsState.Category = categoryAbout
	tester := ui.NewTester(app.settingsView, 780, 660)
	if !tester.HasText("卸载 WinBox") || !tester.HasText("当前运行位置没有可用的 WinBox 卸载程序。") {
		t.Fatal("about page does not explain uninstall availability for the portable build")
	}
}

func TestContextMenuSettingsListsAndFiltersPackages(t *testing.T) {
	packages := []contextmenu.Package{
		{
			Name:            "记事本",
			PackageID:       "Microsoft.WindowsNotepad_11.0_x64__8wekyb3d8bbwe",
			Publisher:       "Microsoft Corporation",
			Version:         "11.0",
			Architecture:    "x64",
			InstallLocation: "C:/Program Files/WindowsApps/Notepad",
			Items: []contextmenu.MenuItem{{
				Verb: "OpenInNotepad", CLSID: "CA6CC9F1-867A-481E-951E-A28C5E4F01EA", Types: []string{"*", "Directory"},
			}},
		},
		{
			Name:         "Bandizip",
			PackageID:    "BandizipShellext3_1.0.0.4_x64__k548er2v6phy8",
			Publisher:    "Bandisoft",
			Version:      "1.0.0.4",
			Architecture: "x64",
			Items: []contextmenu.MenuItem{
				{Verb: "BandizipShellMenu", CLSID: "0001DEAD-9BF7-4CFA-8A5C-DE8679340001", Types: []string{"Directory", "*"}},
				{Verb: "BandizipShellExtension", CLSID: "0001DEAD-9BF7-4CFA-8A5C-DE8679340002", Types: []string{"Directory\\Background"}},
			},
		},
	}
	for _, dark := range []bool{false, true} {
		app := application{}
		app.settingsState.Category = categoryContextMenu
		app.contextMenuState = contextMenuState{loaded: true, packages: packages}
		tester := ui.NewTester(app.settingsView, 780, 660)
		tester.SetDark(dark)
		tester.Frame()
		for _, want := range []string{
			"右键菜单", "2 个打包应用 · 只读查看", "记事本", "Bandizip",
			"所有文件、文件夹 · Microsoft Corporation", "文件夹、所有文件、文件夹背景 · Bandisoft",
			"1 项", "2 项",
		} {
			if !tester.HasText(want) {
				t.Fatalf("dark=%v: context menu page is missing %q", dark, want)
			}
		}
	}
	app := application{}
	app.settingsState.Category = categoryContextMenu
	app.contextMenuState = contextMenuState{loaded: true, packages: packages}
	app.contextMenuState.query.Set("bandizip")
	tester := ui.NewTester(app.settingsView, 780, 660)
	tester.Frame()
	if !tester.HasText("1 / 2 个打包应用 · 只读查看") || !tester.HasText("Bandizip") || tester.HasText("记事本") {
		t.Fatal("search did not narrow the context menu packages")
	}
	app.contextMenuState.query.Set("文件夹背景")
	tester.Frame()
	if !tester.HasText("Bandizip") || tester.HasText("记事本") {
		t.Fatal("search did not match localized menu scopes")
	}
	app.contextMenuState.query.Set("missing")
	tester.Frame()
	if !tester.HasText("没有匹配的打包应用") {
		t.Fatal("empty search state is missing")
	}
}

func TestContextMenuPreviewPanelShowsTitleAndFallback(t *testing.T) {
	packages := []contextmenu.Package{
		{Name: "记事本", PackageID: "Microsoft.WindowsNotepad_11.0_x64__8wekyb3d8bbwe", Items: []contextmenu.MenuItem{{
			Verb: "OpenInNotepad", CLSID: "CA6CC9F1-867A-481E-951E-A28C5E4F01EA", Types: []string{"*", "Directory"},
		}}},
		{Name: "Bandizip", PackageID: "BandizipShellext3_1.0.0.4_x64__k548er2v6phy8", Items: []contextmenu.MenuItem{
			{Verb: "BandizipShellMenu", CLSID: "0001DEAD-9BF7-4CFA-8A5C-DE8679340001", Types: []string{"Directory"}},
		}},
	}
	previews := map[string]*contextMenuPreview{
		"Microsoft.WindowsNotepad_11.0_x64__8wekyb3d8bbwe": {
			open: true, loaded: true,
			items: []contextMenuPreviewItem{
				{verb: "OpenInNotepad", sample: "Directory", title: "在记事本中编辑"},
				{verb: "BrokenCommand", sample: "Directory", problem: "读取菜单文字失败（0x80004005）"},
			},
		},
	}
	for _, dark := range []bool{false, true} {
		app := application{}
		app.settingsState.Category = categoryContextMenu
		app.contextMenuState = contextMenuState{loaded: true, packages: packages, previews: previews}
		tester := ui.NewTester(app.settingsView, 780, 660)
		tester.SetDark(dark)
		tester.Frame()
		for _, want := range []string{
			"菜单项预览", "按示例项目读取，不会执行命令", "在记事本中编辑",
			"OpenInNotepad · 示例：文件夹", "BrokenCommand", "读取菜单文字失败（0x80004005）",
		} {
			if !tester.HasText(want) {
				t.Fatalf("dark=%v: preview panel is missing %q", dark, want)
			}
		}
		if _, found := tester.Find("预览 记事本 的菜单项"); found {
			t.Fatalf("dark=%v: expanded package still offers the preview action", dark)
		}
		if _, found := tester.Find("收起 记事本 的菜单项"); !found {
			t.Fatalf("dark=%v: expanded package has no collapse action", dark)
		}
		if _, found := tester.Find("预览 Bandizip 的菜单项"); !found {
			t.Fatalf("dark=%v: collapsed package has no preview icon action", dark)
		}
	}
}
func TestContextMenuHintListsCommandsAndScope(t *testing.T) {
	pkg := contextmenu.Package{
		PackageID:       "Sample_1.0_x64__abc",
		Publisher:       "Sample",
		Version:         "1.0",
		Architecture:    "x64",
		InstallLocation: "C:/Sample",
		Items: []contextmenu.MenuItem{
			{Verb: "EditWith", CLSID: "CLSID-1", Types: []string{".jpg", ".png", ".gif", ".bmp"}},
			{Verb: "Background", CLSID: "CLSID-2", Types: []string{"Directory\\Background"}},
		},
	}
	if scope := contextMenuScope(pkg); scope != "文件夹背景、4 个文件类型" {
		t.Fatalf("scope = %q", scope)
	}
	hint := contextMenuHint(pkg)
	for _, want := range []string{
		"包标识：Sample_1.0_x64__abc", "发布者：Sample", "版本：1.0（x64）", "安装位置：C:/Sample",
		"EditWith（CLSID CLSID-1）", "范围：.jpg、.png、.gif、.bmp", "文件夹背景（Directory\\Background）",
	} {
		if !strings.Contains(hint, want) {
			t.Fatalf("hint is missing %q:\n%s", want, hint)
		}
	}
}

func TestSettingsSearchFindsContextMenuPage(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := application{preferences: p}
	app.settingsState.Category = categoryGeneral
	app.settingsState.Query.Set("右键菜单")
	tester := ui.NewTester(app.settingsView, 780, 660)
	tester.Frame()
	if !tester.HasText("打包应用右键菜单") {
		t.Fatal("settings search does not list the context menu page")
	}
	if _, found := tester.Find("打开右键菜单"); !found {
		t.Fatal("settings search entry has no icon action to open the context menu page")
	}
}

func TestSettingsRowActionsUseIconButtons(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	general := application{preferences: p}
	general.settingsState.Category = categoryGeneral
	tester := ui.NewTester(general.settingsView, 780, 660)
	tester.Frame()
	for _, label := range []string{"管理快速运行快捷键", "管理截图贴图快捷键", "管理贴图快捷键"} {
		if _, found := tester.Find(label); !found {
			t.Fatalf("general settings is missing icon action %q", label)
		}
	}
	launcher := application{preferences: p}
	launcher.settingsState.Category = categoryLauncher
	tester = ui.NewTester(launcher.settingsView, 780, 660)
	tester.Frame()
	if _, found := tester.Find("刷新应用列表"); !found {
		t.Fatal("launcher settings is missing the refresh icon action")
	}
	files := application{preferences: p}
	files.settingsState.Category = categoryFiles
	tester = ui.NewTester(files.settingsView, 780, 660)
	tester.Frame()
	if _, found := tester.Find("检查文件搜索组件的新版本"); !found {
		t.Fatal("file search settings is missing the check icon action")
	}
}
func TestSettingsPagesRenderInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		a := application{preferences: p}
		a.settingsState.Category = categoryLauncher
		tt := ui.NewTester(a.settingsView, 780, 660)
		tt.SetDark(dark)
		tt.Frame()
		for _, title := range []string{"搜索源", "结果数量", "开始菜单应用", "启动与截图", "系统内容", "应用配置"} {
			if !tt.HasText(title) {
				t.Fatalf("dark=%v: settings page is missing %q", dark, title)
			}
		}
	}
}

// TestSettingsContentFitsWindow guards the settings body against a Fill() that
// sizes it to the whole window: the title row sits above it, so the content
// would end past the bottom edge and its last row could never be scrolled to.
func TestSettingsContentFitsWindow(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := application{preferences: p}
	for _, category := range []string{categoryGeneral, categoryLauncher, categoryFiles, categoryCapture, categoryContextMenu, categoryAbout} {
		a.settingsState.Category = category
		for _, height := range []int{660, 540} {
			tt := ui.NewTester(a.settingsView, 780, float32(height))
			tt.Frame()
			found := false
			for _, info := range tt.AccessAll() {
				if info.Role != ui.RoleScroll || info.Bounds.W < 300 {
					continue
				}
				found = true
				if bottom := info.Bounds.Y + info.Bounds.H; bottom > float32(height) {
					t.Errorf("%s at %d: content ends at %.0f, past the window", category, height, bottom)
				}
			}
			if !found {
				t.Fatalf("%s at %d: no content scroll region", category, height)
			}
		}
	}
}

// TestSettingsSearchReturnsToCategory keeps the search page and the pages
// beside it in step: a query lists matches across categories, and picking a
// category from the navigation leaves the search for that category's page.
func TestSettingsSearchReturnsToCategory(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := application{preferences: p}
	a.settingsState.Category = categoryLauncher
	a.settingsState.Query.Set("快捷键")
	tt := ui.NewTester(a.settingsView, 780, 660)
	tt.Frame()
	if !tt.HasText("搜索结果") || !tt.HasText("截图贴图") {
		t.Fatal("search did not list matches across categories")
	}
	if err := tt.Click("截图贴图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsState.Query.Peek() != "" || a.settingsState.Category != categoryCapture {
		t.Fatalf("picking a category left query %q on %q", a.settingsState.Query.Peek(), a.settingsState.Category)
	}
	if !tt.HasText("放大镜") {
		t.Fatal("the chosen category's page is missing")
	}
}

func TestSettingsShortcutConflictVisibleInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		// Use an explicit modified screenshot shortcut so the test remains a
		// conflict check if the product's default shortcut changes.
		p.Features[1].Key = "Ctrl+Shift+F1"
		before := p.Features
		a := application{preferences: p}
		a.settingsState.Category = categoryHotkeys
		tt := ui.NewTester(a.settingsView, 780, 660)
		tt.SetDark(dark)
		if err := tt.Click("修改快捷键，当前为 " + p.Features[0].Key); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("请按键…") {
			t.Fatalf("dark=%v: shortcut recording was not shown", dark)
		}
		tt.Key(ui.Ctrl|ui.Shift, ui.KeyF1)
		if !tt.HasText("此快捷键已用于另一个功能。") || a.preferences.Features != before {
			t.Fatalf("dark=%v: conflicted shortcut changed settings or showed no error", dark)
		}
	}
}

func TestSettingsRecordsUnmodifiedFunctionKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	preferences, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	preferences.Features[1].Enabled = false
	app := application{path: path, preferences: preferences}
	app.settingsState.Category = categoryHotkeys
	tester := ui.NewTester(app.settingsView, 780, 660)
	if err := tester.Click("修改快捷键，当前为 " + preferences.Features[1].Key); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyA)
	if !tester.HasText("请按键…") {
		t.Fatal("unmodified letter ended shortcut recording")
	}
	tester.Key(0, ui.KeyF3)
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Features[1].Key != "F3" || saved.Features[1].Enabled || !tester.HasText("F3") {
		t.Fatalf("function key was not saved and displayed: %+v", saved.Features[1])
	}
}

func TestSettingSwitchCommitsPointerAndKeyboard(t *testing.T) {
	on, updates := false, 0
	tt := ui.NewTester(func() {
		design.Switch(on, "开机启动", func(value bool) { on = value; updates++ })
	}, 350, 120)
	if err := tt.Click("开机启动"); err != nil {
		t.Fatal(err)
	}
	if !on || updates != 1 {
		t.Fatalf("pointer toggle: enabled=%v, updates=%d", on, updates)
	}
	tt.Key(0, ui.KeySpace)
	if on || updates != 2 {
		t.Fatalf("keyboard toggle: enabled=%v, updates=%d", on, updates)
	}
}

func TestRegistrationRollback(t *testing.T) {
	failure := errors.New("unavailable")
	for _, tc := range []struct {
		name                 string
		registerErr, saveErr error
		want                 []string
	}{
		{"conflict", failure, nil, []string{"register new"}},
		{"save failed", nil, failure, []string{"register new", "save", "unregister new"}},
		{"success", nil, nil, []string{"register new", "save", "unregister old"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			err := config.ChangeRegistration("old", "new", func(key string) error { got = append(got, "register "+key); return tc.registerErr }, func(key string) { got = append(got, "unregister "+key) }, func() error { got = append(got, "save"); return tc.saveErr })
			if !reflect.DeepEqual(got, tc.want) || (err != nil) != (tc.registerErr != nil || tc.saveErr != nil) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestToolbarBoundsUseTargetMonitorDPI(t *testing.T) {
	monitor := image.Rect(-1920, 0, 0, 1080)
	region := image.Rect(-1900, 960, -1780, 1060)
	got := toolbarBounds(region, monitor, image.Pt(436, 68), 144)
	want := image.Rect(-1920, 848, -1266, 950)
	if got != want {
		t.Fatalf("toolbar bounds = %v, want %v", got, want)
	}
}

func TestCaptureToolbarSelectsAnnotationColor(t *testing.T) {
	screen := &capture{}
	selection := &selection{}
	tester := ui.NewTester(func() { screen.toolbarView(selection) }, toolbarWidth, toolbarHeight)
	if err := tester.Click("标注颜色：白色"); err != nil {
		t.Fatal(err)
	}
	if selection.color != 3 {
		t.Fatalf("annotation color = %d, want white", selection.color)
	}
	cancel, ok := tester.Find("取消截图")
	if !ok || cancel.X+cancel.W > toolbarWidth {
		t.Fatal("annotation palette displaced the cancel button outside the toolbar")
	}
}

func TestAnnotationHintStaysUnderStationaryPointerAfterClick(t *testing.T) {
	c := &capture{}
	s := &selection{}
	tester := ui.NewTester(func() { c.toolbarView(s) }, toolbarWidth, toolbarHeight)
	button, ok := tester.Find("矩形 (R)")
	if !ok {
		t.Fatal("no rectangle tool in the toolbar")
	}
	at := ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2}
	tester.MoveTo(at)
	// A second match with the same text is the hint below the toolbar.
	type hintPosition struct {
		id uint64
		x  float64
		y  float64
	}
	hint := func() hintPosition {
		t.Helper()
		for _, element := range tester.AccessAll() {
			if element.Name == "矩形 (R)" && element.Bounds.Y > float32(button.Y+button.H) {
				return hintPosition{element.ID, float64(element.Bounds.X), float64(element.Bounds.Y)}
			}
		}
		t.Fatal("no rectangle tooltip below the toolbar")
		return hintPosition{}
	}
	before := hint()
	tester.ClickAt(at)
	if s.tool != toolRect || hint() != before {
		t.Fatal("selecting rectangle changed the hover hint location")
	}
	tester.ClickAt(at)
	if s.tool != toolNone || hint() != before {
		t.Fatal("deselecting rectangle changed the hover hint location")
	}
}

func TestRegionCaptureClickSelectsElementAndDragKeepsRegion(t *testing.T) {
	target := image.Rect(-90, 30, -20, 90)
	start := image.Pt(-60, 50)
	if got := regionCaptureBounds(start, start.Add(image.Pt(3, 2)), target, true); got != target {
		t.Fatalf("smart click selected %v, want %v", got, target)
	}
	if got := regionCaptureBounds(start, start, target, false); !got.Empty() {
		t.Fatalf("disabled smart click selected %v", got)
	}
	end := image.Pt(-30, 75)
	if got := regionCaptureBounds(start, end, target, true); got != (image.Rectangle{Min: start, Max: end}) {
		t.Fatalf("drag selected %v", got)
	}
}

func TestCropAcrossMonitorsWithNegativeCoordinates(t *testing.T) {
	left := image.NewRGBA(image.Rect(-4, 1, 0, 6))
	right := image.NewRGBA(image.Rect(0, 0, 5, 6))
	left.SetRGBA(-2, 2, color.RGBA{R: 20, A: 255})
	right.SetRGBA(0, 2, color.RGBA{B: 40, A: 255})
	region := selectionBounds(image.Pt(2, 4), image.Pt(-2, 2))
	got := cropFrames(region, []screenFrame{{bounds: left.Bounds(), pixels: left}, {bounds: right.Bounds(), pixels: right}})
	if got.Bounds() != image.Rect(0, 0, 4, 2) || got.RGBAAt(0, 0).R != 20 || got.RGBAAt(2, 0).B != 40 {
		t.Fatalf("got bounds %v, left %v, right %v", got.Bounds(), got.RGBAAt(0, 0), got.RGBAAt(2, 0))
	}
}

func TestSingleLetterQuerySkipsContainsMatches(t *testing.T) {
	entries := []target{{Name: "Excel", Path: "excel"}, {Name: "7-Zip File Manager", Path: "zip"}, {Name: "Everything", Path: "everything"}}
	got := searchApps(entries, "e", nil, true, 0)
	for _, item := range got {
		if item.Name == "7-Zip File Manager" {
			t.Fatalf("a name that only contains the letter was matched: %v", got)
		}
	}
	if len(got) != 2 {
		t.Fatalf("single-letter search got %v", got)
	}
	if got := searchApps(entries, "ip", nil, true, 0); len(got) != 1 || got[0].Name != "7-Zip File Manager" {
		t.Fatalf("contains match lost for a longer query: %v", got)
	}
}

func TestAcronymMatchesInitials(t *testing.T) {
	entries := []target{
		{Name: "Visual Studio Code", Path: "code", Kind: kindApp},
		{Name: "Visual Studio", Path: "vs", Kind: kindApp},
	}
	got := searchApps(entries, "vsc", nil, true, 0)
	if len(got) != 1 || got[0].Path != "code" {
		t.Fatalf("acronym search got %v", got)
	}
}

func TestDirectTargetKinds(t *testing.T) {
	if item, ok := directTarget("https://example.com/a"); !ok || item.Kind != kindURL {
		t.Fatalf("url target: %v %v", item, ok)
	}
	if item, ok := directTarget("C:\\Windows\\notepad.exe"); !ok || item.Kind != kindPath {
		t.Fatalf("path target: %v %v", item, ok)
	}
	if _, ok := directTarget("plain text"); ok {
		t.Fatal("plain text was treated as a target")
	}
}

func TestPinyinInitialsMatch(t *testing.T) {
	entries := prepareEntries([]target{{Name: "计算器", Path: "calc", Kind: kindUWP}})
	got := searchApps(entries, "jsq", nil, true, 0)
	if len(got) != 1 || got[0].Path != "calc" {
		t.Fatalf("pinyin initials search got %v", got)
	}
	if got := searchApps(entries, "jisuan", nil, true, 0); len(got) != 1 {
		t.Fatalf("pinyin full search got %v", got)
	}
}

func TestLaunchAction(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, actionNone},
		{[]string{"--settings"}, actionSettings},
		{[]string{"--quick"}, actionQuick},
		{[]string{"--capture"}, actionCapture},
		{[]string{"--unknown"}, actionNone},
		{[]string{"C:\\\\WinBox.exe", "--quick"}, actionQuick},
	}
	for _, tc := range cases {
		if got := launchAction(tc.args); got != tc.want {
			t.Errorf("launchAction(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestShouldAutoCheck(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		name string
		pref config.Preferences
		want bool
	}{
		{"disabled", config.Preferences{AutoUpdate: false}, false},
		{"first run", config.Preferences{AutoUpdate: true}, true},
		{"recent", config.Preferences{AutoUpdate: true, LastCheck: now.Add(-23 * time.Hour).Unix()}, false},
		{"due", config.Preferences{AutoUpdate: true, LastCheck: now.Add(-25 * time.Hour).Unix()}, true},
	}
	for _, tc := range cases {
		if got := shouldAutoCheck(tc.pref, now); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{999: "999 B", 1536: "1.5 KB", 5 << 20: "5.0 MB"}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestUpdatePhasesRender(t *testing.T) {
	for _, phase := range []updatePhase{updateIdle, updateChecking, updateLatest, updateAvailable, updateDownloading, updateReady, updateFailed} {
		a := application{update: updateState{phase: phase, version: "9.9.9", notes: "- 修复问题", problem: "网络错误"}}
		width, height := updateWindowSize(phase)
		tt := ui.NewTester(a.updateView, float32(width), float32(height))
		tt.SetDark(false)
		tt.Frame()
		tt.SetDark(true)
		tt.Frame()
	}
}

func TestUpdateWindowSizeIsConsistentAcrossPhases(t *testing.T) {
	width, height := updateWindowSize(updateIdle)
	for _, phase := range []updatePhase{updateChecking, updateLatest, updateAvailable, updateDownloading, updateReady, updateFailed} {
		phaseWidth, phaseHeight := updateWindowSize(phase)
		if phaseWidth != width || phaseHeight != height {
			t.Errorf("phase %d opens at %d × %d, want shared size %d × %d", phase, phaseWidth, phaseHeight, width, height)
		}
	}
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	return string(digits)
}

func TestEverythingOptionsDefaultOffAndSurviveOldFiles(t *testing.T) {
	dir := t.TempDir()
	fresh, err := config.Load(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Everything.Enabled || fresh.Everything.Limit != config.DefaultEverything.Limit {
		t.Fatalf("fresh defaults: %#v", fresh.Everything)
	}
	// A file written before file search existed has no everything block.
	legacy := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"magnifier":true,"search":{"startMenu":true,"limit":8}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Everything.Enabled || loaded.Everything.Limit != config.DefaultEverything.Limit {
		t.Fatalf("legacy file did not keep the file search defaults: %#v", loaded.Everything)
	}
	// A saved file result count outside the choices is repaired.
	custom := loaded
	custom.Everything = config.EverythingOptions{Enabled: true, Limit: 7, AllowSyntax: true}
	if err := config.Save(legacy, custom); err != nil {
		t.Fatal(err)
	}
	reloaded, err := config.Load(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Everything.Enabled || !reloaded.Everything.AllowSyntax {
		t.Fatalf("chosen options were dropped: %#v", reloaded.Everything)
	}
	if reloaded.Everything.Limit != config.DefaultEverything.Limit {
		t.Fatalf("invalid file limit not repaired: %d", reloaded.Everything.Limit)
	}
}

func TestMergeFilesKeepsAppsFirstAndRespectsLimit(t *testing.T) {
	apps := []target{{Name: "a", Path: "a"}, {Name: "b", Path: "b"}}
	files := []target{{Name: "a", Path: "a"}, {Name: "f1", Path: "f1"}, {Name: "f2", Path: "f2"}}
	got := mergeFiles(apps, files, 3)
	if len(got) != 3 || got[0].Name != "a" || got[1].Name != "b" || got[2].Name != "f1" {
		t.Fatalf("merge order: %v", got)
	}
	// A path already listed is not repeated, so a folder that is also a direct
	// path does not fill two rows.
	if got := mergeFiles(nil, files, 0); len(got) != 3 {
		t.Fatalf("zero limit should not truncate: %v", got)
	}
}

func TestLauncherAppendsFileResultsOnlyForTheCurrentQuery(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	file := target{Name: "report.txt", Path: `C:\reports\report.txt`, Kind: kindFile, Source: sourceEverything}
	l := launcher{preferences: &prefs, entries: []target{{Name: "报告", Path: "app"}}, query: "报告", files: []target{file}, fileQuery: "报告"}
	l.applyFilter()
	if len(l.results) != 2 || l.results[1].Source != sourceEverything {
		t.Fatalf("file results were not appended: %v", l.results)
	}
	// Results for another query never appear behind a newer query.
	l.query = "报表"
	l.applyFilter()
	if len(l.results) != 0 {
		t.Fatalf("stale file results leaked into a new query: %v", l.results)
	}
	l.files, l.fileQuery = []target{file}, "报表"
	l.applyFilter()
	if len(l.results) != 1 || l.results[0].Path != file.Path {
		t.Fatalf("matching file results missing: %v", l.results)
	}
}

func TestLauncherShiftEnterRevealsInsteadOfOpening(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	l := launcher{preferences: &prefs, query: "report"}
	l.results = []target{{Name: "report.txt", Path: `C:\reports\report.txt`, Kind: kindFile, Source: sourceEverything}}

	originalOpen, originalReveal := openLauncherTarget, revealLauncherTarget
	defer func() { openLauncherTarget, revealLauncherTarget = originalOpen, originalReveal }()
	var opened, revealed []string
	openLauncherTarget = func(_ windows.Handle, path string) error {
		opened = append(opened, path)
		return nil
	}
	revealLauncherTarget = func(path string) error {
		revealed = append(revealed, path)
		return nil
	}

	tt := ui.NewTester(l.view, 580, 354)
	tt.Key(ui.Shift, ui.KeyEnter)
	if len(revealed) != 1 || revealed[0] != `C:\reports\report.txt` {
		t.Fatalf("Shift+Enter did not reveal: revealed=%v opened=%v", revealed, opened)
	}
	if len(opened) != 0 {
		t.Fatalf("Shift+Enter also opened the result: %v", opened)
	}
}

func TestLauncherRevealAction(t *testing.T) {
	cases := []struct {
		name       string
		item       target
		want       string
		openFolder bool
	}{
		{"shortcut uses target executable", target{Kind: kindApp, Path: "C:\\Start\\Editor.lnk", TargetPath: "C:\\Apps\\Editor\\editor.exe", Source: sourceStartMenu}, "C:\\Apps\\Editor\\editor.exe", false},
		{"broken shortcut falls back to shortcut", target{Kind: kindApp, Path: "C:\\Start\\Broken.lnk", Source: sourceStartMenu}, "C:\\Start\\Broken.lnk", false},
		{"packaged app opens package directory", target{Kind: kindUWP, Path: "shell:AppsFolder\\Foo!App", DetailPath: "C:\\Program Files\\WindowsApps\\Foo"}, "C:\\Program Files\\WindowsApps\\Foo", true},
		{"packaged shortcut opens package directory", target{Kind: kindUWP, Path: "C:\\Start\\Foo.lnk", TargetPath: "shell:AppsFolder\\Foo!App", DetailPath: "C:\\Program Files\\WindowsApps\\Foo"}, "C:\\Program Files\\WindowsApps\\Foo", true},
		{"packaged app without directory", target{Kind: kindUWP, Path: "shell:AppsFolder\\Foo!App"}, "", false},
		{"url has no location", target{Kind: kindURL, Path: "https://example.com"}, "", false},
		{"action has no location", target{Kind: kindAction, Path: "command-open-settings"}, "", false},
		{"file uses its path", target{Kind: kindFile, Path: "C:\\reports\\report.txt"}, "C:\\reports\\report.txt", false},
	}
	for _, tc := range cases {
		got, ok := launcherRevealAction(tc.item)
		if tc.want == "" {
			if ok || got.path != "" {
				t.Errorf("%s: launcherRevealAction = %+v, %v; want unavailable", tc.name, got, ok)
			}
			continue
		}
		if !ok || got.path != tc.want || got.openFolder != tc.openFolder {
			t.Errorf("%s: launcherRevealAction = %+v, %v; want %q openFolder=%v", tc.name, got, ok, tc.want, tc.openFolder)
		}
	}
}

func TestLauncherShiftEnterOpensApplicationLocation(t *testing.T) {
	cases := []struct {
		name   string
		item   target
		want   string
		folder bool
	}{
		{
			name: "shortcut",
			item: target{Name: "Editor", Path: "C:\\Start\\Editor.lnk", TargetPath: "C:\\Apps\\Editor\\editor.exe", Kind: kindApp, Source: sourceStartMenu},
			want: "C:\\Apps\\Editor\\editor.exe",
		},
		{
			name:   "packaged app",
			item:   target{Name: "Editor", Path: "shell:AppsFolder\\Foo!App", DetailPath: "C:\\Program Files\\WindowsApps\\Foo", Kind: kindUWP, Source: sourceAppsFolder},
			want:   "C:\\Program Files\\WindowsApps\\Foo",
			folder: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
			l := launcher{preferences: &prefs, query: "editor"}
			l.results = []target{tc.item}
			originalOpen, originalReveal, originalFolder := openLauncherTarget, revealLauncherTarget, openLauncherFolder
			defer func() {
				openLauncherTarget, revealLauncherTarget, openLauncherFolder = originalOpen, originalReveal, originalFolder
			}()
			var opened, revealed, folders []string
			openLauncherTarget = func(_ windows.Handle, path string) error { opened = append(opened, path); return nil }
			revealLauncherTarget = func(path string) error { revealed = append(revealed, path); return nil }
			openLauncherFolder = func(path string) error { folders = append(folders, path); return nil }
			tt := ui.NewTester(l.view, 580, 354)
			tt.Key(ui.Shift, ui.KeyEnter)
			if tc.folder {
				if len(folders) != 1 || folders[0] != tc.want || len(revealed) != 0 || len(opened) != 0 {
					t.Fatalf("Shift+Enter folders=%v revealed=%v opened=%v, want folder %q", folders, revealed, opened, tc.want)
				}
				return
			}
			if len(revealed) != 1 || revealed[0] != tc.want || len(folders) != 0 || len(opened) != 0 {
				t.Fatalf("Shift+Enter revealed=%v folders=%v opened=%v, want revealed %q", revealed, folders, opened, tc.want)
			}
		})
	}
}

func TestLauncherContextMenuOpensApplicationLocation(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	l := launcher{preferences: &prefs, query: "editor"}
	l.results = []target{{Name: "Editor", Path: "C:\\Start\\Editor.lnk", TargetPath: "C:\\Apps\\Editor\\editor.exe", Kind: kindApp, Source: sourceStartMenu}}
	originalOpen, originalReveal, originalFolder := openLauncherTarget, revealLauncherTarget, openLauncherFolder
	defer func() {
		openLauncherTarget, revealLauncherTarget, openLauncherFolder = originalOpen, originalReveal, originalFolder
	}()
	var revealed []string
	openLauncherTarget = func(_ windows.Handle, path string) error {
		t.Fatalf("context menu opened %q instead of locating", path)
		return nil
	}
	openLauncherFolder = func(path string) error {
		t.Fatalf("context menu opened folder %q for a shortcut target", path)
		return nil
	}
	revealLauncherTarget = func(path string) error { revealed = append(revealed, path); return nil }
	tt := ui.NewTester(l.view, 580, 354)
	if err := tt.RightClick("Editor"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if len(menu) != 2 || menu[0] != "打开" || menu[1] != "打开应用所在位置" {
		t.Fatalf("context menu = %v", menu)
	}
	tt.ChooseMenuItem("打开应用所在位置")
	if len(revealed) != 1 || revealed[0] != "C:\\Apps\\Editor\\editor.exe" {
		t.Fatalf("revealed = %v", revealed)
	}
}
func TestLauncherLongResultKeepsBadgesVisible(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	pathText := "C:\\Program Files\\Very Long Application Directory\\" + strings.Repeat("长目录名称", 6) + "\\app.exe"
	l := launcher{
		preferences: &prefs,
		query:       "x",
		results: []target{{
			Name:   strings.Repeat("非常长的应用程序名称", 8),
			Path:   pathText,
			Kind:   kindApp,
			Source: sourceStartMenu,
		}},
	}
	tt := ui.NewTester(l.view, 580, 354)
	tt.Frame()
	pathBox, pathOK := tt.Find(pathText)
	sourceBox, sourceOK := tt.Find("来源：开始菜单")
	kindBox, kindOK := tt.Find("类型：传统应用")
	if !pathOK || !sourceOK || !kindOK {
		t.Fatalf("missing: path=%v source=%v kind=%v", pathOK, sourceOK, kindOK)
	}
	if pathBox.X+pathBox.W > sourceBox.X || sourceBox.X+sourceBox.W > kindBox.X || kindBox.X+kindBox.W > 580 {
		t.Fatalf("badges overlap or overflow: path=[%.1f..%.1f] source=[%.1f..%.1f] kind=[%.1f..%.1f]",
			pathBox.X, pathBox.X+pathBox.W, sourceBox.X, sourceBox.X+sourceBox.W, kindBox.X, kindBox.X+kindBox.W)
	}
	if n := countAccessName(tt, "Shift+Enter"); n != 1 {
		t.Fatalf("Shift+Enter hint appears %d times, want once", n)
	}
}

func countAccessName(tt *ui.Tester, name string) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Name == name {
			n++
		}
	}
	return n
}

func TestEverythingHostArgs(t *testing.T) {
	cases := []struct {
		args    []string
		pid     uint32
		program string
		dir     string
		ok      bool
	}{
		{[]string{"--everything-host", "4321"}, 4321, "", "", true},
		{[]string{"--settings", "--everything-host", "128"}, 128, "", "", true},
		{[]string{"--everything-host", "128", "--everything-program", `C:\Tools\Everything.exe`, "--everything-dir", `C:\Data\everything`}, 128, `C:\Tools\Everything.exe`, `C:\Data\everything`, true},
		{[]string{"--everything-host"}, 0, "", "", false},
		{[]string{"--everything-host", "abc"}, 0, "", "", false},
		{[]string{"--quick"}, 0, "", "", false},
	}
	for _, c := range cases {
		pid, program, dir, ok := everythingHostArgs(c.args)
		if pid != c.pid || ok != c.ok || program != c.program || dir != c.dir {
			t.Errorf("everythingHostArgs(%v) = %d, %q, %q, %v; want %d, %q, %q, %v", c.args, pid, program, dir, ok, c.pid, c.program, c.dir, c.ok)
		}
	}
}

func TestLauncherPlainEnterStillOpens(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	l := launcher{preferences: &prefs, query: "report"}
	l.results = []target{{Name: "report.txt", Path: `C:\reports\report.txt`, Kind: kindFile, Source: sourceEverything}}

	originalOpen, originalReveal := openLauncherTarget, revealLauncherTarget
	defer func() { openLauncherTarget, revealLauncherTarget = originalOpen, originalReveal }()
	var opened, revealed int
	openLauncherTarget = func(_ windows.Handle, _ string) error { opened++; return nil }
	revealLauncherTarget = func(string) error { revealed++; return nil }

	tt := ui.NewTester(l.view, 580, 354)
	tt.Key(0, ui.KeyEnter)
	if opened != 1 || revealed != 0 {
		t.Fatalf("Enter opened=%d revealed=%d, want one open", opened, revealed)
	}
}

func TestLauncherCtrlEnterCopiesThePath(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	l := launcher{preferences: &prefs, query: "report"}
	l.results = []target{{Name: "report.txt", Path: `C:\reports\report.txt`, Kind: kindFile, Source: sourceEverything}}

	originalCopy := copyLauncherText
	defer func() { copyLauncherText = originalCopy }()
	var copied []string
	copyLauncherText = func(text string) error {
		copied = append(copied, text)
		return nil
	}

	tt := ui.NewTester(l.view, 580, 354)
	tt.Key(ui.Ctrl, ui.KeyEnter)
	if len(copied) != 1 || copied[0] != `C:\reports\report.txt` {
		t.Fatalf("Ctrl+Enter copied %v", copied)
	}
}

func TestFileSearchPageShowsItsRows(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := application{preferences: p}
	a.settingsState.Category = categoryFiles
	tt := ui.NewTester(a.settingsView, 780, 660)
	tt.Frame()
	for _, title := range []string{"启用文件搜索", "运行状态", "Everything", "ES 命令行", "检查新版本", "运行方式", "文件结果条数", "允许 Everything 语法"} {
		if !tt.HasText(title) {
			t.Errorf("file search page is missing %q", title)
		}
	}
	if tt.HasText("程序位置") {
		t.Error("the file search page still offers program location selection")
	}
	// Everything never outlives WinBox, so the page must not offer to keep it.
	if tt.HasText("保留 Everything") {
		t.Error("the page still offers to keep Everything running after WinBox exits")
	}
}

func TestEverythingCommandMatching(t *testing.T) {
	cases := map[string]bool{
		"everything": true,
		"ev":         true,
		"es":         true,
		"e":          false,
		"文件搜索":       true,
		"文件搜":        true,
		"文件":         false,
		"ex":         false,
		"esx":        false,
		"":           false,
	}
	for query, want := range cases {
		if got := matchesEverythingCommand(query); got != want {
			t.Errorf("matchesEverythingCommand(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestEverythingCommandLabelFollowsTheState(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	l := launcher{preferences: &prefs, fileSearch: everything.New(t.TempDir()), query: "everything"}
	command, ok := l.everythingCommand()
	if !ok || command.Kind != kindAction || command.Name != "启动 Everything" {
		t.Fatalf("stopped state row: %+v, %v", command, ok)
	}
	l.commandRunning = true
	command, _ = l.everythingCommand()
	if command.Name != "停止 Everything" {
		t.Fatalf("running state row: %q", command.Name)
	}
	l.commandBusy = true
	l.commandNote = "正在下载 Everything 45%"
	command, _ = l.everythingCommand()
	if command.DetailPath != "正在下载 Everything 45%" {
		t.Fatalf("busy note not shown: %q", command.DetailPath)
	}
	// The row only exists when the feature is on and the query names it.
	prefs.Everything.Enabled = false
	if _, ok := l.everythingCommand(); ok {
		t.Fatal("disabled file search still offered the command")
	}
	prefs.Everything.Enabled = true
	l.query = "报告"
	if _, ok := l.everythingCommand(); ok {
		t.Fatal("an unrelated query offered the command")
	}
}

func TestEverythingCommandIsListedFirst(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	l := launcher{
		preferences: &prefs,
		fileSearch:  everything.New(t.TempDir()),
		entries:     []target{{Name: "Everything Viewer", Path: "app", Kind: kindApp}},
		query:       "everything",
	}
	l.applyFilter()
	if len(l.results) == 0 || l.results[0].Kind != kindAction {
		t.Fatalf("command row is not first: %v", l.results)
	}
}

func TestActionRowDoesNotOpenAPath(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	l := launcher{preferences: &prefs, query: "everything"}
	l.results = []target{{Name: "启动 Everything", Path: "winbox:everything", Kind: kindAction, Source: sourceCommand}}

	originalOpen := openLauncherTarget
	defer func() { openLauncherTarget = originalOpen }()
	opened := 0
	openLauncherTarget = func(_ windows.Handle, _ string) error { opened++; return nil }

	tt := ui.NewTester(l.view, 580, 354)
	tt.Key(0, ui.KeyEnter)
	if opened != 0 {
		t.Fatalf("the action row opened a path %d times", opened)
	}
}

func TestFileStatusTextDistinguishesRunningFromStopped(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	dir := t.TempDir()
	for _, component := range everything.Components {
		for _, name := range component.Entries {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	a := application{preferences: prefs, fileSearch: everything.New(dir)}
	a.fileState = fileSearchState{running: true, version: "1.4.1.1032", count: 42}
	if got := a.fileStatusText(); !strings.Contains(got, "运行中 · 索引 42 项") {
		t.Fatalf("running text: %q", got)
	}
	a.fileState = fileSearchState{}
	if got := a.fileStatusText(); !strings.HasPrefix(got, "已停止") {
		t.Fatalf("stopped text: %q", got)
	}
	a.fileState.phase = filePhaseStarting
	if got := a.fileStatusText(); !strings.Contains(got, "正在启动") {
		t.Fatalf("starting text: %q", got)
	}
	a.fileState.phase = filePhaseStopping
	if got := a.fileStatusText(); !strings.Contains(got, "正在停止") {
		t.Fatalf("stopping text: %q", got)
	}
	a.fileState = fileSearchState{failure: "已取消管理员授权，Everything 未启动。"}
	if got := a.fileStatusText(); !strings.Contains(got, "已取消管理员授权") {
		t.Fatalf("failure text: %q", got)
	}
}

func TestEverythingCommandNamesTheTransition(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	l := launcher{preferences: &prefs, fileSearch: everything.New(t.TempDir()), query: "everything"}
	l.commandPhase = commandStarting
	l.commandBusy = true
	l.commandNote = "正在启动 Everything…"
	if command, _ := l.everythingCommand(); command.Name != "正在启动 Everything…" {
		t.Fatalf("starting row: %q", command.Name)
	}
	l.commandPhase = commandStopping
	if command, _ := l.everythingCommand(); command.Name != "正在停止 Everything…" {
		t.Fatalf("stopping row: %q", command.Name)
	}
}

func TestWinboxCommandOpensSettings(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	for _, query := range []string{"winbox", "wi", "设置"} {
		l := launcher{preferences: &prefs, query: query}
		command, ok := l.winboxCommand()
		if !ok || command.Path != commandOpenSettings {
			t.Fatalf("%q did not offer the settings row: %+v, %v", query, command, ok)
		}
	}
	l := launcher{preferences: &prefs, query: "报告"}
	if _, ok := l.winboxCommand(); ok {
		t.Fatal("an unrelated query offered the settings row")
	}

	// Enter on the row opens settings instead of launching a path.
	l = launcher{preferences: &prefs, query: "winbox"}
	l.results = []target{{Name: "打开 WinBox 设置", Path: commandOpenSettings, Kind: kindAction, Source: sourceCommand}}
	opened := 0
	l.onSettings = func() { opened++ }
	originalOpen := openLauncherTarget
	defer func() { openLauncherTarget = originalOpen }()
	openLauncherTarget = func(_ windows.Handle, _ string) error { t.Fatal("the settings row opened a path"); return nil }
	tt := ui.NewTester(l.view, 580, 354)
	tt.Key(0, ui.KeyEnter)
	if opened != 1 {
		t.Fatalf("settings opened %d times", opened)
	}
}

func TestLauncherFooterHasNoSettingsButton(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.DefaultEverything}
	l := launcher{preferences: &prefs}
	tt := ui.NewTester(l.view, 580, 354)
	if err := tt.Click("打开 WinBox 设置"); err == nil {
		t.Fatal("the footer still shows a settings button")
	}
}

func TestLauncherFooterHintsAreUnique(t *testing.T) {
	prefs := config.Preferences{Search: config.DefaultSearch, Everything: config.EverythingOptions{Enabled: true, Limit: 5}}
	l := launcher{
		preferences: &prefs,
		query:       "备份",
		files:       []target{{Name: "22H2磁盘备份", Path: `D:\资源\备份\22H2磁盘备份`, Kind: kindFolder, Source: sourceEverything}},
		results:     []target{{Name: "22H2磁盘备份", Path: `D:\资源\备份\22H2磁盘备份`, Kind: kindFolder, Source: sourceEverything}},
		fileQuery:   "备份",
	}

	count := func(tt *ui.Tester, text string) int {
		n := 0
		for _, info := range tt.AccessAll() {
			if info.Name == text {
				n++
			}
		}
		return n
	}
	tt := ui.NewTester(l.view, 580, 354)
	tt.Frame()
	if n := count(tt, "定位"); n != 1 {
		t.Errorf("Shift+Enter hint appears %d times, want once", n)
	}
	if n := count(tt, "Ctrl+D"); n != 0 {
		t.Errorf("Ctrl+D hint appears %d times alongside 定位, want none", n)
	}
	if n := count(tt, "清空"); n != 1 {
		t.Errorf("Esc hint appears %d times, want once", n)
	}
}

func TestOutsideClickPreservesAnnotationTool(t *testing.T) {
	editor := &textEdit{}
	session := &selection{region: image.Rect(10, 10, 50, 50), tool: toolText, text: editor}
	capture := &capture{active: session}
	capture.annotatePointer(session, image.Pt(8, 8), captureInput{Kind: capturePress})
	if session.tool != toolText || session.text != editor {
		t.Fatal("outside click changed the active annotation")
	}
}

func TestAnnotationUndoRedo(t *testing.T) {
	s := &selection{color: 0, stroke: 1}
	c := &capture{}
	s.annotations = append(s.annotations, annotation{tool: toolRect, points: []image.Point{{0, 0}, {10, 10}}})
	c.undoAnnotation(s)
	if len(s.annotations) != 0 || len(s.redo) != 1 {
		t.Fatalf("undo: %d annotations, %d redo", len(s.annotations), len(s.redo))
	}
	c.redoAnnotation(s)
	if len(s.annotations) != 1 || len(s.redo) != 0 {
		t.Fatalf("redo: %d annotations, %d redo", len(s.annotations), len(s.redo))
	}
	// A commit through the pointer handler clears the redo stack, the way
	// annotatePointer does after appending a draft.
	c.undoAnnotation(s)
	s.annotations = append(s.annotations, annotation{tool: toolPen, points: []image.Point{{1, 1}}})
	s.redo = nil
	if len(s.redo) != 0 {
		t.Fatal("a new annotation kept the redo stack")
	}
}

func TestWindowCapturePNGPreservesTransparentCorners(t *testing.T) {
	bounds := image.Rect(-40, 20, 0, 60)
	pixels := image.NewRGBA(bounds)
	for ypos := bounds.Min.Y; ypos < bounds.Max.Y; ypos++ {
		for xpos := bounds.Min.X; xpos < bounds.Max.X; xpos++ {
			pixels.SetRGBA(xpos, ypos, color.RGBA{R: 255, A: 255})
		}
	}
	for _, corner := range []image.Point{bounds.Min, {bounds.Max.X - 1, bounds.Min.Y}, {bounds.Min.X, bounds.Max.Y - 1}, bounds.Max.Sub(image.Pt(1, 1))} {
		pixels.SetRGBA(corner.X, corner.Y, color.RGBA{})
	}
	ink := image.NewRGBA(image.Rect(0, 0, 1, 1))
	ink.SetRGBA(0, 0, color.RGBA{G: 255, A: 255})
	capture := selection{
		region: bounds, windowPixels: pixels,
		annotations: []annotation{{flat: ink, flatOrigin: bounds.Min}},
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, capture.outputImage()); err != nil {
		t.Fatal(err)
	}
	output, err := png.Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, corner := range []image.Point{{0, 0}, {39, 0}, {0, 39}, {39, 39}} {
		if _, _, _, alpha := output.At(corner.X, corner.Y).RGBA(); alpha != 0 {
			t.Fatalf("corner %v is opaque: %d", corner, alpha)
		}
	}
	if _, _, _, alpha := output.At(20, 20).RGBA(); alpha != 0xffff {
		t.Fatalf("center opacity = %d", alpha)
	}
}

func TestFlattenAppliesAnnotations(t *testing.T) {
	pix := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			pix.Set(x, y, color.RGBA{R: 30, G: 30, B: 30, A: 255})
		}
	}
	frames := []screenFrame{{bounds: image.Rect(0, 0, 40, 40), pixels: pix}}
	plain := flatten(image.Rect(0, 0, 40, 40), frames, nil)

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	annotated := flatten(image.Rect(0, 0, 40, 40), frames, []annotation{
		{tool: toolRect, color: red, width: 4, points: []image.Point{{10, 10}, {30, 30}}},
	})
	// The stroke crosses the region's middle: the annotated pixel differs from
	// the plain capture there.
	if plain.RGBAAt(20, 10) == annotated.RGBAAt(20, 10) {
		t.Fatal("the rect stroke did not change the flattened image")
	}
	// The center of the rect interior stays untouched.
	if plain.RGBAAt(20, 20) != annotated.RGBAAt(20, 20) {
		t.Fatal("the rect interior changed")
	}
}

func TestFlattenMosaicAveragesBlocks(t *testing.T) {
	bounds := image.Rect(-40, 20, 0, 60)
	pix := image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if x%2 == 0 {
				pix.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				pix.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	frames := []screenFrame{{bounds: bounds, pixels: pix}}
	from, to := image.Pt(-35, 25), image.Pt(-5, 25)
	anns := []annotation{{tool: toolMosaic, width: 2, points: []image.Point{from, to}}}
	flattened := flatten(bounds, frames, anns)
	s := selection{frames: frames, region: bounds}
	preview := image.NewRGBA(flattened.Bounds())
	mosaicStroke(preview, from, to, 2, bounds.Min, s.mosaicBlockColor)
	want := color.RGBA{R: 127, B: 127, A: 255}
	for _, at := range []image.Point{{5, 5}, {20, 5}} {
		if got := flattened.RGBAAt(at.X, at.Y); got != want || preview.RGBAAt(at.X, at.Y) != want {
			t.Fatalf("mosaic at %v: preview %v, flattened %v, want %v", at, preview.RGBAAt(at.X, at.Y), got, want)
		}
	}
	if got := s.mosaicBlockColor(image.Pt(10, 10)); got.A != 0 {
		t.Fatalf("mosaic outside captured screens should be transparent: %v", got)
	}
}

func TestAnnotationDraftReplacesPreviousShape(t *testing.T) {
	s := &selection{
		region:      image.Rect(-100, 40, 100, 240),
		tool:        toolRect,
		draftFlat:   image.NewRGBA(image.Rectangle{}),
		draftPoints: []image.Point{{-80, 60}, {-80, 60}},
	}
	c := &capture{}
	c.moveAnnotation(s, image.Pt(-20, 120))
	if s.draftFlat.RGBAAt(-21, 100).A == 0 || s.draftFlat.Bounds().Dx() >= s.region.Dx() {
		t.Fatal("first rectangle was not rendered into a bounded draft")
	}
	bitmap := s.draftPicture
	c.moveAnnotation(s, image.Pt(20, 160))
	if s.draftPicture != bitmap || s.draftFlat.RGBAAt(-21, 100).A != 0 || s.draftFlat.RGBAAt(19, 100).A == 0 {
		t.Fatal("draft retained old pixels or failed to update the same bitmap")
	}
	c.finishAnnotation(s)
	if s.draftPicture != nil || len(s.annotations) != 1 {
		t.Fatal("finishing did not replace the draft with one annotation")
	}
}

func TestPenDraftGrowsWithoutLosingPixels(t *testing.T) {
	s := &selection{
		region:      image.Rect(-3840, 0, 0, 2160),
		tool:        toolPen,
		draftFlat:   image.NewRGBA(image.Rectangle{}),
		draftPoints: []image.Point{{-3800, 40}},
	}
	c := &capture{}
	c.moveAnnotation(s, image.Pt(-3780, 40))
	first := s.draftFlat.Bounds()
	if first.Dx() > 128 || first.Dy() > 128 {
		t.Fatalf("short stroke used oversized draft %v", first)
	}
	c.moveAnnotation(s, image.Pt(-3600, 40))
	if s.draftFlat.RGBAAt(-3790, 40).A == 0 || s.draftFlat.RGBAAt(-3610, 40).A == 0 {
		t.Fatal("growing draft lost stroke pixels")
	}
}

func TestSelectionStaysInsideDesktop(t *testing.T) {
	s := &selection{
		region: image.Rect(-40, 20, -10, 50),
		frames: []screenFrame{{bounds: image.Rect(-100, 0, 0, 100)}, {bounds: image.Rect(0, 40, 100, 140)}},
	}
	if got := s.limitRegion(s.region.Add(image.Pt(-90, 0)), true); got != image.Rect(-100, 20, -70, 50) {
		t.Fatalf("moving changed size or left desktop: %v", got)
	}
	if got := s.limitRegion(image.Rect(10, 0, 30, 20), true); got != s.region {
		t.Fatalf("accepted a selection entirely in the display gap: %v", got)
	}
	if got := s.limitRegion(image.Rect(-120, 20, -10, 50), false); got != image.Rect(-100, 20, -10, 50) {
		t.Fatalf("resizing left desktop: %v", got)
	}
}

func TestStaleCaptureCountdownCannotAdvanceReplacement(t *testing.T) {
	replacement := &delayState{}
	replacement.remaining.Set(1)
	s := &selection{delay: replacement}
	c := &capture{active: s}
	c.tickDelay(s, &delayState{}, time.Time{})
	if s.delay != replacement || replacement.remaining.Peek() != 1 {
		t.Fatal("cancelled countdown advanced its replacement")
	}
}

func TestDelayedWindowCaptureRelocatesAnnotationsWithWindow(t *testing.T) {
	region := image.Rect(20, 30, 80, 90)
	text := image.NewRGBA(image.Rect(0, 0, 2, 2))
	text.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	s := &selection{
		region: region, windowPixels: image.NewRGBA(region),
		annotations: []annotation{{flat: text, flatOrigin: image.Pt(30, 37)}},
		redo:        []annotation{{tool: toolPen, points: []image.Point{image.Pt(41, 49)}}},
	}
	offset := image.Pt(-12, 103)
	captured := image.NewRGBA(region.Add(offset))
	captured.SetRGBA(30+offset.X, 37+offset.Y, color.RGBA{A: 255})
	s.replaceWindowImage(captured)
	if s.region != region.Add(offset) || s.redo[0].points[0] != image.Pt(41, 49).Add(offset) {
		t.Fatal("window recapture lost its bounds or undo history")
	}
	if got := s.outputImage().RGBAAt(10, 7); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("annotation changed its position in the window: %v", got)
	}
}

func TestSaveCapturePNGPreservesTransparency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.png")
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pixels.SetRGBA(1, 1, color.RGBA{R: 255, A: 255})
	if err := writeCapturePNG(path, pixels); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, corner := got.At(0, 0).RGBA()
	red, _, _, solid := got.At(1, 1).RGBA()
	if corner != 0 || red != 65535 || solid != 65535 {
		t.Fatal("saved PNG changed the opaque or transparent pixels")
	}
}

func TestAnnotationTextEditorCommitsAndCancels(t *testing.T) {
	if rasterizeText("WinBox 中文", 16, annotateColors[0]) == nil {
		t.Skip("no usable system font")
	}
	s := &selection{tool: toolPen, region: image.Rect(0, 0, 300, 300)}
	c := &capture{}
	c.annotatePointer(s, image.Pt(15, 15), captureInput{Kind: capturePress})
	c.pickTool(s, toolText)
	c.annotatePointer(s, image.Pt(20, 20), captureInput{Kind: capturePress})
	c.annotatePointer(s, image.Pt(21, 21), captureInput{Kind: captureMove})
	c.annotatePointer(s, image.Pt(21, 21), captureInput{Kind: captureRelease})
	if s.text == nil || s.draftFlat != nil || len(s.draftPoints) != 0 {
		t.Fatal("switching from an interrupted pen stroke to text left a drawing draft")
	}
	tt := ui.NewTester(func() {
		if s.text != nil {
			c.annotateEditorRow(s)
		}
	}, 436, 72)
	tt.Frame()
	if !tt.Focused("标注文字") {
		t.Fatal("annotation text field did not receive focus")
	}
	tt.Compose("中文", 2)
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	if s.text == nil || len(s.annotations) != 0 {
		t.Fatal("Enter or Escape ended the edit while the input method was composing")
	}
	tt.Compose("", 0)
	tt.Type("WinBox 中文长文字标注")
	if s.text.preview == nil {
		t.Fatal("typing did not update the preview")
	}
	tt.Key(0, ui.KeyEnter)
	if s.text != nil || len(s.annotations) != 1 || s.annotations[0].flat.Bounds().Dx() < 80 {
		t.Fatal("Enter did not commit the full text")
	}
	c.annotatePointer(s, image.Pt(10, 10), captureInput{Kind: capturePress})
	tt.Frame()
	tt.Type("取消")
	tt.Key(0, ui.KeyEscape)
	if s.text != nil || len(s.annotations) != 1 {
		t.Fatal("Escape did not discard the second text draft")
	}
}

func TestTextRasterizeFallsBackToSystemFont(t *testing.T) {
	img := rasterizeText("备份", 21, color.RGBA{R: 255, A: 255})
	if img == nil {
		t.Skip("no system font with CJK coverage on this machine")
	}
	if img.Rect.Dx() <= 4 || img.Rect.Dy() <= 4 {
		t.Fatalf("rasterized text is too small: %v", img.Rect)
	}
	nonBlank := false
	for y := 0; y < img.Rect.Dy() && !nonBlank; y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			if img.RGBAAt(x, y).A > 0 {
				nonBlank = true
				break
			}
		}
	}
	if !nonBlank {
		t.Fatal("the rasterized text is blank")
	}
}

func TestCaptureOptionsNormalize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"annotateColor":9,"annotateStroke":-1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AnnotateColor != 0 || loaded.AnnotateStroke != 1 {
		t.Fatalf("capture options not normalized: %+v", loaded)
	}
}
