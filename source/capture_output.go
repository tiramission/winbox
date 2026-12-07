package main

import (
	"fmt"
	"image"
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
