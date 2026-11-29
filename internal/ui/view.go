package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	sidebarWidth = 22
	tileWidth    = 24
	barHeight    = 4
)

var (
	accent       = lipgloss.Color("#1DB954")
	dimColor     = lipgloss.Color("243")
	dimStyle     = lipgloss.NewStyle().Foreground(dimColor)
	accentStyle  = lipgloss.NewStyle().Foreground(accent).Bold(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8"))
	selectedSty  = lipgloss.NewStyle().Foreground(lipgloss.Color("#0f110f")).Background(accent)
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffffff"))
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(accent).MarginBottom(0)
	playingStyle = lipgloss.NewStyle().Foreground(accent)
	spinner      = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	navItems     = []string{"Home", "Artists", "Playlists", "Search"}
)

var placeholderCache = map[string]string{}

func (a *App) View() string {
	if a.quitting {
		return ""
	}
	if a.showLogin {
		if a.connecting && a.login.err == "" && !a.login.submit {
			return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center,
				lipgloss.NewStyle().Foreground(accent).Bold(true).Render("♫  Connecting to server "+spinner[a.spinner%len(spinner)]))
		}
		return a.login.view(a.width)
	}

	bodyH := a.height - barHeight - 1
	if bodyH < 5 {
		bodyH = 5
	}
	sidebar := a.renderSidebar(bodyH)
	content := a.renderContent(bodyH)
	body := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, content)
	bar := a.renderBar()
	help := a.renderHelp()

	view := lipgloss.JoinVertical(lipgloss.Left, body, bar, help)
	return lipgloss.NewStyle().MaxWidth(a.width).Render(view)
}

func (a *App) contentWidth() int {
	w := a.width - sidebarWidth - 4
	if w < 20 {
		w = 20
	}
	return w
}

func (a *App) renderSidebar(h int) string {
	var b strings.Builder
	b.WriteString(accentStyle.Render(" ♫ NAVIDROME") + "\n")
	b.WriteString(dimStyle.Render(strings.Repeat("─", sidebarWidth-2)) + "\n")
	for i, item := range navItems {
		num := fmt.Sprintf("%d ", i+1)
		if a.sideCursor == i {
			if a.view == viewKind(i) && i != 3 {
				b.WriteString(accentStyle.Render("▸ "+num+item) + "\n")
			} else {
				b.WriteString(titleStyle.Render("▸ "+num+item) + "\n")
			}
		} else {
			b.WriteString(dimStyle.Render("  "+num+item) + "\n")
		}
	}
	b.WriteString(dimStyle.Render(strings.Repeat("─", sidebarWidth-2)) + "\n")
	if a.current != nil {
		b.WriteString(dimStyle.Render(" NOW") + "\n")
		state := "▶"
		if a.paused {
			state = "⏸"
		}
		b.WriteString(playingStyle.Render(" "+state+" ") + fits(a.current.Title, sidebarWidth-6) + "\n")
		b.WriteString(dimStyle.Render(" "+fits(a.current.Artist, sidebarWidth-6)) + "\n")
	} else {
		b.WriteString(dimStyle.Render(" Nothing playing") + "\n")
	}
	gap := h - strings.Count(b.String(), "\n") - 1
	if gap > 0 {
		b.WriteString(strings.Repeat("\n", gap))
	}
	vol := fmt.Sprintf(" 🔊 %d%%", a.volume)
	b.WriteString(dimStyle.Render(fits(vol, sidebarWidth-2)) + "\n")
	return lipgloss.NewStyle().Width(sidebarWidth).MaxHeight(h).Render(b.String())
}

func (a *App) renderContent(h int) string {
	if a.view == viewAlbumDetail {
		return a.renderDetail(h)
	}
	var header string
	var body string
	switch a.view {
	case viewHome:
		header = headerStyle.Render("  RECENTLY ADDED")
		body = a.renderAlbumGrid()
	case viewArtists:
		header = headerStyle.Render("  ARTISTS")
		body = a.renderArtistList()
	case viewPlaylists:
		header = headerStyle.Render("  PLAYLISTS")
		body = a.renderPlaylistList()
	case viewSearch:
		header = headerStyle.Render("  SEARCH")
		body = a.renderSearch()
	}
	out := header + "\n" + body
	return lipgloss.NewStyle().Width(a.contentWidth()).MaxHeight(h).Render(out)
}

