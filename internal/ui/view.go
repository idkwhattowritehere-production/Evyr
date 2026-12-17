package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/idkwhattowritehere-production/Evyr/internal/subsonic"
	"github.com/idkwhattowritehere-production/Evyr/internal/version"
)

const sidebarWidth = 22

type clickKind int

const (
	ckNav clickKind = iota
	ckAlbum
	ckArtist
	ckPlaylist
	ckSong
	ckBtnPrev
	ckBtnPlay
	ckBtnNext
	ckTheme
	ckSortOption
	ckCustomBG
	ckCustomAcc
	ckToggle
	ckCheckUpd
	ckUpdInstall
	ckUpdLink
	ckPlPlay
	ckPlShuffle
)

type click struct {
	x0, y0, x1, y1 int
	kind           clickKind
	idx            int
}

func (a *App) addClick(x0, y0, x1, y1 int, kind clickKind, idx int) {
	a.clicks = append(a.clicks, click{x0: x0, y0: y0, x1: x1, y1: y1, kind: kind, idx: idx})
}

func (a *App) View() string {
	if a.quitting {
		return ""
	}
	a.clicks = nil

	if a.updateOpen {
		return a.renderUpdateModal()
	}

	if a.sortOpen && len(sortOptions(a.view)) > 0 {
		return a.renderSortModal()
	}

	if a.view == viewNowPlaying {
		return a.renderNowPlaying()
	}

	var view string
	if a.showLogin {
		if a.connecting && a.login.err == "" && !a.login.submit {
			view = lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center,
				lipgloss.NewStyle().Foreground(accent).Bold(true).Render("♫  Connecting to server "+spinner[a.spinner%len(spinner)]))
		} else {
			view = a.login.view(a.width)
		}
	} else {
		bodyH := a.height - 4
		if bodyH < 5 {
			bodyH = 5
		}
		sidebar := a.renderSidebar(bodyH)
		content := a.renderContent(bodyH)
		body := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, content)
		bar := a.renderBar()
		help := a.renderHelp()
		view = lipgloss.JoinVertical(lipgloss.Left, body, bar, help)
	}

	return lipgloss.NewStyle().MaxWidth(a.width).Render(view)
}

func (a *App) contentWidth() int {
	w := a.width - sidebarWidth - 4
	if w < 20 {
		w = 20
	}
	return w
}

func (a *App) computeTileW() int {
	tw := (a.contentWidth() - 8) / 3
	if tw < 14 {
		tw = 14
	}
	if tw > tileWidth {
		tw = tileWidth
	}
	return tw
}

func (a *App) renderSidebar(h int) string {
	var b strings.Builder
	b.WriteString(accentStyle.Render(" ♫ NAVIDROME") + "\n")
	b.WriteString(dimStyle.Render(strings.Repeat("─", sidebarWidth-2)) + "\n")
	for i, item := range navItems {
		clickY := 2 + i
		a.addClick(0, clickY, sidebarWidth, clickY+1, ckNav, i)
		active := a.view
		if active == viewAlbumDetail {
			active = a.prevView
		}
		isActive := active == viewKind(i)
		cursor := "  "
		if a.sideCursor == i {
			cursor = "▸ "
		}
		line := cursor + fmt.Sprintf("%d ", i+1) + item
		switch {
		case a.sideCursor == i && isActive:
			b.WriteString(accentStyle.Render(line) + "\n")
		case a.sideCursor == i:
			b.WriteString(titleStyle.Render(line) + "\n")
		case isActive:
			b.WriteString(accentStyle.Render("  "+fmt.Sprintf("%d ", i+1)+item) + "\n")
		default:
			b.WriteString(dimStyle.Render(line) + "\n")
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
		body = a.renderAlbumGrid(h-2, 1)
	case viewArtists:
		header = headerStyle.Render("  ARTISTS")
		body = a.renderArtistList()
	case viewPlaylists:
		header = headerStyle.Render("  PLAYLISTS")
		body = a.renderPlaylistGrid(h-2, 1)
	case viewTracks:
		header = headerStyle.Render("  TRACKS")
		body = a.renderSongList(a.allSongs, &a.tracksCursor, &a.tracksScroll, h-2, 1)
	case viewSearch:
		header = headerStyle.Render("  SEARCH")
		body = a.renderSearch(h)
	case viewSettings:
		header = headerStyle.Render("  SETTINGS")
		body = a.renderSettings()
	case viewCustom:
		return a.renderCustom()
	}
	out := header + "\n" + body
	return lipgloss.NewStyle().Width(a.contentWidth()).MaxHeight(h).Render(out)
}

func (a *App) loadingLine() string {
	return "  " + dimStyle.Render("Loading "+spinner[a.spinner%len(spinner)])
}

func (a *App) coverFor(artID, fallbackID string, cols, rows int) string {
	art := a.covers[artID]
	if art == "" {
		art = cachedPlaceholder("c"+fallbackID, tileWidth)
	}
	if cols == tileWidth && rows == tileWidth/2 {
		return art
	}
	return cropCover(art, cols, rows)
}

func (a *App) renderAlbumGrid(maxRows, baseY int) string {
	if len(a.albums) == 0 {
		return a.loadingLine()
	}
	tileH := a.tileW / 2
	cols := a.gridCols()
	rows := (len(a.albums) + cols - 1) / cols
	visible := (maxRows + tileH + 1) / (tileH + 3)
	if visible < 1 {
		visible = 1
	}
	a.clampScroll(&a.albumScroll, a.albumCursor/cols, rows, visible)

	var out []string
	for r := a.albumScroll; r < rows && r < a.albumScroll+visible; r++ {
		var cells []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cells = append(cells, a.renderCard(idx))
			if idx < len(a.albums) {
				x0 := sidebarWidth + c*(a.tileW+3)
				y0 := baseY + r*(tileH+3)
				a.addClick(x0, y0, x0+a.tileW+2, y0+tileH+2, ckAlbum, idx)
			}
		}
		out = append(out, joinRow(cells, "   "))
	}
	res := ""
	if a.albumScroll+visible < rows {
		res = "\n" + dimStyle.Render(fmt.Sprintf("  ↓ more (%d/%d)", a.albumCursor+1, len(a.albums)))
	}
	return strings.Join(out, "\n") + res
}

