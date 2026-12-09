package apps

import (
	"encoding/json"
	"image"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/winapi"
)

// Kinds of launch targets.
const (
	KindApp    = "app"
	KindURL    = "url"
	KindPath   = "path"
	KindUWP    = "uwp"
	KindFile   = "file"
	KindFolder = "folder"
	// KindAction is a launcher row that runs a WinBox command instead of
	// opening a path.
	KindAction            = "action"
	KindTraditional       = KindApp
	KindPackaged          = KindUWP
	SourceStartMenu       = "start_menu"
	SourceDesktop         = "desktop"
	SourceAppsFolder      = "apps_folder"
	SourceDirect          = "direct"
	SourceEverything      = "everything"
	SourceCommand         = "command"
	startAppsCacheVersion = 3
)

// Target is something the launcher can open.
type Target struct {
	Name, Path, Kind, Source string
	// DetailPath is the user-facing location shown in launcher result details.
	// Packaged apps keep Path as their shell activation ID and use their package
	// install location here instead.
	DetailPath string
	// TargetPath is the resolved destination of a shortcut.
	TargetPath string
	arguments  string
	aliases    []targetAlias
	Icon       *image.RGBA
	Pinyin     string
	Initials   string
}

type targetAlias struct {
	name, path, pinyin, initials string
}

func Installed(includeStartMenu, includeDesktop bool) []Target {
	var folders []shortcutFolder
	if includeStartMenu {
		folders = append(folders, shortcutFolder{windows.FOLDERID_StartMenu, SourceStartMenu}, shortcutFolder{windows.FOLDERID_CommonStartMenu, SourceStartMenu})
	}
	if includeDesktop {
		folders = append(folders, shortcutFolder{windows.FOLDERID_Desktop, SourceDesktop}, shortcutFolder{windows.FOLDERID_PublicDesktop, SourceDesktop})
	}
	var entries []Target
	seen := map[string]bool{}
	for _, folder := range folders {
		root, err := windows.KnownFolderPath(folder.id, 0)
		if err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if folder.source == SourceDesktop && path != root {
					return fs.SkipDir
				}
				return nil
			}
			extension := filepath.Ext(path)
			if !strings.EqualFold(extension, ".lnk") ||
				(folder.source == SourceStartMenu && strings.EqualFold(filepath.Base(filepath.Dir(path)), "Startup")) {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), extension)
			key := strings.ToLower(path)
			if !seen[key] {
				entries = append(entries, Target{Name: name, Path: path, Kind: KindTraditional, Source: folder.source})
				seen[key] = true
			}
			return nil
		})
	}
	return classifyShortcutTargets(entries)
}

type shortcutFolder struct {
	id     *windows.KNOWNFOLDERID
	source string
}

func mergeTargetAliases(entries []Target) []Target {
	type destination struct{ kind, path, arguments string }
	seen := make(map[destination]int)
	kept := entries[:0]
	for _, entry := range entries {
		path := entry.TargetPath
		if entry.Source == SourceAppsFolder {
			path = entry.Path
		}
		if path != "" && (entry.Kind != KindPackaged || strings.HasPrefix(strings.ToLower(path), "shell:appsfolder\\")) {
			key := destination{entry.Kind, strings.ToLower(filepath.Clean(path)), entry.arguments}
			if index, exists := seen[key]; exists {
				main := &kept[index]
				main.aliases = append(main.aliases, targetAlias{name: entry.Name, path: entry.Path})
				if main.DetailPath == "" {
					main.DetailPath = entry.DetailPath
				}
				continue
			}
			seen[key] = len(kept)
		}
		kept = append(kept, entry)
	}
	return kept
}

type startApp struct {
	Name            string `json:"Name"`
	AppID           string `json:"AppID"`
	InstallLocation string `json:"InstallLocation"`
}

// Cache describes the packaged-app list kept between launches, so a launcher
// window opens without waiting for the native package query.
type Cache struct {
	Path    string
	MaxAge  time.Duration
	Refresh bool
}

type startAppCache struct {
	Version   int        `json:"version"`
	FetchedAt int64      `json:"fetchedAt"`
	Apps      []startApp `json:"apps"`
}

