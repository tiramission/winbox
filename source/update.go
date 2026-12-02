package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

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
				a.updateWindow.Invalidate()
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
					a.updateWindow.Invalidate()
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
				a.updateWindow.Invalidate()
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
		a.updateWindow = mygo.NewWindow(mygo.WindowOptions{
			Title: "WinBox 更新",
			Width: updateWindowWidth, Height: updateWindowHeight,
			MinWidth: updateWindowWidth, MinHeight: updateWindowHeight,
			MaxWidth: updateWindowWidth, MaxHeight: updateWindowHeight,
			Frameless: true, SkipTaskbar: true, Hidden: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
			Content: ui.View(a.updateView),
		})
		a.updateWindow.OnClosed(func() { a.updateWindow = nil })
		winapi.RoundWindow(a.updateWindow.NativeHandle())
		winapi.TrimCaption(a.updateWindow.NativeHandle())
		design.FadeIn(a.updateWindow)
	}
	a.updateWindow.Show()
	a.updateWindow.Focus()
	a.updateWindow.Invalidate()
}

func (a *application) updateView(c *ui.Context) {
	design.ApplyVibrant(c)
	c.OnShortcut(0, ui.KeyEscape, a.closeUpdateWindow)
	root := ui.Column(c).Fill().Padding(design.SpaceL).Gap(design.SpaceM)
	root.Children(func() {
		a.updateHeader(c)
		ui.Column(c).FillWidth().Grow(1).Shrink(1).MinHeight(0).Children(func() {
			switch a.update.phase {
			case updateChecking:
				a.updateCheckingState(c)
			case updateLatest:
				a.updateState(c, lucide.Check, "已是最新版本", "当前版本 "+appVersion+checkedSuffix(a.update.checkedAt))
			case updateFailed:
				a.updateState(c, lucide.TriangleAlert, "检查更新失败", a.update.problem)
			case updateAvailable:
				a.updateDetails(c)
			case updateDownloading:
				a.updateProgress(c)
			case updateReady:
				a.updateReadyView(c)
			default:
				a.updateState(c, lucide.RefreshCw, "准备检查更新", "当前版本 "+appVersion)
			}
		})
		ui.Row(c).FillWidth().Shrink(0).Gap(design.SpaceS).Children(func() {
			ui.Spacer(c)
			switch a.update.phase {
			case updateAvailable:
				components.Button(c, "跳过此版本", components.ButtonGhost).OnClick(a.skipUpdate)
				components.Button(c, "稍后", components.ButtonSecondary).OnClick(a.closeUpdateWindow)
				components.Button(c, "立即更新", components.ButtonPrimary).OnClick(a.installUpdate)
			case updateDownloading:
				components.Button(c, "取消", components.ButtonSecondary).OnClick(func() {
					if a.updateCancel != nil {
						a.updateCancel()
					}
				})
			case updateReady:
				components.Button(c, "稍后", components.ButtonSecondary).OnClick(a.closeUpdateWindow)
				components.Button(c, "立即重启", components.ButtonPrimary).OnClick(func() { mygo.App.Relaunch() })
			case updateFailed:
				components.Button(c, "关闭", components.ButtonSecondary).OnClick(a.closeUpdateWindow)
				components.Button(c, "重试", components.ButtonPrimary).OnClick(func() { a.checkUpdates(true) })
			default:
				components.Button(c, "关闭", components.ButtonSecondary).OnClick(a.closeUpdateWindow)
			}
		})
	})
}

// updateCheckingState renders the checking phase with an indeterminate ring,
// so the wait visibly spins instead of sitting on a static icon.
func (a *application) updateCheckingState(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().FillHeight().Center().Gap(design.SpaceS).Children(func() {
		components.ProgressRing(c, -1)
		components.Text(c, "正在检查更新…").FontSize(design.FontBody).TextColor(t.Text)
		components.Text(c, "当前版本 "+appVersion).FontSize(design.FontHint).TextColor(t.TextMuted)
	})
}

