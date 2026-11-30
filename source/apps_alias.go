package main

import "github.com/tiramission/winbox/source/internal/apps"

type target = apps.Target

const (
	kindApp  = apps.KindApp
	kindURL  = apps.KindURL
	kindPath = apps.KindPath
	kindUWP  = apps.KindUWP
)

var (
	installedApps  = apps.Installed
	mergeStartApps = apps.MergeStartApps
	prepareEntries = apps.Prepare
	searchApps     = apps.Search
	directTarget   = apps.Direct
)
