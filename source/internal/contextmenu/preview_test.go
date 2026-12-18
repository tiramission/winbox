package contextmenu

import (
	"strings"
	"testing"
)

func TestPreviewSampleTypeChoosesRepresentativeItem(t *testing.T) {
	cases := []struct {
		name  string
		types []string
		want  string
		ok    bool
	}{
		{"folder over file and background", []string{"*", "Directory", "Directory\\Background"}, "Directory", true},
		{"common extension preferred", []string{".3g2", ".jpg", ".png"}, ".jpg", true},
		{"first extension fallback", []string{".3g2", ".webp"}, ".3g2", true},
		{"background folder", []string{"Directory\\Background"}, "Directory\\Background", true},
		{"drive", []string{"Drive"}, "Drive", true},
		{"unsupported", []string{"Network"}, "", false},
	}
	for _, tc := range cases {
		got, ok := previewSampleType(tc.types)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: previewSampleType(%v) = %q, %v; want %q, %v", tc.name, tc.types, got, ok, tc.want, tc.ok)
		}
	}
}

func TestValidPreviewTitleRejectsCorruptText(t *testing.T) {
	for _, value := range []string{"在记事本中编辑", "Bandizip (&B)", "使用 Clipchamp 进行编辑"} {
		if got := validPreviewTitle(value); got != value {
			t.Errorf("validPreviewTitle(%q) = %q", value, got)
		}
	}
	for _, value := range []string{"", "   ", "garbled" + string(rune(6)), strings.Repeat("a", 201)} {
		if got := validPreviewTitle(value); got != "" {
			t.Errorf("validPreviewTitle(%q) = %q, want empty", value, got)
		}
	}
}

func TestPreviewReportsUnsupportedSample(t *testing.T) {
	items, err := Preview(Package{Items: []MenuItem{{Verb: "Sample", CLSID: "", Types: []string{"Network"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Problem != "该适用范围暂不支持预览" {
		t.Fatalf("items = %+v", items)
	}
}
