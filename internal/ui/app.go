package ui

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/Evyr/internal/config"
	"github.com/idkwhattowritehere-production/Evyr/internal/discord"
	"github.com/idkwhattowritehere-production/Evyr/internal/lrclib"
	"github.com/idkwhattowritehere-production/Evyr/internal/media"
	"github.com/idkwhattowritehere-production/Evyr/internal/player"
	"github.com/idkwhattowritehere-production/Evyr/internal/subsonic"
	"github.com/idkwhattowritehere-production/Evyr/internal/update"
	"github.com/idkwhattowritehere-production/Evyr/internal/version"
)

type viewKind int

const (
	viewHome viewKind = iota
	viewArtists
	viewPlaylists
	viewTracks
	viewSearch
	viewSettings
	viewAlbumDetail
	viewNowPlaying
	viewCustom
)

var navItems = []string{"Home", "Artists", "Playlists", "Tracks", "Search", "Settings"}

var albumSorts = []string{"Recently added", "Title", "Artist", "Year", "Random"}
var artistSorts = []string{"Name", "Album count"}
var playlistSorts = []string{"Name", "Song count"}
var trackSorts = []string{"Title", "Artist", "Album", "Random"}

func sortOptions(v viewKind) []string {
	switch v {
	case viewHome:
		return albumSorts
	case viewArtists:
		return artistSorts
	case viewPlaylists:
		return playlistSorts
	case viewTracks:
		return trackSorts
	}
	return nil
}

func (a *App) currentSortIdx() int {
	switch a.view {
	case viewHome:
		return a.albumSort
	case viewArtists:
		return a.artistSort
	case viewPlaylists:
		return a.playlistSort
	case viewTracks:
		return a.trackSort
	}
	return 0
}

func (a *App) setSortIdx(i int) {
	switch a.view {
	case viewHome:
		a.albumSort = i
	case viewArtists:
		a.artistSort = i
	case viewPlaylists:
		a.playlistSort = i
	case viewTracks:
		a.trackSort = i
	}
}

func (a *App) applySort() {
	switch a.view {
	case viewHome:
		list := append([]subsonic.Album{}, a.albumsOrigin...)
		switch a.albumSort {
		case 1:
			sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Title) < strings.ToLower(list[j].Title) })
		case 2:
			sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Artist) < strings.ToLower(list[j].Artist) })
		case 3:
			sort.Slice(list, func(i, j int) bool { return list[i].Year < list[j].Year })
		case 4:
			rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		}
		a.albums = list
		a.albumCursor, a.albumScroll = 0, 0
	case viewArtists:
		list := append([]subsonic.Artist{}, a.artistsOrigin...)
		switch a.artistSort {
		case 1:
			sort.Slice(list, func(i, j int) bool { return list[i].AlbumCount > list[j].AlbumCount })
		}
		a.artists = list
		a.artistCursor, a.artistScroll = 0, 0
	case viewPlaylists:
		list := append([]subsonic.Playlist{}, a.playlistsOrigin...)
		switch a.playlistSort {
		case 1:
			sort.Slice(list, func(i, j int) bool { return list[i].SongCount > list[j].SongCount })
		}
		a.playlists = list
		a.plCursor, a.plScroll = 0, 0
	case viewTracks:
		list := append([]subsonic.Song{}, a.allSongsOrigin...)
		switch a.trackSort {
		case 1:
			sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Artist) < strings.ToLower(list[j].Artist) })
		case 2:
			sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Album) < strings.ToLower(list[j].Album) })
		case 3:
			rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		}
		a.allSongs = list
		a.tracksCursor, a.tracksScroll = 0, 0
	}
}

// UpdateAvailMsg is sent from main when the startup update check (or a
// manual one) finds a newer release.
type UpdateAvailMsg struct{ Version string }

type updateCheckedMsg struct {
	newer   bool
	version string
	err     string
}

type updateResultMsg struct {
	result  update.Result
	version string
	err     string
}

func (a *App) discordEnabled() bool {
	if a.cfg == nil {
		return true
	}
	return config.Bool(a.cfg.DiscordRPC, true)
}

func (a *App) scrobbling() bool {
	if a.cfg == nil {
		return true
	}
	return config.Bool(a.cfg.Scrobble, true)
}

func (a *App) autoUpdate() bool {
	if a.cfg == nil {
		return true
	}
	return config.Bool(a.cfg.AutoUpdate, true)
}

// coverEnabled reflects the BETA "track cover in Discord" toggle (off by default).
func (a *App) coverEnabled() bool {
	if a.cfg == nil {
		return false
	}
	return config.Bool(a.cfg.DiscordCover, false)
}

// toggleSetting flips one of the settings-screen toggles and persists it.
func (a *App) toggleSetting(idx int) tea.Cmd {
	if a.cfg == nil {
		a.cfg = &config.Config{}
	}
	var v bool
	switch idx {
	case 0:
		v = !a.discordEnabled()
		a.cfg.DiscordRPC = &v
		discord.SetEnabled(v)
		a.setStatus("Discord Rich Presence: %s", onOff(v))
	case 1:
		v = !a.coverEnabled()
		a.cfg.DiscordCover = &v
		discord.SetCoverEnabled(v)
		if v {
			a.setStatus("Discord track cover (BETA): on — uploading covers")
		} else {
			a.setStatus("Discord track cover (BETA): off")
		}
	case 2:
		v = !a.scrobbling()
		a.cfg.Scrobble = &v
		a.setStatus("Scrobbling: %s", onOff(v))
	case 3:
		v = !a.autoUpdate()
		a.cfg.AutoUpdate = &v
		a.setStatus("Update check on start: %s", onOff(v))
	default:
		return nil
	}
	_ = config.Save(a.cfg)
	return nil
}

func (a *App) checkUpdatesCmd() tea.Cmd {
	a.setStatus("Checking for updates…")
	return func() tea.Msg {
		newer, ver, err := update.Check(version.Version)
		errStr := ""
		if err != nil {
			errStr = err.Error()
		}
		return updateCheckedMsg{newer: newer, version: ver, err: errStr}
	}
}

func (a *App) installUpdateCmd() tea.Cmd {
	if a.updateBusy {
		return nil
	}
	a.updateBusy = true
	return func() tea.Msg {
		res, ver, err := update.Install()
		errStr := ""
		if err != nil {
			errStr = err.Error()
		}
		return updateResultMsg{result: res, version: ver, err: errStr}
	}
}

type repeatMode int

const (
	repeatOff repeatMode = iota
	repeatAll
	repeatOne
)

