package winapi

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUninstallerRequiresMatchingInstallation(t *testing.T) {
	installed := t.TempDir()
	portable := t.TempDir()
	for _, directory := range []string{installed, portable} {
		if err := os.WriteFile(filepath.Join(directory, "Uninstall.exe"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := filepath.Join(installed, "Uninstall.exe")
	if path, err := uninstallerForInstall(installed, installed); err != nil || path != want {
		t.Fatalf("installed uninstaller = %q, %v; want %q", path, err, want)
	}
	if path, err := uninstallerForInstall(portable, installed); !errors.Is(err, os.ErrNotExist) || path != "" {
		t.Fatalf("portable executable resolved an uninstaller: %q, %v", path, err)
	}
	if err := os.Remove(want); err != nil {
		t.Fatal(err)
	}
	if path, err := uninstallerForInstall(installed, installed); !errors.Is(err, os.ErrNotExist) || path != "" {
		t.Fatalf("missing uninstaller reported available: %q, %v", path, err)
	}
}
