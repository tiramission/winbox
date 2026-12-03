package main

import "github.com/tiramission/winbox/source/internal/apps"

type target = apps.Target
type appCache = apps.Cache

const (
	kindApp          = apps.KindApp
	kindURL          = apps.KindURL
	kindPath         = apps.KindPath
	kindUWP          = apps.KindUWP
	kindFile         = apps.KindFile
	kindFolder       = apps.KindFolder
	kindAction       = apps.KindAction
	sourceStartMenu  = apps.SourceStartMenu
	sourceDesktop    = apps.SourceDesktop
	sourceAppsFolder = apps.SourceAppsFolder
	sourceDirect     = apps.SourceDirect
	sourceEverything = apps.SourceEverything
	sourceCommand    = apps.SourceCommand
)

var (
	installedApps  = apps.Installed
	mergeStartApps = apps.MergeStartApps
	prepareEntries = apps.Prepare
	searchApps     = apps.Search
	mergeFiles     = apps.MergeFiles
	directTarget   = apps.Direct
	cacheFetchedAt = apps.LastFetch
)