func (a *App) gridCols() int {
	cols := (a.contentWidth() - 6) / (a.tileW + 3)
	if cols < 1 {
		cols = 1
	}
	return cols
}

func (a *App) renderCard(idx int) string {
	if idx >= len(a.albums) {
		return strings.Repeat(" ", a.tileW)
	}
	al := a.albums[idx]
	art := a.coverFor(al.CoverArt, al.ID, a.tileW, a.tileW/2)
	selected := idx == a.albumCursor && !a.focusSide
	title := fits(al.Title, a.tileW)
	artist := fits(al.Artist, a.tileW)
	if selected {
		title = selectedSty.Render(title)
	} else {
		title = titleStyle.Render(title)
	}
	return art + "\n" + title + "\n" + dimStyle.Render(artist)
}

func (a *App) renderArtistList() string {
	if len(a.artists) == 0 {
		return a.loadingLine()
	}
	visible := a.listVisibleRows()
	a.clampScroll(&a.artistScroll, a.artistCursor, len(a.artists), visible)
	var out []string
	for i := a.artistScroll; i < len(a.artists) && i < a.artistScroll+visible; i++ {
		y := 1 + i - a.artistScroll
		a.addClick(sidebarWidth, y, a.width-2, y+1, ckArtist, i)
		ar := a.artists[i]
		name := fits(ar.Name, a.contentWidth()-10)
		meta := dimStyle.Render(fmt.Sprintf("%3d", ar.AlbumCount))
		if a.artistCursor == i && !a.focusSide {
			out = append(out, selectedSty.Render(fits(" ▸ "+ar.Name, a.contentWidth()-1))+"  "+meta)
		} else {
			out = append(out, "   "+name+"  "+meta)
		}
	}
	return strings.Join(out, "\n")
}

func (a *App) renderPlaylistGrid(maxRows, baseY int) string {
	if len(a.playlists) == 0 {
		return a.loadingLine()
	}
	tileH := a.tileW / 2
	cols := a.gridCols()
	rows := (len(a.playlists) + cols - 1) / cols
	visible := (maxRows + tileH + 1) / (tileH + 3)
	if visible < 1 {
		visible = 1
	}
	a.clampScroll(&a.plScroll, a.plCursor/cols, rows, visible)
	var out []string
	for r := a.plScroll; r < rows && r < a.plScroll+visible; r++ {
		var cells []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cells = append(cells, a.renderPlaylistCard(idx))
			if idx < len(a.playlists) {
				x0 := sidebarWidth + c*(a.tileW+3)
				y0 := baseY + r*(tileH+3)
				a.addClick(x0, y0, x0+a.tileW+2, y0+tileH+2, ckPlaylist, idx)
			}
		}
		out = append(out, joinRow(cells, "   "))
	}
	res := ""
	if a.plScroll+visible < rows {
		res = "\n" + dimStyle.Render(fmt.Sprintf("  ↓ more (%d/%d)", a.plCursor+1, len(a.playlists)))
	}
	return strings.Join(out, "\n") + res
}

