package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

func (c *capture) saveCapture(s *selection) {
	if c.active != s || s.toolbar == nil || s.region.Empty() || s.delay != nil || s.dialogOpen || s.dragging {
		return
	}
	c.commitText(s)
	s.dialogOpen = true
	parent := s.toolbar
	pixels := s.outputImage()
	s.hideDesktopOverlays()
	parent.SetAlwaysOnTop(false)
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: parent, Title: "保存截图为 PNG",
			DefaultPath: "WinBox-" + time.Now().Format("20060102-150405") + ".png",
			Filters:     []mygo.FileFilter{{Name: "PNG 图片", Extensions: []string{"png"}}},
		})
		if err == nil && path != "" {
			err = writeCapturePNG(path, pixels)
		}
		mygo.RunOnMain(func() {
			if c.active != s {
				return
			}
			s.dialogOpen = false
			if err != nil {
				s.problem = "保存失败：" + err.Error()
				s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
			} else if path != "" {
				c.closeSelection()
				if c.feedback != nil {
					c.feedback("已保存截图")
				}
				return
			}
			parent.SetAlwaysOnTop(true)
			c.resumeCapture(s)
		})
	}()
}

func writeCapturePNG(path string, pixels image.Image) error {
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		return fmt.Errorf("文件名需要以 .png 结尾")
	}
	// Encode beside the destination so a failed write leaves any existing
	// file intact. The system dialog confirms replacement before returning.
	file, err := os.CreateTemp(filepath.Dir(path), ".winbox-capture-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = png.Encode(file, pixels)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (c *capture) requestReselect(s *selection) {
	if c.active != s || s.toolbar == nil || s.delay != nil || s.dialogOpen || s.dragging {
		return
	}
	if len(s.annotations) == 0 && len(s.redo) == 0 && s.text == nil {
		c.reselect(s)
		return
	}
	s.confirmReselect.Set(true)
}

func cropFrames(region image.Rectangle, frames []screenFrame) *image.RGBA {
	result := image.NewRGBA(image.Rectangle{Max: region.Size()})
	for _, f := range frames {
		source := region.Intersect(f.bounds)
		if !source.Empty() {
			draw.Draw(result, source.Sub(region.Min), f.pixels, source.Min, draw.Src)
		}
	}
	return result
}

func (c *capture) finishCapture(s *selection) {
	if c.active != s || s.delay != nil || s.dialogOpen {
		return
	}
	if s.region.Empty() || s.dragging && !s.adjusting {
		c.closeSelection()
		return
	}
	c.copy(s)
}

func (c *capture) copy(s *selection) {
	if c.active != s || s.delay != nil || s.dialogOpen || s.region.Empty() {
		return
	}
	c.commitText(s)
	var data bytes.Buffer
	err := png.Encode(&data, s.outputImage())
	if err == nil {
		err = mygo.Clipboard.WriteImage(data.Bytes())
	}
	if err != nil {
		s.problem = "复制失败，请重试。"
		c.positionToolbar(s)
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
		return
	}
	c.closeSelection()
}
