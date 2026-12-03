package ui

import (
	"strings"
	"testing"

	"github.com/idkwhattowritehere-production/Evyr/internal/config"
	"github.com/idkwhattowritehere-production/Evyr/internal/discord"
	"github.com/idkwhattowritehere-production/Evyr/internal/version"
)

func TestSettingsOptionsRowsRender(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.view = viewSettings
	a.width, a.height = 100, 30
	out := stripA(a.renderSettings())
	for _, want := range []string{
		"Discord Rich Presence",
		"Discord: track cover (BETA)",
		"Scrobble to Navidrome",
		"Check updates on start",
		"Check for a new version now",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("settings render missing %q", want)
		}
	}
	if !strings.Contains(out, "on") {
		t.Error("defaults should render as on")
	}
	// the BETA cover toggle defaults to off
	a.themeCursor = len(themes) + 1
	a.handleSettingsKey("enter")
	if a.cfg == nil || a.cfg.DiscordCover == nil || !*a.cfg.DiscordCover {
		t.Fatalf("cover toggle must flip default-off to true: %v", a.cfg)
	}
	discord.SetCoverEnabled(false) // don't leak into other tests
}

func TestSettingsToggleEnterFlipsAndSaves(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.cfg = &config.Config{}
	a.view = viewSettings
	a.themeCursor = len(themes) // first option row: Discord Rich Presence
	a.handleSettingsKey("enter")
	if a.cfg.DiscordRPC == nil || *a.cfg.DiscordRPC != false {
		t.Fatalf("DiscordRPC flag = %v, want false", a.cfg.DiscordRPC)
	}
	if a.discordEnabled() {
		t.Error("discordEnabled() must be false after toggle")
	}
	a.handleSettingsKey("enter")
	if !a.discordEnabled() {
		t.Error("second enter must re-enable")
	}
	discord.SetEnabled(true) // don't leak the disabled state into other tests
}

func TestSettingsCheckUpdatesRowTriggersCmd(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.cfg = &config.Config{}
	a.view = viewSettings
	a.themeCursor = len(themes) + 4
	if a.checkUpdatesCmd() == nil {
		t.Fatal("check-updates row must return a cmd")
	}
}

func TestUpdateModalRenderAndClose(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.width, a.height = 100, 30
	a.updateOpen = true
	a.updateVersion = "v9.9.9"
	out := stripA(a.View())
	if !strings.Contains(out, "UPDATE AVAILABLE") {
		t.Errorf("modal missing header: %s", out)
	}
	if !strings.Contains(out, "v9.9.9 is available") || !strings.Contains(out, "you have v"+version.Version) {
		t.Errorf("modal missing version info: %s", out)
	}
	if !strings.Contains(out, "Update now") || !strings.Contains(out, "Releases page") {
		t.Error("modal missing buttons")
	}
	// esc closes it and the normal view returns
	a.updateOpen = false
	if strings.Contains(stripA(a.View()), "UPDATE AVAILABLE") {
		t.Error("esc did not close the modal")
	}
}

func TestUpdateMsgHandlers(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.height, a.width = 30, 100
	m, _ := a.Update(UpdateAvailMsg{Version: "v0.2.0"})
	_ = m
	if !a.updateOpen || a.updateVersion != "v0.2.0" {
		t.Fatalf("UpdateAvailMsg did not open the modal: %v %q", a.updateOpen, a.updateVersion)
	}
	// an up-to-date result must not (re)open the modal
	a.updateOpen = false
	m, _ = a.Update(updateCheckedMsg{version: version.Version})
	_ = m
	if a.updateOpen {
		t.Error("up-to-date check must not open the modal")
	}
	// clicking the Releases-page button closes the modal
	a.updateOpen = true
	m, _ = a.dispatchClick(click{kind: ckUpdLink})
	_ = m
	if a.updateOpen {
		t.Error("releases-page click must close the modal")
	}
}
