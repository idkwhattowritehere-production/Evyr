package subsonic

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	clientName  = "navidrome-tui"
	apiVersion  = "1.16.1"
	coverPx     = 300
	defaultBR   = 320
	pasteFormat = "http://host:4533"
)

type Album struct {
	ID        string `json:"id"`
	Title     string `json:"name"`
	Artist    string `json:"artist"`
	ArtistID  string `json:"artistId"`
	CoverArt  string `json:"coverArt"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
	Year      int    `json:"year"`
	Genre     string `json:"genre"`
}

type Song struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	Album    string `json:"album"`
	AlbumID  string `json:"albumId"`
	CoverArt string `json:"coverArt"`
	Duration int    `json:"duration"`
	Track    int    `json:"track"`
	BitRate  int    `json:"bitRate"`
	Suffix   string `json:"suffix"`
}

type Artist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	AlbumCount int    `json:"albumCount"`
	CoverArt   string `json:"coverArt"`
}

type Playlist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
	Owner     string `json:"owner"`
	CoverArt  string `json:"coverArt"`
}

type ArtistAlbums struct {
	Artist Artist  `json:"-"`
	Albums []Album `json:"-"`
}

type response struct {
	Status string `json:"status"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	SubsonicResponse
}

type SubsonicResponse struct {
	ArtistsList *struct {
		IgnoredArticles string   `json:"ignoredArticles"`
		Index           []_Index `json:"index"`
	} `json:"artists"`
	Artist *struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		CoverArt   string  `json:"coverArt"`
		AlbumCount int     `json:"albumCount"`
		Album      []Album `json:"album"`
	} `json:"artist"`
	Album *struct {
		ID        string `json:"id"`
		Title     string `json:"name"`
		Artist    string `json:"artist"`
		CoverArt  string `json:"coverArt"`
		Duration  int    `json:"duration"`
		SongCount int    `json:"songCount"`
		Song      []Song `json:"song"`
	} `json:"album"`
	AlbumList2 *struct {
		Album []Album `json:"album"`
	} `json:"albumList2"`
	SearchResult3 *struct {
		Artist []Artist `json:"artist"`
		Album  []Album  `json:"album"`
		Song   []Song   `json:"song"`
	} `json:"searchResult3"`
	Playlists *struct {
		Playlist []Playlist `json:"playlist"`
	} `json:"playlists"`
	Playlist *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		SongCount int    `json:"songCount"`
		CoverArt  string `json:"coverArt"`
		Entry     []Song `json:"entry"`
	} `json:"playlist"`
}

type _Index struct {
	Name    string   `json:"name"`
	Artists []Artist `json:"artist"`
}

type Client struct {
	Base  string
	User  string
	Pass  string
	HTTP  *http.Client
	salt  string
	token string
}

func New(base, user, pass string) *Client {
	return &Client{
		Base: base,
		User: user,
		Pass: pass,
		HTTP: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 15 * time.Second,
			},
		},
	}
}

func (c *Client) refreshAuth() error {
	salt := make([]byte, 6)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	c.salt = hex.EncodeToString(salt)
	sum := md5.Sum([]byte(c.Pass + c.salt))
	c.token = hex.EncodeToString(sum[:])
	return nil
}

