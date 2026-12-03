package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/Evyr/internal/lrclib"
	"github.com/idkwhattowritehere-production/Evyr/internal/subsonic"
)

func TestSetCustomColorsDarkBackground(t *testing.T) {
	SetCustomColors("#121212", "#7aa2f7")
	bg, acc := CustomColors()
	if bg != "#121212" || acc != "#7aa2f7" {
		t.Fatalf("colors not stored: %s / %s", bg, acc)
	}
	if customTheme.FG != "#f2f2f2" {
		t.Fatalf("dark bg must pick light fg, got %s", customTheme.FG)
	}
}

func TestSetCustomColorsLightBackground(t *testing.T) {
	SetCustomColors("#f5f5f5", "#1DB954")
	if customTheme.FG != "#1a1a1a" {
		t.Fatalf("light bg must pick dark fg, got %s", customTheme.FG)
	}
	SetCustomColors("#121212", "#1DB954")
}

func TestCustomThemeInThemeList(t *testing.T) {
	idx := themeIndex("custom")
	if idx < 0 || idx >= len(themes) {
		t.Fatalf("custom theme missing from list: %d of %d", idx, len(themes))
	}
	if themes[idx].Name != "custom" {
		t.Fatalf("wrong entry: %+v", themes[idx])
	}
	if themes[len(themes)-1].Name != "custom" {
		t.Fatal("custom theme must be last")
	}
}

func TestCustomSwatchClicks(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 30
	a.view = viewCustom
	a.customBGIdx, a.customAccIdx = 0, 0
	_ = a.renderCustom()

	var bgZone, accZone *click
	for i := range a.clicks {
		if a.clicks[i].kind == ckCustomBG && bgZone == nil {
			bgZone = &a.clicks[i]
		}
		if a.clicks[i].kind == ckCustomAcc && accZone == nil {
			accZone = &a.clicks[i]
		}
	}
	if bgZone == nil || accZone == nil {
		t.Fatalf("swatch click zones missing (bg=%v acc=%v)", bgZone, accZone)
	}
	if bgZone.idx != 0 || accZone.idx != 0 {
		t.Fatalf("zone indexes wrong: %d / %d", bgZone.idx, accZone.idx)
	}
	a.dispatchClick(click{kind: ckCustomBG, idx: 3})
	if a.customBGIdx != 3 {
		t.Fatalf("bg swatch click ignored: %d", a.customBGIdx)
	}
	a.dispatchClick(click{kind: ckCustomAcc, idx: 2})
	if a.customAccIdx != 2 {
		t.Fatalf("accent swatch click ignored: %d", a.customAccIdx)
	}
}

func TestCustomApplyViaKeys(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 30
	a.view = viewCustom
	a.customBGIdx, a.customAccIdx = 2, 4
	a.handleCustomKey("enter")
	bg, acc := CustomColors()
	if bg != bgOptions[2] || acc != accentOptions[4] {
		t.Fatalf("custom apply failed: %s / %s", bg, acc)
	}
	if a.themeIdx != themeIndex("custom") {
		t.Fatal("themeIdx must point at custom")
	}
}

func TestCustomThemeClickOpensEditor(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.view = viewSettings
	_ = a.renderSettings()
	a.dispatchClick(click{kind: ckTheme, idx: themeIndex("custom")})
	if a.view != viewCustom {
		t.Fatalf("click on custom must open editor, got view %v", a.view)
	}
	if !strings.Contains(stripA(a.renderCustom()), "CUSTOM THEME") {
		t.Fatal("custom editor not rendered")
	}
}

func TestNowPlayingKaraokeActiveLine(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 30
	a.view = viewNowPlaying
	a.current = &subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist", Album: "Album", Duration: 200}
	a.lyrics = []lrclib.Line{
		{Time: 0, Text: "one"},
		{Time: 4 * time.Second, Text: "two"},
		{Time: 8 * time.Second, Text: "three"},
		{Time: 12 * time.Second, Text: "four"},
		{Time: 16 * time.Second, Text: "five"},
		{Time: 20 * time.Second, Text: "six"},
		{Time: 24 * time.Second, Text: "seven"},
		{Time: 28 * time.Second, Text: "eight"},
	}
	a.position = 17 * time.Second
	a.lyricsTrackID = "s1"
	win := strings.Join(a.lyricsWindow(6, 40), "\n")
	out := stripA(win)
	if !strings.Contains(out, "five") {
		t.Fatal("active line missing")
	}
	if !strings.Contains(out, "four") || !strings.Contains(out, "six") {
		t.Fatal("window must keep lines around the active one")
	}
	if strings.Contains(out, "one") || strings.Contains(out, "eight") {
		t.Fatal("window must scroll so the active line stays centered")
	}
}

func TestNowPlayingNothingPlaying(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	out := stripA(a.renderNowPlaying())
	if !strings.Contains(out, "Nothing playing") {
		t.Fatalf("empty state missing: %q", out)
	}
}

func TestNowPlayingViewLineCount(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewNowPlaying
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	out := m.(*App).View()
	if lines := strings.Split(stripA(out), "\n"); len(lines) != 30 {
		t.Fatalf("expected 30 lines, got %d", len(lines))
	}
}

func TestLKeyOpensNowPlaying(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewHome
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'L'}})
	if m.(*App).view != viewNowPlaying {
		t.Fatalf("L must open Now Playing, got %v", m.(*App).view)
	}
}