type App struct {
	prog    *tea.Program
	cfg     *config.Config
	client  *subsonic.Client
	player  *player.Player
	initErr error

	width  int
	height int

	showLogin   bool
	login       loginForm
	connecting  bool
	bootingDone bool

	view         viewKind
	prevView     viewKind
	albumsKind   string
	focusSide    bool
	sideCursor   int
	albums       []subsonic.Album
	albumCursor  int
	albumScroll  int
	artists      []subsonic.Artist
	artistCursor int
	artistScroll int
	playlists    []subsonic.Playlist
	plCursor     int
	plScroll     int
	songs        []subsonic.Song
	songCursor   int
	songScroll   int
	allSongs     []subsonic.Song
	tracksCursor int
	tracksScroll int
	detailAlbum  *subsonic.Album
	detailKind   string

	albumsOrigin    []subsonic.Album
	artistsOrigin   []subsonic.Artist
	playlistsOrigin []subsonic.Playlist
	allSongsOrigin  []subsonic.Song
	albumSort       int
	artistSort      int
	playlistSort    int
	trackSort       int
	sortOpen        bool
	sortCursor      int

	customRow    int
	customBGIdx  int
	customAccIdx int

	updateOpen    bool
	updateVersion string
	updateBusy    bool

	lyrics        []lrclib.Line
	lyricsTrackID string
	lyricsLoading bool
	lyricsErr     string

	search      textinput.Model
	searchTyped bool
	searchPane  int

	themeIdx    int
	themeCursor int
	tileW       int
	clicks      []click

	queue    []subsonic.Song
	queuePos int

	current  *subsonic.Song
	paused   bool
	position time.Duration
	duration time.Duration
	shuffle  bool
	repeat   repeatMode
	volume   int

	covers       map[string]string
	coverPending map[string]bool
	coverData    map[string][]byte // raw bytes per coverArt id, for Discord BETA

	token      int
	spinner    int
	status     string
	statusAt   time.Time
	prevVolume int
	quitting   bool
}

func NewApp(cfg *config.Config, client *subsonic.Client, pl *player.Player, initErr error) *App {
	in := textinput.New()
	in.Placeholder = "Search songs, albums, artists…"
	in.Prompt = "Search ▸ "
	a := &App{
		cfg:          cfg,
		client:       client,
		player:       pl,
		initErr:      initErr,
		showLogin:    client == nil,
		login:        newLogin(cfgURL(cfg), cfgUser(cfg)),
		search:       in,
		volume:       80,
		covers:       map[string]string{},
		coverPending: map[string]bool{},
		coverData:    map[string][]byte{},
		width:        100,
		height:       30,
	}
	if cfg != nil {
		if cfg.Volume > 0 && cfg.Volume <= 100 {
			a.volume = cfg.Volume
		}
		if cfg.CustomBG != "" && cfg.CustomAccent != "" {
			SetCustomColors(cfg.CustomBG, cfg.CustomAccent)
		}
		a.themeIdx = themeIndex(cfg.Theme)
	}
	applyTheme(themes[a.themeIdx])
	a.tileW = a.computeTileW()
	if pl != nil {
		pl.SetVolume(float64(a.volume) / 100)
	}
	return a
}

func setBGCmd(hex string) tea.Cmd {
	if hex == "" {
		return nil
	}
	return func() tea.Msg {
		fmt.Fprintf(os.Stdout, "\x1b]11;%s\x1b\\", hex)
		return nil
	}
}

func (a *App) applyThemeIdx(i int) tea.Cmd {
	if i < 0 || i >= len(themes) {
		return nil
	}
	a.themeIdx = i
	currentThemeIdx = i
	applyTheme(themes[i])
	if a.cfg != nil {
		a.cfg.Theme = themes[i].Name
		_ = config.Save(a.cfg)
	}
	a.setStatus("Theme: %s", themes[i].Name)
	return setBGCmd(themes[i].BG)
}

func cfgURL(c *config.Config) string {
	if c == nil {
		return ""
	}
	return c.ServerURL
}
func cfgUser(c *config.Config) string {
	if c == nil {
		return ""
	}
	return c.Username
}

func (a *App) SetProgram(p *tea.Program) {
	a.prog = p
	if a.player != nil {
		a.player.SetOnEnd(func() {
			p.Send(trackEndedMsg{})
		})
	}
}

func (a *App) Init() tea.Cmd {
	bg := setBGCmd(themes[a.themeIdx].BG)
	if a.showLogin {
		return tea.Batch(tickCmd(), textinput.Blink, bg)
	}
	a.connecting = true
	return tea.Batch(tickCmd(), a.pingCmd(), bg)
}

func tickCmd() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

type tickMsg time.Time
type pingMsg struct{ err error }
type errMsg struct{ err error }
type albumsMsg struct {
	albums []subsonic.Album
	kind   string
	token  int
}
type albumDetailMsg struct {
	album *subsonic.Album
	songs []subsonic.Song
	token int
}
type artistsMsg struct{ artists []subsonic.Artist }
type playlistsMsg struct{ playlists []subsonic.Playlist }
type playlistDetailMsg struct {
	pl    *subsonic.Playlist
	songs []subsonic.Song
	token int
}
type searchMsg struct {
	artists []subsonic.Artist
	albums  []subsonic.Album
	songs   []subsonic.Song
	token   int
}
type tracksMsg struct{ songs []subsonic.Song }
type lyricsMsg struct {
	id    string
	lines []lrclib.Line
	err   error
}

type MediaMsg string

type mediaState = media.State
type playlistCoverMsg struct {
	id    string
	art   string
	token int
}
type coverMsg struct {
	key string
	art string
}
type trackEndedMsg struct{}

func (a *App) pingCmd() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		return pingMsg{err: client.Ping()}
	}
}

func (a *App) setStatus(format string, args ...interface{}) {
	a.status = fmt.Sprintf(format, args...)
	a.statusAt = time.Now()
}

func (a *App) connectClient(url, user, pass string) tea.Cmd {
	a.connecting = true
	a.login.err = ""
	return func() tea.Msg {
		cl := subsonic.New(url, user, pass)
		if err := cl.Ping(); err != nil {
			return errMsg{fmt.Errorf("connect failed: %w", err)}
		}
		cfg := &config.Config{ServerURL: url, Username: user, Password: pass, Volume: a.volume}
		if err := config.Save(cfg); err != nil {
			return errMsg{fmt.Errorf("cannot save config: %w", err)}
		}
		return pingMsg{}
	}
}

func (a *App) onConnected() tea.Cmd {
	a.showLogin = false
	a.connecting = false
	a.bootingDone = true
	a.view = viewHome
	a.status = ""
	return tea.Batch(a.loadHomeCmd(), a.loadArtistsCmd(), a.loadPlaylistsCmd(), a.loadTracksCmd())
}