// updateState centers the short status states in the same content area used by
// release notes and download progress. Long error details wrap within the
// dialog instead of forcing the window to grow.
func (a *application) updateState(c *ui.Context, icon func() *ui.SVG, title, hint string) {
	t := c.Theme()
	ui.Column(c).FillWidth().FillHeight().Center().Gap(design.SpaceS).Children(func() {
		components.Icon(c, icon).Size(22, 22).TextColor(t.TextMuted)
		components.Text(c, title).FontSize(design.FontBody).TextColor(t.Text)
		components.Text(c, hint).FontSize(design.FontHint).TextColor(t.TextMuted).Wrap()
	})
}

// updateHeader draws the product icon, the title and the version badge, so the
// window reads as part of WinBox rather than a bare dialog.
func (a *application) updateHeader(c *ui.Context) {
	header := ui.Row(c).FillWidth().Gap(design.SpaceS).AlignItems(ui.Center).Padding(0, 4, 0, 4)
	header.Children(func() {
		if icon := appIconBitmap(); icon != nil {
			components.Image(c, icon).Size(24, 24).Radius(6)
		}
		components.Text(c, "WinBox 更新").FontSize(design.FontCard).Bold()
		if v := a.update.version; v != "" && a.update.phase != updateLatest && a.update.phase != updateFailed {
			components.Badge(c, "v"+v, components.BadgeOptions{Tone: components.BadgeAccent})
		}
		ui.Spacer(c)
		components.IconButton(c, lucide.X(), "关闭", components.IconButtonCompact).OnClick(a.closeUpdateWindow)
	})
	header.DragWindow()
}

func (a *application) updateDetails(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().FillHeight().Gap(design.SpaceS).Children(func() {
		ui.Row(c).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
			components.Text(c, "新版本 v"+a.update.version).FontSize(design.FontBody).Bold()
			components.Text(c, "当前 "+appVersion).FontSize(design.FontHint).TextColor(t.TextMuted)
		})
		components.Text(c, "发行说明").FontSize(design.FontHint).TextColor(t.TextMuted)
		components.ScrollView(c, components.ScrollViewOptions{}).Grow(1).Shrink(1).MinHeight(0).Children(func() {
			markdown.View(c, a.update.notes, nil)
		})
	})
}

func (a *application) updateProgress(c *ui.Context) {
	t := c.Theme()
	value := 0.0
	if a.update.size > 0 {
		value = float64(a.update.downloaded) / float64(a.update.size)
	}
	ui.Column(c).FillWidth().FillHeight().Center().Gap(design.SpaceS).Children(func() {
		components.Icon(c, lucide.Download()).Size(22, 22).TextColor(t.TextMuted)
		components.Text(c, "正在下载 v"+a.update.version).FontSize(design.FontBody).TextColor(t.Text)
		components.Text(c, formatBytes(a.update.downloaded)+" / "+formatBytes(a.update.size)).FontSize(design.FontHint).TextColor(t.TextMuted)
		components.Progress(c, value).FillWidth()
		components.Text(c, "下载完成后可以立即重启升级").FontSize(design.FontHint).TextColor(t.TextMuted)
	})
}

func (a *application) updateReadyView(c *ui.Context) {
	ui.Column(c).FillWidth().FillHeight().Center().Gap(design.SpaceS).Children(func() {
		components.Icon(c, lucide.Check()).Size(22, 22).TextColor(c.Theme().TextMuted)
		components.Text(c, "更新已下载").FontSize(design.FontBody).TextColor(c.Theme().Text)
		components.Text(c, "重启 WinBox 后完成升级").FontSize(design.FontHint).TextColor(c.Theme().TextMuted)
		components.Text(c, "新版本 v"+a.update.version).FontSize(design.FontHint).TextColor(c.Theme().TextMuted)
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