func (a *App) renderPlaylistCard(idx int) string {
	if idx >= len(a.playlists) {
		return strings.Repeat(" ", a.tileW)
	}
	pl := a.playlists[idx]
	art := a.coverFor(pl.CoverArt, "pl"+pl.ID, a.tileW, a.tileW/2)
	selected := idx == a.plCursor && !a.focusSide
	title := fits(pl.Name, a.tileW)
	sub := fits(fmt.Sprintf("%d songs", pl.SongCount), a.tileW)
	if selected {
		title = selectedSty.Render(title)
	} else {
		title = titleStyle.Render(title)
	}
	return art + "\n" + title + "\n" + dimStyle.Render(sub)
}

func (a *App) renderSongList(songs []subsonic.Song, cursor, scroll *int, maxRows, baseY int) string {
	if len(songs) == 0 {
		return a.loadingLine()
	}
	a.clampScroll(scroll, *cursor, len(songs), maxRows)
	var out []string
	for i := *scroll; i < len(songs) && i < *scroll+maxRows; i++ {
		s := songs[i]
		y := baseY + i - *scroll
		a.addClick(sidebarWidth, y, a.width-2, y+1, ckSong, i)
		playing := a.current != nil && a.current.ID == s.ID
		num := fmt.Sprintf("%3d", s.Track)
		if s.Track == 0 {
			num = fmt.Sprintf("%3d", i+1)
		}
		title := fits(s.Title, a.contentWidth()-30)
		var row string
		if *cursor == i && !a.focusSide {
			row = selectedSty.Render(fits(" ▸ "+num+". "+title, a.contentWidth()-28))
		} else if playing {
			row = " ♪ " + num + ". " + playingStyle.Render(title)
		} else {
			row = "   " + num + ". " + titleStyle.Render(title)
		}
		meta := dimStyle.Render("  " + fits(s.Artist, 22) + " — " + fits(s.Album, 22) + fmt.Sprintf("  %d:%02d", s.Duration/60, s.Duration%60))
		out = append(out, row+meta)
	}
	return strings.Join(out, "\n")
}

func (a *App) renderSearch(h int) string {
	absY := 1
	var b strings.Builder
	b.WriteString("  " + a.search.View() + "\n")
	absY++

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

	songRowsVis := 0
	if hasSongs {
		avail := h - absY
		if hasAlbums {
			avail -= 2 + (a.tileW/2 + 3)
		}
		songRowsVis = avail
		if songRowsVis < 1 {
			songRowsVis = 1
		}
		b.WriteString(dimStyle.Render("  SONGS") + "\n")
		absY++
		b.WriteString(a.renderSongList(a.songs, &a.songCursor, &a.songScroll, songRowsVis, absY))
		absY += songRowsVis
	}
	if hasAlbums {
		b.WriteString("\n" + dimStyle.Render("  ALBUMS") + "\n")
		absY += 2
		b.WriteString(a.renderAlbumGrid(h-absY, absY))
	}
	return b.String()
}

func (a *App) songTileW() int {
	cw := a.contentWidth()
	per := a.songPerRow()
	tw := (cw - 4 - (per-1)*2) / per
	if tw < 12 {
		tw = 12
	}
	return tw
}

func (a *App) songPerRow() int {
	per := (a.contentWidth() - 4) / 26
	if per < 2 {
		per = 2
	}
	return per
}

func (a *App) songTileRows() int {
	return 2
}

func (a *App) songGridRows() int {
	if len(a.songs) == 0 {
		return 0
	}
	return (len(a.songs) + a.songPerRow() - 1) / a.songPerRow()
}

func (a *App) renderSongTiles(maxRows, baseY int) string {
	if len(a.songs) == 0 {
		return ""
	}
	tw := a.songTileW()
	per := a.songPerRow()
	rows := a.songGridRows()
	visible := (maxRows + 1) / (a.songTileRows() + 1)
	if visible < 1 {
		visible = 1
	}
	a.clampScroll(&a.songScroll, a.songCursor/per, rows, visible)

	var out []string
	for r := a.songScroll; r < rows && r < a.songScroll+visible; r++ {
		var cells []string
		for c := 0; c < per; c++ {
			idx := r*per + c
			cells = append(cells, a.renderSongTile(idx, tw))
			if idx < len(a.songs) {
				x0 := sidebarWidth + c*(tw+2)
				y0 := baseY + r*(a.songTileRows()+1)
				a.addClick(x0, y0, x0+tw+1, y0+a.songTileRows(), ckSong, idx)
			}
		}
		out = append(out, joinRow(cells, "  "))
	}
	return strings.Join(out, "\n")
}