func (a *App) loadHomeCmd() tea.Cmd {
	token := a.token
	client := a.client
	kind := "newest"
	return func() tea.Msg {
		albums, err := client.GetAlbumList2("newest", 60, 0)
		if err != nil {
			return errMsg{err}
		}
		return albumsMsg{albums: albums, kind: kind, token: token}
	}
}

func (a *App) loadArtistAlbumsCmd(id, name string) tea.Cmd {
	token := a.token
	client := a.client
	kind := "artist:" + id
	return func() tea.Msg {
		ar, albums, err := client.GetArtist(id)
		if err != nil {
			return errMsg{err}
		}
		if ar == nil {
			ar = &subsonic.Artist{ID: id, Name: name}
		}
		return albumsMsg{albums: albums, kind: kind, token: token}
	}
}

func (a *App) loadAlbumDetailCmd(id string) tea.Cmd {
	token := a.token
	client := a.client
	return func() tea.Msg {
		al, songs, err := client.GetAlbum(id)
		if err != nil {
			return errMsg{err}
		}
		return albumDetailMsg{album: al, songs: songs, token: token}
	}
}

func (a *App) loadArtistsCmd() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		list, err := client.GetArtists()
		if err != nil {
			return errMsg{err}
		}
		return artistsMsg{artists: list}
	}
}

func (a *App) loadPlaylistsCmd() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		list, err := client.GetPlaylists()
		if err != nil {
			return errMsg{err}
		}
		return playlistsMsg{playlists: list}
	}
}

func (a *App) loadTracksCmd() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		songs, err := client.GetAllSongs(500)
		if err != nil {
			return errMsg{err}
		}
		return tracksMsg{songs: songs}
	}
}

func (a *App) loadPlaylistCoverCmd(id string) tea.Cmd {
	token := a.token
	client := a.client
	return func() tea.Msg {
		pl, _, err := client.GetPlaylist(id)
		if err != nil || pl == nil {
			return playlistCoverMsg{id: id, token: token}
		}
		return playlistCoverMsg{id: id, art: pl.CoverArt, token: token}
	}
}

func (a *App) loadPlaylistCmd(id string) tea.Cmd {
	token := a.token
	client := a.client
	return func() tea.Msg {
		pl, songs, err := client.GetPlaylist(id)
		if err != nil {
			return errMsg{err}
		}
		return playlistDetailMsg{pl: pl, songs: songs, token: token}
	}
}

func (a *App) searchCmd(q string) tea.Cmd {
	token := a.token
	client := a.client
	return func() tea.Msg {
		ar, al, so, err := client.Search3(q)
		if err != nil {
			return errMsg{err}
		}
		return searchMsg{artists: ar, albums: al, songs: so, token: token}
	}
}

func (a *App) coverCmd(key string, size int, cols int) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		data, _, err := client.FetchImage(key, size)
		if err != nil {
			return coverMsg{key: key, art: ""}
		}
		art, ok := renderCover(data, cols)
		if !ok {
			return coverMsg{key: key, art: ""}
		}
		return coverMsg{key: key, art: art}
	}
}

// loadNPCoverCmd fetches and renders a large cover for the Now Playing screen,
// cached under a dedicated "np<cols>:" key so the small tile render stays intact.
func (a *App) loadNPCoverCmd() tea.Cmd {
	if a.current == nil {
		return nil
	}
	cols := a.npCols()
	key := fmt.Sprintf("np%d:%s", cols, a.current.CoverArt)
	if a.current.CoverArt == "" || a.covers[key] != "" || a.coverPending[key] {
		return nil
	}
	a.coverPending[key] = true
	artID := a.current.CoverArt
	client := a.client
	return func() tea.Msg {
		data, _, err := client.FetchImage(artID, 600)
		if err != nil {
			return coverMsg{key: key, art: ""}
		}
		art, ok := renderCover(data, cols)
		if !ok {
			return coverMsg{key: key, art: ""}
		}
		return coverMsg{key: key, art: art}
	}
}

