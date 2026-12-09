package icons

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

var winBoxMark = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" fill="currentColor">
  <path d="M398 694H324a92 92 0 0 1-92-92V328a92 92 0 0 1 92-92h274a92 92 0 0 1 92 92v74h-60v-56a50 50 0 0 0-50-50H342a50 50 0 0 0-50 50v238a50 50 0 0 0 50 50h56z"/>
  <rect x="448" y="452" width="364" height="308" rx="86"/>
</svg>`))
})

func WinBoxMark() *ui.SVG { return winBoxMark() }
