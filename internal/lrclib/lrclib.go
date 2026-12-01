package lrclib

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const userAgent = "navidrome-tui (https://github.com/idkwhattowritehere-production/navidrome-tui)"

type Line struct {
	Time time.Duration
	Text string
}

var client = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
	},
}

type apiGet struct {
	SyncedLyrics string `json:"syncedLyrics"`
	PlainLyrics  string `json:"plainLyrics"`
	Instrumental bool   `json:"instrumental"`
}

type apiSearchResult struct {
	ID           int    `json:"id"`
	TrackName    string `json:"trackName"`
	ArtistName   string `json:"artistName"`
	SyncedLyrics string `json:"syncedLyrics"`
	PlainLyrics  string `json:"plainLyrics"`
}

func Fetch(artist, title, album string, duration time.Duration) ([]Line, error) {
	q := url.Values{
		"track_name":  {title},
		"artist_name": {artist},
	}
	if album != "" {
		q.Set("album_name", album)
	}
	if duration > 0 {
		q.Set("duration", strconv.Itoa(int(duration.Seconds())))
	}
	lines, err := fetchURL("https://lrclib.net/api/get?" + q.Encode())
	if err == nil {
		return lines, nil
	}

	sq := url.Values{"q": {strings.TrimSpace(title + " " + artist)}}
	req, err := http.NewRequest("GET", "https://lrclib.net/api/search?"+sq.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lrclib search: HTTP %d", resp.StatusCode)
	}
	var results []apiSearchResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return nil, err
	}
	for _, r := range results {
		if r.SyncedLyrics != "" {
			lines := ParseLRC(r.SyncedLyrics)
			if len(lines) > 0 {
				return lines, nil
			}
		}
	}
	if len(results) > 0 && results[0].PlainLyrics != "" {
		return plainLines(results[0].PlainLyrics), nil
	}
	return nil, fmt.Errorf("no lyrics found")
}

func fetchURL(full string) ([]Line, error) {
	req, err := http.NewRequest("GET", full, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lrclib: HTTP %d", resp.StatusCode)
	}
	var r apiGet
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if r.SyncedLyrics != "" {
		if lines := ParseLRC(r.SyncedLyrics); len(lines) > 0 {
			return lines, nil
		}
	}
	if r.PlainLyrics != "" {
		return plainLines(r.PlainLyrics), nil
	}
	return nil, fmt.Errorf("no synced lyrics")
}

func plainLines(text string) []Line {
	var lines []Line
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		lines = append(lines, Line{Text: l})
	}
	return lines
}

func ParseLRC(src string) []Line {
	var lines []Line
	for _, raw := range strings.Split(src, "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" || raw[0] != '[' {
			continue
		}
		var stamps []time.Duration
		for len(raw) > 0 && raw[0] == '[' {
			closeIdx := strings.Index(raw, "]")
			if closeIdx < 0 {
				break
			}
			t, ok := parseStamp(raw[1:closeIdx])
			if !ok {
				break
			}
			stamps = append(stamps, t)
			raw = strings.TrimSpace(raw[closeIdx+1:])
		}
		if len(stamps) == 0 {
			continue
		}
		for _, t := range stamps {
			lines = append(lines, Line{Time: t, Text: raw})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Time < lines[j].Time })
	return lines
}

func parseStamp(s string) (time.Duration, bool) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) < 2 {
		return 0, false
	}
	mins, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0, false
	}
	secs, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return 0, false
	}
	total := mins*60 + secs
	d := time.Duration(total * float64(time.Second))
	if len(parts) == 3 {
		frac, err := strconv.ParseFloat("0."+parts[2], 64)
		if err == nil {
			d += time.Duration(frac * float64(time.Second))
		}
	}
	return d, true
}
