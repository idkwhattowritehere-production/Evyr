package ui

import (
	"image/color"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/navidrome-tui/internal/subsonic"
)

func stripA(s string) string {
	var b []byte
	inEsc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inEsc {
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				inEsc = false
			}
			continue
		}
		if c == 0x1b {
			inEsc = true
			continue
		}
		b = append(b, c)
	}
	return string(b)
}

func TestDetailHeaderAlignment(t *testing.T) {
	data := testPNG(300, 300, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	art, _ := renderCover(data, 24)
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.covers["cv"] = art
	a.detailAlbum = &subsonic.Album{ID: "x", CoverArt: "cv", Title: "FINAL BREATHE", Artist: "Fr0Da", Year: 2020, SongCount: 8, Duration: 1800}
	a.detailKind = "album"
	out := a.renderDetail(26)
	lines := strings.Split(stripA(out), "\n")
	for i := 0; i < 3; i++ {
		l := lines[i]
		if !strings.HasPrefix(l, "  ") || !strings.Contains(l, "▀") {
			t.Fatalf("line %d missing cover: %q", i, l)
		}
		runes := func(sub string) int {
			idx := strings.Index(l, sub)
			if idx < 0 {
				return -1
			}
			return len([]rune(l[:idx]))
		}
		if i == 0 && runes("FINAL") != 2+24+3 {
			t.Fatalf("title gap wrong: %q", l)
		}
		if i == 1 && runes("Fr0Da") != 2+24+3 {
			t.Fatalf("artist not aligned with title: %q", l)
		}
		if i == 2 && runes("2020") != 2+24+3 {
			t.Fatalf("info not aligned: %q", l)
		}
	}
}

func TestSidebarHighlightsCurrentView(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewArtists
	a.artists = []subsonic.Artist{{ID: "1", Name: "Someone"}}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	out := m.(*App).View()
	stripped := stripA(out)
	if !strings.Contains(stripped, "2 Artists") {
		t.Fatal("artists nav missing")
	}
	nav := strings.Split(stripA(a.renderSidebar(20)), "\n")
	if !strings.Contains(nav[2], "Home") || !strings.Contains(nav[3], "Artists") {
		t.Fatalf("nav lines wrong: %q %q", nav[2], nav[3])
	}
}

func TestSearchSongTilesMultiplePerRow(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 34
	a.view = viewSearch
	a.albums = nil
	for i := 0; i < 7; i++ {
		a.songs = append(a.songs, subsonic.Song{ID: string(rune('a' + i)), Title: "Song", Artist: "Art", Duration: 100})
	}
	out := a.renderSearch(30)
	lines := strings.Split(stripA(out), "\n")
	tilesInRow := 0
	for _, l := range lines {
		if strings.Contains(l, "Art  1:40") {
			n := strings.Count(l, "1:40")
			if n > tilesInRow {
				tilesInRow = n
			}
		}
	}
	if tilesInRow < 2 {
		t.Fatalf("expected >=2 song tiles side-by-side, got %d:\n%s", tilesInRow, out)
	}
}

func TestSettingsRenderAndApply(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.view = viewSettings
	out := a.renderSettings()
	for _, name := range []string{"gruvbox", "dracula", "nord", "tokyonight"} {
		if !strings.Contains(stripA(out), name) {
			t.Fatalf("theme %s missing", name)
		}
	}
	a.themeCursor = themeIndex("dracula")
	m, cmd := a.dispatchClick(click{kind: ckTheme, idx: a.themeCursor})
	_ = m
	if cmd == nil {
		t.Fatal("expected bg cmd")
	}
	if a.themeIdx != themeIndex("dracula") {
		t.Fatal("theme not applied")
	}
}

func TestMouseClickNav(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewHome
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app := m.(*App)
	_ = app.View()
	mm, cmd := app.handleMouse(tea.MouseMsg{X: 3, Y: 3, Type: tea.MouseLeft, Action: tea.MouseActionPress})
	_ = mm
	if cmd == nil {
		t.Fatal("expected nav switch cmd")
	}
	if app.view != viewArtists {
		t.Fatalf("expected viewArtists after click on nav item 1, got %v", app.view)
	}
}
