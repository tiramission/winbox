package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/tiramission/winbox/source/internal/apps"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/winapi"
	"golang.org/x/sys/windows"
)

// commandPhase marks the transition the action row is going through, so the row
// can name the step instead of showing the state it started from.
type commandPhase int

const (
	commandIdle commandPhase = iota
	commandStarting
	commandStopping
)

// commandAlias is a query prefix that surfaces the file search start/stop row.
// The minimum keeps a two-letter query such as "es" from matching rows that
// merely contain those letters.
type commandAlias struct {
	text     string
	min      int
	initials []string
}

var everythingCommandAliases = []commandAlias{
	commandAliasFor("everything", 2),
	commandAliasFor("es", 2),
	commandAliasFor("文件搜索", 3),
}

var winboxCommandAliases = []commandAlias{
	commandAliasFor("winbox", 2),
	commandAliasFor("设置", 1),
}

// commandAliasFor builds an alias with the pinyin initials its Chinese text
// matches, so sz brings up 设置 just as 设 does.
func commandAliasFor(text string, min int, extra ...string) commandAlias {
	_, initials := apps.PinyinKeys(text)
	candidates := make([]string, 0, len(extra)+1)
	if initials != "" {
		candidates = append(candidates, initials)
	}
	candidates = append(candidates, extra...)
	return commandAlias{text: text, min: min, initials: candidates}
}

func matchesAlias(query string, aliases []commandAlias) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	length := len([]rune(q))
	if length == 0 {
		return false
	}
	for _, alias := range aliases {
		if length >= alias.min && strings.HasPrefix(alias.text, q) {
			return true
		}
		// Two letters are enough for initials, which never type a word.
		if length >= 2 {
			for _, initials := range alias.initials {
				if strings.HasPrefix(initials, q) {
					return true
				}
			}
		}
	}
	return false
}

func matchesEverythingCommand(query string) bool {
	return matchesAlias(query, everythingCommandAliases)
}

// everythingCommand is the row that starts or stops the file search instance.
// Its label follows the state, so one row always offers the next step.
// commandOpenSettings is the path of the row that opens WinBox settings, which
// keeps the footer free of a separate button.
const commandOpenSettings = "winbox:settings"

// commandShutdown and commandRestart are the power rows. Each is armed by one
// Enter and runs on the next, so a stray key does not power off the machine.
const (
	commandShutdown = "winbox:shutdown"
	commandRestart  = "winbox:restart"
)

// winboxCommand opens WinBox settings from the result list.
func (l *launcher) winboxCommand() (target, bool) {
	if !matchesAlias(l.query, winboxCommandAliases) {
		return target{}, false
	}
	return target{
		Name:       "打开 WinBox 设置",
		Path:       commandOpenSettings,
		Kind:       kindAction,
		Source:     sourceCommand,
		DetailPath: "搜索源、快捷键、文件搜索等都在设置里",
	}, true
}

// builtinOperationItems lists every builtin operation and the words that
// bring it up, for the settings row's information button.
func builtinOperationItems() []*mygo.MenuItem {
	lines := []struct{ label, keys string }{
		{"打开 WinBox 设置", "输入 winbox 或 设置"},
		{"启动 / 停止 Everything", "输入 everything、es 或 文件搜索"},
		{"关机", "输入 关机 或 shutdown，按两次 Enter 确认"},
		{"重启", "输入 重启 或 restart，按两次 Enter 确认"},
	}
	items := make([]*mygo.MenuItem, 0, len(lines))
	for _, line := range lines {
		items = append(items, &mygo.MenuItem{Label: line.label, Subtitle: line.keys})
	}
	return items
}

var shutdownCommandAliases = []commandAlias{
	commandAliasFor("关机", 2),
	commandAliasFor("关闭计算机", 4),
	commandAliasFor("shutdown", 6),
}

var restartCommandAliases = []commandAlias{
	// 重 reads chong here, so cq brings up 重启 although the pinyin library
	// defaults to zhong.
	commandAliasFor("重启", 2, "cq"),
	commandAliasFor("重新启动", 4, "cxqd"),
	commandAliasFor("restart", 6),
}