// MergeStartApps adds packaged application entries from AppsFolder.
// The list comes from the cache when it is fresh, otherwise from the Windows
// Shell and AppModel APIs;
// a failed query keeps the stale list instead of dropping packaged results.
func MergeStartApps(entries []Target, includeUWP bool, cache Cache) []Target {
	if !includeUWP {
		return mergeTargetAliases(entries)
	}
	list := packagedApps(cache)
	for _, app := range list {
		if app.Name == "" || app.AppID == "" {
			continue
		}
		path := "shell:AppsFolder\\" + app.AppID
		entries = append(entries, Target{
			Name:       app.Name,
			Path:       path,
			Kind:       KindPackaged,
			Source:     SourceAppsFolder,
			DetailPath: app.InstallLocation,
		})
	}
	return mergeTargetAliases(entries)
}

// LastFetch reports when the packaged-app cache was written, zero when there is
// no readable cache.
func LastFetch(path string) time.Time {
	var saved startAppCache
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &saved)
	}
	return time.Unix(saved.FetchedAt, 0)
}

func packagedApps(cache Cache) []startApp {
	var saved startAppCache
	if cache.Path != "" {
		if data, err := os.ReadFile(cache.Path); err == nil {
			_ = json.Unmarshal(data, &saved)
		}
	}
	if !cache.Refresh && saved.Version == startAppsCacheVersion && saved.Apps != nil && time.Since(time.Unix(saved.FetchedAt, 0)) < cache.MaxAge {
		return saved.Apps
	}
	list, err := queryStartApps()
	if err != nil || list == nil {
		return saved.Apps
	}
	if cache.Path != "" {
		if data, err := json.Marshal(startAppCache{Version: startAppsCacheVersion, FetchedAt: time.Now().Unix(), Apps: list}); err == nil {
			_ = os.MkdirAll(filepath.Dir(cache.Path), 0o700)
			_ = os.WriteFile(cache.Path, data, 0o600)
		}
	}
	return list
}

func queryStartApps() ([]startApp, error) {
	return queryStartAppsNative()
}

// Prepare fills icons and pronunciation keys used for matching.
func Prepare(entries []Target) []Target {
	for i := range entries {
		if entries[i].Kind == KindPackaged && strings.HasPrefix(entries[i].Path, "shell:AppsFolder\\") {
			entries[i].Icon = winapi.ShellImage(entries[i].Path)
		}
		if entries[i].Icon == nil {
			entries[i].Icon = winapi.ShellIcon(entries[i].Path)
		}
		entries[i].Pinyin, entries[i].Initials = pinyinKeys(entries[i].Name)
		for index := range entries[i].aliases {
			alias := &entries[i].aliases[index]
			alias.pinyin, alias.initials = pinyinKeys(alias.name)
		}
	}
	return entries
}

// PinyinKeys returns the full pinyin and the pinyin initials of name, so
// command aliases match the way app names do.
func PinyinKeys(name string) (string, string) { return pinyinKeys(name) }

func pinyinKeys(name string) (string, string) {
	if !containsHan(name) {
		return "", ""
	}
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	var full, initials strings.Builder
	runes := []rune(name)
	for i := 0; i < len(runes); {
		if isHan(runes[i]) {
			end := i + 1
			for end < len(runes) && isHan(runes[end]) {
				end++
			}
			for _, word := range pinyin.Pinyin(string(runes[i:end]), args) {
				if len(word) == 0 || word[0] == "" {
					continue
				}
				syllable := strings.ToLower(word[0])
				full.WriteString(syllable)
				initials.WriteByte(syllable[0])
			}
			i = end
			continue
		}
		if isLatinOrDigit(runes[i]) {
			end := i + 1
			for end < len(runes) && isLatinOrDigit(runes[end]) {
				end++
			}
			word := strings.ToLower(string(runes[i:end]))
			full.WriteString(word)
			initials.WriteByte(word[0])
			i = end
			continue
		}
		i++
	}
	return full.String(), initials.String()
}

func containsHan(text string) bool {
	for _, r := range text {
		if isHan(r) {
			return true
		}
	}
	return false
}

func isHan(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF
}

func isLatinOrDigit(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func containsLatin(text string) bool {
	for _, r := range text {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return true
		}
	}
	return false
}

