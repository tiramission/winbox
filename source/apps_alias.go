package main

import "github.com/tiramission/winbox/source/internal/apps"

type target = apps.Target
type appCache = apps.Cache

const (
	kindApp          = apps.KindApp
	kindURL          = apps.KindURL
	kindPath         = apps.KindPath
	kindUWP          = apps.KindUWP
	sourceStartMenu  = apps.SourceStartMenu
	sourceAppsFolder = apps.SourceAppsFolder
	sourceDirect     = apps.SourceDirect
)

var (
	installedApps  = apps.Installed
	mergeStartApps = apps.MergeStartApps
	prepareEntries = apps.Prepare
	searchApps     = apps.Search
	directTarget   = apps.Direct
	cacheFetchedAt = apps.LastFetch
)
