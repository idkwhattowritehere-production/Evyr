// Package discord implements Discord Rich Presence for the client: it shows
// "Listening to Evyr" with the current track, artist, a live progress
// timestamp, a profile progress bar while playing, an "Evyr v<version>" icon
// tooltip and a
// "Get Evyr" button. It speaks the Discord IPC protocol (local
// socket / named pipe) directly — no external dependencies.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

const (
	clientID = "1577729975014924438"
	repoURL  = "https://github.com/idkwhattowritehere-production/Evyr"
)

// Info is the playback snapshot the UI provides for the presence update.
type Info struct {
	Playing  bool
	Paused   bool
	Title    string
	Artist   string
	Album    string
	Duration time.Duration
	Position time.Duration
	CoverKey string // Subsonic coverArt id, for the BETA cover feature
}

// IPC opcode numbers (Discord RPC protocol).
const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
)

// rpcResponse is the envelope Discord answers every command with.
type rpcResponse struct {
	Cmd   string          `json:"cmd"`
	Evt   string          `json:"evt"`
	Nonce string          `json:"nonce"`
	Data  json.RawMessage `json:"data"`
}

// rpcError is the Data of an ERROR response.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var (
	getFn func() Info
	// poll interval; a var so tests can speed the loop up.
	tickInterval = 2 * time.Second
)

// enabled gates the whole presence; toggled from the settings screen.
var enabled = true

// SetEnabled turns the Rich Presence on or off. Disabling clears the
// presence from Discord on the next tick; re-enabling reconnects.
func SetEnabled(on bool) {
	enabled = on
}

func isEnabled() bool { return enabled }

// Start launches the presence goroutine. getInfo is polled twice a second;
// updates are only sent to Discord when something meaningfully changed.
func Start(getInfo func() Info) {
	getFn = getInfo
	go loop()
}

func loop() {
	var conn io.ReadWriteCloser
	var lastSig string
	tick := time.NewTicker(tickInterval)
	defer tick.Stop()
	for range tick.C {
		if !isEnabled() {
			// Clear the presence once, then drop the connection until re-enabled.
			if conn != nil {
				_ = sendActivity(conn, nil)
				conn.Close()
				conn = nil
				lastSig = ""
			}
			continue
		}
		if conn == nil {
			c, err := dialIPC()
			if err != nil {
				continue // Discord is probably not running; retry next tick
			}
			if err := handshake(c); err != nil {
				c.Close()
				logErr("handshake: %v", err)
				continue
			}
			conn = c
			lastSig = "" // force a full update after (re)connect
		}
		if getFn == nil {
			continue
		}
		info := getFn()
		if coverEnabled() {
			refreshCover(info)
		}
		sig, activity := buildActivity(info)
		if sig == lastSig {
			continue
		}
		if err := sendActivity(conn, activity); err != nil {
			conn.Close()
			conn = nil
			logErr("set activity: %v", err)
			continue
		}
		lastSig = sig
	}
}

// buildActivity computes a change signature and the activity payload for the
// current playback state. A nil activity clears the presence.
func buildActivity(in Info) (string, any) {
	if !in.Playing || in.Title == "" {
		return "off", nil // cleared once, then sig matches and no resend
	}
	// Discord renders the profile progress bar only when BOTH start and end
	// are present; end alone shows a plain countdown. So while the music is
	// playing (not paused) send start = now - position and end = now + rest.
	var start, end int64
	if !in.Paused && in.Duration > 0 {
		now := time.Now()
		pos := in.Position
		if pos < 0 {
			pos = 0
		}
		rem := in.Duration - pos
		if rem < 0 {
			rem = 0
		}
		start = now.Add(-pos).UnixMilli()
		end = now.Add(rem).UnixMilli()
	}
	largeImage, largeText := largeAsset()
	activity := map[string]any{
		"name":    "Evyr",
		"type":    2, // LISTENING
		"details": in.Title,
		"state":   in.Artist,
		"assets": map[string]any{
			"large_image": largeImage,
			"large_text":  largeText,
			"small_image": smallImage(in),
			"small_text":  smallText(in),
		},
		"buttons": []map[string]string{
			{"label": "Get Evyr", "url": repoURL},
		},
		"instance": false,
	}
	if end > 0 {
		activity["timestamps"] = map[string]any{"start": start, "end": end}
	}
	// 10s buckets on the end timestamp keep updates rare but correct drift
	// after seeks; play/pause/track/cover changes change the signature instantly.
	sig := fmt.Sprintf("%s|%s|%v|%d|%s", in.Title, in.Artist, in.Paused, end/10000, largeImage)
	return sig, activity
}