func (a *App) renderSongTile(idx int, tw int) string {
	if idx >= len(a.songs) {
		return strings.Repeat(" ", tw)
	}
	s := a.songs[idx]
	selected := a.searchPane == 0 && a.songCursor == idx && !a.focusSide
	playing := a.current != nil && a.current.ID == s.ID
	title := fits(s.Title, tw)
	if selected {
		title = selectedSty.Render(title)
	} else if playing {
		title = playingStyle.Render("▶ " + title)
	} else {
		title = titleStyle.Render(title)
	}
	artist := dimStyle.Render(fits(s.Artist, tw))
	dur := dimStyle.Render(fmt.Sprintf("%d:%02d", s.Duration/60, s.Duration%60))
	return title + "\n" + artist + "  " + dur
}

func (a *App) renderSettings() string {
	var b strings.Builder
	b.WriteString(dimStyle.Render("  Theme — enter to apply, esc to go back") + "\n\n")
	for i, t := range themes {
		y := 3 + i
		a.addClick(sidebarWidth, y, a.width-2, y+1, ckTheme, i)
		swatch := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Render("██") +
			lipgloss.NewStyle().Background(lipgloss.Color(t.BG)).Render("  ")
		name := fmt.Sprintf(" %-12s", t.Name)
		marker := "  "
		if i == a.themeIdx {
			marker = accentStyle.Render("● ")
		}
		cursor := "   "
		if a.themeCursor == i && !a.focusSide {
			cursor = " ▸ "
			name = titleStyle.Render(name)
		} else {
			name = dimStyle.Render(name)
		}
		b.WriteString(cursor + marker + name + " " + swatch + "\n")
	}

	opts := a.settingOptions()
	b.WriteString("\n" + dimStyle.Render("  Options — enter to toggle") + "\n\n")
	for i, o := range opts {
		y := 3 + len(themes) + 3 + i
		if o.kind == settingCheckUpd {
			a.addClick(sidebarWidth, y, a.width-2, y+1, ckCheckUpd, 0)
		} else {
			a.addClick(sidebarWidth, y, a.width-2, y+1, ckToggle, i)
		}
		cursor := "   "
		label := dimStyle.Render(fmt.Sprintf(" %-30s", o.name))
		if a.themeCursor == len(themes)+i && !a.focusSide {
			cursor = " ▸ "
			label = titleStyle.Render(fmt.Sprintf(" %-30s", o.name))
		}
		var value string
		if o.kind == settingCheckUpd {
			value = accentStyle.Render("[ Check updates now ]")
		} else if o.on {
			value = accentStyle.Render("on ")
		} else {
			value = dimStyle.Render("off")
		}
		b.WriteString(cursor + label + " " + value + "\n")
	}
	return b.String()
}

type settingOpt struct {
	name string
	on   bool
	kind settingKind
}

type settingKind int

const (
	settingDiscord settingKind = iota
	settingCover
	settingScrobble
	settingAutoUpdate
	settingCheckUpd
)

func (a *App) settingOptions() []settingOpt {
	return []settingOpt{
		{"Discord Rich Presence", a.discordEnabled(), settingDiscord},
		{"Discord: track cover (BETA)", a.coverEnabled(), settingCover},
		{"Scrobble to Navidrome", a.scrobbling(), settingScrobble},
		{"Check updates on start", a.autoUpdate(), settingAutoUpdate},
		{"Check for a new version now", false, settingCheckUpd},
	}
}