func (a *App) loadingLine() string {
	return "  " + dimStyle.Render("Loading "+spinner[a.spinner%len(spinner)])
}

func (a *App) renderAlbumGrid() string {
	if len(a.albums) == 0 {
		return a.loadingLine()
	}
	cols := a.gridCols()
	rows := (len(a.albums) + cols - 1) / cols

	visible := a.gridVisibleRows()
	if visible < 1 {
		visible = 1
	}
	if a.albumScroll > rows-visible {
		a.albumScroll = rows - visible
	}
	if a.albumScroll < 0 {
		a.albumScroll = 0
	}
	curRow := a.albumCursor / cols
	if curRow < a.albumScroll {
		a.albumScroll = curRow
	}
	if curRow >= a.albumScroll+visible {
		a.albumScroll = curRow - visible + 1
	}

	var out []string
	for r := a.albumScroll; r < rows && r < a.albumScroll+visible; r++ {
		var cells []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cells = append(cells, a.renderCard(idx))
		}
		out = append(out, strings.Join(cells, "   "))
	}
	res := ""
	if a.albumScroll > 0 || a.albumScroll+visible < rows {
		res = "\n" + dimStyle.Render(fmt.Sprintf("  ↓ more (%d/%d)", a.albumCursor+1, len(a.albums)))
	}
	return strings.Join(out, "\n") + res
}

func (a *App) gridVisibleRows() int {
	h := a.height - barHeight - 1 - 2 - 1
	tileH := tileWidth / 2
	perGridRow := tileH + 2
	return h / perGridRow
}

func (a *App) renderCard(idx int) string {
	if idx >= len(a.albums) {
		return strings.Repeat(" ", tileWidth)
	}
	al := a.albums[idx]
	art, ok := a.covers[al.CoverArt]
	if !ok || art == "" {
		art = cachedPlaceholder(al.CoverArt+al.ID, tileWidth)
	}
	selected := idx == a.albumCursor && !a.focusSide
	title := fits(al.Title, tileWidth)
	artist := fits(al.Artist, tileWidth)
	if selected {
		title = selectedSty.Render(title)
	} else {
		title = titleStyle.Render(title)
	}
	artist = dimStyle.Render(artist)
	card := art + "\n" + title + "\n" + artist
	lines := strings.Split(card, "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = " " + lines[i]
	}
	return strings.Join(lines, "\n")
}

func cachedPlaceholder(seed string, cols int) string {
	if s, ok := placeholderCache[seed]; ok {
		return s
	}
	s := placeholderCover(seed, cols)
	placeholderCache[seed] = s
	return s
}

func (a *App) renderArtistList() string {
	if len(a.artists) == 0 {
		return a.loadingLine()
	}
	visible := a.listVisibleRows()
	a.clampScroll(&a.artistScroll, a.artistCursor, len(a.artists), visible)
	var out []string
	for i := a.artistScroll; i < len(a.artists) && i < a.artistScroll+visible; i++ {
		ar := a.artists[i]
		line := fmt.Sprintf("%-2s %s", "", fits(ar.Name, a.contentWidth()-10))
		if a.artistCursor == i && !a.focusSide {
			line = selectedSty.Render(fits(" ▸ "+ar.Name, a.contentWidth()-1))
		} else {
			line = "   " + line
		}
		cnt := dimStyle.Render(fmt.Sprintf("%3d", ar.AlbumCount))
		out = append(out, line+"  "+cnt)
	}
	return strings.Join(out, "\n")
}

func (a *App) renderPlaylistList() string {
	if len(a.playlists) == 0 {
		return a.loadingLine()
	}
	visible := a.listVisibleRows()
	a.clampScroll(&a.plScroll, a.plCursor, len(a.playlists), visible)
	var out []string
	for i := a.plScroll; i < len(a.playlists) && i < a.plScroll+visible; i++ {
		pl := a.playlists[i]
		name := fits(pl.Name, a.contentWidth()-20)
		meta := dimStyle.Render(fmt.Sprintf("%d songs", pl.SongCount))
		if a.plCursor == i && !a.focusSide {
			out = append(out, selectedSty.Render(fits(" ▸ "+name, a.contentWidth()-18))+"  "+meta)
		} else {
			out = append(out, "   "+name+"  "+meta)
		}
	}
	return strings.Join(out, "\n")
}

