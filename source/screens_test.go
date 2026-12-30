package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/config"
)

// previewGroups lists the surfaces the preview page shows, in order.
var previewGroups = []struct {
	Title, Description string
	Shots              []string
}{
	{"启动器", "空态、三条结果、八条结果，浅色与深色成对", []string{"launcher-0", "launcher-0-dark", "launcher-3", "launcher-3-dark", "launcher-8", "launcher-8-dark"}},
	{"设置 · 常规", "开机启动与快捷键总览", []string{"settings-general", "settings-general-dark"}},
	{"设置 · 快速运行", "搜索源五个开关与结果数量", []string{"settings-launcher", "settings-launcher-dark"}},
	{"设置 · 截图贴图", "启用、快捷键、放大镜", []string{"settings-capture", "settings-capture-dark"}},
	{"设置 · 关于与更新", "版本与自动检查", []string{"settings-about", "settings-about-dark"}},
	{"设置 · 其余页面", "文件搜索、快捷键管理、托盘菜单、应用列表、右键菜单的玻璃卡片、分段控件与行内按钮", []string{"settings-files", "settings-files-dark", "settings-hotkeys", "settings-tray", "settings-apps", "settings-apps-dark", "settings-contextmenu"}},
	{"截图工具栏", "选区标注栏：玻璃面板、工具按钮、色板与提示", []string{"capture-toolbar", "capture-toolbar-dark"}},
	{"首次引导", "两个快捷键与常用按键", []string{"guide", "guide-dark"}},
	{"更新窗口", "已是最新、有新版本、已下载", []string{"update-2", "update-3", "update-3-dark", "update-6"}},
}

