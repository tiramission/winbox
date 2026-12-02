package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// fileSearchState caches the running state of WinBox's Everything, so drawing
// the settings page never launches a query itself.
type fileSearchState struct {
	checked time.Time
	running bool
	version string
	count   int
	busy    bool
}

// fileSettingsGroups is the "文件搜索" page: the switch, the install state of
// the two downloads, where the program lives and how its results appear.
func (a *application) fileSettingsGroups(c *ui.Context) []components.SettingsGroup {
	return []components.SettingsGroup{
		{ID: "files", Title: "", Items: []components.SettingsItem{
			{ID: "enabled", Title: "启用文件搜索", Description: "用 WinBox 自己的 Everything 索引搜索全盘文件", Keywords: []string{"启用", "文件", "everything", "搜索", "file"}, Leading: settingLeadingIcon(lucide.FileSearch),
				Build: func(c *ui.Context) {
					a.settingSwitch(c, a.preferences.Everything.Enabled, "启用文件搜索", func(v bool) {
						a.updateFileOptions(func(o *config.EverythingOptions) { o.Enabled = v })
					})
				}},
			{ID: "status", Title: "运行状态", Description: a.fileStatusText(), Keywords: []string{"运行", "状态", "启动", "停止", "everything", "索引", "管理员"},
				Build: func(c *ui.Context) { a.fileStatusControls(c) }},
		}},
		{ID: "download", Title: "下载", Items: []components.SettingsItem{
			{ID: "everything", Title: "Everything", Description: a.fileComponentText(0), Keywords: []string{"下载", "安装", "移除", "everything", "版本"},
				Leading: settingLeadingIcon(lucide.Download),
				Build:   func(c *ui.Context) { a.fileComponentControls(c, 0) }},
			{ID: "es", Title: "ES 命令行", Description: a.fileComponentText(1), Keywords: []string{"下载", "安装", "移除", "es", "命令行", "查询"},
				Leading: settingLeadingIcon(lucide.Terminal),
				Build:   func(c *ui.Context) { a.fileComponentControls(c, 1) }},
			{ID: "check", Title: "检查新版本", Description: a.fileVersionText(), Keywords: []string{"检查", "新版本", "更新", "everything", "es"},
				Build: func(c *ui.Context) {
					components.Button(c, "检查", components.ButtonSecondary).Label("检查文件搜索组件的新版本").OnClick(a.checkFileSearchUpdates)
				}},
		}},
		{ID: "program", Title: "程序", Items: []components.SettingsItem{
			{ID: "location", Title: "程序位置", Description: a.fileLocationText(), Keywords: []string{"位置", "路径", "everything.exe", "外部", "选择"},
				Build: func(c *ui.Context) { a.fileLocationControls(c) }},
			{ID: "lifecycle", Title: "运行方式", Description: "Everything 只在设置里手动启动，并随 WinBox 退出一起停止，不会留在后台", Keywords: []string{"退出", "关闭", "生命周期", "后台", "everything"},
				Build: func(c *ui.Context) {}},
		}},
		{ID: "results", Title: "搜索", Items: []components.SettingsItem{
			{ID: "limit", Title: "文件结果条数", Description: "应用结果之后最多显示几条文件", Keywords: []string{"结果", "数量", "文件", "条数"},
				Build: func(c *ui.Context) { a.fileLimitSelect(c) }},
			{ID: "syntax", Title: "允许 Everything 语法", Description: "关闭时把输入当作字面文本搜索", Keywords: []string{"语法", "通配符", "正则", "everything", "syntax"},
				Build: func(c *ui.Context) {
					a.settingSwitch(c, a.preferences.Everything.AllowSyntax, "允许 Everything 语法", func(v bool) {
						a.updateFileOptions(func(o *config.EverythingOptions) { o.AllowSyntax = v })
					})
				}},
		}},
	}
}

func (a *application) fileSnapshot() everything.Snapshot {
	if a.fileSearch == nil {
		return everything.Snapshot{}
	}
	return a.fileSearch.Snapshot()
}

