package ui

import (
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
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

func TestViewLineCountMatchesHeight(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewHome
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
	a.queue = []subsonic.Song{*a.current}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	out := m.(*App).View()
	lines := strings.Split(stripA(out), "\n")
	if len(lines) != 30 {
		t.Fatalf("expected 30 lines, got %d", len(lines))
	}
}

func TestBarButtonsClickCoordinates(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewHome
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
	a.queue = []subsonic.Song{*a.current, {ID: "s2", Title: "T2", Artist: "A", Duration: 50}}
	a.queuePos = 1
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app := m.(*App)
	_ = app.View()

	barY := 30 - 3
	var prev, play, next *click
	for i := range app.clicks {
		c := &app.clicks[i]
		switch c.kind {
		case ckBtnPrev:
			prev = c
		case ckBtnPlay:
			play = c
		case ckBtnNext:
			next = c
		default:
			continue
		}
		if c.y0 != barY || c.y1 != barY+1 {
			t.Fatalf("button click rows [%d,%d), want [%d,%d)", c.y0, c.y1, barY, barY+1)
		}
		if c.x0 < 0 || c.x1 > 100 {
			t.Fatalf("button zone out of screen: [%d,%d)", c.x0, c.x1)
		}
	}
	if prev == nil || play == nil || next == nil {
		t.Fatalf("missing button clicks: %+v", app.clicks)
	}
	if prev.x0 > play.x0 || play.x0 > next.x0 {
		t.Fatalf("buttons out of order: prev=%v play=%v next=%v", *prev, *play, *next)
	}

	w := app.contentWidth()
	cx := (w - 8) / 2
	glyphX := cx - 1
	if glyphX < prev.x0 || glyphX >= prev.x1 {
		t.Fatalf("first button glyph at x=%d outside prev zone [%d,%d)", glyphX, prev.x0, prev.x1)
	}
	hit := func(x, y int) *click {
		for i := range app.clicks {
			c := &app.clicks[i]
			if x >= c.x0 && x < c.x1 && y >= c.y0 && y < c.y1 {
				return c
			}
		}
		return nil
	}
	for x := play.x0; x < play.x1; x++ {
		if c := hit(x, barY); c == nil || c.kind != ckBtnPlay {
			t.Fatalf("x=%d does not hit play zone", x)
		}
	}
	for x := next.x0; x < next.x1; x++ {
		if c := hit(x, barY); c == nil || c.kind != ckBtnNext {
			t.Fatalf("x=%d does not hit next zone", x)
		}
	}
}

func TestSeekOpenerUsesRangeForMP3(t *testing.T) {
	var gotRange string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			gotRange = r.Header.Get("Range")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte{0xFF, 0xFB, 0x90, 0x00})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a := NewApp(nil, subsonic.New(srv.URL, "u", "p"), nil, nil)
	song := &subsonic.Song{ID: "s1", Suffix: "mp3", BitRate: 128, Duration: 200}
	opener := a.openStreamOpener(song)
	rc, err := opener(10)
	if err != nil {
		t.Fatalf("opener error = %v", err)
	}
	defer rc.Close()
	if gotRange != "bytes=160000-" {
		t.Fatalf("expected Range bytes=160000-, got %q", gotRange)
	}
	buf := make([]byte, 4)
	if _, err := rc.Read(buf); err != nil {
		t.Fatalf("read through sync reader: %v", err)
	}
	if buf[0] != 0xFF || buf[1] != 0xFB {
		t.Fatalf("sync bytes not surfaced: %v", buf)
	}
}

func TestSeekOpenerFallsBackToTranscode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a := NewApp(nil, subsonic.New(srv.URL, "u", "p"), nil, nil)
	song := &subsonic.Song{ID: "s1", Suffix: "mp3", BitRate: 128, Duration: 200}
	opener := a.openStreamOpener(song)
	rc, err := opener(10)
	if err != nil {
		t.Fatalf("opener error = %v", err)
	}
	rc.Close()
}

func TestShiftVolumeKeys(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.showLogin = false
	a.volume = 50

	a.handleKey(tea.KeyMsg{Type: tea.KeyShiftUp})
	if a.volume != 51 {
		t.Fatalf("shift+up volume = %d, want 51", a.volume)
	}
	a.handleKey(tea.KeyMsg{Type: tea.KeyShiftDown})
	if a.volume != 50 {
		t.Fatalf("shift+down volume = %d, want 50", a.volume)
	}
	a.handleKey(tea.KeyMsg{Type: tea.KeyShiftUp})
	if a.volume != 51 {
		t.Fatalf("shift+up again volume = %d, want 51", a.volume)
	}
	a.handleKey(tea.KeyMsg{Type: tea.KeyShiftDown})
	if a.volume != 50 {
		t.Fatalf("shift+down again volume = %d, want 50", a.volume)
	}

	a.handleKey(tea.KeyMsg{Type: tea.KeyUp})
	if a.volume != 50 {
		t.Fatalf("plain up must not change volume, got %d", a.volume)
	}
}

func TestSettingsThemeClickRows(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewSettings
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app := m.(*App)
	out := app.View()
	lines := strings.Split(stripA(out), "\n")
	for _, c := range app.clicks {
		if c.kind != ckTheme {
			continue
		}
		if c.y0 >= len(lines) {
			t.Fatalf("theme click row %d outside view", c.y0)
		}
		if !strings.Contains(lines[c.y0], themes[c.idx].Name) {
			t.Fatalf("theme %q zone row %d does not match text: %q", themes[c.idx].Name, c.y0, lines[c.y0])
		}
	}
}

func TestDetailSongClickRows(t *testing.T) {
	data := testPNG(300, 300, color.RGBA{R: 10, G: 200, B: 40, A: 255})
	art, _ := renderCover(data, 24)
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 40
	a.showLogin = false
	a.view = viewAlbumDetail
	a.detailAlbum = &subsonic.Album{ID: "x", CoverArt: "cv", Title: "Playlist X", Artist: "Me", SongCount: 5, Duration: 900}
	a.detailKind = "playlist"
	a.covers["cv"] = art
	for i := 0; i < 5; i++ {
		a.songs = append(a.songs, subsonic.Song{ID: string(rune('a' + i)), Title: fmt.Sprintf("Track %d", i), Artist: "Art", Duration: 100})
	}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	app := m.(*App)
	out := app.View()
	lines := strings.Split(stripA(out), "\n")
	songZones := 0
	for _, c := range app.clicks {
		if c.kind != ckSong {
			continue
		}
		songZones++
		if c.y0 >= len(lines) {
			t.Fatalf("song click row %d outside view", c.y0)
		}
		want := fmt.Sprintf("Track %d", c.idx)
		if !strings.Contains(lines[c.y0], want) {
			t.Fatalf("song %q zone row %d does not match text: %q", want, c.y0, lines[c.y0])
		}
	}
	if songZones != 5 {
		t.Fatalf("expected 5 song zones, got %d", songZones)
	}
}