// mixedQueryTerms returns ordered full-pinyin and initial sequences for a
// query containing both Han characters and Latin text. Latin runs stay intact.
func mixedQueryTerms(query string) ([]string, []string) {
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	var full, initials []string
	runes := []rune(query)
	for i := 0; i < len(runes); {
		if isHan(runes[i]) {
			end := i + 1
			for end < len(runes) && isHan(runes[end]) {
				end++
			}
			var pinyinRun, initialRun strings.Builder
			for _, word := range pinyin.Pinyin(string(runes[i:end]), args) {
				if len(word) == 0 || word[0] == "" {
					continue
				}
				syllable := strings.ToLower(word[0])
				pinyinRun.WriteString(syllable)
				initialRun.WriteByte(syllable[0])
			}
			if pinyinRun.Len() > 0 {
				full = append(full, pinyinRun.String())
				initials = append(initials, initialRun.String())
			}
			i = end
			continue
		}
		if isLatinOrDigit(runes[i]) {
			end := i + 1
			for end < len(runes) && isLatinOrDigit(runes[end]) {
				end++
			}
			word := strings.ToLower(string(runes[i:end]))
			full = append(full, word)
			initials = append(initials, word)
			i = end
			continue
		}
		i++
	}
	return full, initials
}

func orderedContains(text string, terms []string) bool {
	position := 0
	for _, term := range terms {
		index := strings.Index(text[position:], term)
		if term == "" || index < 0 {
			return false
		}
		position += index + len(term)
	}
	return len(terms) > 0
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

// matchScore ranks how well item matches query. A one-character query only
// accepts a name that starts with it, so a stray letter does not pull in every
// application whose name happens to contain it.
func matchScore(item Target, query string) int {
	score := nameScore(item.Name, item.Pinyin, item.Initials, query)
	for _, alias := range item.aliases {
		if score == 100 {
			break
		}
		score = max(score, nameScore(alias.name, alias.pinyin, alias.initials, query))
	}
	return score
}

func nameScore(name, pinyinName, initials, query string) int {
	lower := strings.ToLower(name)
	if pinyinName == "" && containsHan(name) {
		pinyinName, initials = pinyinKeys(name)
	}
	if lower == query {
		return 100
	}
	if strings.HasPrefix(lower, query) {
		return 90 - min(len(lower)-len(query), 20)
	}
	if initials != "" {
		if initials == query {
			return 82
		}
		if strings.HasPrefix(initials, query) {
			return 80
		}
	}
	if pinyinName != "" && strings.HasPrefix(pinyinName, query) {
		return 76
	}
	if containsHan(query) && containsLatin(query) {
		fullTerms, initialTerms := mixedQueryTerms(query)
		if orderedContains(pinyinName, fullTerms) {
			return 74
		}
		if orderedContains(initials, initialTerms) {
			return 72
		}
	}
	if acronym(name) == query {
		return 70
	}
	if len([]rune(query)) > 1 && strings.Contains(lower, query) {
		return 60
	}
	return 0
}

func (item Target) LastUsed(history map[string]int64) int64 {
	at := history[item.Path]
	for _, alias := range item.aliases {
		at = max(at, history[alias.path])
	}
	return at
}

// Search ranks targets by name match, then by recent use when useHistory is
// set, and returns at most limit results. A limit below one means no limit.
func Search(entries []Target, query string, history map[string]int64, useHistory bool, limit int) []Target {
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
		if useHistory {
			if a, b := x.item.LastUsed(history), y.item.LastUsed(history); a != b {
				return a > b
			}
		}
		return strings.ToLower(x.item.Name) < strings.ToLower(y.item.Name)
	})
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	results := make([]Target, 0, len(matches))
	for _, match := range matches {
		results = append(results, match.item)
	}
	return results
}

// MergeFiles appends file results after the application results, filling the
// remaining room up to limit. A limit below one means no limit. Paths already
// in the list are skipped, so a folder that is also a direct path is not shown
// twice.
func MergeFiles(results, files []Target, limit int) []Target {
	if len(files) == 0 {
		return results
	}
	seen := make(map[string]bool, len(results))
	for _, item := range results {
		seen[strings.ToLower(item.Path)] = true
	}
	for _, item := range files {
		if limit > 0 && len(results) >= limit {
			break
		}
		key := strings.ToLower(item.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		results = append(results, item)
	}
	return results
}

// Direct recognizes a URL or an absolute path typed as the query.
func Direct(text string) (Target, bool) {
	text = strings.TrimSpace(text)
	if u, err := url.Parse(text); err == nil && u.Host != "" && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) {
		return Target{Name: text, Path: text, Kind: KindURL, Source: SourceDirect}, true
	}
	text = strings.Trim(text, "\"")
	if filepath.IsAbs(text) {
		return Target{Name: text, Path: text, Kind: KindPath, Source: SourceDirect}, true
	}
	return Target{}, false
}