// fileStatusText describes what the user would get right now.
func (a *application) fileStatusText() string {
	if !a.preferences.Everything.Enabled {
		return "已关闭"
	}
	snap := a.fileSnapshot()
	switch {
	case snap.Everything.State == everything.StateMissing && snap.ES.State == everything.StateMissing:
		return "未下载，先在下方下载 Everything 与 ES 命令行"
	case snap.Everything.State == everything.StateMissing:
		return "未下载 Everything"
	case snap.ES.State == everything.StateMissing:
		return "未下载 ES 命令行"
	case snap.Everything.State == everything.StateFailed || snap.ES.State == everything.StateFailed:
		return "下载失败，可重试"
	case a.fileStatus().busy:
		return "正在检查运行状态…"
	case !a.fileStatus().running:
		return "未运行：启动需要管理员权限，每次启动都会请求确认"
	}
	status := a.fileStatus()
	if status.version != "" {
		return fmt.Sprintf("运行中 · 索引 %d 项 · Everything %s", status.count, status.version)
	}
	return fmt.Sprintf("运行中 · 索引 %d 项", status.count)
}

func (a *application) fileStatus() fileSearchState {
	return a.fileState
}

func (a *application) fileStatusControls(c *ui.Context) {
	status := a.fileStatus()
	snap := a.fileSnapshot()
	ready := (snap.Everything.State == everything.StateInstalled || snap.Everything.State == everything.StateExternal) && snap.ES.State == everything.StateInstalled
	ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
		if status.running {
			components.Button(c, "立即停止", components.ButtonSecondary).Label("立即停止 Everything").OnClick(a.stopEverything)
			return
		}
		// A primary button that cannot be pressed reads as a washed-out accent,
		// so the waiting state uses the neutral face the rest of the settings use.
		variant := components.ButtonPrimary
		if !ready || !a.preferences.Everything.Enabled {
			variant = components.ButtonSecondary
		}
		button := components.Button(c, "启动", variant).Label("以管理员权限启动 Everything").OnClick(a.startEverything)
		if !ready || !a.preferences.Everything.Enabled {
			button.Disabled(true).Opacity(0.45)
		}
	})
}

// fileComponentText is the state line of one download.
func (a *application) fileComponentText(index int) string {
	snap := a.fileSnapshot()
	state := snap.Everything
	if index == 1 {
		state = snap.ES
	}
	component := everything.Components[index]
	size := ""
	if state.State == everything.StateInstalled {
		size = " · " + formatBytes(componentSize(snap.Dir, component.Entries))
	}
	switch state.State {
	case everything.StateDownloading:
		return downloadProgressText(state.Downloaded, state.Total)
	case everything.StateFailed:
		return state.Problem + "，可重试"
	case everything.StateInstalled:
		return "已安装 " + state.Version + size
	case everything.StateExternal:
		return "使用外部位置 · " + state.Version
	}
	return fmt.Sprintf("未下载 · %s", component.Version)
}

// componentSize is how much one component occupies in the WinBox directory.
func componentSize(dir string, names []string) int64 {
	var total int64
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
			total += info.Size()
		}
	}
	return total
}

func downloadProgressText(downloaded, total int64) string {
	if total <= 0 {
		return "下载中 · " + formatBytes(downloaded)
	}
	percent := downloaded * 100 / total
	return fmt.Sprintf("下载中 %d%% · %s / %s", percent, formatBytes(downloaded), formatBytes(total))
}

func (a *application) fileComponentControls(c *ui.Context, index int) {
	snap := a.fileSnapshot()
	state := snap.Everything
	if index == 1 {
		state = snap.ES
	}
	component := everything.Components[index]
	ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
		switch state.State {
		case everything.StateDownloading:
			components.Progress(c, float64(state.Downloaded)/float64(max(state.Total, 1))).Width(120)
			components.Button(c, "取消", components.ButtonSecondary).Label("取消下载").OnClick(func() {
				if a.fileSearch != nil {
					a.fileSearch.Cancel()
				}
			})
		case everything.StateFailed:
			components.Button(c, "重试", components.ButtonPrimary).Label("重新下载 " + component.Name).OnClick(func() { a.downloadComponent(index) })
		case everything.StateInstalled, everything.StateExternal:
			components.Button(c, "移除", components.ButtonGhost).Label("移除 " + component.Name).OnClick(func() { a.removeComponent(index) })
		default:
			components.Button(c, "下载", components.ButtonPrimary).Label("下载 " + component.Name).OnClick(func() { a.downloadComponent(index) })
		}
	})
}

func (a *application) fileVersionText() string {
	snap := a.fileSnapshot()
	if snap.Everything.Version == everything.Components[0].Version && snap.ES.Version == everything.Components[1].Version {
		return "已是最新 · " + everything.Components[0].Version + " / " + everything.Components[1].Version
	}
	return "内置版本 " + everything.Components[0].Version + " / " + everything.Components[1].Version
}

