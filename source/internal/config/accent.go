package config

var AccentColors = []struct {
	Label string
	Value string
}{
	{Label: "默认", Value: ""},
	{Label: "蓝色", Value: "#2864D7"},
	{Label: "青色", Value: "#087E88"},
	{Label: "绿色", Value: "#318146"},
	{Label: "紫色", Value: "#8054CF"},
	{Label: "玫红", Value: "#B94577"},
	{Label: "橙色", Value: "#B65D19"},
}

func NormalizeAccentColor(value string) string {
	for _, choice := range AccentColors {
		if choice.Value == value {
			return value
		}
	}
	return ""
}