// powerCommand offers to shut down or restart Windows. Its label asks for a
// second Enter before anything happens.
func (l *launcher) powerCommand() (target, bool) {
	path, name, detail := "", "", ""
	switch {
	case matchesAlias(l.query, shutdownCommandAliases):
		path, name, detail = commandShutdown, "关机", "按 Enter 确认关机；Esc 取消"
	case matchesAlias(l.query, restartCommandAliases):
		path, name, detail = commandRestart, "重启", "按 Enter 确认重启；Esc 取消"
	default:
		return target{}, false
	}
	if l.pendingPower == path {
		name = "再按 Enter 确认" + name
	}
	return target{Name: name, Path: path, Kind: kindAction, Source: sourceCommand, DetailPath: detail}, true
}

func (l *launcher) everythingCommand() (target, bool) {
	if l.fileSearch == nil || !l.preferences.Everything.Enabled || !matchesEverythingCommand(l.query) {
		return target{}, false
	}
	name := "启动 Everything"
	detail := "未安装时先自动下载；启动需要在 UAC 里确认一次"
	switch l.commandPhase {
	case commandStarting:
		name, detail = "正在启动 Everything…", "正在准备文件搜索"
	case commandStopping:
		name, detail = "正在停止 Everything…", "正在关闭文件搜索"
	default:
		if l.commandRunning {
			name = "停止 Everything"
			detail = "文件搜索正在运行，按 Enter 停止"
		}
	}
	if l.commandNote != "" {
		detail = l.commandNote
	}
	return target{Name: name, Path: "winbox:everything", Kind: kindAction, Source: sourceCommand, DetailPath: detail}, true
}

func (l *launcher) everythingAnswers() bool {
	if l.fileSearch == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := l.fileSearch.Version(ctx)
	return err == nil
}

// refreshCommandState asks whether the file search instance answers, so the
// action row and the footer chip name the step that is actually possible. The
// check is a single ES call and never starts or elevates Everything. force
// skips the query and throttle guards, as when the window opens.
func (l *launcher) refreshCommandState(force bool) {
	if l.fileSearch == nil || !l.preferences.Everything.Enabled || l.commandBusy {
		return
	}
	if !force && (!matchesEverythingCommand(l.query) || time.Since(l.commandChecked) < time.Second) {
		return
	}
	l.commandChecked = time.Now()
	go func() {
		running := l.everythingAnswers()
		mygo.RunOnMain(func() {
			if l.commandRunning != running {
				l.commandRunning = running
				l.refreshCommandRow()
			}
		})
	}()
}

func (l *launcher) setCommandNote(note string) {
	l.commandNote = note
	l.refreshCommandRow()
}

// refreshCommandRow rebuilds the result list, because the action row's label
// and note are baked into the target the list was built from. Redrawing alone
// would keep showing the state from the previous frame.
func (l *launcher) refreshCommandRow() {
	l.applyFilter()
	l.fit()
	if l.window != nil {
		l.refreshView()
	}
}

// runEverythingCommand downloads what is missing, then starts the helper, or
// stops the running instance. The launcher stays open so the row can turn into
// the opposite step.
// runPowerAction shuts down or restarts Windows; tests replace it.
var runPowerAction = func(restart bool) error {
	flag := "/s"
	if restart {
		flag = "/r"
	}
	process := exec.Command("shutdown.exe", flag, "/t", "0")
	process.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return process.Run()
}

func (l *launcher) runPowerCommand(item target) {
	if l.pendingPower != item.Path {
		l.pendingPower = item.Path
		l.refreshCommandRow()
		return
	}
	l.pendingPower = ""
	restart := item.Path == commandRestart
	if l.window != nil {
		l.window.Hide()
	}
	go func() {
		if err := runPowerAction(restart); err != nil {
			mygo.RunOnMain(func() {
				l.problem = "无法执行：" + err.Error()
				if l.window != nil {
					l.window.Show()
				}
				l.refreshCommandRow()
			})
		}
	}()
}

