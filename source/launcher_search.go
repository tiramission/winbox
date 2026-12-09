package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// refresh rebuilds the index for the current search sources. A newer request
// supersedes a running one, so a settings change cannot be overwritten by the
// results it replaced.
func (l *launcher) refresh(force bool) {
	options := l.preferences.Search
	// Rebuilding is only skippable while the index matches the sources in use.
	if !force && !l.loading && l.built && l.builtOptions == options {
		return
	}
	l.generation++
	generation := l.generation
	l.loading = true
	l.built = true
	l.builtOptions = options
	cache := appCache{Path: l.cachePath, MaxAge: time.Duration(config.NormalizeAppRefreshSeconds(l.preferences.AppRefreshSeconds)) * time.Second, Refresh: force}
	loadHistory := l.history == nil
	go func() {
		var entries []target
		if options.StartMenu || options.Desktop || options.UWP {
			entries = prepareEntries(mergeStartApps(installedApps(options.StartMenu, options.Desktop), options.UWP, cache))
		}
		history := make(map[string]int64)
		if loadHistory {
			if data, err := os.ReadFile(l.historyPath); err == nil {
				_ = json.Unmarshal(data, &history)
			}
		}
		mygo.RunOnMain(func() {
			if generation != l.generation {
				return
			}
			l.loading = false
			l.entries = entries
			if l.history == nil {
				l.history = history
			}
			l.recent = recentTargets(l.entries, l.history)
			l.filter()
			l.fit()
			if l.window != nil {
				l.refreshView()
			}
		})
	}()
}

// recentTargets lists the most recently opened applications that still exist,
// newest first.
func recentTargets(entries []target, history map[string]int64) []target {
	type used struct {
		item target
		at   int64
	}
	var list []used
	for _, entry := range entries {
		if at := entry.LastUsed(history); at != 0 {
			list = append(list, used{entry, at})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at > list[j].at })
	var recent []target
	for _, item := range list {
		if len(recent) == launcherRecent {
			break
		}
		if _, err := os.Stat(item.item.Path); err != nil && item.item.Kind != kindUWP {
			continue
		}
		recent = append(recent, item.item)
	}
	return recent
}

func (l *launcher) filter() {
	l.applyFilter()
	l.scheduleFiles()
}

// applyFilter ranks the application sources and appends the file results that
// already belong to the current query. File results arrive asynchronously, so
// they are merged only once their query matches what is typed now.
func (l *launcher) applyFilter() {
	options := l.preferences.Search
	query := strings.TrimSpace(l.query)
	var results []target
	if query == "" {
		results = l.recent
	} else {
		results = searchApps(l.entries, l.query, l.history, options.History, 0)
		if direct, ok := directTarget(l.query); ok && (direct.Kind != kindURL || options.URL) && (direct.Kind != kindPath || options.Path) {
			results = append([]target{direct}, results...)
		}
		if options.Builtin {
			if command, ok := l.everythingCommand(); ok {
				results = append([]target{command}, results...)
			}
			if command, ok := l.winboxCommand(); ok {
				results = append([]target{command}, results...)
			}
			if command, ok := l.powerCommand(); ok {
				results = append([]target{command}, results...)
			}
		}
	}
	if len(results) > options.Limit {
		results = results[:options.Limit]
	}
	if query != "" && l.fileQuery == query && len(l.files) > 0 {
		results = mergeFiles(results, l.files, options.Limit)
	}
	l.results = results
	l.selected = 0
}

// scheduleFiles starts one file query after the typing pause. A newer query
// supersedes the timer and any query already running, so results for a stale
// query never appear.
func (l *launcher) scheduleFiles() {
	l.refreshCommandState(false)
	if l.fileTimer != nil {
		l.fileTimer.Stop()
		l.fileTimer = nil
	}
	l.fileGeneration++
	query := strings.TrimSpace(l.query)
	if l.fileSearch == nil || !l.preferences.Everything.Enabled {
		l.files, l.fileQuery = nil, ""
		return
	}
	if !l.fileSearch.Ready() {
		// Installed files are missing: there is nothing to ask. The footer note
		// is only for a query that actually failed, so it stays off here.
		l.files, l.fileQuery = nil, ""
		return
	}
	if query == "" {
		l.files, l.fileQuery = nil, ""
		return
	}
	generation := l.fileGeneration
	limit := l.fileLimit()
	syntax := l.preferences.Everything.AllowSyntax
	l.fileTimer = time.AfterFunc(fileSearchDelay, func() {
		l.runFileQuery(generation, query, limit, syntax)
	})
}

func (l *launcher) fileLimit() int {
	limit := l.preferences.Everything.Limit
	if total := l.preferences.Search.Limit; total > 0 && limit > total {
		return total
	}
	return limit
}

// runFileQuery asks Everything for files in the background and posts the
// result to the UI thread only while the query is still current.
func (l *launcher) runFileQuery(generation int, query string, limit int, syntax bool) {
	ctx, cancel := context.WithTimeout(context.Background(), fileSearchTimeout)
	defer cancel()
	entries, err := l.fileSearch.Search(ctx, query, max(limit, 2), syntax)
	files := make([]target, 0, len(entries))
	for _, entry := range entries {
		files = append(files, fileTarget(entry.Path, entry.Dir))
	}
	mygo.RunOnMain(func() {
		if generation != l.fileGeneration {
			return
		}
		l.fileQuery = query
		l.files = files
		// A missing instance is a reliable signal the file search is off; other
		// errors, such as a timeout, say nothing about the state.
		if errors.Is(err, everything.ErrNotRunning) {
			l.commandRunning = false
		}
		l.applyFilter()
		l.fit()
		if l.window != nil {
			l.refreshView()
		}
	})
}

// fileTarget turns an Everything hit into a launcher row.
func fileTarget(path string, dir bool) target {
	kind := kindFile
	if dir {
		kind = kindFolder
	}
	return target{Name: filepath.Base(path), Path: path, Kind: kind, Source: sourceEverything, DetailPath: path, Icon: winapi.ShellIcon(path)}
}