func (a *App) ensureCovers(keys []string, size, cols int) tea.Cmd {
	var cmds []tea.Cmd
	for _, k := range keys {
		if k == "" || a.covers[k] != "" || a.coverPending[k] {
			continue
		}
		a.coverPending[k] = true
		cmds = append(cmds, a.coverCmd(k, size, cols))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (a *App) openStreamOpener(song *subsonic.Song) player.StreamOpener {
	client := a.client
	return func(offsetSeconds int) (io.ReadCloser, error) {
		if offsetSeconds > 0 && song.Suffix == "mp3" && song.BitRate > 0 {
			offset := int64(offsetSeconds) * int64(song.BitRate) * 125
			rc, err := client.StreamRange(song.ID, offset)
			if err == nil {
				return player.NewMP3SyncReader(rc), nil
			}
		}
		u, err := client.StreamURL(song.ID, offsetSeconds)
		if err != nil {
			return nil, err
		}
		resp, err := client.HTTP.Get(u)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("stream HTTP %d", resp.StatusCode)
		}
		return resp.Body, nil
	}
}

func (a *App) playQueue(index int) tea.Cmd {
	if len(a.queue) == 0 || a.player == nil || a.client == nil {
		return nil
	}
	if index < 0 || index >= len(a.queue) {
		return nil
	}
	a.queuePos = index
	song := a.queue[index]
	a.current = &song
	a.duration = time.Duration(song.Duration) * time.Second
	a.position = 0
	a.paused = false
	opener := a.openStreamOpener(&song)
	if err := a.player.Play(opener, 0); err != nil {
		a.setStatus("Playback error: %v", err)
		return nil
	}
	client := a.client
	id := song.ID
	if a.scrobbling() {
		go func() {
			_ = client.ScrobbleNowPlaying(id)
		}()
	}
	return tea.Batch(a.loadLyricsCmd(), a.loadNPCoverCmd())
}

func (a *App) MediaState() mediaState {
	st := mediaState{}
	if a.current != nil {
		st.Title = a.current.Title
		st.Artist = a.current.Artist
		st.Album = a.current.Album
		st.Duration = a.duration
		st.Position = a.position
		st.Playing = true
		st.Paused = a.paused
		st.CoverKey = a.current.CoverArt
		if a.client != nil && a.current.CoverArt != "" {
			if u, err := a.client.CoverURL(a.current.CoverArt, 300); err == nil {
				st.ArtURL = u
			}
		}
	}
	return st
}

// CoverArtByKey downloads the raw cover bytes for a Subsonic coverArt id.
// Used by the BETA Discord cover feature (upload-to-relay); results are cached.
func (a *App) CoverArtByKey(key string) []byte {
	if a.client == nil || key == "" {
		return nil
	}
	if d, ok := a.coverData[key]; ok {
		return d
	}
	data, _, err := a.client.FetchImage(key, 600)
	if err != nil || len(data) == 0 {
		return nil
	}
	a.coverData[key] = data
	return data
}

func (a *App) mediaAction(action string) tea.Cmd {
	switch action {
	case "playpause":
		a.togglePause()
	case "pause":
		if a.player != nil && !a.paused {
			a.player.Pause()
			a.paused = true
		}
	case "play":
		if a.player != nil && a.paused {
			a.paused = a.player.Toggle()
		}
	case "next":
		return a.next(false)
	case "prev":
		return a.prev()
	case "stop":
		if a.player != nil {
			a.player.Stop()
		}
		a.current = nil
		a.paused = false
		a.position = 0
	}
	return nil
}

func (a *App) next(auto bool) tea.Cmd {
	if len(a.queue) == 0 {
		return nil
	}
	if auto && a.repeat == repeatOne {
		return a.playQueue(a.queuePos)
	}
	nextPos := a.queuePos + 1
	if nextPos >= len(a.queue) {
		if a.repeat == repeatAll {
			nextPos = 0
		} else {
			if auto {
				a.paused = false
				a.position = 0
			}
			return nil
		}
	}
	return a.playQueue(nextPos)
}

func (a *App) prev() tea.Cmd {
	if len(a.queue) == 0 {
		return nil
	}
	if a.player.Position() > 3*time.Second {
		return a.playQueue(a.queuePos)
	}
	prevPos := a.queuePos - 1
	if prevPos < 0 {
		if a.repeat == repeatAll {
			prevPos = len(a.queue) - 1
		} else {
			prevPos = 0
		}
	}
	return a.playQueue(prevPos)
}

func (a *App) seek(delta time.Duration) tea.Cmd {
	if a.current == nil || a.player == nil {
		return nil
	}
	pos := a.player.Position() + delta
	if pos < 0 {
		pos = 0
	}
	if a.duration > 0 && pos > a.duration {
		pos = a.duration
	}
	a.position = pos
	opener := a.openStreamOpener(a.current)
	if err := a.player.Play(opener, pos); err != nil {
		a.setStatus("Seek failed: %v", err)
	}
	return nil
}

func (a *App) toggleShuffle() {
	a.shuffle = !a.shuffle
	// Turning shuffle ON mid-playback: rebuild the queue from the FULL source
	// list (playlist/album/all tracks), not from the tail the queue happened
	// to be built from — otherwise part of the list is silently missing.
	if a.shuffle && a.current != nil {
		if list, idx := a.sourceListForCurrent(); len(list) > 1 && idx >= 0 {
			rest := make([]subsonic.Song, 0, len(list)-1)
			for i, s := range list {
				if i != idx {
					rest = append(rest, s)
				}
			}
			rand.Shuffle(len(rest), func(i, j int) {
				rest[i], rest[j] = rest[j], rest[i]
			})
			a.queue = append([]subsonic.Song{list[idx]}, rest...)
			a.queuePos = 0
			a.setStatus("Shuffle on — %d tracks queued", len(a.queue))
			return
		}
	}
	if len(a.queue) < 3 {
		a.setStatus("Shuffle %s", onOff(a.shuffle))
		return
	}
	cur := a.queue[a.queuePos]
	rest := make([]subsonic.Song, 0, len(a.queue)-a.queuePos-1)
	rest = append(rest, a.queue[a.queuePos+1:]...)
	if a.shuffle {
		rand.Shuffle(len(rest), func(i, j int) {
			rest[i], rest[j] = rest[j], rest[i]
		})
	}
	queue := append([]subsonic.Song{cur}, rest...)
	a.queue = queue
	a.queuePos = 0
	a.setStatus("Shuffle %s", onOff(a.shuffle))
}

// sourceListForCurrent finds the full track list the currently playing song
// belongs to (the view's list first, then any other known list).
func (a *App) sourceListForCurrent() ([]subsonic.Song, int) {
	if a.current == nil {
		return nil, -1
	}
	var candidates [][]subsonic.Song
	if a.view == viewTracks {
		candidates = append(candidates, a.allSongs)
	}
	candidates = append(candidates, a.songs, a.allSongs)
	for _, list := range candidates {
		for i, s := range list {
			if s.ID == a.current.ID {
				return list, i
			}
		}
	}
	return nil, -1
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (a *App) setVolume(delta int) tea.Cmd {
	a.volume += delta
	if a.volume > 100 {
		a.volume = 100
	}
	if a.volume < 0 {
		a.volume = 0
	}
	if a.player != nil {
		a.player.SetVolume(float64(a.volume) / 100)
	}
	if a.cfg != nil {
		a.cfg.Volume = a.volume
		_ = config.Save(a.cfg)
	}
	a.setStatus("Volume %d%%", a.volume)
	return nil
}

func (a *App) togglePause() {
	if a.player == nil || a.current == nil {
		return
	}
	a.paused = a.player.Toggle()
}

func (a *App) playFromList() tea.Cmd {
	switch a.view {
	case viewAlbumDetail:
		return a.queueFrom(a.songs, a.songCursor)
	case viewTracks:
		return a.queueFrom(a.allSongs, a.tracksCursor)
	case viewSearch:
		return a.queueFrom(a.songs, a.songCursor)
	}
	return nil
}

// queueFrom builds the play queue out of list starting at idx. With shuffle
// on, the WHOLE list is queued (clicked track first, the rest shuffled) —
// previously only the tracks after the clicked one were queued, which made
// shuffled queues arbitrarily short. Without shuffle it queues from the
// clicked track onward (wrapping around when repeat-all is on).
func (a *App) queueFrom(list []subsonic.Song, idx int) tea.Cmd {
	if len(list) == 0 || idx < 0 || idx >= len(list) {
		return nil
	}
	if a.shuffle {
		rest := make([]subsonic.Song, 0, len(list)-1)
		for i, s := range list {
			if i != idx {
				rest = append(rest, s)
			}
		}
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		a.queue = append([]subsonic.Song{list[idx]}, rest...)
		a.queuePos = 0
		return a.playQueue(0)
	}
	q := append([]subsonic.Song{}, list[idx:]...)
	if a.repeat == repeatAll && idx > 0 {
		q = append(q, list[:idx]...)
	}
	a.queue = q
	a.queuePos = 0
	return a.playQueue(0)
}

// playPlaylistOrdered queues the whole playlist in order and starts it from
// the first track (the "Play playlist" button).
func (a *App) playPlaylistOrdered() tea.Cmd {
	if len(a.songs) == 0 {
		return nil
	}
	a.queue = append([]subsonic.Song{}, a.songs...)
	a.queuePos = 0
	a.setStatus("Playing playlist from the start")
	return a.playQueue(0)
}

// playPlaylistShuffled turns shuffle mode ON, shuffles the whole playlist and
// immediately starts a random track from it (the "Shuffle and play" button).
// With shuffle mode on, any track picked later also queues the whole list.
func (a *App) playPlaylistShuffled() tea.Cmd {
	if len(a.songs) == 0 {
		return nil
	}
	a.shuffle = true
	q := append([]subsonic.Song{}, a.songs...)
	rand.Shuffle(len(q), func(i, j int) { q[i], q[j] = q[j], q[i] })
	a.queue = q
	a.queuePos = 0
	if len(q) > 1 {
		a.queuePos = rand.Intn(len(q))
	}
	a.setStatus("Shuffle on — playing a random track of %d", len(q))
	return a.playQueue(a.queuePos)
}

func (a *App) switchView(v viewKind) tea.Cmd {
	if a.view != v {
		a.prevView = a.view
	}
	a.view = v
	a.focusSide = false
	a.token++
	switch v {
	case viewHome:
		a.albumCursor, a.albumScroll = 0, 0
		if a.albumsKind != "newest" || len(a.albums) == 0 {
			return a.loadHomeCmd()
		}
	case viewArtists:
		a.artistCursor, a.artistScroll = 0, 0
		if len(a.artists) == 0 {
			return a.loadArtistsCmd()
		}
	case viewPlaylists:
		a.plCursor, a.plScroll = 0, 0
		if len(a.playlists) == 0 {
			return a.loadPlaylistsCmd()
		}
	case viewTracks:
		a.tracksCursor, a.tracksScroll = 0, 0
		if len(a.allSongs) == 0 {
			return a.loadTracksCmd()
		}
	case viewSearch:
		a.search.Focus()
		a.searchTyped = true
		return textinput.Blink
	case viewSettings:
		a.themeCursor = a.themeIdx
	case viewNowPlaying:
		if a.current != nil {
			cmd := a.loadNPCoverCmd()
			if a.lyricsTrackID != a.current.ID {
				return tea.Batch(cmd, a.loadLyricsCmd())
			}
			return cmd
		}
	}
	return nil
}

func (a *App) openSidebarItem() tea.Cmd {
	switch a.sideCursor {
	case 0:
		return a.switchView(viewHome)
	case 1:
		return a.switchView(viewArtists)
	case 2:
		return a.switchView(viewPlaylists)
	case 3:
		return a.switchView(viewTracks)
	case 4:
		return a.switchView(viewSearch)
	case 5:
		return a.switchView(viewSettings)
	}
	return nil
}

func (a *App) openAlbum() tea.Cmd {
	if a.albumCursor >= len(a.albums) {
		return nil
	}
	al := a.albums[a.albumCursor]
	a.token++
	a.prevView = a.view
	a.view = viewAlbumDetail
	a.detailKind = "album"
	a.songCursor, a.songScroll = 0, 0
	return a.loadAlbumDetailCmd(al.ID)
}

func (a *App) openPlaylist() tea.Cmd {
	if a.plCursor >= len(a.playlists) {
		return nil
	}
	pl := a.playlists[a.plCursor]
	a.token++
	a.prevView = a.view
	a.view = viewAlbumDetail
	a.detailKind = "playlist"
	a.songCursor, a.songScroll = 0, 0
	return a.loadPlaylistCmd(pl.ID)
}

func (a *App) goBack() tea.Cmd {
	if a.searchTyped && a.view == viewSearch && a.search.Focused() {
		a.search.Blur()
		a.searchTyped = false
		return nil
	}
	var cmd tea.Cmd
	if a.view == viewSettings {
		a.view = a.prevView
		return cmd
	}
	if a.view == viewAlbumDetail {
		a.token++
		a.view = a.prevView
		a.songs = nil
		a.detailAlbum = nil
		if a.view == viewSearch {
			a.search.Focus()
			a.searchTyped = true
			return textinput.Blink
		}
		if a.view == viewHome && a.albumsKind != "newest" {
			cmd = a.loadHomeCmd()
		}
	}
	return cmd
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		a.tileW = a.computeTileW()
		return a, nil

	case tea.MouseMsg:
		return a.handleMouse(m)

	case tickMsg:
		a.spinner++
		if a.player != nil {
			a.position = a.player.Position()
		}
		if a.status != "" && time.Since(a.statusAt) > 3*time.Second {
			a.status = ""
		}
		return a, tickCmd()

	case pingMsg:
		if m.err != nil {
			if a.connecting && a.cfg != nil && a.login.inputs[fieldURL].Value() == "" {
				a.login.inputs[fieldURL].SetValue(a.cfg.ServerURL)
				a.login.inputs[fieldUser].SetValue(a.cfg.Username)
			}
			a.login.err = m.err.Error()
			a.showLogin = true
			a.connecting = false
			return a, nil
		}
		if a.login.submit {
			a.cfg = &config.Config{
				ServerURL: a.login.inputs[fieldURL].Value(),
				Username:  a.login.inputs[fieldUser].Value(),
				Password:  a.login.inputs[fieldPass].Value(),
				Volume:    a.volume,
			}
			a.client = subsonic.New(a.cfg.ServerURL, a.cfg.Username, a.cfg.Password)
			return a, a.onConnected()
		}
		if a.client == nil {
			return a, nil
		}
		if a.connecting {
			return a, a.onConnected()
		}
		return a, nil

	case errMsg:
		if a.login.submit {
			a.login.err = m.err.Error()
			a.login.submit = false
			a.connecting = false
			return a, nil
		}
		a.connecting = false
		a.setStatus("✗ %v", m.err)
		return a, nil

	case albumsMsg:
		if m.token != a.token {
			return a, nil
		}
		a.albums = m.albums
		if m.kind == "newest" {
			a.albumsOrigin = append([]subsonic.Album{}, m.albums...)
		}
		a.albumsKind = m.kind
		a.albumCursor, a.albumScroll = 0, 0
		var keys []string
		for _, al := range a.albums {
			keys = append(keys, al.CoverArt)
		}
		return a, a.ensureCovers(keys, 300, tileWidth)

	case albumDetailMsg:
		if m.token != a.token {
			return a, nil
		}
		a.detailAlbum = m.album
		a.songs = m.songs
		a.songCursor, a.songScroll = 0, 0
		var cmd tea.Cmd
		if m.album != nil && m.album.CoverArt != "" {
			cmd = a.ensureCovers([]string{m.album.CoverArt}, 300, tileWidth)
		}
		return a, cmd

	case artistsMsg:
		a.artists = m.artists
		a.artistsOrigin = append([]subsonic.Artist{}, m.artists...)
		return a, nil

	case playlistsMsg:
		a.playlists = m.playlists
		a.playlistsOrigin = append([]subsonic.Playlist{}, m.playlists...)
		var cmds []tea.Cmd
		var keys []string
		for _, pl := range a.playlists {
			if pl.CoverArt == "" {
				cmds = append(cmds, a.loadPlaylistCoverCmd(pl.ID))
			} else {
				keys = append(keys, pl.CoverArt)
			}
		}
		if cmd := a.ensureCovers(keys, 300, tileWidth); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if len(cmds) == 0 {
			return a, nil
		}
		return a, tea.Batch(cmds...)

	case playlistCoverMsg:
		if m.token != a.token {
			return a, nil
		}
		if m.art == "" {
			return a, nil
		}
		for i := range a.playlists {
			if a.playlists[i].ID == m.id {
				a.playlists[i].CoverArt = m.art
			}
		}
		for i := range a.playlistsOrigin {
			if a.playlistsOrigin[i].ID == m.id {
				a.playlistsOrigin[i].CoverArt = m.art
			}
		}
		return a, a.ensureCovers([]string{m.art}, 300, tileWidth)

	case lyricsMsg:
		a.lyricsLoading = false
		if a.current != nil && a.current.ID == m.id {
			if m.err != nil {
				a.lyrics = nil
				a.lyricsErr = m.err.Error()
			} else {
				a.lyrics = m.lines
				a.lyricsErr = ""
			}
		}
		return a, nil

	case tracksMsg:
		a.allSongs = m.songs
		a.allSongsOrigin = append([]subsonic.Song{}, m.songs...)
		a.tracksCursor, a.tracksScroll = 0, 0
		return a, nil

	case playlistDetailMsg:
		if m.token != a.token {
			return a, nil
		}
		a.detailAlbum = &subsonic.Album{ID: m.pl.ID, Title: m.pl.Name, Artist: fmt.Sprintf("%d songs", m.pl.SongCount), CoverArt: m.pl.CoverArt}
		a.songs = m.songs
		a.songCursor, a.songScroll = 0, 0
		var cmd tea.Cmd
		if m.pl.CoverArt != "" {
			cmd = a.ensureCovers([]string{m.pl.CoverArt}, 300, tileWidth)
		}
		return a, cmd

	case searchMsg:
		if m.token != a.token {
			return a, nil
		}
		a.albums = m.albums
		a.albumsKind = "search"
		a.artists = m.artists
		a.songs = m.songs
		a.songCursor, a.songScroll = 0, 0
		a.albumCursor, a.albumScroll = 0, 0
		a.artistCursor = 0
		a.searchPane = 0
		return a, nil

	case coverMsg:
		a.coverPending[m.key] = false
		if m.art != "" {
			a.covers[m.key] = m.art
		}
		return a, nil

	case trackEndedMsg:
		if a.current != nil && a.client != nil && a.scrobbling() {
			client, id := a.client, a.current.ID
			go func() {
				_ = client.ScrobblePlayed(id)
			}()
		}
		return a, a.next(true)

	case MediaMsg:
		return a, a.mediaAction(string(m))

	case UpdateAvailMsg:
		a.updateVersion = m.Version
		a.updateOpen = true
		return a, nil

	case updateCheckedMsg:
		if m.err != "" {
			a.setStatus("✗ Update check failed: %s", m.err)
			return a, nil
		}
		if m.newer {
			a.updateVersion = m.version
			a.updateOpen = true
			return a, nil
		}
		a.setStatus("Evyr v%s — you are up to date", version.Version)
		return a, nil

	case updateResultMsg:
		a.updateBusy = false
		if m.err != "" {
			a.setStatus("✗ Update failed: %s", m.err)
			return a, nil
		}
		switch m.result {
		case update.ResultRestart:
			a.setStatus("Updating Evyr to %s…", m.version)
			a.quitting = true
			return a, tea.Quit
		case update.ResultInPlace:
			a.updateOpen = false
			a.setStatus("Updated to %s — restart Evyr to apply", m.version)
		case update.ResultLink:
			a.updateOpen = false
			a.setStatus("Opened the releases page in your browser")
		}
		return a, nil

	case tea.KeyMsg:
		return a.handleKey(m)
	}
	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if a.showLogin {
		if key == "ctrl+c" {
			a.quitting = true
			return a, tea.Quit
		}
		var handled bool
		var cmd tea.Cmd
		a.login, cmd, handled = a.login.update(msg)
		if !handled {
			return a, cmd
		}
		if a.login.submit {
			url, user, pass := a.login.values()
			a.login.err = ""
			return a, a.connectClient(url, user, pass)
		}
		return a, cmd
	}

	if a.updateOpen {
		switch key {
		case "ctrl+c":
			a.quitting = true
			return a, tea.Quit
		case "enter":
			return a, a.installUpdateCmd()
		case "u":
			update.OpenReleases()
			a.updateOpen = false
		case "esc":
			a.updateOpen = false
		}
		return a, nil
	}

	if a.sortOpen {
		switch key {
		case "ctrl+c":
			a.quitting = true
			return a, tea.Quit
		case "up", "k":
			if a.sortCursor > 0 {
				a.sortCursor--
			}
		case "down", "j":
			if a.sortCursor < len(sortOptions(a.view))-1 {
				a.sortCursor++
			}
		case "enter":
			a.setSortIdx(a.sortCursor)
			a.applySort()
			a.sortOpen = false
			a.setStatus("Sorted by %s", sortOptions(a.view)[a.sortCursor])
		case "esc", "ctrl+t":
			a.sortOpen = false
		}
		return a, nil
	}

	if a.searchTyped && a.view == viewSearch && a.search.Focused() {
		switch key {
		case "esc":
			a.search.Blur()
			a.searchTyped = false
			return a, nil
		case "enter":
			q := strings.TrimSpace(a.search.Value())
			if q == "" {
				return a, nil
			}
			a.token++
			return a, a.searchCmd(q)
		case "tab":
			a.search.Blur()
			a.searchTyped = false
			return a, nil
		}
		var cmd tea.Cmd
		a.search, cmd = a.search.Update(msg)
		return a, cmd
	}

	switch key {
	case "ctrl+c", "q":
		a.quitting = true
		return a, tea.Quit
	case "ctrl+t":
		if len(sortOptions(a.view)) > 0 {
			a.sortCursor = a.currentSortIdx()
			a.sortOpen = true
		}
		return a, nil
	case "L":
		if a.current != nil {
			return a, a.switchView(viewNowPlaying)
		}
		return a, nil
	case "?":
		a.status = "tabs 1-6 · enter play/open · space pause · n/p next/prev · ,/. seek · +/- vol · shift+↑/↓ ±1% · s shuffle · r repeat · ctrl+t sort · / search · ? help"
		a.statusAt = time.Now()
		return a, nil
	case "tab", "shift+tab":
		a.focusSide = !a.focusSide
		return a, nil
	case "1":
		return a, a.switchView(viewHome)
	case "2":
		return a, a.switchView(viewArtists)
	case "3":
		return a, a.switchView(viewPlaylists)
	case "4":
		return a, a.switchView(viewTracks)
	case "5":
		return a, a.switchView(viewSearch)
	case "6", "o":
		return a, a.switchView(viewSettings)
	case "/":
		return a, a.switchView(viewSearch)
	case "+", "=", "shift+up":
		if key == "shift+up" {
			return a, a.setVolume(1)
		}
		return a, a.setVolume(5)
	case "-", "_", "shift+down":
		if key == "shift+down" {
			return a, a.setVolume(-1)
		}
		return a, a.setVolume(-5)
	case "m":
		if a.volume > 0 {
			a.prevVolume = a.volume
			a.volume = 0
		} else {
			a.volume = a.prevVolume
		}
		if a.player != nil {
			a.player.SetVolume(float64(a.volume) / 100)
		}
		a.setStatus("Volume %d%%", a.volume)
		return a, nil
	case " ":
		a.togglePause()
		return a, nil
	case "n":
		return a, a.next(false)
	case "p":
		return a, a.prev()
	case "s":
		a.toggleShuffle()
		return a, nil
	case "r":
		a.repeat = (a.repeat + 1) % 3
		a.setStatus("Repeat %s", []string{"off", "all", "one"}[a.repeat])
		return a, nil
	case ",":
		return a, a.seek(-5 * time.Second)
	case ".":
		return a, a.seek(5 * time.Second)
	}

	if a.focusSide {
		switch key {
		case "up", "k":
			if a.sideCursor > 0 {
				a.sideCursor--
			}
		case "down", "j":
			if a.sideCursor < len(navItems)-1 {
				a.sideCursor++
			}
		case "enter", "l", "right":
			return a, a.openSidebarItem()
		}
		return a, nil
	}

	return a, a.contentKey(key)
}

func (a *App) contentKey(key string) tea.Cmd {
	switch a.view {
	case viewHome:
		return a.handleGridKey(key)
	case viewSearch:
		return a.handleSearchKey(key)
	case viewArtists:
		return a.handleArtistKey(key)
	case viewPlaylists:
		return a.handlePlaylistKey(key)
	case viewTracks:
		return a.handleTracksKey(key)
	case viewSettings:
		return a.handleSettingsKey(key)
	case viewCustom:
		return a.handleCustomKey(key)
	case viewNowPlaying:
		return a.handleNowPlayingKey(key)
	case viewAlbumDetail:
		return a.handleSongKey(key)
	}
	return nil
}

func (a *App) handleMouse(m tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.showLogin {
		return a, nil
	}
	switch m.Type {
	case tea.MouseWheelUp:
		return a, a.contentKey("up")
	case tea.MouseWheelDown:
		return a, a.contentKey("down")
	case tea.MouseLeft:
		if m.Action != tea.MouseActionPress {
			return a, nil
		}
		for _, c := range a.clicks {
			if m.X >= c.x0 && m.X < c.x1 && m.Y >= c.y0 && m.Y < c.y1 {
				return a.dispatchClick(c)
			}
		}
	}
	return a, nil
}

func (a *App) dispatchClick(c click) (tea.Model, tea.Cmd) {
	a.focusSide = false
	switch c.kind {
	case ckNav:
		a.sideCursor = c.idx
		return a, a.openSidebarItem()
	case ckAlbum:
		if a.albumCursor == c.idx {
			return a, a.openAlbum()
		}
		a.albumCursor = c.idx
	case ckArtist:
		if a.artistCursor == c.idx {
			return a, a.openArtist()
		}
		a.artistCursor = c.idx
	case ckPlaylist:
		if a.plCursor == c.idx {
			return a, a.openPlaylist()
		}
		a.plCursor = c.idx
	case ckSong:
		if a.view == viewSearch {
			a.searchPane = 0
		}
		if a.view == viewTracks {
			if a.tracksCursor == c.idx {
				return a, a.playFromList()
			}
			a.tracksCursor = c.idx
			return a, nil
		}
		if a.songCursor == c.idx {
			return a, a.playFromList()
		}
		a.songCursor = c.idx
	case ckBtnPrev:
		return a, a.prev()
	case ckBtnPlay:
		a.togglePause()
		return a, nil
	case ckBtnNext:
		return a, a.next(false)
	case ckTheme:
		a.themeCursor = c.idx
		if themes[c.idx].Name == "custom" {
			a.customRow = 0
			bg, acc := CustomColors()
			for i, c := range bgOptions {
				if c == bg {
					a.customBGIdx = i
				}
			}
			for i, c := range accentOptions {
				if c == acc {
					a.customAccIdx = i
				}
			}
			a.view = viewCustom
			return a, nil
		}
		return a, a.applyThemeIdx(c.idx)
	case ckCustomBG:
		a.customBGIdx = c.idx
	case ckCustomAcc:
		a.customAccIdx = c.idx
	case ckSortOption:
		a.setSortIdx(c.idx)
		a.applySort()
		a.sortOpen = false
		a.setStatus("Sorted by %s", sortOptions(a.view)[c.idx])
		return a, nil
	case ckToggle:
		if a.view == viewSettings {
			return a, a.toggleSetting(c.idx)
		}
	case ckCheckUpd:
		return a, a.checkUpdatesCmd()
	case ckUpdInstall:
		return a, a.installUpdateCmd()
	case ckUpdLink:
		update.OpenReleases()
		a.updateOpen = false
		return a, nil
	case ckPlPlay:
		return a, a.playPlaylistOrdered()
	case ckPlShuffle:
		return a, a.playPlaylistShuffled()
	}
	return a, nil
}

func (a *App) handleGridKey(key string) tea.Cmd {
	cols := a.gridCols()
	if cols < 1 {
		cols = 1
	}
	switch key {
	case "up", "k":
		if a.albumCursor >= cols {
			a.albumCursor -= cols
		}
	case "down", "j":
		if a.albumCursor+cols < len(a.albums) {
			a.albumCursor += cols
		}
	case "left", "h":
		if a.albumCursor > 0 {
			a.albumCursor--
		}
	case "right", "l":
		if a.albumCursor < len(a.albums)-1 {
			a.albumCursor++
		}
	case "enter":
		return a.openAlbum()
	case "esc":
		return a.goBack()
	}
	return nil
}

func (a *App) handleSearchKey(key string) tea.Cmd {
	if a.searchPane == 0 {
		switch key {
		case "up", "k":
			if a.songCursor > 0 {
				a.songCursor--
			}
		case "down", "j":
			if a.songCursor < len(a.songs)-1 {
				a.songCursor++
			} else if len(a.albums) > 0 {
				a.searchPane = 1
			}
		case "enter":
			return a.playFromList()
		case "esc":
			return a.goBack()
		}
		return nil
	}
	cmd := a.handleGridKey(key)
	if key == "up" || key == "k" {
		if a.albumCursor < a.gridCols() {
			if len(a.songs) > 0 {
				a.searchPane = 0
				a.songCursor = len(a.songs) - 1
				return nil
			}
		}
	}
	return cmd
}

func (a *App) handleArtistKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		if a.artistCursor > 0 {
			a.artistCursor--
		}
	case "down", "j":
		if a.artistCursor < len(a.artists)-1 {
			a.artistCursor++
		}
	case "enter", "l", "right":
		return a.openArtist()
	case "esc":
		return a.goBack()
	}
	return nil
}

