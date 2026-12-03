package update

import (
	"runtime"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v0.1.15", "0.1.14", true},
		{"0.1.15", "v0.1.14", true},
		{"v0.2.0", "v0.1.99", true},
		{"v1.0.0", "v0.9.9", true},
		{"v0.1.14", "0.1.14", false},
		{"v0.1.13", "v0.1.14", false},
		{"v0.1.9", "v0.1.10", false},
		{"garbage", "0.1.14", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.tag, c.cur); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.tag, c.cur, got, c.want)
		}
	}
}

func TestAssetURL(t *testing.T) {
	rel := &Release{TagName: "v9.9.9"}
	rel.Assets = []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	}{
		{"evyr", "https://example.com/evyr"},
		{"evyr.exe", "https://example.com/evyr.exe"},
	}
	got := rel.AssetURL()
	want := "evyr"
	if runtime.GOOS == "windows" {
		want = "evyr.exe"
	}
	if got != "https://example.com/"+want {
		t.Errorf("AssetURL() = %q, want %q", got, "https://example.com/"+want)
	}
}
