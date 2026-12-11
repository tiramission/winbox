package winapi

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func InstalledUninstaller() (string, error) {
	const record = `Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.tiramission.winbox`
	key, err := registry.OpenKey(registry.CURRENT_USER, record, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer key.Close()
	directory, _, err := key.GetStringValue("InstallLocation")
	if err != nil {
		return "", err
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return uninstallerForInstall(filepath.Dir(executable), directory)
}

func uninstallerForInstall(runningDirectory, installedDirectory string) (string, error) {
	if !filepath.IsAbs(installedDirectory) {
		return "", os.ErrNotExist
	}
	running, err := os.Stat(runningDirectory)
	if err != nil {
		return "", err
	}
	installed, err := os.Stat(installedDirectory)
	if err != nil {
		return "", err
	}
	if !installed.IsDir() || !os.SameFile(running, installed) {
		return "", os.ErrNotExist
	}
	path := filepath.Join(installedDirectory, "Uninstall.exe")
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	return path, nil
}
