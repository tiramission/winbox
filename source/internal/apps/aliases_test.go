package apps

import "testing"

func TestShortcutAliasesPreserveNamesAndLaunchArguments(t *testing.T) {
	const executable = "C:/Tools/Editor.exe"
	start := []Target{
		{Name: "Editor", Path: "start.lnk", TargetPath: executable, Source: SourceStartMenu, Kind: KindApp},
		{Name: "写代码", Path: "start-alias.lnk", TargetPath: "c:/tools/editor.exe", Source: SourceStartMenu, Kind: KindApp},
		{Name: "Editor", Path: "project.lnk", TargetPath: executable, arguments: "project.txt", Source: SourceStartMenu, Kind: KindApp},
		{Name: "Editor", Path: "other.lnk", TargetPath: "C:/Other/Editor.exe", Source: SourceStartMenu, Kind: KindApp},
	}
	desktop := []Target{
		{Name: "Work Editor", Path: "personal.lnk", TargetPath: executable, Source: SourceDesktop, Kind: KindApp},
		{Name: "Shared Editor", Path: "public.lnk", TargetPath: executable, Source: SourceDesktop, Kind: KindApp},
	}
	entries := mergeTargetAliases(append(append([]Target(nil), start...), desktop...))
	for _, query := range []string{"写代码", "xdm", "xiedaima", "Work Editor", "Shared Editor"} {
		got := Search(entries, query, nil, false, 8)
		if len(got) != 1 || got[0].Path != "start.lnk" {
			t.Fatalf("search %q = %v, want the canonical start menu shortcut", query, got)
		}
	}
	if got := Search(entries, "Editor", nil, false, 8); len(got) != 3 {
		t.Fatalf("search Editor = %v, want separate targets and arguments", got)
	}
	if entries[0].LastUsed(map[string]int64{"personal.lnk": 3}) != 3 {
		t.Fatal("merged shortcut lost its recent-use history")
	}
	if got := Search(mergeTargetAliases(start), "Shared Editor", nil, false, 8); len(got) != 0 {
		t.Fatalf("disabled desktop source retained aliases: %v", got)
	}
}

func TestPackagedAliasesMergeByID(t *testing.T) {
	const appID = "shell:AppsFolder\\Example!App"
	entries := mergeTargetAliases([]Target{
		{Name: "桌面名称", Path: "desktop.lnk", TargetPath: appID, Source: SourceDesktop, Kind: KindPackaged},
		{Name: "Registered name", Path: appID, Source: SourceAppsFolder, Kind: KindPackaged, DetailPath: "C:/Package"},
		{Name: "Registered name", Path: "shell:AppsFolder\\Different!App", Source: SourceAppsFolder, Kind: KindPackaged},
	})
	got := Search(entries, "Registered name", nil, false, 8)
	if len(got) != 2 || entries[0].Path != "desktop.lnk" || entries[0].DetailPath != "C:/Package" {
		t.Fatalf("packaged matches = %v, want distinct app IDs and merged package location", got)
	}
}