func (a *application) fileLocationText() string {
	if a.preferences.Everything.External != "" {
		return a.preferences.Everything.External
	}
	snap := a.fileSnapshot()
	if snap.Dir == "" {
		return "WinBox 自己的目录"
	}
	// The managed program is always everything.exe beside its database, so the
	// directory reads better than a long path that wraps mid-name.
	return snap.Dir
}

func (a *application) fileLocationControls(c *ui.Context) {
	ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
		components.Button(c, "选择…", components.ButtonSecondary).Label("选择本地已有的 Everything.exe").OnClick(a.chooseExternalEverything)
		if a.preferences.Everything.External != "" {
			components.Button(c, "恢复内置", components.ButtonGhost).OnClick(a.restoreBundledEverything)
		}
	})
}

func (a *application) fileLimitSelect(c *ui.Context) {
	limit := a.preferences.Everything.Limit
	sel := components.Select(c, &limit)
	sel.Trigger.Label("文件结果条数").Children(func() {
		components.Text(c, fmt.Sprintf("%d 条", limit)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, choice := range config.FileLimitChoices {
			item := sel.Item(choice)
			item.Children(func() {
				components.Text(c, fmt.Sprintf("%d 条", choice)).SingleLine()
			})
		}
	})
	if sel.Trigger.Changed() && limit != a.preferences.Everything.Limit {
		a.updateFileOptions(func(o *config.EverythingOptions) { o.Limit = limit })
	}
}

// updateFileOptions saves one change and keeps the launcher and settings in
// step with it.
func (a *application) updateFileOptions(change func(*config.EverythingOptions)) {
	next := a.preferences
	change(&next.Everything)
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
		return
	}
	a.preferences = next
	a.launcher.preferences = &a.preferences
	a.toastMessage, a.toastKind = "设置已保存", "success"
	if a.settings != nil {
		a.settings.Invalidate()
	}
	if a.launcher.window != nil {
		a.launcher.window.Invalidate()
	}
	a.refreshFileSearchStatus()
}

func (a *application) downloadComponent(index int) {
	if a.fileSearch == nil {
		return
	}
	component := everything.Components[index]
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		err := a.fileSearch.Install(ctx, index, func() {
			mygo.RunOnMain(func() {
				if a.settings != nil {
					a.settings.Invalidate()
				}
			})
		})
		mygo.RunOnMain(func() {
			switch {
			case err == nil:
				a.toastMessage, a.toastKind = component.Name+" "+component.Version+" 已安装", "success"
			case errors.Is(err, context.Canceled):
				a.toastMessage, a.toastKind = "已取消下载", "warning"
			default:
				a.toastMessage, a.toastKind = "下载失败："+err.Error(), "danger"
			}
			if a.settings != nil {
				a.settings.Invalidate()
			}
			a.refreshFileSearchStatus()
		})
	}()
}

func (a *application) removeComponent(index int) {
	if a.fileSearch == nil {
		return
	}
	component := everything.Components[index]
	go func() {
		if index == 0 && everything.HostActive(a.fileSearch.Dir()) {
			_ = everything.StopHost(a.fileSearch.Dir())
			waitForHostExit(a.fileSearch.Dir(), 2*time.Second)
		}
		err := a.fileSearch.Remove(index)
		mygo.RunOnMain(func() {
			if err != nil {
				a.toastMessage, a.toastKind = "无法移除 "+component.Name+"："+err.Error(), "danger"
			} else {
				a.toastMessage, a.toastKind = component.Name+" 已移除", "success"
			}
			if a.settings != nil {
				a.settings.Invalidate()
			}
		})
	}()
}

func waitForHostExit(dir string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) && everything.HostActive(dir) {
		time.Sleep(50 * time.Millisecond)
	}
}

func (a *application) startEverything() {
	if a.fileSearch == nil {
		return
	}
	// The shell call stays up while Windows shows its consent prompt, so it
	// must not run on the thread that draws the page.
	program := a.fileSearch.ProgramPath()
	dir := a.fileSearch.Dir()
	go func() {
		err := everything.StartHost(dir, program)
		mygo.RunOnMain(func() {
			switch {
			case errors.Is(err, winapi.ErrElevationCancelled):
				a.toastMessage, a.toastKind = "已取消管理员授权，Everything 未启动", "warning"
			case err != nil:
				a.toastMessage, a.toastKind = "无法启动 Everything："+err.Error(), "danger"
			default:
				a.toastMessage, a.toastKind = "正在启动 Everything…", "success"
			}
			if a.settings != nil {
				a.settings.Invalidate()
			}
			time.AfterFunc(time.Second, func() {
				mygo.RunOnMain(func() { a.refreshFileSearchStatus() })
			})
		})
	}()
}