func (a *App) renderSearch() string {
	var b strings.Builder
	b.WriteString("  " + a.search.View() + "\n\n")

	hasSongs := len(a.songs) > 0
	hasAlbums := len(a.albums) > 0
	if !hasSongs && !hasAlbums {
		if a.search.Value() == "" {
			b.WriteString(dimStyle.Render("  Type to search, enter to run"))
		} else {
			b.WriteString(a.loadingLine())
		}
		return b.String()
	}

	if hasSongs {
		b.WriteString(dimStyle.Render("  SONGS") + "\n")
		visible := a.listVisibleRows() - 4
		if visible < 1 {
			visible = 1
		}
		a.clampScroll(&a.songScroll, a.songCursor, len(a.songs), visible)
		for i := a.songScroll; i < len(a.songs) && i < a.songScroll+visible; i++ {
			s := a.songs[i]
			playing := a.current != nil && a.current.ID == s.ID
			marker := "   "
			if a.searchPane == 0 && a.songCursor == i && !a.focusSide {
				marker = " ▸ "
			}
			title := fits(s.Title, a.contentWidth()-30)
			row := marker + title
			if a.searchPane == 0 && a.songCursor == i && !a.focusSide {
				row = selectedSty.Render(fits(" ▸ "+s.Title, a.contentWidth()-30))
			} else if playing {
				row = "   " + playingStyle.Render(title)
			} else {
				row = "   " + titleStyle.Render(title)
			}
			artist := dimStyle.Render(fits(s.Artist, 20))
			dur := dimStyle.Render(fmt.Sprintf("%3d:%02d", s.Duration/60, s.Duration%60))
			b.WriteString(row + "  " + artist + "  " + dur + "\n")
		}
		b.WriteString("\n")
	}
	if hasAlbums {
		b.WriteString(dimStyle.Render("  ALBUMS") + "\n")
		grid := a.renderAlbumGridForSearch()
		b.WriteString(grid)
	}
	return b.String()
}

func (a *App) renderAlbumGridForSearch() string {
	old := a.albumScroll
	a.albumScroll = 0
	s := a.renderAlbumGrid()
	a.albumScroll = old
	return s
}

func (a *App) renderDetail(h int) string {
	var b strings.Builder
	if a.detailAlbum != nil {
		coverRows := 12
		var art string
		if a.detailAlbum.CoverArt != "" {
			art, _ = a.covers[a.detailAlbum.CoverArt]
		}
		if art == "" {
			art = cachedPlaceholder("detail"+a.detailAlbum.ID, 24)
		}
		meta := titleStyle.Render(fits(a.detailAlbum.Title, a.contentWidth()-30)) + "\n"
		meta += dimStyle.Render(fits(a.detailAlbum.Artist, a.contentWidth()-30)) + "\n"
		info := ""
		if a.detailAlbum.Year > 0 {
			info += fmt.Sprintf("%d · ", a.detailAlbum.Year)
		}
		if a.detailAlbum.SongCount > 0 {
			info += fmt.Sprintf("%d songs · ", a.detailAlbum.SongCount)
		}
		if a.detailAlbum.Duration > 0 {
			info += fmt.Sprintf("%d min", a.detailAlbum.Duration/60)
		}
		meta += dimStyle.Render(info)
		header := lipgloss.JoinHorizontal(lipgloss.Top, art, "   "+meta)
		b.WriteString("  " + header)
		for i := lipgloss.Height(header); i < coverRows+1; i++ {
			b.WriteString("\n")
		}
	}
	b.WriteString(dimStyle.Render("  "+strings.Repeat("─", a.contentWidth()-4)) + "\n")

	if len(a.songs) == 0 {
		b.WriteString(a.loadingLine())
		return lipgloss.NewStyle().MaxHeight(h).Render(b.String())
	}
	visible := h - lipgloss.Height(b.String()) - 2
	if visible < 1 {
		visible = 1
	}
	a.clampScroll(&a.songScroll, a.songCursor, len(a.songs), visible)
	for i := a.songScroll; i < len(a.songs) && i < a.songScroll+visible; i++ {
		s := a.songs[i]
		playing := a.current != nil && a.current.ID == s.ID
		num := fmt.Sprintf("%3d", s.Track)
		if s.Track == 0 {
			num = fmt.Sprintf("%3d", i+1)
		}
		title := fits(s.Title, a.contentWidth()-26)
		var row string
		if a.songCursor == i && !a.focusSide {
			row = selectedSty.Render(fits(" ▸ "+num+". "+s.Title, a.contentWidth()-24))
		} else if playing {
			state := "♪"
			if !a.paused {
				state = "▶"
			}
			row = fmt.Sprintf("  %s %s", playingStyle.Render(state), playingStyle.Render(title))
		} else {
			row = fmt.Sprintf("   %s %s", dimStyle.Render(num), titleStyle.Render(title))
		}
		artist := ""
		if a.detailKind != "album" {
			artist = "  " + dimStyle.Render(fits(s.Artist, 24))
		}
		dur := dimStyle.Render(fmt.Sprintf("%d:%02d", s.Duration/60, s.Duration%60))
		b.WriteString(row + artist + "  " + dur + "\n")
	}
	return lipgloss.NewStyle().MaxHeight(h).Render(b.String())
}

