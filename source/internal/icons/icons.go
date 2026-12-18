// Package icons provides the Lucide SVGs used by WinBox.
package icons

import (
	"github.com/egoist/mygo/ui"
	"sync"
)

var appWindow = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect x="2" y="4" width="20" height="16" rx="2" />
  <path d="M10 4v4" />
  <path d="M2 8h20" />
  <path d="M6 4v4" />`)
})

func AppWindow() *ui.SVG { return appWindow() }

var boxes = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M2.97 12.92A2 2 0 0 0 2 14.63v3.24a2 2 0 0 0 .97 1.71l3 1.8a2 2 0 0 0 2.06 0L12 19v-5.5l-5-3-4.03 2.42Z" />
  <path d="m7 16.5-4.74-2.85" />
  <path d="m7 16.5 5-3" />
  <path d="M7 16.5v5.17" />
  <path d="M12 13.5V19l3.97 2.38a2 2 0 0 0 2.06 0l3-1.8a2 2 0 0 0 .97-1.71v-3.24a2 2 0 0 0-.97-1.71L17 10.5l-5 3Z" />
  <path d="m17 16.5-5-3" />
  <path d="m17 16.5 4.74-2.85" />
  <path d="M17 16.5v5.17" />
  <path d="M7.97 4.42A2 2 0 0 0 7 6.13v4.37l5 3 5-3V6.13a2 2 0 0 0-.97-1.71l-3-1.8a2 2 0 0 0-2.06 0l-3 1.8Z" />
  <path d="M12 8 7.26 5.15" />
  <path d="m12 8 4.74-2.85" />
  <path d="M12 13.5V8" />`)
})

func Boxes() *ui.SVG { return boxes() }

var check = sync.OnceValue(func() *ui.SVG { return strokeIcon(`<path d="M20 6 9 17l-5-5" />`) })

func Check() *ui.SVG { return check() }

var chevronDown = sync.OnceValue(func() *ui.SVG { return strokeIcon(`<path d="m6 9 6 6 6-6" />`) })

func ChevronDown() *ui.SVG { return chevronDown() }

var chevronRight = sync.OnceValue(func() *ui.SVG { return strokeIcon(`<path d="m9 18 6-6-6-6" />`) })

func ChevronRight() *ui.SVG { return chevronRight() }

var circle = sync.OnceValue(func() *ui.SVG { return strokeIcon(`<circle cx="12" cy="12" r="10" />`) })

func Circle() *ui.SVG { return circle() }

var circleQuestionMark = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
  <path d="M12 17h.01" />`)
})

func CircleQuestionMark() *ui.SVG { return circleQuestionMark() }

var circleSlash = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <line x1="9" x2="15" y1="15" y2="9" />`)
})

func CircleSlash() *ui.SVG { return circleSlash() }

var circleStop = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <rect x="9" y="9" width="6" height="6" rx="1" />`)
})

func CircleStop() *ui.SVG { return circleStop() }

var clock3 = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <path d="M12 6v6h4" />`)
})

func Clock3() *ui.SVG { return clock3() }

var command = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3" />`)
})

func Command() *ui.SVG { return command() }

var contextMenu = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="18" height="18" x="3" y="3" rx="2" />
  <path d="M7 8h10" />
  <path d="M7 12h10" />
  <path d="M7 16h10" />`)
})

func ContextMenu() *ui.SVG { return contextMenu() }

var copy = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2" />
  <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />`)
})

func Copy() *ui.SVG { return copy() }

var crop = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M6 2v14a2 2 0 0 0 2 2h14" />
  <path d="M18 22V8a2 2 0 0 0-2-2H2" />`)
})

func Crop() *ui.SVG { return crop() }

var download = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M12 15V3" />
  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
  <path d="m7 10 5 5 5-5" />`)
})

func Download() *ui.SVG { return download() }