func TestLowercaseLNavigatesGrid(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 100, 30
	a.showLogin = false
	a.view = viewHome
	a.albums = []subsonic.Album{{ID: "1"}, {ID: "2"}}
	a.albumCursor = 0
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if m.(*App).albumCursor != 1 {
		t.Fatalf("lowercase l must move grid cursor right, got %d", m.(*App).albumCursor)
	}
}

func TestNowPlayingNoBorderWithButtons(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 40
	a.showLogin = false
	a.view = viewNowPlaying
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
	a.queue = []subsonic.Song{*a.current, {ID: "s2", Title: "T2", Duration: 50}}
	a.queuePos = 0
	out := stripA(a.renderNowPlaying())
	if strings.Contains(out, "┌") || strings.Contains(out, "│") {
		t.Fatal("now playing must not draw a border")
	}
	if !strings.Contains(out, "⏮") || !strings.Contains(out, "⏭") {
		t.Fatal("transport buttons missing")
	}
	var havePrev, havePlay, haveNext bool
	for _, c := range a.clicks {
		switch c.kind {
		case ckBtnPrev:
			havePrev = true
		case ckBtnPlay:
			havePlay = true
		case ckBtnNext:
			haveNext = true
		}
		if c.y0 < 0 || c.y1 > a.height || c.x0 < 0 || c.x1 > a.width {
			t.Fatalf("button zone out of screen: [%d,%d)x[%d,%d)", c.x0, c.x1, c.y0, c.y1)
		}
	}
	if !havePrev || !havePlay || !haveNext {
		t.Fatal("transport button click zones not registered")
	}
}

func TestNowPlayingLyricsWrappedNotTruncated(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.lyrics = []lrclib.Line{
		{Time: 0, Text: "This is a very long lyric line that definitely will not fit into the lyrics column width at all"},
	}
	a.lyricsTrackID = "s1"
	win := strings.Join(a.lyricsWindow(9, 40), "\n")
	out := stripA(win)
	for _, tail := range []string{"lyric", "column", "width"} {
		if !strings.Contains(out, tail) {
			t.Fatalf("long lyric line was cut off: missing %q in %q", tail, out)
		}
	}
}

func TestWrapText(t *testing.T) {
	got := wrapText("one two three four five", 8)
	joined := strings.Join(got, "|")
	if joined != "one two|three|four|five" {
		t.Fatalf("wrapText = %q", joined)
	}
	long := wrapText(strings.Repeat("x", 25), 10)
	if len(long) != 3 {
		t.Fatalf("hard break failed: %v", long)
	}
	if got := wrapText("", 20); len(got) != 1 || got[0] != "" {
		t.Fatalf("empty wrap = %v", got)
	}
}

func TestNowPlayingLyricsCenteredAndSpaced(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.lyrics = []lrclib.Line{
		{Time: 0, Text: "one"}, {Time: 4 * time.Second, Text: "two"},
		{Time: 8 * time.Second, Text: "three"}, {Time: 12 * time.Second, Text: "four"},
		{Time: 16 * time.Second, Text: "five"}, {Time: 20 * time.Second, Text: "six"},
	}
	a.lyricsTrackID = "s1"
	a.position = 17 * time.Second // active = "five"
	rows := a.lyricsWindow(6, 40) // 6 text lines -> 11 display rows
	if len(rows) != 11 {
		t.Fatalf("display rows = %d, want 11", len(rows))
	}
	if !strings.Contains(stripA(rows[5]), "five") {
		t.Fatalf("active line not centered: %q", stripA(strings.Join(rows, "|")))
	}
	// Double spacing: text rows alternate with blank rows.
	if !strings.Contains(stripA(rows[3]), "four") || rows[4] != "" {
		t.Fatalf("expected blank row between lyric lines: %q", stripA(strings.Join(rows, "|")))
	}
}

func TestNowPlayingProgressBar(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.width, a.height = 120, 40
	a.showLogin = false
	a.view = viewNowPlaying
	a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 200}
	a.duration = 200 * time.Second
	a.position = 50 * time.Second
	out := stripA(a.renderNowPlaying())
	if !strings.Contains(out, "0:50") || !strings.Contains(out, "3:20") {
		t.Fatalf("progress timestamps missing: %q", out)
	}
	if !strings.Contains(out, "━") {
		t.Fatal("progress bar missing")
	}
}

func TestNowPlayingLayoutStableWithLongLyrics(t *testing.T) {
	newApp := func(lyr string) *App {
		a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
		a.width, a.height = 120, 40
		a.showLogin = false
		a.view = viewNowPlaying
		a.current = &subsonic.Song{ID: "s", Title: "T", Artist: "A", Duration: 100}
		a.lyrics = []lrclib.Line{{Time: 0, Text: lyr}, {Time: 5, Text: "next"}}
		a.lyricsTrackID = "s1"
		a.position = 1 * time.Second
		return a
	}
	indent := func(a *App) int {
		out := stripA(a.renderNowPlaying())
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) == "T" {
				return len(line) - len(strings.TrimLeft(line, " "))
			}
		}
		return -1
	}
	short := indent(newApp("hi"))
	long := indent(newApp(strings.Repeat("word ", 24)))
	if short < 0 || long < 0 {
		t.Fatal("title line not found in render")
	}
	if short != long {
		t.Fatalf("cover shifts when a long lyric line plays: short=%d long=%d", short, long)
	}
}