func (a *App) openArtist() tea.Cmd {
	if a.artistCursor >= len(a.artists) {
		return nil
	}
	ar := a.artists[a.artistCursor]
	a.token++
	a.albumCursor, a.albumScroll = 0, 0
	a.prevView = a.view
	a.view = viewAlbumDetail
	a.detailKind = "artist"
	a.detailAlbum = &subsonic.Album{Title: ar.Name, Artist: fmt.Sprintf("%d albums", ar.AlbumCount)}
	a.songCursor, a.songScroll = 0, 0
	return a.loadArtistAlbumsCmd(ar.ID, ar.Name)
}

func (a *App) handleSettingsKey(key string) tea.Cmd {
	maxCursor := len(themes) + 4 // 4 toggles + check-updates button
	switch key {
	case "up", "k":
		if a.themeCursor > 0 {
			a.themeCursor--
		}
	case "down", "j":
		if a.themeCursor < maxCursor {
			a.themeCursor++
		}
	case "enter":
		if a.themeCursor >= len(themes) {
			idx := a.themeCursor - len(themes)
			if idx == 4 {
				return a.checkUpdatesCmd()
			}
			return a.toggleSetting(idx)
		}
		if themes[a.themeCursor].Name == "custom" {
			a.customRow = 0
			for i, c := range bgOptions {
				if c == customTheme.BG {
					a.customBGIdx = i
				}
			}
			for i, c := range accentOptions {
				if c == customTheme.Accent {
					a.customAccIdx = i
				}
			}
			a.view = viewCustom
			return nil
		}
		return a.applyThemeIdx(a.themeCursor)
	case "esc":
		return a.goBack()
	}
	return nil
}

