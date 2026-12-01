package main

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Cyenoch/mygoui/form"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/apps"
	"github.com/tiramission/winbox/source/internal/config"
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
	l := launcher{preferences: &prefs, entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}, {Name: "笔记编辑器", Path: "b", Kind: kindApp}}, focus: true}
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
	l := launcher{preferences: &prefs, entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}}, focus: true}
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

func TestLauncherShowsClosedSourcesState(t *testing.T) {
	prefs := config.Preferences{Search: config.SearchOptions{Limit: 8}}
	l := launcher{preferences: &prefs}
	tt := ui.NewTester(l.view, 580, 354)
	if !tt.HasText("所有搜索源已关闭") {
		t.Fatal("empty state did not mention the closed sources")
	}
}

func TestCaptureToolbarActionsAccessibleInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := &capture{}
		tt := ui.NewTester(a.actionBarView(&selection{}), 112, 48)
		tt.SetDark(dark)
		tt.Frame()
		for _, label := range []string{"复制截图", "贴图", "取消截图"} {
			info, ok := tt.Access(label)
			if !ok || info.Role != ui.RoleButton {
				t.Errorf("dark=%v: %q is not an accessible button: %+v", dark, label, info)
			}
		}
	}
}

func TestPinWindowActionsAccessibleInBothThemes(t *testing.T) {
	pixels := previewDesktopFrame().pixels
	bitmap := ui.NewBitmap(pixels)
	for _, dark := range []bool{false, true} {
		scale := 1.25
		closed := false
		view := func(c *ui.Context) {
			shownAt := c.Now()
			pinWindowView(c, bitmap, &scale, &shownAt, func(ui.InputEvent) bool { return false }, func() { closed = true })
		}
		tt := ui.NewTester(view, 340, 260)
		tt.SetDark(dark)
		tt.Frame()
		if !tt.HasText("125%") {
			t.Errorf("dark=%v: scale hint missing", dark)
		}
		info, ok := tt.Access("关闭贴图")
		if !ok || info.Role != ui.RoleButton {
			t.Errorf("dark=%v: close action is not an accessible button: %+v", dark, info)
		}
		if err := tt.Click("关闭贴图"); err != nil {
			t.Errorf("dark=%v: click close action: %v", dark, err)
		} else if !closed {
			t.Errorf("dark=%v: close callback did not run", dark)
		}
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
	if err = config.Save(path, p); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil || got != p {
		t.Fatalf("reload got %#v, %v", got, err)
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
		for _, title := range []string{"搜索源", "结果数量", "开始菜单应用"} {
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
	for _, category := range []string{categoryGeneral, categoryLauncher, categoryCapture, categoryAbout} {
		a.settingsState.Category = category
		a.settingsState.SidebarSelected = category
		for _, size := range [][2]int{{780, 660}, {780, 540}, {680, 660}, {680, 540}} {
			width, height := size[0], size[1]
			tt := ui.NewTester(a.settingsView, width, height)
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

func TestSettingsLargeTextFitsCompactWindow(t *testing.T) {
	p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		categoryGeneral:  "退出 WinBox",
		categoryLauncher: "结果数量",
		categoryCapture:  "放大镜",
		categoryAbout:    "自动检查更新",
	}
	for _, dark := range []bool{false, true} {
		for _, category := range []string{categoryGeneral, categoryLauncher, categoryCapture, categoryAbout} {
			a := application{preferences: p}
			a.settingsState.Category = category
			a.settingsState.SidebarSelected = category
			tt := ui.NewTester(a.settingsView, 680, 540)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{TextScale: 1.5})
			tt.Frame()
			if !tt.HasText(want[category]) {
				t.Errorf("dark=%v category=%s: missing %q at 150%% text scale", dark, category, want[category])
			}
			foundScroll := false
			for _, info := range tt.AccessAll() {
				if info.Role != ui.RoleScroll {
					continue
				}
				foundScroll = true
				if info.Bounds.X < 0 || info.Bounds.Y < 0 || info.Bounds.X+info.Bounds.W > 680 || info.Bounds.Y+info.Bounds.H > 540 {
					t.Errorf("dark=%v category=%s: scroll viewport escapes compact window: %+v", dark, category, info.Bounds)
				}
			}
			if !foundScroll {
				t.Errorf("dark=%v category=%s: missing settings scroll viewport", dark, category)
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
	a.settingsState.Query = "快捷键"
	tt := ui.NewTester(a.settingsView, 780, 660)
	tt.Frame()
	if !tt.HasText("搜索结果") || !tt.HasText("截图贴图") {
		t.Fatal("search did not list matches across categories")
	}
	if err := tt.Click("截图贴图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsState.Query != "" || a.settingsState.Category != categoryCapture {
		t.Fatalf("picking a category left query %q on %q", a.settingsState.Query, a.settingsState.Category)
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
		a.settingsState.Category = categoryLauncher
		tt := ui.NewTester(a.settingsView, 780, 660)
		tt.SetDark(dark)
		if err := tt.Click("Alt+Space"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("按下组合键…") {
			t.Fatalf("dark=%v: shortcut recording was not shown", dark)
		}
		tt.Key(ui.Ctrl|ui.Shift, ui.KeyF1)
		if !tt.HasText("此快捷键已用于另一个功能。") || a.preferences.Features != before {
			t.Fatalf("dark=%v: conflicted shortcut changed settings or showed no error", dark)
		}
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleSwitch && info.Name == "启用" && info.Invalid {
				t.Fatalf("dark=%v: shortcut conflict marked the feature switch invalid", dark)
			}
		}
	}
}

func TestSettingSwitchCommitsPointerAndKeyboard(t *testing.T) {
	on, updates := false, 0
	tt := ui.NewTester(func(c *ui.Context) {
		value := on
		form.Switch(c, form.SwitchOptions{On: &value, Label: "开机启动", OnChange: func(next bool) { on = next; updates++ }})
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
		tt := ui.NewTester(a.updateView, width, height)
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