func (l *launcher) runEverythingCommand() {
	if l.fileSearch == nil || l.commandBusy || l.commandPhase != commandIdle {
		return
	}
	l.problem = ""
	if l.commandRunning {
		l.stopEverythingFromLauncher()
		return
	}
	l.startEverythingFromLauncher()
}

func (l *launcher) stopEverythingFromLauncher() {
	dir := l.fileSearch.Dir()
	l.commandBusy = true
	l.commandPhase = commandStopping
	l.setCommandNote("正在停止 Everything…")
	go func() {
		if everything.HostActive(dir) {
			_ = everything.StopHost(dir)
		} else {
			// Nothing watches the instance, so ask it directly.
			_ = everything.StopInstance(l.fileSearch.ProgramPath(), dir)
		}
		stopped := false
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			if !l.everythingAnswers() {
				stopped = true
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		mygo.RunOnMain(func() {
			l.commandBusy = false
			l.commandPhase = commandIdle
			l.commandNote = ""
			l.commandChecked = time.Now()
			l.commandRunning = !stopped
			if !stopped {
				l.problem = "Everything 没有在预期时间内停止。"
			}
			l.refreshCommandRow()
		})
	}()
}

func (l *launcher) componentReady(index int) bool {
	snap := l.fileSearch.Snapshot()
	if index == 0 {
		return snap.Everything.State == everything.StateInstalled
	}
	return snap.ES.State == everything.StateInstalled
}

func downloadNote(index int, state everything.ComponentState) string {
	name := everything.Components[index].Name
	if state.State == everything.StateDownloading && state.Total > 0 {
		return fmt.Sprintf("正在下载 %s %d%%", name, state.Downloaded*100/state.Total)
	}
	return "正在下载 " + name + "…"
}

func (l *launcher) startEverythingFromLauncher() {
	dir := l.fileSearch.Dir()
	l.commandBusy = true
	l.commandPhase = commandStarting
	l.setCommandNote("正在准备 Everything…")
	go func() {
		for index, component := range everything.Components {
			if l.componentReady(index) {
				continue
			}
			mygo.RunOnMain(func() { l.setCommandNote("正在下载 " + component.Name + "…") })
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			err := l.fileSearch.Install(ctx, index, func() {
				snap := l.fileSearch.Snapshot()
				state := snap.Everything
				if index == 1 {
					state = snap.ES
				}
				mygo.RunOnMain(func() { l.setCommandNote(downloadNote(index, state)) })
			})
			cancel()
			if err != nil {
				message := "下载 " + component.Name + " 失败：" + err.Error()
				l.finishCommand(message)
				return
			}
		}
		mygo.RunOnMain(func() { l.setCommandNote("正在启动 Everything…") })
		err := everything.StartHost(dir, l.fileSearch.ProgramPath())
		if err != nil {
			if errors.Is(err, winapi.ErrElevationCancelled) {
				l.finishCommand("已取消管理员授权，Everything 未启动。")
			} else {
				l.finishCommand("无法启动 Everything：" + err.Error())
			}
			return
		}
		running := false
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(250 * time.Millisecond)
			if l.everythingAnswers() {
				running = true
				break
			}
		}
		mygo.RunOnMain(func() {
			l.commandBusy = false
			l.commandPhase = commandIdle
			l.commandNote = ""
			l.commandChecked = time.Now()
			l.commandRunning = running
			if !running {
				l.problem = "Everything 没有在预期时间内启动。"
			} else {
				// The instance now answers, so file results become available.
				l.filter()
				l.fit()
			}
			if l.window != nil {
				l.refreshView()
			}
		})
	}()
}

func (l *launcher) finishCommand(message string) {
	mygo.RunOnMain(func() {
		l.commandBusy = false
		l.commandPhase = commandIdle
		l.commandNote = ""
		l.commandChecked = time.Now()
		l.problem = message
		l.refreshCommandRow()
	})
}