func (a *App) renderUpdateModal() string {
	boxW := 52
	ox := (a.width - boxW) / 2
	if ox < 0 {
		ox = 0
	}
	boxH := 7 + 2 // content lines + border
	oy := (a.height - boxH) / 2
	if oy < 0 {
		oy = 0
	}

	btn := "[ Update now ]"
	btn2 := "[ Releases page ]"
	lines := []string{
		accentStyle.Render(" UPDATE AVAILABLE"),
		"",
		fmt.Sprintf("Evyr %s is available (you have v%s).", a.updateVersion, version.Version),
		"",
		accentStyle.Render(btn) + "   " + dimStyle.Render(btn2),
		"",
		dimStyle.Render(" enter update · u releases page · esc close"),
	}
	for i, l := range lines {
		pad := boxW - 4 - lipgloss.Width(l)
		if pad < 0 {
			pad = 0
		}
		lines[i] = l + strings.Repeat(" ", pad)
	}

	btnRow := oy + 1 + 4 // border + lines[4]
	a.addClick(ox+2, btnRow, ox+2+lipgloss.Width(btn), btnRow+1, ckUpdInstall, 0)
	a.addClick(ox+2+lipgloss.Width(btn)+3, btnRow, ox+2+lipgloss.Width(btn)+3+lipgloss.Width(btn2), btnRow+1, ckUpdLink, 0)

	var b strings.Builder
	b.WriteString(accentStyle.Render("┌"+strings.Repeat("─", boxW-2)+"┐") + "\n")
	for _, l := range lines {
		b.WriteString(accentStyle.Render("│") + " " + l + " " + accentStyle.Render("│") + "\n")
	}
	b.WriteString(accentStyle.Render("└" + strings.Repeat("─", boxW-2) + "┘"))
	box := b.String()
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

func (a *App) renderDetail(h int) string {
	var b strings.Builder
	if a.detailAlbum != nil {
		var metaLines []string
		metaW := a.contentWidth() - 30
		if metaW < 16 {
			metaW = 16
		}
		metaLines = append(metaLines, fits(a.detailAlbum.Title, metaW))
		if a.detailKind != "artist" {
			metaLines = append(metaLines, fits(a.detailAlbum.Artist, metaW))
		}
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
		if info != "" {
			metaLines = append(metaLines, info)
		}

		var artLines []string
		if a.detailKind != "artist" {
			art := a.coverFor(a.detailAlbum.CoverArt, "d"+a.detailAlbum.ID, tileWidth, tileWidth/2)
			artLines = strings.Split(art, "\n")
		}
		headerRows := len(artLines)
		if headerRows == 0 {
			headerRows = len(metaLines)
		}
		for i := 0; i < headerRows; i++ {
			left := "  "
			if i < len(artLines) {
				left = "  " + artLines[i]
			}
			right := ""
			if i < len(metaLines) {
				right = "   " + metaLines[i]
			}
			b.WriteString(left + right + "\n")
		}
	}
	b.WriteString(dimStyle.Render("  "+strings.Repeat("─", a.contentWidth()-4)) + "\n")

	// Playlist detail: one-click "Play playlist" / "Shuffle and play" buttons.
	if a.detailKind == "playlist" && len(a.songs) > 0 {
		btn1 := accentStyle.Render("[ ▶ Play playlist ]")
		btn2 := accentStyle.Render("[ 🔀 Shuffle and play ]")
		// lipgloss.Height counts the trailing "\n", so it equals the 0-based
		// row the buttons will land on (the leading "\n" adds a blank line).
		row := lipgloss.Height(b.String())
		b.WriteString("\n  " + btn1 + "  " + btn2 + "\n")
		x := sidebarWidth + 2
		a.addClick(x, row, x+lipgloss.Width(btn1), row+1, ckPlPlay, 0)
		x += lipgloss.Width(btn1) + 2
		a.addClick(x, row, x+lipgloss.Width(btn2), row+1, ckPlShuffle, 0)
	}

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
		y := lipgloss.Height(b.String()) - 1
		a.addClick(sidebarWidth, y, a.width-2, y+1, ckSong, i)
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
	h := a.height - 4 - 2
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

func (a *App) renderCustom() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("  CUSTOM THEME") + "\n\n")
	b.WriteString(dimStyle.Render("  Background") + "\n")
	swatchW := 12
	{
		var cells []string
		for i, c := range bgOptions {
			sty := lipgloss.NewStyle().Background(lipgloss.Color(c)).Foreground(lipgloss.Color(c))
			label := fmt.Sprintf("%-*s", swatchW, c)
			if i == a.customBGIdx {
				cells = append(cells, accentStyle.Render("\u25b8 "+sty.Render(label)))
			} else {
				cells = append(cells, "  "+sty.Render(label))
			}
		}
		b.WriteString("  " + strings.Join(cells, " ") + "\n\n")
	}
	for i := range bgOptions {
		x0 := sidebarWidth + 2 + i*(swatchW+3)
		a.addClick(x0, 4, x0+swatchW+1, 5, ckCustomBG, i)
	}
	b.WriteString(dimStyle.Render("  Accent") + "\n")
	{
		var cells []string
		for i, c := range accentOptions {
			sty := lipgloss.NewStyle().Foreground(lipgloss.Color(c))
			label := fmt.Sprintf("%-*s", swatchW, c)
			if i == a.customAccIdx {
				cells = append(cells, accentStyle.Render("\u25b8 "+sty.Render(label)))
			} else {
				cells = append(cells, "  "+sty.Render(label))
			}
		}
		b.WriteString("  " + strings.Join(cells, " ") + "\n\n")
	}
	for i := range accentOptions {
		x0 := sidebarWidth + 2 + i*(swatchW+3)
		a.addClick(x0, 7, x0+swatchW+1, 8, ckCustomAcc, i)
	}
	b.WriteString(dimStyle.Render("  ←/→ change · ↑/→ row · enter apply · esc back"))
	return lipgloss.NewStyle().Width(a.contentWidth()).Render(b.String())
}