// TestCaptureScreens writes PNGs of each surface, plus a self-contained HTML
// page that embeds them, so the layout can be reviewed without running the app.
// It only runs when WINBOX_SCREENS names a folder.
func TestCaptureScreens(t *testing.T) {
	dir := os.Getenv("WINBOX_SCREENS")
	if dir == "" {
		t.Skip("set WINBOX_SCREENS to a folder to write preview images")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A sample list shaped like a real Start Menu: enough names sharing a
	// prefix to fill the window, and a few Chinese entries for the detail line.
	entries := []target{
		{Name: "Excel", Path: "excel", Kind: kindUWP},
		{Name: "Event Viewer", Path: "eventvwr", Kind: kindApp},
		{Name: "Everything", Path: "everything", Kind: kindApp},
		{Name: "Edge", Path: "edge", Kind: kindUWP},
		{Name: "Evernote", Path: "evernote", Kind: kindApp},
		{Name: "eMule", Path: "emule", Kind: kindApp},
		{Name: "Envoy", Path: "envoy", Kind: kindApp},
		{Name: "EmEditor", Path: "emeditor", Kind: kindApp},
		{Name: "计算器", Path: "calc", Kind: kindUWP},
		{Name: "文件资源管理器", Path: "explorer", Kind: kindApp},
		{Name: "记事本", Path: "notepad", Kind: kindApp},
		{Name: "终端", Path: "terminal", Kind: kindApp},
		{Name: "设置", Path: "settings", Kind: kindApp},
		{Name: "Visual Studio Code", Path: "code", Kind: kindApp},
	}
	shots := map[string][]byte{}
	shot := func(name string, view func(), width, height int, dark bool) {
		tt := ui.NewTester(func() {
			// Match the transparent implicit root that design.View gives every
			// window, so previews show the real rounded corners.
			ui.Current().Root().Style(style.Background(style.Transparent))
			view()
		}, float32(width), float32(height))
		tt.SetDark(dark)
		tt.Frame()
		var buf bytes.Buffer
		if err := png.Encode(&buf, tt.Image()); err != nil {
			t.Fatal(err)
		}
		shots[name] = buf.Bytes()
		if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefs := config.Preferences{Search: config.DefaultSearch, Features: config.DefaultFeatures, Magnifier: true, AutoUpdate: true}
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		for _, sample := range []struct {
			name  string
			query string
		}{{"launcher-0", ""}, {"launcher-3", "ev"}, {"launcher-8", "e"}} {
			l := launcher{preferences: &prefs, entries: entries}
			l.query = sample.query
			l.queryInput.Set(sample.query)
			l.filter()
			shot(sample.name+suffix, l.view, 660, l.preferredHeight(), dark)
		}
		a := application{preferences: prefs}
		for _, category := range []string{categoryGeneral, categoryLauncher, categoryFiles, categoryCapture, categoryHotkeys, categoryTray, categoryApps, categoryContextMenu, categoryAbout} {
			a.settingsState.Category = category
			shot("settings-"+category+suffix, a.settingsView, 780, 660, dark)
		}
		c := &capture{}
		sel := &selection{}
		shot("capture-toolbar"+suffix, func() { c.toolbarView(sel) }, toolbarWidth, toolbarHeight, dark)
		guideApp := application{preferences: prefs}
		shot("guide"+suffix, func() { guideApp.guideView(func() {}) }, 500, 580, dark)
		for _, phase := range []updatePhase{updateChecking, updateLatest, updateAvailable, updateFailed, updateReady} {
			app := application{update: updateState{phase: phase, version: "0.5.0", notes: "- 启动器高度随结果收缩\n- 新增五个搜索源开关", problem: "网络连接超时"}}
			width, height := updateWindowSize(phase)
			shot("update-"+itoa(int64(phase))+suffix, app.updateView, width, height, dark)
		}
	}
	page := previewPage(shots)
	if err := os.WriteFile(filepath.Join(dir, "ui-preview.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
}

// previewPage embeds the shots in one HTML file, so the preview can be opened
// or sent anywhere without the PNGs beside it.
func previewPage(shots map[string][]byte) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>WinBox 界面</title><style>
*{box-sizing:border-box}
body{margin:0;background:#f7f5f2;color:#33332f;line-height:1.6;
font-family:"Segoe UI","PingFang SC","Microsoft YaHei",system-ui,sans-serif}
.wrap{max-width:1000px;margin:0 auto;padding:32px 20px 64px}
h1{font-size:26px;margin:0 0 6px}
header p{margin:0;color:#72726a;font-size:14px}
.meta{font-size:13px;color:#72726a;margin-top:10px}
section{margin-top:40px}
h2{font-size:17px;margin:0 0 4px;padding-bottom:8px;border-bottom:1px solid #deded5}
.desc{margin:8px 0 16px;font-size:13px;color:#72726a}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:16px}
figure{margin:0;background:#fff;border:1px solid #deded5;border-radius:10px;overflow:hidden;align-self:start}
img{display:block;width:100%;height:auto}
figcaption{padding:8px 12px;font-size:12px;color:#72726a;border-top:1px solid #efece7}
@media (prefers-color-scheme:dark){
body{background:#211f1c;color:#eeeae2}
header p,.meta,.desc,figcaption{color:#bdb6aa}
h2{border-bottom-color:#504b43}
figure{background:#2b2925;border-color:#504b43}
figcaption{border-top-color:#3a3731}
}
</style></head><body><div class="wrap">
<h1>WinBox 界面</h1>
<header><p>Windows 11 · 单屏 2560×1440 @150% · MyGo 原生主题</p>
<div class="meta">无头渲染图，不含 Mica 材质与真实系统图标。浅色与深色成对展示。</div></header>`)
	for _, group := range previewGroups {
		fmt.Fprintf(&b, "\n<section><h2>%s</h2><p class=\"desc\">%s</p><div class=\"grid\">", group.Title, group.Description)
		for _, name := range group.Shots {
			data, ok := shots[name]
			if !ok {
				continue
			}
			label := strings.ReplaceAll(name, "-dark", " · 深色")
			fmt.Fprintf(&b, "\n<figure><img alt=%q src=\"data:image/png;base64,%s\"><figcaption>%s</figcaption></figure>",
				label, base64.StdEncoding.EncodeToString(data), label)
		}
		b.WriteString("</div></section>")
	}
	b.WriteString("\n</div></body></html>\n")
	return b.String()
}