func (a *App) handleCustomKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		a.customRow = 0
	case "down", "j":
		a.customRow = 1
	case "left", "h":
		if a.customRow == 0 {
			if a.customBGIdx > 0 {
				a.customBGIdx--
			}
		} else if a.customAccIdx > 0 {
			a.customAccIdx--
		}
	case "right", "l":
		if a.customRow == 0 {
			if a.customBGIdx < len(bgOptions)-1 {
				a.customBGIdx++
			}
		} else if a.customAccIdx < len(accentOptions)-1 {
			a.customAccIdx++
		}
	case "enter":
		bg, acc := bgOptions[a.customBGIdx], accentOptions[a.customAccIdx]
		SetCustomColors(bg, acc)
		a.themeIdx = themeIndex("custom")
		currentThemeIdx = a.themeIdx
		if a.cfg != nil {
			a.cfg.Theme = "custom"
			a.cfg.CustomBG = bg
			a.cfg.CustomAccent = acc
			_ = config.Save(a.cfg)
		}
		a.setStatus("Custom theme: %s / %s", bg, acc)
		return setBGCmd(bg)
	case "esc":
		a.view = viewSettings
	}
	return nil
}

func (a *App) handlePlaylistKey(key string) tea.Cmd {
	cols := a.gridCols()
	if cols < 1 {
		cols = 1
	}
	switch key {
	case "up", "k":
		if a.plCursor >= cols {
			a.plCursor -= cols
		}
	case "down", "j":
		if a.plCursor+cols < len(a.playlists) {
			a.plCursor += cols
		}
	case "left", "h":
		if a.plCursor > 0 {
			a.plCursor--
		}
	case "right", "l":
		if a.plCursor < len(a.playlists)-1 {
			a.plCursor++
		}
	case "enter":
		return a.openPlaylist()
	case "esc":
		return a.goBack()
	}
	return nil
}

