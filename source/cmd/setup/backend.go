package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const userDataFolder = "WinBox"

type setupRequest struct {
	uninstall bool
	backend   string
	directory string
}

func parseRequest(args []string) (setupRequest, error) {
	if len(args) != 3 || (args[0] != "install" && args[0] != "uninstall") || !filepath.IsAbs(args[1]) {
		return setupRequest{}, fmt.Errorf("无效的安装器参数")
	}
	directory, err := installDirectory(args[2])
	if err != nil {
		return setupRequest{}, err
	}
	request := setupRequest{uninstall: args[0] == "uninstall", backend: filepath.Clean(args[1]), directory: directory}
	if request.uninstall && !strings.EqualFold(request.backend, filepath.Join(directory, "Uninstall.exe")) {
		return setupRequest{}, fmt.Errorf("卸载程序与安装目录不匹配")
	}
	return request, nil
}

func installDirectory(value string) (string, error) {
	directory := filepath.Clean(strings.TrimSpace(value))
	if !filepath.IsAbs(directory) || filepath.Dir(directory) == directory || strings.ContainsAny(directory, "\"\r\n") {
		return "", fmt.Errorf("请选择有效的安装目录")
	}
	return directory, nil
}

func removeUserData(configDirectory string) error {
	if !filepath.IsAbs(configDirectory) {
		return fmt.Errorf("无法定位用户数据目录")
	}
	root, err := os.OpenRoot(configDirectory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(userDataFolder)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("用户数据路径不是普通目录")
	}
	return root.RemoveAll(userDataFolder)
}

func (request setupRequest) run(desktop bool) error {
	backend := request.backend
	options := "/S"
	if request.uninstall {
		scratch, err := os.MkdirTemp("", "winbox-uninstall-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		payload, err := os.ReadFile(backend)
		if err != nil {
			return err
		}
		backend = filepath.Join(scratch, "Uninstall.exe")
		if err := os.WriteFile(backend, payload, 0o700); err != nil {
			return err
		}
		options += " _?=" + request.directory
	} else {
		if desktop {
			options += " /WINBOXDESKTOP"
		}
		options += " /D=" + request.directory
	}
	command := exec.Command(backend)
	command.Dir = filepath.Dir(os.Args[0])
	command.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       syscall.EscapeArg(backend) + " " + options,
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	if err := command.Run(); err != nil {
		return fmt.Errorf("安装引擎返回错误：%w", err)
	}
	if request.uninstall {
		if _, err := os.Stat(request.backend); !os.IsNotExist(err) {
			return fmt.Errorf("卸载后仍无法确认程序已移除")
		}
	} else {
		for _, name := range []string{"WinBox.exe", "Uninstall.exe"} {
			if _, err := os.Stat(filepath.Join(request.directory, name)); err != nil {
				return fmt.Errorf("安装后未找到 %s", name)
			}
		}
	}
	return nil
}