func (a *App) listVisibleRows() int {
	h := a.height - barHeight - 3
	if h < 1 {
		h = 1
	}
	return h
}

func (a *App) clampScroll(scroll *int, cursor, total, visible int) {
	if visible < 1 {
		visible = 1
	}
	if *scroll > cursor {
		*scroll = cursor
	}
	if cursor >= *scroll+visible {
		*scroll = cursor - visible + 1
	}
	if *scroll > total-visible {
		*scroll = total - visible
	}
	if *scroll < 0 {
		*scroll = 0
	}
}

func (a *App) renderBar() string {
	w := a.contentWidth()
	var b strings.Builder
	b.WriteString(dimStyle.Render(strings.Repeat("─", a.width)) + "\n")

	if a.initErr != nil {
		b.WriteString(errorStyle.Render(fits(" ⚠ Audio output unavailable: "+a.initErr.Error()+" (browse only)", w)))
		b.WriteString("\n")
		return b.String()
	}

	if a.current == nil {
		b.WriteString(dimStyle.Render(fits(" Nothing playing — open an album and press enter", w)) + "\n")
		b.WriteString(dimStyle.Render(strings.Repeat(" ", a.width)) + "\n")
		return b.String()
	}

	state := "▶"
	if a.paused {
		state = "⏸"
	}
	title := fits(a.current.Title, w/3)
	artist := fits(a.current.Artist, w/4)
	left := playingStyle.Render(" "+state+" ") + titleStyle.Render(title) + dimStyle.Render(" — "+artist)

	indicators := ""
	if a.shuffle {
		indicators += accentStyle.Render("🔀 ")
	}
	if a.repeat != repeatOff {
		mode := "🔁"
		if a.repeat == repeatOne {
			mode = "🔂"
		}
		indicators += accentStyle.Render(mode + " ")
	}
	queueInfo := dimStyle.Render(fmt.Sprintf("%d/%d", a.queuePos+1, len(a.queue)))
	right := indicators + queueInfo
	gap := w - 3 - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	b.WriteString(fits(left+strings.Repeat(" ", gap)+right, w) + "\n")

	progressW := a.width - 16
	fill := 0.0
	if a.duration > 0 {
		fill = float64(a.position) / float64(a.duration)
	}
	if fill < 0 {
		fill = 0
	}
	if fill > 1 {
		fill = 1
	}
	filled := int(fill * float64(progressW))
	barStr := accentStyle.Render(strings.Repeat("━", filled)) + dimStyle.Render(strings.Repeat("━", progressW-filled))
	pos := fmt.Sprintf(" %d:%02d", int(a.position.Minutes()), int(a.position.Seconds())%60)
	dur := fmt.Sprintf("%d:%02d ", int(a.duration.Minutes()), int(a.duration.Seconds())%60)
	b.WriteString(fits(pos+barStr+dur, a.width) + "\n")
	return b.String()
}

func (a *App) renderHelp() string {
	if a.status != "" {
		return accentStyle.Render(fits(" "+a.status, a.width))
	}
	help := " tab views · enter play · space pause · n/p next/prev · ,/. seek · +/- vol · s shuffle · r repeat · / search · ? help · q quit"
	return dimStyle.Render(fits(help, a.width))
}