func (a *App) renderNowPlaying() string {
	if a.current == nil {
		return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center,
			dimStyle.Render("Nothing playing \u2014 open an album and press enter"))
	}
	state := "\u25b6 playing"
	if a.paused {
		state = "\u23f8 paused"
	}
	cols := a.npCols()
	cover := a.npCover(cols)
	coverLines := strings.Split(cover, "\n")

	left := append([]string{}, coverLines...)
	left = append(left, "")
	for _, l := range wrapText(a.current.Title, cols-2) {
		left = append(left, "  "+titleStyle.Render(l))
	}
	for _, l := range wrapText(a.current.Artist, cols-2) {
		left = append(left, "  "+dimStyle.Render(l))
	}
	left = append(left, "  "+dimStyle.Render(state), "")

	// Thin progress bar, as wide as the cover, right above the buttons.
	left = append(left, a.npProgress(cols), "")

	// Transport buttons under the cover (clickable, same handlers as the bar).
	playGlyph := "\u23f8"
	if a.paused {
		playGlyph = "\u25b6"
	}
	btns := "\u23ee  " + playGlyph + "  \u23ed"
	btnPad := (cols - lipgloss.Width(btns)) / 2
	if btnPad < 1 {
		btnPad = 1
	}
	btnLine := strings.Repeat(" ", btnPad) + titleStyle.Render(btns)
	btnIdx := len(left) // row index of the buttons inside the left column
	left = append(left, btnLine)

	lyrW := 46
	if avail := a.width - (cols + 4) - lyrW; avail < 14 {
		lyrW = a.width - (cols + 4) - 14
		if lyrW < 20 {
			lyrW = 20
		}
	}
	right := a.lyricsWindow(11, lyrW)
	// Pad the lyrics column to exactly lyrW cells: a wide active line must not
	// change the block width, or the centered layout (and the cover with it)
	// would shift sideways as the song plays.
	for i, r := range right {
		if pad := lyrW - lipgloss.Width(r); pad > 0 {
			right[i] = r + strings.Repeat(" ", pad)
		}
	}

	gap := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 8)+"\n", len(left)), "\n")
	content := lipgloss.JoinHorizontal(lipgloss.Center,
		strings.Join(left, "\n"), gap, strings.Join(right, "\n"))
	contentLines := strings.Split(content, "\n")

	var lines []string
	lines = append(lines, accentStyle.Render("\u266a NOW PLAYING"))
	lines = append(lines, "")
	lines = append(lines, contentLines...)
	lines = append(lines, "", dimStyle.Render(" esc back \u00b7 L reload lyrics \u00b7 space play/pause \u00b7 n/p skip"))

	// No border: the plain block is centered on screen; the offset is kept so
	// the transport buttons get real click zones.
	bw := 0
	for _, l := range lines {
		if w := lipgloss.Width(l); w > bw {
			bw = w
		}
	}
	bh := len(lines)
	ox := (a.width - bw) / 2
	if ox < 1 {
		ox = 1
	}
	oy := (a.height - bh) / 2
	if oy < 0 {
		oy = 0
	}

	// JoinHorizontal(Center) pads the shorter column on both sides; account
	// for that when locating the buttons row on screen.
	leftPad := 0
	if rh := len(contentLines); rh > len(left) {
		leftPad = (rh - len(left)) / 2
	}
	btnY := oy + 2 + leftPad + btnIdx // header + blank + content offset
	bx := ox + btnPad
	a.addClick(bx-2, btnY, bx+2, btnY+1, ckBtnPrev, 0)
	a.addClick(bx+2, btnY, bx+6, btnY+1, ckBtnPlay, 0)
	a.addClick(bx+6, btnY, bx+11, btnY+1, ckBtnNext, 0)

	block := strings.Join(lines, "\n")
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, block)
}

// npProgress renders the thin Now Playing progress row: elapsed time, bar,
// remaining/total time — the whole row is exactly cols cells wide (the cover
// width).
func (a *App) npProgress(cols int) string {
	mmss := func(d time.Duration) string {
		if d < 0 {
			d = 0
		}
		return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
	}
	pos, dur := mmss(a.position), mmss(a.duration)
	barW := cols - len(pos) - len(dur) - 2
	if barW < 3 {
		barW = 3
	}
	fill := 0.0
	if a.duration > 0 {
		fill = float64(a.position) / float64(a.duration)
		if fill > 1 {
			fill = 1
		}
	}
	filled := int(fill * float64(barW-1))
	bar := accentStyle.Render(strings.Repeat("\u2501", filled)) +
		dimStyle.Render("\u25cb") +
		dimStyle.Render(strings.Repeat("\u2501", barW-1-filled))
	return " " + pos + " " + bar + " " + dur
}

