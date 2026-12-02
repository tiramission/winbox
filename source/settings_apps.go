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
	note    string
	// filter is the selected scope: 全部, 系统 or 用户.
	filter appFilter
	// query is the case-insensitive name/publisher filter typed locally.
	query string
}

type appFilter int

const (
	appFilterAll appFilter = iota
	appFilterMachine
	appFilterUser
)

func (f appFilter) label() string {
	switch f {
	case appFilterMachine:
		return "系统"
	case appFilterUser:
		return "用户"
	default:
		return "全部"
	}
}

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

func (a *application) scopeCounts() (machine, user int) {
	for _, app := range a.appListState.apps {
		if app.Scope == winapi.ScopeMachine {
			machine++
		} else {
			user++
		}
	}
	return machine, user
}

// appListSettingsGroups is the "应用列表" page: a read-only view of the
// Windows uninstall registry with scope filters.
func (a *application) appListSettingsGroups(c *ui.Context) []components.SettingsGroup {
	return []components.SettingsGroup{
		{ID: "app-list", Title: "已安装应用", Items: []components.SettingsItem{
			{ID: "app-list", Title: "应用列表", Description: "Windows 卸载注册表中的程序（HKLM/HKCU …\\Uninstall），只读；按系统/用户安装来源过滤", Keywords: []string{"应用", "列表", "程序", "卸载", "安装", "uninstall", "注册表", "系统", "用户"},
				Content: func(c *ui.Context) { a.appListView(c) }},
		}},
	}
}

func (a *application) appListView(c *ui.Context) {
	t := c.Theme()
	a.ensureApps()

	ui.Column(c).FillWidth().Gap(design.SpaceS).Children(func() {
		// Scope filter and search share the header row.
		head := ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceS)
		head.Children(func() {
			filter := a.appListState.filter
			sel := components.Select(c, &filter)
			sel.Trigger.Label("安装来源").Children(func() {
				components.Text(c, filter.label()).SingleLine()
			})
			sel.Popup(func(panel ui.Element) {
				for _, choice := range []appFilter{appFilterAll, appFilterMachine, appFilterUser} {
					item := sel.Item(choice)
					item.Children(func() {
						components.Text(c, choice.label()).SingleLine()
					})
				}
			})
			if sel.Trigger.Changed() && filter != a.appListState.filter {
				a.appListState.filter = filter
				if a.settings != nil {
					a.settings.Invalidate()
				}
			}
			components.TextBox(c, &a.appListState.query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
				Label("搜索应用").Grow(1).MinWidth(0).Placeholder("按名称或发布者过滤")
			components.Button(c, "刷新", components.ButtonGhost).Label("重新读取应用列表").OnClick(a.loadApps)
		})

		if a.appListState.loading {
			components.Text(c, "正在读取应用列表…").FontSize(design.FontHint).TextColor(t.TextMuted)
		} else if !a.appListState.loaded {
			components.Text(c, "尚未读取应用列表").FontSize(design.FontHint).TextColor(t.TextMuted)
		} else if a.appListState.note != "" {
			components.Text(c, a.appListState.note).FontSize(design.FontHint).TextColor(t.TextMuted)
		}

		apps := a.filteredApps()
		machine, user := a.scopeCounts()
		summary := "尚未读取"
		if a.appListState.loaded && !a.appListState.loading {
			switch a.appListState.filter {
			case appFilterMachine:
				summary = fmt.Sprintf("系统安装 %d 项", machine)
			case appFilterUser:
				summary = fmt.Sprintf("用户安装 %d 项", user)
			default:
				summary = fmt.Sprintf("共 %d 项：系统 %d，用户 %d", machine+user, machine, user)
			}
			if a.appListState.query != "" {
				summary += fmt.Sprintf("，匹配 %d 项", len(apps))
			}
		}
		components.Text(c, summary).FontSize(design.FontHint).TextColor(t.TextMuted)

		if len(apps) == 0 && a.appListState.loaded && !a.appListState.loading {
			components.Text(c, "没有匹配的应用").FontSize(design.FontHint).TextColor(t.TextMuted)
		}
		list := ui.Column(c).FillWidth().Gap(1).Shrink(1).MinHeight(0)
		list.Children(func() {
			for _, app := range apps {
				a.appRow(c, app)
			}
		})
	})
}

// appRow draws one uninstall entry with its real icon when available.
func (a *application) appRow(c *ui.Context, app winapi.InstalledApp) {
	t := c.Theme()
	scope := "用户"
	scopeColor := t.Accent
	if app.Scope == winapi.ScopeMachine {
		scope = "系统"
		scopeColor = t.TextMuted
	}

	row := ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceS)
	row.Padding(design.SpaceXS, 0)
	row.Children(func() {
		if icon := a.appIcon(app); icon != nil {
			components.Image(c, icon).Size(18, 18).Shrink(0)
		} else {
			components.Icon(c, lucide.Package).Size(16, 16).Shrink(0).TextColor(t.TextMuted)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			name := app.Name
			if app.SystemComponent {
				name += "（系统组件）"
			}
			components.Text(c, name).FontSize(design.FontHint).SingleLine().Ellipsis("…").TextColor(t.Text)
			detail := strings.TrimSpace(app.Publisher)
			if app.Version != "" {
				if detail != "" {
					detail = app.Version + " · " + detail
				} else {
					detail = app.Version
				}
			}
			if size := winapi.AppSizeText(app.EstimateKB); size != "" {
				if detail != "" {
					detail += " · " + size
				} else {
					detail = size
				}
			}
			if detail != "" {
				components.Text(c, detail).FontSize(design.FontKeycap).SingleLine().Ellipsis("…").TextColor(t.TextMuted)
			}
		})
		components.Text(c, scope).FontSize(design.FontKeycap).TextColor(scopeColor).Shrink(0)
	})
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
