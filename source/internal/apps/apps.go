package apps

import (
	"encoding/json"
	"image"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/winapi"
)

// Kinds of launch targets.
const (
	KindApp  = "app"
	KindURL  = "url"
	KindPath = "path"
	KindUWP  = "uwp"
)

// Target is something the launcher can open.
type Target struct {
	Name, Path, Kind string
	Icon             *image.RGBA
	Pinyin           string
	Initials         string
}

// Installed lists Start Menu shortcuts.
func Installed() []Target {
	var entries []Target
	seen := map[string]bool{}
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_StartMenu, windows.FOLDERID_CommonStartMenu} {
		root, err := windows.KnownFolderPath(folder, 0)
		if err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			extension := filepath.Ext(path)
			if !strings.EqualFold(extension, ".lnk") || strings.EqualFold(filepath.Base(filepath.Dir(path)), "Startup") {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), extension)
			key := strings.ToLower(path)
			if !seen[key] {
				entries = append(entries, Target{Name: name, Path: path, Kind: KindApp})
				seen[key] = true
			}
			return nil
		})
	}
	return entries
}

type startApp struct {
	Name  string `json:"Name"`
	AppID string `json:"AppID"`
}

// MergeStartApps adds packaged applications without a Start Menu shortcut.
func MergeStartApps(entries []Target) []Target {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-StartApps | ConvertTo-Json -Compress")
	command.SysProcAttr = winapi.HiddenProcess()
	out, err := command.Output()
	if err != nil {
		return entries
	}
	var list []startApp
	if err := json.Unmarshal(out, &list); err != nil {
		return entries
	}
	names := map[string]bool{}
	for _, entry := range entries {
		names[strings.ToLower(entry.Name)] = true
	}
	for _, app := range list {
		if app.Name == "" || app.AppID == "" {
			continue
		}
		key := strings.ToLower(app.Name)
		if names[key] {
			continue
		}
		names[key] = true
		entries = append(entries, Target{Name: app.Name, Path: "shell:AppsFolder\\" + app.AppID, Kind: KindUWP})
	}
	return entries
}

// Prepare fills icons and pronunciation keys used for matching.
func Prepare(entries []Target) []Target {
	for i := range entries {
		if entries[i].Kind == KindUWP {
			entries[i].Icon = winapi.ShellImage(entries[i].Path)
		}
		if entries[i].Icon == nil {
			entries[i].Icon = winapi.ShellIcon(entries[i].Path)
		}
		entries[i].Pinyin, entries[i].Initials = pinyinKeys(entries[i].Name)
	}
	return entries
}

func pinyinKeys(name string) (string, string) {
	if !containsHan(name) {
		return "", ""
	}
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	var full, initials strings.Builder
	for _, word := range pinyin.Pinyin(name, args) {
		if len(word) == 0 {
			continue
		}
		full.WriteString(word[0])
		initials.WriteByte(word[0][0])
	}
	return full.String(), initials.String()
}

func containsHan(text string) bool {
	for _, r := range text {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func acronym(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '.'
	})
	if len(words) < 2 {
		return ""
	}
	var b strings.Builder
	for _, word := range words {
		runes := []rune(word)
		if len(runes) > 0 {
			b.WriteRune(runes[0])
		}
	}
	return strings.ToLower(b.String())
}

func matchScore(item Target, query string) int {
	lower := strings.ToLower(item.Name)
	if lower == query {
		return 100
	}
	if strings.HasPrefix(lower, query) {
		return 90 - min(len(lower)-len(query), 20)
	}
	if item.Initials != "" {
		if item.Initials == query {
			return 82
		}
		if strings.HasPrefix(item.Initials, query) {
			return 80
		}
	}
	if item.Pinyin != "" && strings.HasPrefix(item.Pinyin, query) {
		return 76
	}
	if acronym(item.Name) == query {
		return 70
	}
	if strings.Contains(lower, query) {
		return 60
	}
	return 0
}

// Search ranks targets by name match, then by recent use.
func Search(entries []Target, query string, history map[string]int64) []Target {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	type scored struct {
		item  Target
		score int
	}
	var matches []scored
	seen := map[string]bool{}
	for _, entry := range entries {
		score := matchScore(entry, q)
		if score == 0 || seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		matches = append(matches, scored{entry, score})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		x, y := matches[i], matches[j]
		if x.score != y.score {
			return x.score > y.score
		}
		if a, b := history[x.item.Path], history[y.item.Path]; a != b {
			return a > b
		}
		return strings.ToLower(x.item.Name) < strings.ToLower(y.item.Name)
	})
	results := make([]Target, 0, len(matches))
	for _, match := range matches {
		results = append(results, match.item)
	}
	return results
}

// Direct recognizes a URL or an absolute path typed as the query.
func Direct(text string) (Target, bool) {
	text = strings.TrimSpace(text)
	if u, err := url.Parse(text); err == nil && u.Host != "" && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) {
		return Target{Name: text, Path: text, Kind: KindURL}, true
	}
	text = strings.Trim(text, "\"")
	if filepath.IsAbs(text) {
		return Target{Name: text, Path: text, Kind: KindPath}, true
	}
	return Target{}, false
}
