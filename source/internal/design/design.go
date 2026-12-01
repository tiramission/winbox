// Package design applies WinBox's shared MyGoUI theme and a few small layout
// conventions used by its native windows.
package design

import (
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/Cyenoch/mygoui"
	"github.com/Cyenoch/mygoui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	SpaceXS = 4
	SpaceS  = 8
	SpaceM  = 12
	SpaceL  = 16
	SpaceXL = 24

	RadiusKeycap  = 4
	RadiusControl = 6
	RadiusCard    = 10
	RadiusWindow  = 12

	FontKeycap = 11
	FontHint   = 12
	FontButton = 14
	FontBody   = 16
	FontCard   = 18
	FontTitle  = 20

	KeycapHeight    = 24
	KeycapMinWidth  = 24
	KeycapPadding   = 6
	KeycapWideWidth = 36
)

// Apply is called at the root of each WinBox view. MyGoUI follows the active
// native light or dark appearance and installs the matching control theme.
func Apply(c *ui.Context) { theme.Apply(c) }

// PageTitle gives pages a semantic, accessible heading.
func PageTitle(c *ui.Context, text string) ui.Element { return mygoui.Heading(c, 4, text) }

// Card composes WinBox's section card from MyGoUI's padded card parts.
func Card(c *ui.Context, title, description string, body func()) ui.Element {
	return mygoui.Card(c, mygoui.CardOptions{}, func() {
		if title != "" || description != "" {
			mygoui.CardHeader(c, func() {
				if title != "" {
					mygoui.CardTitle(c, title)
				}
				if description != "" {
					mygoui.CardDescription(c, description)
				}
			})
		}
		mygoui.CardContent(c, body)
	})
}

// Keycap renders keyboard help with the library's accessible chord treatment.
func Keycap(c *ui.Context, label string) ui.Element {
	keys := []string{label}
	if label != "↑↓" && strings.Contains(label, "+") {
		keys = strings.Split(label, "+")
	}
	return mygoui.KbdGroup(c, mygoui.KbdOptions{Keys: keys})
}

// Hint pairs a shortcut with its action.
func Hint(c *ui.Context, key, label string) ui.Element {
	return ui.Row(c).Gap(theme.Space(1)).AlignItems(ui.Center).Children(func() {
		Keycap(c, key)
		mygoui.Typography(c, label, mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true})
	})
}

type TagTone uint8

const (
	TagSource TagTone = iota
	TagKind
)

// Tag uses distinct neutral MyGoUI badge treatments for result metadata.
func Tag(c *ui.Context, text string, tone TagTone) ui.Element {
	variant := mygoui.BadgeInfo
	if tone == TagKind {
		variant = mygoui.BadgeOutline
	}
	return mygoui.Badge(c, mygoui.BadgeOptions{Label: text, Variant: variant, Size: mygoui.BadgeSmall})
}

// StateBlock fills a result area with the library's semantic empty state.
func StateBlock(c *ui.Context, icon func() *ui.SVG, title, hint string) ui.Element {
	var mark *ui.SVG
	if icon != nil {
		mark = icon()
	}
	return mygoui.EmptyState(c, mygoui.EmptyStateOptions{Icon: mark, Title: title, Description: hint}).Fill()
}

// IconButton keeps icon-only actions native, focusable, and accessibly named.
func IconButton(c *ui.Context, icon *ui.SVG, label string, action func()) ui.Element {
	return mygoui.Button(c, mygoui.ButtonOptions{
		Label: label, Icon: icon, IconOnly: true, Size: theme.ButtonSmall,
		Variant: mygoui.ButtonGhost, OnClick: action,
	})
}

// ShadowCard adds the theme's restrained surface lift to a custom native row.
func ShadowCard(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 1, 3, 0, c.Theme().Text.Alpha(0.06))
}

// ShadowOverlay lifts a transient native surface above its window.
func ShadowOverlay(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 2, 10, 0, c.Theme().Text.Alpha(0.12))
}

// ShadowToolbar separates the screenshot toolbar from arbitrary desktop pixels.
func ShadowToolbar(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 6, 18, 0, c.Theme().Text.Alpha(0.18))
}

// FadeIn shows a hidden window with the shared native transition.
func FadeIn(w *mygo.Window) {
	if w == nil {
		return
	}
	w.SetOpacity(0)
	go func() {
		const steps = 8
		for i := 1; i <= steps; i++ {
			time.Sleep(140 * time.Millisecond / steps)
			if w.IsDestroyed() {
				return
			}
			w.SetOpacity(float64(i) / steps)
		}
	}()
}

// ApplyVibrant applies MyGoUI's semantic palette over a native window material.
func ApplyVibrant(c *ui.Context) {
	theme.Apply(c)
	if !c.Vibrancy() {
		return
	}
	th := *c.Theme()
	th.Background = th.Background.Alpha(.78)
	th.Surface = th.Surface.Alpha(.92)
	th.SurfaceHover = th.SurfaceHover.Alpha(.96)
	th.SurfacePressed = th.SurfacePressed.Alpha(1)
	c.SetTheme(&th)
	c.Root().Background(th.Background)
}

// WindowHeader draws a draggable title row with a native close action.
func WindowHeader(c *ui.Context, title string, onClose func()) ui.Element {
	header := ui.Row(c).FillWidth().Gap(theme.Space(3)).Padding(0, theme.Space(1), 0, theme.Space(1)).AlignItems(ui.Center)
	header.Children(func() {
		mygoui.Heading(c, 5, title)
		ui.Spacer(c)
		IconButton(c, lucide.X(), "关闭", onClose)
	})
	return header.DragWindow()
}