func (a *App) handleTracksKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		if a.tracksCursor > 0 {
			a.tracksCursor--
		}
	case "down", "j":
		if a.tracksCursor < len(a.allSongs)-1 {
			a.tracksCursor++
		}
	case "enter":
		return a.playFromList()
	case "esc":
		return a.goBack()
	}
	return nil
}

func (a *App) handleNowPlayingKey(key string) tea.Cmd {
	if key == "esc" {
		a.view = a.prevView
		return nil
	}
	if key == "L" {
		if a.current != nil && a.lyricsTrackID != a.current.ID {
			return a.loadLyricsCmd()
		}
	}
	return nil
}

func (a *App) loadLyricsCmd() tea.Cmd {
	s := a.current
	if s == nil {
		return nil
	}
	a.lyrics = nil
	a.lyricsErr = ""
	a.lyricsLoading = true
	a.lyricsTrackID = s.ID
	return func() tea.Msg {
		lines, err := lrclib.Fetch(s.Artist, s.Title, s.Album, time.Duration(s.Duration)*time.Second)
		return lyricsMsg{id: s.ID, lines: lines, err: err}
	}
}

func (a *App) handleSongKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		if a.songCursor > 0 {
			a.songCursor--
		}
	case "down", "j":
		if a.songCursor < len(a.songs)-1 {
			a.songCursor++
		}
	case "enter":
		return a.playFromList()
	case "esc":
		return a.goBack()
	}
	return nil
}
