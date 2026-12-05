package docker

import "testing"

func TestParseBytesReadsDockerUnits(t *testing.T) {
	for text, want := range map[string]int64{
		"0B":      0,
		"512B":    512,
		"1.5kB":   1500,
		"2MiB":    2 << 20,
		" 1.5GiB": 3 << 29,
		"3GB":     3e9,
		"--":      0,
		"12XB":    0,
	} {
		if got := ParseBytes(text); got != want {
			t.Errorf("ParseBytes(%q) = %d, want %d", text, got, want)
		}
	}
}