var ellipsis = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="1" />
  <circle cx="19" cy="12" r="1" />
  <circle cx="5" cy="12" r="1" />`)
})

func Ellipsis() *ui.SVG { return ellipsis() }

var eyeOff = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49" />
  <path d="M14.084 14.158a3 3 0 0 1-4.242-4.242" />
  <path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143" />
  <path d="m2 2 20 20" />`)
})

func EyeOff() *ui.SVG { return eyeOff() }

var fileSearch = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z" />
  <path d="M14 2v5a1 1 0 0 0 1 1h5" />
  <circle cx="11.5" cy="14.5" r="2.5" />
  <path d="M13.3 16.3 15 18" />`)
})

func FileSearch() *ui.SVG { return fileSearch() }

var fileText = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z" />
  <path d="M14 2v5a1 1 0 0 0 1 1h5" />
  <path d="M10 9H8" />
  <path d="M16 13H8" />
  <path d="M16 17H8" />`)
})

func FileText() *ui.SVG { return fileText() }

var folder = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" />`)
})

func Folder() *ui.SVG { return folder() }

var folderOpen = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" />`)
})

func FolderOpen() *ui.SVG { return folderOpen() }

var globe = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20" />
  <path d="M2 12h20" />`)
})

func Globe() *ui.SVG { return globe() }

var grid3x3 = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="18" height="18" x="3" y="3" rx="2" />
  <path d="M3 9h18" />
  <path d="M3 15h18" />
  <path d="M9 3v18" />
  <path d="M15 3v18" />`)
})

func Grid3x3() *ui.SVG { return grid3x3() }

var info = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<circle cx="12" cy="12" r="10" />
  <path d="M12 16v-4" />
  <path d="M12 8h.01" />`)
})

func Info() *ui.SVG { return info() }

var keyboard = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M10 8h.01" />
  <path d="M12 12h.01" />
  <path d="M14 8h.01" />
  <path d="M16 12h.01" />
  <path d="M18 8h.01" />
  <path d="M6 8h.01" />
  <path d="M7 16h10" />
  <path d="M8 12h.01" />
  <rect width="20" height="16" x="2" y="4" rx="2" />`)
})

func Keyboard() *ui.SVG { return keyboard() }

var layoutGrid = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="7" height="7" x="3" y="3" rx="1" />
  <rect width="7" height="7" x="14" y="3" rx="1" />
  <rect width="7" height="7" x="14" y="14" rx="1" />
  <rect width="7" height="7" x="3" y="14" rx="1" />`)
})

func LayoutGrid() *ui.SVG { return layoutGrid() }

var maximize = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M8 3H5a2 2 0 0 0-2 2v3" />
  <path d="M21 8V5a2 2 0 0 0-2-2h-3" />
  <path d="M3 16v3a2 2 0 0 0 2 2h3" />
  <path d="M16 21h3a2 2 0 0 0 2-2v-3" />`)
})

func Maximize() *ui.SVG { return maximize() }

var monitor = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="20" height="14" x="2" y="3" rx="2" />
  <line x1="8" x2="16" y1="21" y2="21" />
  <line x1="12" x2="12" y1="17" y2="21" />`)
})

func Monitor() *ui.SVG { return monitor() }

var moveUpRight = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M13 5H19V11" />
  <path d="M19 5L5 19" />`)
})

func MoveUpRight() *ui.SVG { return moveUpRight() }

var packageIcon = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M11 21.73a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73z" />
  <path d="M12 22V12" />
  <polyline points="3.29 7 12 12 20.71 7" />
  <path d="m7.5 4.27 9 5.15" />`)
})

func Package() *ui.SVG { return packageIcon() }

var panelsTopLeft = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<rect width="18" height="18" x="3" y="3" rx="2" />
  <path d="M3 9h18" />
  <path d="M9 21V9" />`)
})

func PanelsTopLeft() *ui.SVG { return panelsTopLeft() }

