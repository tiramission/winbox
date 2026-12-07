package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type settingsState struct {
	Category string
	Query    ui.Signal[string]
}

type settingsCategory struct {
	ID, Title string
	Icon      *ui.SVG
	Groups    []settingsGroup
}

type settingsGroup struct {
	ID, Title string
	Items     []settingsItem
}

type settingsItem struct {
	ID, Title, Description                      string
	Keywords                                    []string
	Build, Leading, Content, DescriptionContent func()
}

type settingsMatch struct{ Category, Group, Item int }

func searchSettings(categories []settingsCategory, query string) []settingsMatch {
	terms := strings.Fields(strings.ToLower(query))
	var results []settingsMatch
	for ci, category := range categories {
		for gi, group := range category.Groups {
			for ii, item := range group.Items {
				text := strings.ToLower(strings.Join([]string{
					category.Title, group.Title, item.Title, item.Description, strings.Join(item.Keywords, " "),
				}, " "))
				matches := true
				for _, term := range terms {
					if !strings.Contains(text, term) {
						matches = false
						break
					}
				}
				if matches {
					results = append(results, settingsMatch{ci, gi, ii})
				}
			}
		}
	}
	return results
}
