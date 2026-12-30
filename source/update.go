package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/tiramission/winbox/source/internal/icons"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateLatest
	updateAvailable
	updateDownloading
	updateReady
	updateFailed
)

type updateState struct {
	phase            updatePhase
	version, notes   string
	downloaded, size int64
	problem          string
	checkedAt        time.Time
}

// shouldAutoCheck reports whether a background check is due.
func shouldAutoCheck(p config.Preferences, now time.Time) bool {
	if !p.AutoUpdate {
		return false
	}
	if p.LastCheck == 0 {
		return true
	}
	return now.Sub(time.Unix(p.LastCheck, 0)) >= 24*time.Hour
}

func (a *application) checkUpdates(manual bool) {
	if a.update.phase == updateChecking || a.update.phase == updateDownloading {
		if manual {
			a.showUpdateWindow()
		}
		return
	}
	a.update = updateState{phase: updateChecking}
	a.syncTray()
	if manual {
		a.showUpdateWindow()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		found, err := mygo.Updater.Check(ctx)
		mygo.RunOnMain(func() {
			a.update.checkedAt = time.Now()
			a.pending = found
			switch {
			case err != nil:
				a.update.phase = updateFailed
				a.update.problem = friendlyUpdateError(err)
			case found == nil:
				a.update.phase = updateLatest
			default:
				a.update.phase = updateAvailable
				a.update.version = found.Version
				a.update.notes = found.Notes
			}
			next := a.preferences
			next.LastCheck = a.update.checkedAt.Unix()
			if saveErr := config.Save(a.path, next); saveErr == nil {
				a.preferences = next
			}
			if manual || (a.update.phase == updateAvailable && found != nil && found.Version != a.preferences.SkippedVersion) {
				a.showUpdateWindow()
			}
			a.syncTray()
			if a.updateWindow != nil {
				a.updateRevision.Update(func(n uint64) uint64 { return n + 1 })
			}
		})
	}()
}

func friendlyUpdateError(err error) string {
	if errors.Is(err, mygo.ErrUpdatesDisabled) {
		return "当前版本无法自动更新：开发构建或未通过安装包安装。"
	}
	return "检查更新失败：" + err.Error()
}

func (a *application) installUpdate() {
	if a.pending == nil || a.update.phase == updateDownloading {
		return
	}
	a.update.phase = updateDownloading
	a.update.downloaded, a.update.size = 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	up := a.pending
	a.syncTray()
	go func() {
		err := up.Install(ctx, func(downloaded, total int64) {
			mygo.RunOnMain(func() {
				a.update.downloaded, a.update.size = downloaded, total
				if a.updateWindow != nil {
					a.updateRevision.Update(func(n uint64) uint64 { return n + 1 })
				}
			})
		})
		mygo.RunOnMain(func() {
			switch {
			case err != nil && errors.Is(err, context.Canceled):
				a.update.phase = updateAvailable
			case err != nil:
				a.update.phase = updateFailed
				a.update.problem = "下载或安装失败：" + err.Error()
			default:
				a.update.phase = updateReady
			}
			a.syncTray()
			if a.updateWindow != nil {
				a.updateRevision.Update(func(n uint64) uint64 { return n + 1 })
			}
		})
	}()
}

func (a *application) skipUpdate() {
	if a.pending == nil {
		return
	}
	next := a.preferences
	next.SkippedVersion = a.pending.Version
	if err := config.Save(a.path, next); err == nil {
		a.preferences = next
	}
	a.closeUpdateWindow()
}

func (a *application) closeUpdateWindow() {
	if a.updateWindow != nil {
		a.updateWindow.Close()
	}
}

func (a *application) showUpdateWindow() {
	if a.updateWindow == nil {
		a.updateWindow = design.NewWindow(mygo.WindowOptions{
			Title: "WinBox 更新",
			Width: updateWindowWidth, Height: updateWindowHeight,
			MinWidth: updateWindowWidth, MinHeight: updateWindowHeight,
			MaxWidth: updateWindowWidth, MaxHeight: updateWindowHeight,
			Frameless: true, SkipTaskbar: true, Hidden: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
			Content: design.View(a.updateView),
		})
		a.updateWindow.OnClosed(func() { a.updateWindow = nil })
		winapi.RoundWindow(a.updateWindow.NativeHandle())
		winapi.TrimCaption(a.updateWindow.NativeHandle())
		design.FadeIn(a.updateWindow)
	}
	a.updateWindow.Show()
	a.updateWindow.Focus()
	a.updateRevision.Update(func(n uint64) uint64 { return n + 1 })
}