// npCols returns the cover width (in cells) used on the Now Playing screen.
// Bigger than before (was 32 max); the largest tier only kicks in when the
// terminal is tall enough to fit the whole block.
func (a *App) npCols() int {
	switch {
	case a.height >= 34 && a.width >= 108:
		return 40
	case a.height >= 28 && a.width >= 96:
		return 32
	default:
		return 24
	}
}

// npCover returns the big Now Playing cover, falling back to a placeholder
// while the full-size render is loading.
func (a *App) npCover(cols int) string {
	if a.current == nil {
		return ""
	}
	if art := a.covers[fmt.Sprintf("np%d:%s", cols, a.current.CoverArt)]; art != "" {
		return art
	}
	if a.current.CoverArt == "" {
		return cachedPlaceholder("np:"+a.current.ID, cols)
	}
	return placeholderCover("np:"+a.current.CoverArt, cols)
}

func (a *App) activeLyricIdx() int {
	if len(a.lyrics) == 0 {
		return -1
	}
	synced := false
	for _, l := range a.lyrics {
		if l.Time > 0 {
			synced = true
			break
		}
	}
	if !synced {
		return -1
	}
	active := -1
	for i, l := range a.lyrics {
		if l.Time <= a.position+300*time.Millisecond {
			active = i
		} else {
			break
		}
	}
	return active
}

func (a *App) lyricsWindow(rows, w int) []string {
	// Display height: one blank row between lyric lines, so the block is
	// double-spaced and vertically centered around the active line.
	h := rows*2 - 1
	out := make([]string, h)
	mid := h / 2
	switch {
	case a.lyricsLoading:
		out[mid] = dimStyle.Render("  Loading lyrics " + spinner[a.spinner%len(spinner)])
		return out
	case a.lyricsErr != "":
		out[mid] = dimStyle.Render("  No lyrics (" + a.lyricsErr + ")")
		return out
	case len(a.lyrics) == 0:
		out[mid] = dimStyle.Render("  No lyrics found")
		return out
	}
	active := a.activeLyricIdx()
	// Long lines are wrapped (never cut off); remember which lyric each
	// wrapped row belongs to so highlighting survives the wrap.
	type wrow struct {
		idx  int // lyric line index
		part int // wrapped-part index within the lyric line
		text string
	}
	var wrows []wrow
	for i, l := range a.lyrics {
		parts := wrapText(l.Text, w-2)
		for pi, p := range parts {
			wrows = append(wrows, wrow{idx: i, part: pi, text: p})
		}
	}
	// Interleave blank rows between lyric lines.
	type drow struct {
		wrow
		blank bool
	}
	var drows []drow
	for i, r := range wrows {
		if i > 0 && wrows[i-1].idx != r.idx {
			drows = append(drows, drow{blank: true})
		}
		drows = append(drows, drow{wrow: r})
	}
	blankAt := func(i int) string { return "" }

	activeSty := accentStyle.Copy().Bold(true)
	fill := func(i int, d drow) {
		if d.blank {
			out[i] = blankAt(i)
			return
		}
		text := d.text
		if d.idx == active && d.part == 0 {
			text = "\u266a " + text
		}
		switch {
		case d.idx == active:
			out[i] = activeSty.Render(text)
		case active >= 0 && d.idx < active:
			out[i] = titleStyle.Render(text)
		default:
			out[i] = dimStyle.Render(text)
		}
	}

	if active < 0 {
		// Unsynced lyrics (or no active line yet): center the whole block.
		offset := (h - len(drows)) / 2
		if offset < 0 {
			offset = 0
		}
		for i, d := range drows {
			if offset+i >= h {
				break
			}
			fill(offset+i, d)
		}
		return out
	}
	// Synced: pin the active lyric row (its first wrapped row) to the middle.
	activeRow := 0
	for j, d := range drows {
		if !d.blank && d.idx == active {
			activeRow = j
			break
		}
	}
	start := activeRow - mid // may be negative: blanks pad top/bottom
	for i := 0; i < h; i++ {
		j := start + i
		if j < 0 || j >= len(drows) {
			continue
		}
		fill(i, drows[j])
	}
	return out
}

