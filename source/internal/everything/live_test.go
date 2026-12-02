package everything

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLiveInstall downloads the pinned archives and installs them. It runs
// only with WINBOX_EVERYTHING_LIVE=1 because it needs the network.
func TestLiveInstall(t *testing.T) {
	if os.Getenv("WINBOX_EVERYTHING_LIVE") != "1" {
		t.Skip("set WINBOX_EVERYTHING_LIVE=1 to download and verify the pinned archives")
	}
	dir := t.TempDir()
	manager := New(dir)
	for index := range Components {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		err := manager.Install(ctx, index, nil)
		cancel()
		if err != nil {
			t.Fatalf("install %s: %v", Components[index].Name, err)
		}
	}
	snap := manager.Snapshot()
	t.Logf("everything=%+v es=%+v", snap.Everything, snap.ES)
	if snap.Everything.State != StateInstalled || snap.ES.State != StateInstalled {
		t.Fatalf("not installed: %#v", snap)
	}
	if snap.Everything.Version != Components[0].Version {
		t.Fatalf("everything version %q, want %q", snap.Everything.Version, Components[0].Version)
	}
	if snap.ES.Version != Components[1].Version {
		t.Fatalf("es version %q, want %q", snap.ES.Version, Components[1].Version)
	}
	if _, err := os.Stat(filepath.Join(dir, "Everything.ini")); err != nil {
		t.Fatalf("preset ini: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, ".download")); len(entries) != 0 {
		t.Fatalf("scratch directory left behind: %v", entries)
	}
}

// TestLiveHostAndQuery starts Everything through the host helper, queries it
// and stops it, so the process lifecycle is exercised on a real install.
func TestLiveHostAndQuery(t *testing.T) {
	if os.Getenv("WINBOX_EVERYTHING_LIVE") != "1" {
		t.Skip("set WINBOX_EVERYTHING_LIVE=1 to run the host against a real install")
	}
	dir := t.TempDir()
	manager := New(dir)
	for index := range Components {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		err := manager.Install(ctx, index, nil)
		cancel()
		if err != nil {
			t.Fatalf("install %s: %v", Components[index].Name, err)
		}
	}

	done := make(chan error, 1)
	go func() { done <- runHost(dir, uint32(os.Getpid()), "") }()

	deadline := time.Now().Add(30 * time.Second)
	var version string
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		found, err := manager.Version(ctx)
		cancel()
		if err == nil {
			version = found
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if version == "" {
		t.Fatal("Everything did not answer through the host")
	}
	t.Logf("hosted everything version %s", version)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if _, err := manager.Count(ctx); err != nil {
		t.Errorf("index count: %v", err)
	}
	if _, err := manager.Search(ctx, "AGENTS.md", 3, false); err != nil {
		t.Errorf("search: %v", err)
	}
	cancel()

	stopping := time.Now()
	if err := os.WriteFile(filepath.Join(dir, stopRequest), []byte("stop"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("host: %v", err)
		}
		t.Logf("host finished %s after the stop request", time.Since(stopping).Round(time.Millisecond))
	case <-time.After(10 * time.Second):
		t.Fatal("the host did not finish after a stop request")
	}
	if instanceRunning(context.Background(), filepath.Join(dir, "es.exe")) {
		t.Fatal("Everything is still running after the host stopped")
	}
	if _, err := os.Stat(filepath.Join(dir, hostMarker)); !os.IsNotExist(err) {
		t.Fatal("the host marker was left behind")
	}
}
