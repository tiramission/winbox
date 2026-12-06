package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// appListState caches the uninstall-registry snapshot shown on the app list
// page. The registry is read on demand — opening the page, the refresh
// button — never while drawing.
type appListState struct {
	loaded  bool
	loading bool
	apps    []winapi.InstalledApp
	// filter is the selected scope: 全部, 系统 or 用户.
	filter int
	// query is the case-insensitive name/publisher filter typed locally.
	query string
}

const (
	appFilterAll = iota
	appFilterMachine
	appFilterUser
)

func (a *application) loadApps() {
	if a.appListState.loading {
		return
	}
	a.appListState.loading = true
	if a.settings != nil {
		a.settings.Invalidate()
	}
	go func() {
		apps, _ := winapi.InstalledApps()
		mygo.RunOnMain(func() {
			a.appListState.loading = false
			a.appListState.loaded = true
			a.appListState.apps = apps
			if a.settings != nil {
				a.settings.Invalidate()
			}
		})
	}()
}

func (a *application) ensureApps() {
	if !a.appListState.loaded && !a.appListState.loading {
		a.loadApps()
	}
}

// filteredApps applies the scope filter and the local search text.
func (a *application) filteredApps() []winapi.InstalledApp {
	apps := a.appListState.apps
	query := strings.ToLower(strings.TrimSpace(a.appListState.query))
	var out []winapi.InstalledApp
	for _, app := range apps {
		switch a.appListState.filter {
		case appFilterMachine:
			if app.Scope != winapi.ScopeMachine {
				continue
			}
		case appFilterUser:
			if app.Scope != winapi.ScopeUser {
				continue
			}
		}
		if query != "" &&
			!strings.Contains(strings.ToLower(app.Name), query) &&
			!strings.Contains(strings.ToLower(app.Publisher), query) {
			continue
		}
		out = append(out, app)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (a *application) appListSettingsGroups() []components.SettingsGroup {
	return []components.SettingsGroup{{ID: "app-list", Items: []components.SettingsItem{{
		ID: "app-list", Title: "已安装应用", Description: "按名称、发布者或安装来源查看应用。",
		Keywords: []string{"应用", "列表", "程序", "卸载", "安装", "uninstall", "注册表", "系统", "用户"},
		Build: func(c *ui.Context) {
			components.Button(c, "打开", components.ButtonSecondary).Label("打开应用列表").OnClick(func() { a.openCategory(categoryApps) })
		},
	}}}}
}

func (a *application) appListView(c *ui.Context) {
	a.ensureApps()
	state := &a.appListState
	apps := a.filteredApps()
	settingsRecords(c, categoryApps, func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
			components.TextBox(c, &state.query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
				Label("搜索应用").Grow(1).MinWidth(0).Placeholder("搜索名称或发布者")
			components.Tabs(c, &state.filter, components.TabsSegmented, "全部", "系统", "用户").List.Label("安装来源").AlignSelf(ui.Center).Shrink(0)
			components.IconButton(c, lucide.RefreshCw(), "刷新应用列表", components.IconButtonPlain).Shrink(0).
				Disabled(state.loading).OnClick(a.loadApps)
		})
		summary := fmt.Sprintf("%d 个应用", len(apps))
		if state.loading {
			summary = "正在读取应用…"
		}
		components.Text(c, summary).FontSize(design.FontHint).TextColor(c.Theme().TextMuted)
	}, func() {
		if len(apps) == 0 {
			if state.loading {
				return
			}
			if state.filter == appFilterAll && strings.TrimSpace(state.query) == "" {
				design.StateBlock(c, lucide.Package, "没有已安装的应用", "")
			} else {
				design.StateBlock(c, lucide.SearchX, "没有匹配的应用", "试试其他关键词或安装来源")
			}
			return
		}
		settingsRowsCard(c).Children(func() {
			for i, app := range apps {
				if i > 0 {
					settingsRowDivider(c)
				}
				ui.Box(c).Key(app.Key).FillWidth().MinWidth(0).Children(func() { a.appRow(c, app) })
			}
		})
	})
}

func (a *application) appRow(c *ui.Context, app winapi.InstalledApp) {
	scope, installScope, statusColor := "用户", "当前用户", c.Theme().Accent
	if app.Scope == winapi.ScopeMachine {
		scope, installScope, statusColor = "系统", "整台电脑", c.Theme().TextMuted
	}
	name := app.Name
	if app.SystemComponent {
		name += "（系统组件）"
	}
	var details []string
	lines := []string{"安装范围：" + installScope}
	for _, field := range []struct{ label, value string }{
		{"版本", app.Version},
		{"发布者", app.Publisher},
		{"估算大小", winapi.AppSizeText(app.EstimateKB)},
	} {
		if value := strings.TrimSpace(field.value); value != "" {
			lines = append(lines, field.label+"："+value)
			details = append(details, value)
		}
	}
	if location := strings.TrimSpace(app.InstallLocation); location != "" {
		lines = append(lines, "安装位置："+location)
	}
	if app.RegistryPath != "" {
		lines = append(lines, "注册表路径："+app.RegistryPath)
	}
	settingsRecordRow(c, name, strings.Join(details, " · "), scope, strings.Join(lines, "\n"), a.appIcon(app), lucide.Package, statusColor, false, false, nil)
}

// appIcon returns a cached bitmap for an entry's icon reference. Relative
// references resolve against the install location.
func (a *application) appIcon(app winapi.InstalledApp) *ui.Bitmap {
	reference := app.DisplayIcon
	if reference == "" {
		return nil
	}
	if !filepath.IsAbs(reference) && app.InstallLocation != "" {
		reference = filepath.Join(app.InstallLocation, reference)
	}
	if a.appIcons == nil {
		a.appIcons = map[string]*ui.Bitmap{}
	}
	if bitmap, ok := a.appIcons[reference]; ok {
		return bitmap
	}
	var bitmap *ui.Bitmap
	if pixels := winapi.ShellIcon(reference); pixels != nil {
		bitmap = ui.NewBitmap(pixels)
	}
	a.appIcons[reference] = bitmap
	return bitmap
}