// wrapText word-wraps s to at most w cells per line. Words longer than w are
// hard-broken; nothing is ever discarded, unlike fits().
func wrapText(s string, w int) []string {
	if w < 8 {
		w = 8
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{""}
	}
	var out []string
	cur := ""
	for _, word := range strings.Fields(s) {
		for lipgloss.Width(word) > w {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			r := []rune(word)
			out = append(out, string(r[:w]))
			word = string(r[w:])
		}
		if cur == "" {
			cur = word
			continue
		}
		if lipgloss.Width(cur)+1+lipgloss.Width(word) <= w {
			cur += " " + word
		} else {
			out = append(out, cur)
			cur = word
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func (a *App) renderSortModal() string {
	opts := sortOptions(a.view)
	boxW := 36
	boxH := len(opts) + 5

	ox := (a.width - boxW) / 2
	if ox < 0 {
		ox = 0
	}
	oy := (a.height - boxH) / 2
	if oy < 0 {
		oy = 0
	}

	var lines []string
	lines = append(lines, accentStyle.Render(" SORT BY"))
	lines = append(lines, "")
	for i, o := range opts {
		line := "   " + o
		if i == a.currentSortIdx() {
			line = accentStyle.Render(" ● ") + o
		}
		if i == a.sortCursor {
			line = selectedSty.Render(fits(" ▸ "+o, boxW-4))
		}
		lines = append(lines, fits(line, boxW-4))
		a.addClick(ox, oy+3+i, ox+boxW, oy+4+i, ckSortOption, i)
	}
	lines = append(lines, dimStyle.Render(" enter apply · esc close"))

	for i, l := range lines {
		pad := boxW - 4 - lipgloss.Width(l)
		if pad < 0 {
			pad = 0
		}
		lines[i] = l + strings.Repeat(" ", pad)
	}

	var b strings.Builder
	b.WriteString(accentStyle.Render("┌"+strings.Repeat("─", boxW-2)+"┐") + "\n")
	for _, l := range lines {
		b.WriteString(accentStyle.Render("│") + " " + l + " " + accentStyle.Render("│") + "\n")
	}
	b.WriteString(accentStyle.Render("└" + strings.Repeat("─", boxW-2) + "┘"))
	box := b.String()
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

func (a *App) renderBar() string {
	w := a.contentWidth()
	var b strings.Builder
	b.WriteString(dimStyle.Render(strings.Repeat("─", a.width)) + "\n")

	if a.initErr != nil {
		b.WriteString(errorStyle.Render(fits(" ⚠ Audio output unavailable: "+a.initErr.Error()+" (browse only)", w)))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render(strings.Repeat(" ", a.width)))
		return b.String()
	}

	if a.current == nil {
		b.WriteString(dimStyle.Render(fits(" Nothing playing — open an album and press enter", w)) + "\n")
		b.WriteString(dimStyle.Render(strings.Repeat(" ", a.width)))
		return b.String()
	}

	state := "▶"
	if a.paused {
		state = "⏸"
	}
	title := fits(a.current.Title, w/4)
	artist := fits(a.current.Artist, w/5)
	left := playingStyle.Render(" "+state+" ") + titleStyle.Render(title) + dimStyle.Render(" — "+artist)

	btnStr := "⏮  ⏯  ⏭"
	cx := (w - 8) / 2
	if cx < 1 {
		cx = 1
	}
	barY := a.height - 3
	a.addClick(cx-2, barY, cx+2, barY+1, ckBtnPrev, 0)
	a.addClick(cx+2, barY, cx+6, barY+1, ckBtnPlay, 0)
	a.addClick(cx+6, barY, cx+11, barY+1, ckBtnNext, 0)
	btn := titleStyle.Render(btnStr)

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
	lw := lipgloss.Width(left)
	gapL := cx - 1 - lw
	if gapL < 1 {
		gapL = 1
	}
	rw := lipgloss.Width(right)
	gapR := w - (cx + 8) - rw
	if gapR < 1 {
		gapR = 1
	}
	b.WriteString(fits(left+strings.Repeat(" ", gapL)+btn+strings.Repeat(" ", gapR)+right, w) + "\n")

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
	b.WriteString(fits(pos+barStr+dur, a.width))
	return b.String()
}

func (a *App) renderHelp() string {
	if a.status != "" {
		return accentStyle.Render(fits(" "+a.status, a.width))
	}
	help := " 1-6 tabs · enter play · space pause · n/p next/prev · ,/. seek · +/- vol · shift+↑/↓ ±1% · s shuffle · r repeat · ctrl+t sort · / search · mouse · ? help · q quit"
	return dimStyle.Render(fits(help, a.width))
}
