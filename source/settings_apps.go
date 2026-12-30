package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"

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
	filter ui.Signal[int]
	// query is the case-insensitive name/publisher filter typed locally.
	query ui.Signal[string]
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
		a.refreshSettingsView()
	}
	go func() {
		apps, _ := winapi.InstalledApps()
		mygo.RunOnMain(func() {
			a.appListState.loading = false
			a.appListState.loaded = true
			a.appListState.apps = apps
			if a.settings != nil {
				a.refreshSettingsView()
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
	query := strings.ToLower(strings.TrimSpace(a.appListState.query.Get()))
	var out []winapi.InstalledApp
	for _, app := range apps {
		switch a.appListState.filter.Get() {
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

func (a *application) appListSettingsGroups() []settingsGroup {
	return []settingsGroup{{ID: "app-list", Items: []settingsItem{{
		ID: "app-list", Title: "已安装应用", Description: "按名称、发布者或安装来源查看应用。",
		Keywords: []string{"应用", "列表", "程序", "卸载", "安装", "uninstall", "注册表", "系统", "用户"},
		Build: func() {
			design.IconButton(icons.ChevronRight(), "打开应用列表", design.IconButtonPlain).OnClick(func() { a.openCategory(categoryApps) })
		},
	}}}}
}

func (a *application) appListView() {
	state := &a.appListState
	apps := ui.NewMemoFunc(func() []winapi.InstalledApp {
		a.settingsRevision.Get()
		return a.filteredApps()
	}, nil)
	settingsRecords(categoryApps, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
			design.Input(ui.TextInput(&state.query).Search().Placeholder("搜索名称或发布者")).Element.Label("搜索应用").Style(s.Grow(1), s.MinWidth(0))
			design.Segmented(&state.filter, "全部", "系统", "用户").Element.Label("安装来源").Style(s.AlignSelf(s.Center), s.NoShrink(true))
			design.IconButton(icons.RefreshCw(), "刷新应用列表", design.IconButtonPlain).Style(s.NoShrink(true)).
				Disabled(func() bool { a.settingsRevision.Get(); return state.loading }).OnClick(a.loadApps)
		})
		ui.Text(func() string {
			count := len(apps.Get())
			if state.loading {
				return "正在读取应用…"
			}
			return fmt.Sprintf("%d 个应用", count)
		}).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Dynamic(func() {
			visible := apps.Get()
			if len(visible) == 0 {
				if state.loading {
					return
				}
				if state.filter.Get() == appFilterAll && strings.TrimSpace(state.query.Get()) == "" {
					design.StateBlock(icons.Package, "没有已安装的应用", "")
				} else {
					design.StateBlock(icons.SearchX, "没有匹配的应用", "试试其他关键词或安装来源")
				}
				return
			}
			settingsRowsCard().Children(func() {
				for i, app := range visible {
					if i > 0 {
						settingsRowDivider()
					}
					ui.Box().Key(app.Key).Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() { a.appRow(app) })
				}
			})
		})
	})
}

func (a *application) appRow(app winapi.InstalledApp) {
	scope, installScope, statusColor := "用户", "当前用户", s.Palette.Accent
	if app.Scope == winapi.ScopeMachine {
		scope, installScope, statusColor = "系统", "整台电脑", s.Palette.TextMuted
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
	settingsRecordRow(name, strings.Join(details, " · "), scope, strings.Join(lines, "\n"), a.appIcon(app), icons.Package, statusColor, false, false, nil)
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
