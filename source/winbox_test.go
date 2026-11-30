package main

import (
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/config"
)

func TestSearchRanksByMatchBeforeHistory(t *testing.T) {
	entries := []target{{Name: "笔记本工具", Path: "prefix", Kind: kindApp}, {Name: "超级笔记本", Path: "contains", Kind: kindApp}, {Name: "笔记", Path: "exact", Kind: kindApp}, {Name: "笔记编辑器", Path: "recent", Kind: kindApp}, {Name: "Calculator", Path: "other", Kind: kindApp}}
	got := searchApps(entries, " 笔记 ", map[string]int64{"contains": 900, "recent": 20, "prefix": 5})
	want := []target{entries[2], entries[3], entries[0], entries[1]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestLauncherKeyboardAndComposition(t *testing.T) {
	l := launcher{entries: []target{{Name: "笔记", Path: "a", Kind: kindApp}, {Name: "笔记编辑器", Path: "b", Kind: kindApp}}, focus: true}
	l.list.Selected = &l.selected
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

func TestSettingsShortcutConflictVisibleInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p, err := config.Load(filepath.Join(t.TempDir(), "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		a := application{preferences: p}
		a.settingsCategory = 1
		tt := ui.NewTester(a.settingsView, 500, 430)
		tt.SetDark(dark)
		if err := tt.Click("Alt+Space"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("按下组合键…") {
			t.Fatalf("dark=%v: shortcut recording was not shown", dark)
		}
		tt.Key(ui.Ctrl|ui.Shift, ui.KeyF1)
		if !tt.HasText("此快捷键已用于另一个功能。") || a.preferences != p {
			t.Fatalf("dark=%v: conflicted shortcut changed settings or showed no error", dark)
		}
	}
}

func TestSettingSwitchCommitsPointerAndKeyboard(t *testing.T) {
	on, updates := false, 0
	tt := ui.NewTester(func(c *ui.Context) {
		settingSwitch(c, on, "开机启动", func(value bool) { on = value; updates++ })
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

func TestAcronymMatchesInitials(t *testing.T) {
	entries := []target{
		{Name: "Visual Studio Code", Path: "code", Kind: kindApp},
		{Name: "Visual Studio", Path: "vs", Kind: kindApp},
	}
	got := searchApps(entries, "vsc", nil)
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
	got := searchApps(entries, "jsq", nil)
	if len(got) != 1 || got[0].Path != "calc" {
		t.Fatalf("pinyin initials search got %v", got)
	}
	if got := searchApps(entries, "jisuan", nil); len(got) != 1 {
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
		tt := ui.NewTester(a.updateView, 560, 640)
		tt.SetDark(false)
		tt.Frame()
		tt.SetDark(true)
		tt.Frame()
	}
}