var pencil = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z" />
  <path d="m15 5 4 4" />`)
})

func Pencil() *ui.SVG { return pencil() }

var pin = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M12 17v5" />
  <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />`)
})

func Pin() *ui.SVG { return pin() }

var play = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z" />`)
})

func Play() *ui.SVG { return play() }

var plus = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M5 12h14" />
  <path d="M12 5v14" />`)
})

func Plus() *ui.SVG { return plus() }

var power = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M12 2v10" />
  <path d="M18.4 6.6a9 9 0 1 1-12.77.04" />`)
})

func Power() *ui.SVG { return power() }

var redo2 = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="m15 14 5-5-5-5" />
  <path d="M20 9H9.5A5.5 5.5 0 0 0 4 14.5A5.5 5.5 0 0 0 9.5 20H13" />`)
})

func Redo2() *ui.SVG { return redo2() }

var refreshCw = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" />
  <path d="M21 3v5h-5" />
  <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" />
  <path d="M8 16H3v5" />`)
})

func RefreshCw() *ui.SVG { return refreshCw() }

var rotateCcw = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
  <path d="M3 3v5h5" />`)
})

func RotateCcw() *ui.SVG { return rotateCcw() }

var scan = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M3 7V5a2 2 0 0 1 2-2h2" />
  <path d="M17 3h2a2 2 0 0 1 2 2v2" />
  <path d="M21 17v2a2 2 0 0 1-2 2h-2" />
  <path d="M7 21H5a2 2 0 0 1-2-2v-2" />`)
})

func Scan() *ui.SVG { return scan() }

var search = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="m21 21-4.34-4.34" />
  <circle cx="11" cy="11" r="8" />`)
})

func Search() *ui.SVG { return search() }

var searchX = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="m13.5 8.5-5 5" />
  <path d="m8.5 8.5 5 5" />
  <circle cx="11" cy="11" r="8" />
  <path d="m21 21-4.3-4.3" />`)
})

func SearchX() *ui.SVG { return searchX() }

var settings = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915" />
  <circle cx="12" cy="12" r="3" />`)
})

func Settings() *ui.SVG { return settings() }

var square = sync.OnceValue(func() *ui.SVG { return strokeIcon(`<rect width="18" height="18" x="3" y="3" rx="2" />`) })

func Square() *ui.SVG { return square() }

var terminal = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M12 19h8" />
  <path d="m4 17 6-6-6-6" />`)
})

func Terminal() *ui.SVG { return terminal() }

var timer = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<line x1="10" x2="14" y1="2" y2="2" />
  <line x1="12" x2="15" y1="14" y2="11" />
  <circle cx="12" cy="14" r="8" />`)
})

func Timer() *ui.SVG { return timer() }

var triangleAlert = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3" />
  <path d="M12 9v4" />
  <path d="M12 17h.01" />`)
})

func TriangleAlert() *ui.SVG { return triangleAlert() }

var typeIcon = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M12 4v16" />
  <path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2" />
  <path d="M9 20h6" />`)
})

func Type() *ui.SVG { return typeIcon() }

var undo2 = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M9 14 4 9l5-5" />
  <path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5a5.5 5.5 0 0 1-5.5 5.5H11" />`)
})

func Undo2() *ui.SVG { return undo2() }

var x = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M18 6 6 18" />
  <path d="m6 6 12 12" />`)
})

func X() *ui.SVG { return x() }

var zap = sync.OnceValue(func() *ui.SVG {
	return strokeIcon(`<path d="M15.914 4a1.5 1.5 0 00-2.474-1.561l-9 9A1.5 1.5 0 005.5 14h4.002a.5.5 0 01.471.666L8.086 20a1.5 1.5 0 002.475 1.56l9-9A1.5 1.5 0 0018.5 10h-3.997a.5.5 0 01-.472-.667z" />`)
})

func Zap() *ui.SVG { return zap() }

func strokeIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}