func (a *application) stopEverything() {
	if a.fileSearch == nil {
		return
	}
	err := everything.StopHost(a.fileSearch.Dir())
	if err != nil {
		a.toastMessage, a.toastKind = "无法停止 Everything："+err.Error(), "danger"
	} else {
		a.toastMessage, a.toastKind = "正在停止 Everything…", "success"
	}
	if a.settings != nil {
		a.settings.Invalidate()
	}
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() { a.refreshFileSearchStatus() })
	})
}

func (a *application) chooseExternalEverything() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.settings,
			Title:  "选择 Everything.exe",
			Filters: []mygo.FileFilter{{
				Name:       "Everything",
				Extensions: []string{"exe"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		mygo.RunOnMain(func() { a.applyExternalEverything(paths[0]) })
	}()
}

func (a *application) applyExternalEverything(path string) {
	if a.fileSearch == nil {
		return
	}
	if err := a.fileSearch.SetExternal(path); err != nil {
		a.toastMessage, a.toastKind = err.Error(), "danger"
		if a.settings != nil {
			a.settings.Invalidate()
		}
		return
	}
	if everything.HostActive(a.fileSearch.Dir()) {
		_ = everything.StopHost(a.fileSearch.Dir())
		waitForHostExit(a.fileSearch.Dir(), 2*time.Second)
	}
	a.updateFileOptions(func(o *config.EverythingOptions) { o.External = path })
}

func (a *application) restoreBundledEverything() {
	if a.fileSearch == nil {
		return
	}
	a.fileSearch.ClearExternal()
	if everything.HostActive(a.fileSearch.Dir()) {
		_ = everything.StopHost(a.fileSearch.Dir())
		waitForHostExit(a.fileSearch.Dir(), 2*time.Second)
	}
	a.updateFileOptions(func(o *config.EverythingOptions) { o.External = "" })
}

func (a *application) checkFileSearchUpdates() {
	snap := a.fileSnapshot()
	latestEverything := everything.Components[0].Version
	latestES := everything.Components[1].Version
	if snap.Everything.Version == latestEverything && snap.ES.Version == latestES {
		a.toastMessage, a.toastKind = "文件搜索组件已是最新版本", "success"
	} else {
		a.toastMessage, a.toastKind = fmt.Sprintf("内置新版本 %s / %s，可在下载分组重新下载", latestEverything, latestES), "success"
	}
	if a.settings != nil {
		a.settings.Invalidate()
	}
}

// refreshFileSearchStatus asks the running instance for its version and index
// size. It is called when the page opens and after each action, never while
// the page is drawing.
func (a *application) refreshFileSearchStatus() {
	if a.fileSearch == nil || a.fileState.busy {
		return
	}
	snap := a.fileSearch.Snapshot()
	if !a.preferences.Everything.Enabled || snap.ES.State != everything.StateInstalled ||
		(snap.Everything.State != everything.StateInstalled && snap.Everything.State != everything.StateExternal) {
		a.fileState = fileSearchState{checked: time.Now()}
		a.scheduleFileStatusRefresh()
		return
	}
	a.fileState.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		version, err := a.fileSearch.Version(ctx)
		count := 0
		if err == nil {
			count, _ = a.fileSearch.Count(ctx)
		}
		mygo.RunOnMain(func() {
			a.fileState = fileSearchState{checked: time.Now(), running: err == nil, version: version, count: count}
			if a.settings != nil {
				a.settings.Invalidate()
			}
			a.scheduleFileStatusRefresh()
		})
	}()
}

// scheduleFileStatusRefresh keeps the state line live while the page shows it,
// so starting or stopping Everything updates without reopening settings.
func (a *application) scheduleFileStatusRefresh() {
	if a.settings == nil || a.settingsState.Category != categoryFiles || strings.TrimSpace(a.settingsState.Query) != "" {
		return
	}
	generation := a.settingsState.Category
	time.AfterFunc(3*time.Second, func() {
		mygo.RunOnMain(func() {
			if a.settings == nil || a.settingsState.Category != generation {
				return
			}
			a.fileState.busy = false
			a.refreshFileSearchStatus()
		})
	})
}
