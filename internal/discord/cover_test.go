package discord

import (
	"testing"
	"time"

	"github.com/idkwhattowritehere-production/Evyr/internal/version"
)

func withCoverState(t *testing.T, on bool, url, key string) func() {
	t.Helper()
	SetCoverEnabled(on)
	coverMu.Lock()
	coverURL, coverKey = url, key
	coverMu.Unlock()
	return func() {
		SetCoverEnabled(false)
		coverMu.Lock()
		coverURL, coverKey, coverToken, coverID = "", "", "", ""
		coverMu.Unlock()
	}
}

func TestCoverDisabledKeepsStaticIcon(t *testing.T) {
	cleanup := withCoverState(t, false, "https://relay.example/c1", "art-1")
	defer cleanup()

	_, act := buildActivity(Info{Playing: true, Title: "T", Artist: "A"})
	assets := act.(map[string]any)["assets"].(map[string]any)
	if assets["large_image"] != "icon" {
		t.Errorf("large_image = %v, want icon", assets["large_image"])
	}
	if assets["large_text"] != "Evyr v"+version.Version {
		t.Errorf("large_text = %v, want Evyr v%s", assets["large_text"], version.Version)
	}
}

func TestCoverEnabledUsesRelayURLAndVersionTooltip(t *testing.T) {
	cleanup := withCoverState(t, true, "https://cover-hosting.onrender.com/api/covers/abc", "art-1")
	defer cleanup()

	sig, act := buildActivity(Info{Playing: true, Title: "T", Artist: "A", CoverKey: "art-1"})
	assets := act.(map[string]any)["assets"].(map[string]any)
	if assets["large_image"] != "https://cover-hosting.onrender.com/api/covers/abc" {
		t.Errorf("large_image = %v, want relay URL", assets["large_image"])
	}
	if assets["large_text"] != "Evyr v"+version.Version {
		t.Errorf("large_text = %v, want Evyr v%s", assets["large_text"], version.Version)
	}
	if sig == "off" {
		t.Error("signature must not be off")
	}
}

func TestCoverEnabledWithoutUploadFallsBackToIcon(t *testing.T) {
	cleanup := withCoverState(t, true, "", "art-1")
	defer cleanup()

	_, act := buildActivity(Info{Playing: true, Title: "T", Artist: "A"})
	assets := act.(map[string]any)["assets"].(map[string]any)
	if assets["large_image"] != "icon" {
		t.Errorf("large_image = %v, want icon fallback", assets["large_image"])
	}
	if assets["large_text"] != "Evyr v"+version.Version {
		t.Errorf("large_text = %v, want version tooltip while the feature is on", assets["large_text"])
	}
}

func TestCoverURLChangesSignature(t *testing.T) {
	cleanup := withCoverState(t, true, "", "art-1")
	defer cleanup()

	info := Info{Playing: true, Title: "T", Artist: "A", CoverKey: "art-1"}
	_, act := buildActivity(info)
	base := act.(map[string]any)

	coverMu.Lock()
	coverURL = "https://cover-hosting.onrender.com/api/covers/xyz"
	coverMu.Unlock()
	sig2, act2 := buildActivity(info)
	if sig2 == "off" || act2.(map[string]any)["assets"].(map[string]any)["large_image"] == base["assets"].(map[string]any)["large_image"] {
		t.Error("cover upload must change the activity so Discord gets the new asset")
	}
}

func TestSetCoverDisabledTearsDownToken(t *testing.T) {
	SetCoverEnabled(true)
	coverMu.Lock()
	coverToken, coverURL, coverKey = "tok", "https://x/y", "art-1"
	coverMu.Unlock()

	SetCoverEnabled(false) // triggers the teardown goroutine
	time.Sleep(50 * time.Millisecond)

	coverMu.Lock()
	defer coverMu.Unlock()
	if coverToken != "" || coverURL != "" {
		t.Errorf("state not cleared: token=%q url=%q", coverToken, coverURL)
	}
	if coverEnabled() {
		t.Error("coverEnabled must be false")
	}
}