func (c *Client) buildURL(endpoint string, extra url.Values) (string, error) {
	if err := c.refreshAuth(); err != nil {
		return "", err
	}
	u, err := url.Parse(c.Base + "/rest/" + endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("u", c.User)
	q.Set("t", c.token)
	q.Set("s", c.salt)
	q.Set("v", apiVersion)
	q.Set("c", clientName)
	q.Set("f", "json")
	for k, vs := range extra {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Client) getJSON(endpoint string, extra url.Values, out *SubsonicResponse) error {
	full, err := c.buildURL(endpoint, extra)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Get(full)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("authentication failed (check username/password)")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned HTTP %d for %s", resp.StatusCode, endpoint)
	}
	var wrap struct {
		R response `json:"subsonic-response"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return fmt.Errorf("bad response from %s: %w", endpoint, err)
	}
	if wrap.R.Status != "ok" {
		if wrap.R.Error != nil {
			return fmt.Errorf("server error: %s", wrap.R.Error.Message)
		}
		return fmt.Errorf("server error (status=%s)", wrap.R.Status)
	}
	*out = wrap.R.SubsonicResponse
	return nil
}

func (c *Client) Ping() error {
	var r SubsonicResponse
	return c.getJSON("ping", nil, &r)
}

func (c *Client) GetAlbumList2(listType string, size, offset int) ([]Album, error) {
	var r SubsonicResponse
	err := c.getJSON("getAlbumList2", url.Values{
		"type":   {listType},
		"size":   {strconv.Itoa(size)},
		"offset": {strconv.Itoa(offset)},
	}, &r)
	if err != nil {
		return nil, err
	}
	if r.AlbumList2 == nil {
		return nil, nil
	}
	return r.AlbumList2.Album, nil
}

func (c *Client) GetAlbum(id string) (*Album, []Song, error) {
	var r SubsonicResponse
	if err := c.getJSON("getAlbum", url.Values{"id": {id}}, &r); err != nil {
		return nil, nil, err
	}
	if r.Album == nil {
		return nil, nil, fmt.Errorf("album not found")
	}
	al := &Album{
		ID:        r.Album.ID,
		Title:     r.Album.Title,
		Artist:    r.Album.Artist,
		CoverArt:  r.Album.CoverArt,
		Duration:  r.Album.Duration,
		SongCount: r.Album.SongCount,
	}
	return al, r.Album.Song, nil
}

func (c *Client) GetArtists() ([]Artist, error) {
	var r SubsonicResponse
	if err := c.getJSON("getArtists", nil, &r); err != nil {
		return nil, err
	}
	if r.ArtistsList == nil {
		return nil, nil
	}
	var out []Artist
	for _, idx := range r.ArtistsList.Index {
		out = append(out, idx.Artists...)
	}
	return out, nil
}

func (c *Client) GetArtist(id string) (*Artist, []Album, error) {
	var r SubsonicResponse
	if err := c.getJSON("getArtist", url.Values{"id": {id}}, &r); err != nil {
		return nil, nil, err
	}
	if r.Artist == nil {
		return nil, nil, fmt.Errorf("artist not found")
	}
	ar := &Artist{ID: r.Artist.ID, Name: r.Artist.Name, CoverArt: r.Artist.CoverArt, AlbumCount: r.Artist.AlbumCount}
	return ar, r.Artist.Album, nil
}

func (c *Client) Search3(query string) ([]Artist, []Album, []Song, error) {
	var r SubsonicResponse
	err := c.getJSON("search3", url.Values{
		"query":       {query},
		"artistCount": {"12"},
		"albumCount":  {"36"},
		"songCount":   {"30"},
	}, &r)
	if err != nil {
		return nil, nil, nil, err
	}
	if r.SearchResult3 == nil {
		return nil, nil, nil, nil
	}
	return r.SearchResult3.Artist, r.SearchResult3.Album, r.SearchResult3.Song, nil
}

func (c *Client) GetPlaylists() ([]Playlist, error) {
	var r SubsonicResponse
	if err := c.getJSON("getPlaylists", nil, &r); err != nil {
		return nil, err
	}
	if r.Playlists == nil {
		return nil, nil
	}
	return r.Playlists.Playlist, nil
}

func (c *Client) GetPlaylist(id string) (*Playlist, []Song, error) {
	var r SubsonicResponse
	if err := c.getJSON("getPlaylist", url.Values{"id": {id}}, &r); err != nil {
		return nil, nil, err
	}
	if r.Playlist == nil {
		return nil, nil, fmt.Errorf("playlist not found")
	}
	pl := &Playlist{ID: r.Playlist.ID, Name: r.Playlist.Name, SongCount: r.Playlist.SongCount, CoverArt: r.Playlist.CoverArt}
	if pl.CoverArt == "" && len(r.Playlist.Entry) > 0 {
		pl.CoverArt = r.Playlist.Entry[0].CoverArt
	}
	return pl, r.Playlist.Entry, nil
}

func (c *Client) GetAllSongs(limit int) ([]Song, error) {
	if limit <= 0 {
		limit = 500
	}
	var r SubsonicResponse
	err := c.getJSON("search3", url.Values{
		"query":       {""},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {strconv.Itoa(limit)},
	}, &r)
	if err != nil {
		return nil, err
	}
	if r.SearchResult3 == nil {
		return nil, nil
	}
	return r.SearchResult3.Song, nil
}

// ScrobbleNowPlaying tells the server the song is currently playing
// (Subsonic scrobble with submission=false).
func (c *Client) ScrobbleNowPlaying(id string) error {
	var r SubsonicResponse
	return c.getJSON("scrobble", url.Values{"id": {id}, "submission": {"false"}}, &r)
}

// ScrobblePlayed reports the song as played; call it when the track has
// finished playing (Subsonic scrobble with submission=true).
func (c *Client) ScrobblePlayed(id string) error {
	var r SubsonicResponse
	return c.getJSON("scrobble", url.Values{"id": {id}, "submission": {"true"}}, &r)
}

func (c *Client) Star(id string, unstar bool) error {
	ep := "star"
	if unstar {
		ep = "unstar"
	}
	var r SubsonicResponse
	return c.getJSON(ep, url.Values{"id": {id}}, &r)
}

func (c *Client) StreamURL(songID string, offsetSeconds int) (string, error) {
	v := url.Values{
		"id":         {songID},
		"format":     {"mp3"},
		"maxBitRate": {strconv.Itoa(defaultBR)},
	}
	if offsetSeconds > 0 {
		v.Set("timeOffset", strconv.Itoa(offsetSeconds))
	}
	return c.buildURL("stream", v)
}

func (c *Client) StreamRange(songID string, byteOffset int64) (io.ReadCloser, error) {
	u, err := c.buildURL("stream", url.Values{"id": {songID}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(byteOffset, 10)+"-")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, fmt.Errorf("range request not supported: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *Client) CoverURL(artID string, size int) (string, error) {
	if size <= 0 {
		size = coverPx
	}
	return c.buildURL("getCoverArt", url.Values{"id": {artID}, "size": {strconv.Itoa(size)}})
}

func (c *Client) FetchImage(artID string, size int) ([]byte, string, error) {
	full, err := c.CoverURL(artID, size)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.HTTP.Get(full)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("cover art HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	return data, ct, nil
}
