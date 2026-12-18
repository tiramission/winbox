package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAppRefreshUsesSecondsOnly(t *testing.T) {
	if DefaultAppRefreshSeconds != 30 {
		t.Fatalf("default = %d, want 30", DefaultAppRefreshSeconds)
	}
	if !reflect.DeepEqual(AppRefreshChoices, []int{10, 30}) {
		t.Fatalf("choices = %v, want [10 30]", AppRefreshChoices)
	}
	for input, want := range map[int]int{10: 10, 30: 30, 0: 30, 60: 30, 5 * 60: 30, 24 * 60 * 60: 30} {
		if got := NormalizeAppRefreshSeconds(input); got != want {
			t.Errorf("NormalizeAppRefreshSeconds(%d) = %d, want %d", input, got, want)
		}
	}
	if got := AppRefreshLabel(10); got != "10 秒" {
		t.Errorf("label(10) = %q", got)
	}
	if got := AppRefreshLabel(24 * 60 * 60); got != "30 秒" {
		t.Errorf("label(86400) = %q, want fallback 30 秒", got)
	}
}

func TestLoadNormalizesLegacyAppRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	preferences, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if preferences.AppRefreshSeconds != 30 {
		t.Fatalf("fresh install refresh = %d, want 30", preferences.AppRefreshSeconds)
	}
	for _, tc := range []struct {
		content string
		want    int
	}{
		{`{"appRefreshSeconds":10}`, 10},
		{`{"appRefreshSeconds":3600}`, 30},
		{`{"appRefreshHours":1}`, 30},
	} {
		if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		preferences, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if preferences.AppRefreshSeconds != tc.want {
			t.Errorf("Load(%s) refresh = %d, want %d", tc.content, preferences.AppRefreshSeconds, tc.want)
		}
	}
}