// smallImage / smallText add the small badge icon in the corner of the
// large cover: a play symbol while music plays, a pause symbol when paused.
// The assets named "play" and "pause" must exist on the Discord application.
func smallImage(in Info) string {
	if in.Paused {
		return "pause"
	}
	return "play"
}

func smallText(in Info) string {
	if in.Paused {
		return "Paused"
	}
	return "Playing"
}

// handshake performs the op-0 handshake and validates the READY reply. A
// rejected client id arrives as a CLOSE (op 2) frame — that must not be
// mistaken for success.
func handshake(c io.ReadWriteCloser) error {
	hb, err := json.Marshal(map[string]any{"v": 1, "client_id": clientID})
	if err != nil {
		return err
	}
	setDeadline(c, 5*time.Second)
	if err := writeFrame(c, opHandshake, hb); err != nil {
		return err
	}
	op, payload, err := readFrame(c)
	if err != nil {
		return fmt.Errorf("no READY: %w", err)
	}
	var resp rpcResponse
	if err := json.Unmarshal(payload, &resp); err != nil {
		return nil // unexpected shape — accept anyway
	}
	if op == opClose || resp.Evt == "ERROR" || resp.Evt == "CLOSE" {
		return fmt.Errorf("rejected: %s", decodeErr(resp))
	}
	return nil
}

func sendActivity(c io.ReadWriteCloser, activity any) error {
	nonce := fmt.Sprintf("%d", time.Now().UnixNano())
	payload, err := json.Marshal(map[string]any{
		"cmd": "SET_ACTIVITY",
		"args": map[string]any{
			"pid":      os.Getpid(),
			"activity": activity,
		},
		"nonce": nonce,
	})
	if err != nil {
		return err
	}
	setDeadline(c, 5*time.Second)
	if err := writeFrame(c, opFrame, payload); err != nil {
		return err
	}
	// Wait for the ACK with the matching nonce; skip stray frames.
	for {
		op, body, err := readFrame(c)
		if err != nil {
			return fmt.Errorf("no ack: %w", err)
		}
		var resp rpcResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			continue
		}
		if resp.Nonce != "" && resp.Nonce != nonce {
			continue
		}
		if op == opClose || resp.Evt == "ERROR" {
			return fmt.Errorf("rejected: %s", decodeErr(resp))
		}
		return nil
	}
}

func decodeErr(resp rpcResponse) string {
	var e rpcError
	if json.Unmarshal(resp.Data, &e) == nil && e.Message != "" {
		return fmt.Sprintf("%s (code %d)", e.Message, e.Code)
	}
	if resp.Evt != "" {
		return resp.Evt
	}
	return "unknown error"
}

// setDeadline applies a read/write deadline when the transport supports it
// (Windows needs the pipe opened with FILE_FLAG_OVERLAPPED for that).
func setDeadline(c io.ReadWriteCloser, d time.Duration) {
	type deadliner interface{ SetDeadline(time.Time) error }
	if dl, ok := c.(deadliner); ok {
		_ = dl.SetDeadline(time.Now().Add(d))
	}
}

// logErr appends protocol errors to a small log file so a non-working
// presence can be diagnosed from the user's side.
func logErr(format string, args ...any) {
	f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s discord: %s\n",
		time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

func logPath() string {
	name := "evyr.log"
	for _, dir := range []string{os.Getenv("TEMP"), os.Getenv("TMP"), os.TempDir()} {
		if dir != "" {
			return dir + string(os.PathSeparator) + name
		}
	}
	return name
}

func writeFrame(w io.Writer, op int, payload []byte) error {
	hdr := make([]byte, 8)
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(op))
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(payload)))
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func readFrame(r io.Reader) (int, []byte, error) {
	hdr := make([]byte, 8)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}
	op := int(binary.LittleEndian.Uint32(hdr[0:4]))
	n := binary.LittleEndian.Uint32(hdr[4:8])
	if n > 1<<20 {
		return 0, nil, fmt.Errorf("frame too large: %d", n)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return op, payload, nil
}
