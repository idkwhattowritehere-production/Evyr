// BETA cover-relay integration: replaces the static "icon" Discord asset with
// the real track cover. The cover bytes are uploaded to the ephemeral
// cover-hosting service (https://github.com/idkwhattowritehere-production/
// cover-hosting) and the returned public URL is used as large_image — Discord
// fetches the URL server-side. Everything is off by default and toggled from
// the settings screen.
package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"sync"
	"time"

	"github.com/idkwhattowritehere-production/Evyr/internal/version"
)

const (
	coverAPI       = "https://cover-hosting.onrender.com"
	coverTTL       = "300" // seconds; new track => new upload anyway
	coverBeatEvery = 60 * time.Second
)

// coverHTTP is generous on purpose: the free Render instance may need tens of
// seconds for a cold start.
var coverHTTP = &http.Client{Timeout: 45 * time.Second}

var (
	coverOn       bool
	coverOnMu     sync.Mutex
	coverFn       func(key string) []byte // fetches raw cover bytes for a coverArt id
	coverFnMu     sync.Mutex
	coverMu       sync.Mutex
	coverToken    string
	coverID       string // cover currently live on the relay
	coverURL      string // public URL of the live cover
	coverKey      string // coverArt id of the live cover
	coverTriedKey string
	coverTriedAt  time.Time
	coverLastBeat time.Time
)

// SetCoverEnabled turns the BETA cover feature on or off (off by default).
// Disabling tears the relay session down, which also deletes its covers, and
// the presence falls back to the static icon on the next tick.
func SetCoverEnabled(on bool) {
	coverOnMu.Lock()
	was := coverOn
	coverOn = on
	coverOnMu.Unlock()
	if was && !on {
		go coverTeardown()
	}
}

func coverEnabled() bool {
	coverOnMu.Lock()
	defer coverOnMu.Unlock()
	return coverOn
}

// SetCoverFetcher provides the callback that downloads the raw cover bytes
// for a Subsonic coverArt id (wired up in main.go).
func SetCoverFetcher(fn func(key string) []byte) {
	coverFnMu.Lock()
	coverFn = fn
	coverFnMu.Unlock()
}

// Shutdown is a best-effort cleanup for app exit: it removes the relay
// session and with it every uploaded cover.
func Shutdown() {
	coverTeardown()
}

// refreshCover keeps the relay state in sync with the playing track. Called
// once per loop tick while the feature is enabled; failures degrade to the
// static icon and are retried at most once a minute per track.
func refreshCover(in Info) {
	coverBeat()

	if in.CoverKey == "" {
		return
	}
	coverMu.Lock()
	if coverKey == in.CoverKey && (coverURL != "" || time.Since(coverTriedAt) < time.Minute) {
		coverMu.Unlock()
		return
	}
	coverMu.Unlock()

	coverFnMu.Lock()
	fn := coverFn
	coverFnMu.Unlock()
	if fn == nil {
		return
	}
	data := fn(in.CoverKey)
	if len(data) == 0 {
		coverMu.Lock()
		coverKey, coverURL, coverTriedAt = in.CoverKey, "", time.Now()
		coverMu.Unlock()
		return
	}
	url, id, err := coverUpload(data)
	coverMu.Lock()
	defer coverMu.Unlock()
	if err != nil {
		logErr("cover upload: %v", err)
		coverKey, coverURL, coverTriedAt = in.CoverKey, "", time.Now()
		return
	}
	coverKey, coverURL, coverID, coverTriedAt = in.CoverKey, url, id, time.Time{}
}

// coverBeat keeps the relay session alive (must heartbeat at least every
// 120 s or the session — and its covers — is collected).
func coverBeat() {
	coverMu.Lock()
	token := coverToken
	due := token != "" && time.Since(coverLastBeat) > coverBeatEvery
	coverMu.Unlock()
	if !due {
		return
	}
	req, err := http.NewRequest("POST", coverAPI+"/api/sessions/heartbeat", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := coverHTTP.Do(req)
	if err != nil {
		return // transient; retry on the next beat
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
		// Session is gone (service restarted): re-create it lazily.
		coverMu.Lock()
		coverToken, coverURL, coverID, coverKey = "", "", "", ""
		coverMu.Unlock()
		return
	}
	coverMu.Lock()
	coverLastBeat = time.Now()
	coverMu.Unlock()
}

// ensureCoverSession creates a relay session lazily on the first upload.
func ensureCoverSession() (string, error) {
	coverMu.Lock()
	token := coverToken
	coverMu.Unlock()
	if token != "" {
		return token, nil
	}
	resp, err := coverHTTP.Post(coverAPI+"/api/sessions", "application/json", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("session: %s", resp.Status)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil || out.Token == "" {
		return "", fmt.Errorf("session decode: %v", err)
	}
	coverMu.Lock()
	coverToken = out.Token
	coverLastBeat = time.Now()
	coverMu.Unlock()
	return out.Token, nil
}

// coverUpload posts the cover bytes and returns (publicURL, coverID).
// A session may hold at most 2 live covers, so on 409 the previous cover is
// deleted and the upload retried once.
func coverUpload(data []byte) (string, string, error) {
	url, id, err := doUpload(data)
	if err == nil {
		return url, id, nil
	}
	if !bytes.Contains([]byte(err.Error()), []byte("409")) {
		return "", "", err
	}
	coverMu.Lock()
	old := coverID
	coverMu.Unlock()
	if old != "" {
		coverDelete(old)
	}
	return doUpload(data)
}

func doUpload(data []byte) (string, string, error) {
	token, err := ensureCoverSession()
	if err != nil {
		return "", "", err
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", "cover.png")
	if err != nil {
		return "", "", err
	}
	if _, err := fw.Write(data); err != nil {
		return "", "", err
	}
	if err := w.WriteField("ttl", coverTTL); err != nil {
		return "", "", err
	}
	if err := w.Close(); err != nil {
		return "", "", err
	}
	req, err := http.NewRequest("POST", coverAPI+"/api/covers", &body)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := coverHTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", "", fmt.Errorf("upload: %s", resp.Status)
	}
	var out struct {
		CoverID string `json:"cover_id"`
		URL     string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil || out.URL == "" {
		return "", "", fmt.Errorf("upload decode: %v", err)
	}
	return out.URL, out.CoverID, nil
}

func coverDelete(id string) {
	coverMu.Lock()
	token := coverToken
	coverMu.Unlock()
	if token == "" {
		return
	}
	req, err := http.NewRequest("DELETE", coverAPI+"/api/covers/"+id, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, err := coverHTTP.Do(req); err == nil {
		resp.Body.Close()
	}
}

// coverTeardown removes the session (and all of its covers).
func coverTeardown() {
	coverMu.Lock()
	token := coverToken
	coverToken, coverID, coverURL, coverKey = "", "", "", ""
	coverMu.Unlock()
	if token == "" {
		return
	}
	req, err := http.NewRequest("DELETE", coverAPI+"/api/sessions", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, err := coverHTTP.Do(req); err == nil {
		resp.Body.Close()
	}
}

// largeAsset returns what to put into assets.large_image plus the tooltip
// text. With the BETA cover feature on, the tooltip is "Evyr v<version>";
// without a successfully uploaded cover it falls back to the static icon.
func largeAsset() (string, string) {
	if coverEnabled() {
		coverMu.Lock()
		u := coverURL
		coverMu.Unlock()
		if u != "" {
			return u, "Evyr v" + version.Version
		}
		return "icon", "Evyr v" + version.Version
	}
	return "icon", "Terminal client for Subsonic API servers"
}
