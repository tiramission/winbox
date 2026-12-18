package winapi

import "testing"

func TestSplitIconReference(t *testing.T) {
	cases := []struct {
		input string
		file  string
		index int
	}{
		{"C:\\Program Files\\App\\app.exe,-101", "C:\\Program Files\\App\\app.exe", -101},
		{"C:\\Program Files\\App\\app.exe,2", "C:\\Program Files\\App\\app.exe", 2},
		{"C:\\Program Files\\App\\app.exe", "C:\\Program Files\\App\\app.exe", 0},
		{"  \"C:\\App\\icon.ico\"  ", "C:\\App\\icon.ico", 0},
		{"C:\\Dir,WithComma\\app.exe", "C:\\Dir,WithComma\\app.exe", 0},
		{"", "", 0},
	}
	for _, tc := range cases {
		file, index := splitIconReference(tc.input)
		if file != tc.file || index != tc.index {
			t.Errorf("splitIconReference(%q) = %q, %d; want %q, %d", tc.input, file, index, tc.file, tc.index)
		}
	}
}
