package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/navidrome-tui/internal/subsonic"
)

func TestLoginViewRenders(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.width, a.height = 100, 30
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app := m.(*App)
	view := app.View()
	if !strings.Contains(view, "Navidrome") {
		t.Fatal("login view should show title")
	}
	if !strings.Contains(view, "Server") {
		t.Fatal("login view should show server field")
	}
}

func TestConnectingView(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.width, a.height = 100, 30
	a.connecting = true
	a.login.err = ""
	a.login.submit = false
	view := a.View()
	if !strings.Contains(view, "Connecting") {
		t.Fatal("expected connecting message")
	}
}

func TestMainViewWithTrack(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost:4533", "u", "p"), nil, nil)
	a.width, a.height = 120, 34
	a.showLogin = false
	a.connecting = false
	a.albums = []subsonic.Album{
		{ID: "al-1", Title: "Nightdrive", Artist: "Synth", CoverArt: "al-1", Year: 2021},
		{ID: "al-2", Title: "Sunset", Artist: "Chill", CoverArt: "al-2", Year: 2020},
	}
	a.albumsKind = "newest"
	a.current = &subsonic.Song{ID: "so-1", Title: "Neon Rain", Artist: "Synth", Duration: 213}
	a.duration = 213000000000
	song := *a.current
	a.queue = []subsonic.Song{song}
	a.queuePos = 0
	view := a.View()
	if !strings.Contains(view, "RECENTLY ADDED") {
		t.Fatal("home view expected")
	}
	if !strings.Contains(view, "Neon Rain") {
		t.Fatal("now playing title expected")
	}
}
