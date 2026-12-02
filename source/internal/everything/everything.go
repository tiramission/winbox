// Package everything manages WinBox's own portable Everything copy: it
// downloads and verifies the official voidtools archive, keeps the install
// under %AppData%\WinBox\everything, launches the elevated host that watches
// it, and answers launcher queries through the ES command line.
package everything

import (
	"os"
	"path/filepath"
)

// Instance is the Everything instance name WinBox owns. A separate instance
// keeps WinBox's index, settings and database away from an Everything the user
// installed and runs itself.
const Instance = "WinBox"

// Component is one independently downloaded part of the file search support.
type Component struct {
	ID      string
	Name    string
	Version string
	URL     string
	Size    int64
	SHA256  string
	// Entries are the archive members installed under the WinBox directory.
	Entries []string
	// Programs are the installed executables whose Authenticode signature must
	// name voidtools before the download is trusted.
	Programs []string
}

// Components are the two downloads file search needs. Both versions and
// checksums are pinned: WinBox never accepts a different download address.
var Components = []Component{
	{
		ID:      "everything",
		Name:    "Everything",
		Version: "1.4.1.1032",
		URL:     "https://www.voidtools.com/Everything-1.4.1.1032.x64.zip",
		Size:    1906504,
		SHA256:  "698df475ec44e638f66f1b6a32d28fea613cec78d3b6310e6abe53431eeb940c",
		Entries: []string{"everything.exe", "Everything.lng"},
		Programs: []string{
			"everything.exe",
		},
	},
	{
		ID:       "es",
		Name:     "ES 命令行",
		Version:  "1.1.1.40",
		URL:      "https://www.voidtools.com/ES-1.1.1.40.x64.zip",
		Size:     119132,
		SHA256:   "a4e0f429c03f7b768cf777ad25a55c10c1b82ff06d5cae4ac52925b7b19b16ec",
		Entries:  []string{"es.exe"},
		Programs: []string{"es.exe"},
	},
}

// Dir is where WinBox keeps its portable Everything copy and its database.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "WinBox", "everything"), nil
}

func (c Component) entry(name string) bool {
	for _, entry := range c.Entries {
		if entry == name {
			return true
		}
	}
	return false
}