func (a *application) updateView() {
	ui.Shortcut(0, ui.KeyEscape, a.closeUpdateWindow)
	ui.DynamicOn(a.updateRevision.Get, func(_ uint64) {
		root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(design.SpaceL), s.Gap(design.SpaceM), design.WindowBackground(), s.Overflow(s.Clip), s.Radius(design.RadiusWindow))
		root.Children(func() {
			design.Ambient()
			a.updateHeader()
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
				switch a.update.phase {
				case updateChecking:
					a.updateCheckingState()
				case updateLatest:
					a.updateState(icons.Check, "已是最新版本", "当前版本 "+appVersion+checkedSuffix(a.update.checkedAt))
				case updateFailed:
					a.updateState(icons.TriangleAlert, "检查更新失败", a.update.problem)
				case updateAvailable:
					a.updateDetails()
				case updateDownloading:
					a.updateProgress()
				case updateReady:
					a.updateReadyView()
				default:
					a.updateState(icons.RefreshCw, "准备检查更新", "当前版本 "+appVersion)
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(design.SpaceS)).Children(func() {
				ui.Spacer()
				switch a.update.phase {
				case updateAvailable:
					design.Button("跳过此版本", design.ButtonGhost).OnClick(a.skipUpdate)
					design.Button("稍后", design.ButtonSecondary).OnClick(a.closeUpdateWindow)
					design.Button("立即更新", design.ButtonPrimary).OnClick(a.installUpdate)
				case updateDownloading:
					design.Button("取消", design.ButtonSecondary).OnClick(func() {
						if a.updateCancel != nil {
							a.updateCancel()
						}
					})
				case updateReady:
					design.Button("稍后", design.ButtonSecondary).OnClick(a.closeUpdateWindow)
					design.Button("立即重启", design.ButtonPrimary).OnClick(func() { mygo.App.Relaunch() })
				case updateFailed:
					design.Button("关闭", design.ButtonSecondary).OnClick(a.closeUpdateWindow)
					design.Button("重试", design.ButtonPrimary).OnClick(func() { a.checkUpdates(true) })
				default:
					design.Button("关闭", design.ButtonSecondary).OnClick(a.closeUpdateWindow)
				}
			})
		})
	})
}

// updateCheckingState renders the checking phase with an indeterminate ring,
// so the wait visibly spins instead of sitting on a static icon.
func (a *application) updateCheckingState() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
		tile := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center))
		tile.Material(design.ChipGlass())
		tile.Children(func() { ui.Spinner() })
		ui.Text("正在检查更新…").Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text))
		ui.Text("当前版本 "+appVersion).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

// updateState centers the short status states in the same content area used by
// release notes and download progress. Long error details wrap within the
// dialog instead of forcing the window to grow.
func (a *application) updateState(icon func() *ui.SVG, title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
		tile := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center))
		tile.Material(design.ChipGlass())
		tile.Children(func() {
			ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(title).Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text))
		ui.Text(hint).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
	})
}

// updateHeader draws the product icon, the title and the version badge, so the
// window reads as part of WinBox rather than a bare dialog.
func (a *application) updateHeader() {
	header := ui.Row().Style(s.Width(s.Fill), s.Gap(design.SpaceS), s.Align(s.Center), s.Padding(0, 4, 0, 4))
	header.Children(func() {
		design.AppMark(24)
		ui.Text("WinBox 更新").Style(s.FontSize(design.FontCard), s.FontWeight(s.Bold))
		if v := a.update.version; v != "" && a.update.phase != updateLatest && a.update.phase != updateFailed {
			design.Badge("v"+v, s.Palette.Accent)
		}
		ui.Spacer()
		design.IconButton(icons.X(), "关闭", design.IconButtonCompact).OnClick(a.closeUpdateWindow)
	})
	header.DragWindow()
}

func (a *application) updateDetails() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(design.SpaceS)).Children(func() {
		ui.Row().Style(s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
			ui.Text("新版本 v"+a.update.version).Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold))
			ui.Text("当前 "+appVersion).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text("发行说明").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
			notes := ui.Box().Style(s.Width(s.Fill), s.Padding(design.SpaceS, design.SpaceM), s.Radius(design.RadiusControl))
			notes.Material(design.CardGlass())
			notes.Children(func() {
				markdown.View(a.update.notes, nil)
			})
		})
	})
}

func (a *application) updateProgress() {
	value := 0.0
	if a.update.size > 0 {
		value = float64(a.update.downloaded) / float64(a.update.size)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
		tile := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center))
		tile.Material(design.ChipGlass())
		tile.Children(func() { ui.Icon(icons.Download()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted)) })
		ui.Text("正在下载 v"+a.update.version).Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text))
		ui.Text(formatBytes(a.update.downloaded)+" / "+formatBytes(a.update.size)).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		design.Progress(value).Style(s.Width(s.Fill))
		ui.Text("下载完成后可以立即重启升级").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *application) updateReadyView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
		tile := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center))
		tile.Material(design.ChipGlass())
		tile.Children(func() { ui.Icon(icons.Check()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted)) })
		ui.Text("更新已下载").Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text))
		ui.Text("重启 WinBox 后完成升级").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		ui.Text("新版本 v"+a.update.version).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit && exp < 3 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func (a *application) updateAutoUpdate(enabled bool) {
	if a.preferences.AutoUpdate == enabled {
		return
	}
	next := a.preferences
	next.AutoUpdate = enabled
	if err := config.Save(a.path, next); err != nil {
		return
	}
	a.preferences = next
}

func checkedSuffix(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return " · 检查于 " + at.Format("15:04")
}

func lastCheckLabel(unix int64) string {
	if unix == 0 {
		return "尚未检查更新"
	}
	return "上次检查：" + time.Unix(unix, 0).Format("2006-01-02 15:04")
}

const (
	updateWindowWidth  = 420
	updateWindowHeight = 360
)

// updateWindowSize returns the shared frame size. Keeping the phase argument
// preserves the existing call sites while every phase uses the same window.
func updateWindowSize(phase updatePhase) (int, int) {
	return updateWindowWidth, updateWindowHeight
}
