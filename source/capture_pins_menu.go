package main

import (
	"fmt"

	"github.com/egoist/mygo"
)

func (c *capture) showPinWindow(pin *pinWindow) {
	if pin.window.IsDestroyed() {
		return
	}
	pin.setClickThrough(false)
	pin.window.SetAlwaysOnTop(false)
	pin.window.SetAlwaysOnTop(true)
	pin.window.ShowInactive()
}

func (c *capture) pinActions(pin *pinWindow, fromTray bool) []*mygo.MenuItem {
	label := "开启鼠标穿透"
	if pin.through.Peek() {
		label = "恢复鼠标操作"
	} else if fromTray {
		label = "显示此贴图"
	}
	return []*mygo.MenuItem{
		{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) {
			if pin.window.IsDestroyed() {
				return
			}
			if fromTray || pin.through.Peek() {
				c.showPinWindow(pin)
			} else {
				pin.setClickThrough(true)
			}
			if c.changed != nil {
				c.changed()
			}
		}},
		{Label: "关闭此贴图", Click: func(*mygo.MenuItem, *mygo.Window) {
			if !pin.window.IsDestroyed() {
				pin.window.Destroy()
			}
		}},
	}
}

func (c *capture) pinsMenu() *mygo.MenuItem {
	items := []*mygo.MenuItem{
		{Label: "显示全部", Click: func(*mygo.MenuItem, *mygo.Window) { c.showPins() }},
		{Label: "关闭全部", Click: func(*mygo.MenuItem, *mygo.Window) { c.closePins() }},
	}
	if len(c.pins) != 0 {
		items = append(items, &mygo.MenuItem{Type: mygo.MenuItemSeparator})
	}
	for _, pin := range c.pins {
		label := fmt.Sprintf("贴图 %d · %d × %d", pin.id, pin.size.X, pin.size.Y)
		if pin.through.Peek() {
			label += " · 穿透"
		}
		items = append(items, &mygo.MenuItem{Label: label, Submenu: c.pinActions(pin, true)})
	}
	return &mygo.MenuItem{ID: "pins", Label: "贴图", Subtitle: fmt.Sprintf("%d 张", len(c.pins)),
		Disabled: len(c.pins) == 0, Submenu: items}
}
