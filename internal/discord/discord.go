// Package discord implements Discord Rich Presence for the client: it shows
// "Listening to Navidrome TUI" with the current track, artist, a live
// progress timestamp, the client version as the large-image tooltip and a
// "Get Navidrome TUI" button. It speaks the Discord IPC protocol (local
// socket / named pipe) directly — no external dependencies.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/idkwhattowritehere-production/navidrome-tui/internal/version"
)

const (
	clientID = "1577729975014924438"
	repoURL  = "https://github.com/idkwhattowritehere-production/navidrome-tui"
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
}

// IPC opcode numbers (Discord RPC protocol).
const (
	opHandshake   = 0
	opFrame       = 1
	opSetActivity = 1 // cmd inside an opFrame payload
)

var (
	getFn func() Info
	dead  int32 // set by the reader goroutine when the connection drops
)

// Start launches the presence goroutine. getInfo is polled twice a second;
// updates are only sent to Discord when something meaningfully changed.
func Start(getInfo func() Info) {
	getFn = getInfo
	go loop()
}

func loop() {
	var conn io.ReadWriteCloser
	var lastSig string
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if conn != nil && atomic.LoadInt32(&dead) == 1 {
			conn.Close()
			conn = nil
			atomic.StoreInt32(&dead, 0)
		}
		if conn == nil {
			c, err := dialIPC()
			if err != nil {
				continue // Discord is probably not running; retry next tick
			}
			if err := handshake(c); err != nil {
				c.Close()
				continue
			}
			conn = c
			go drain(c)
			lastSig = "" // force a full update after (re)connect
		}
		if getFn == nil {
			continue
		}
		sig, activity := buildActivity(getFn(), lastSig)
		if sig == lastSig {
			continue
		}
		if err := sendActivity(conn, activity); err != nil {
			conn.Close()
			conn = nil
			continue
		}
		lastSig = sig
	}
}

// buildActivity computes a change signature and the activity payload for the
// current playback state. A nil activity clears the presence.
func buildActivity(in Info, _ string) (string, any) {
	if !in.Playing || in.Title == "" {
		return "off", nil // cleared once, then sig matches and no resend
	}
	var end int64
	if !in.Paused && in.Duration > 0 {
		rem := in.Duration - in.Position
		if rem < 0 {
			rem = 0
		}
		end = time.Now().Add(rem).UnixMilli()
	}
	activity := map[string]any{
		"name":    "Navidrome TUI",
		"type":    2, // LISTENING
		"details": in.Title,
		"state":   in.Artist,
		"assets": map[string]any{
			"large_image": "icon",
			"large_text":  "Navidrome TUI v" + version.Version,
		},
		"buttons": []map[string]string{
			{"label": "Get Navidrome TUI", "url": repoURL},
		},
		"instance": false,
	}
	if end > 0 {
		activity["timestamps"] = map[string]any{"end": end}
	}
	// 10s buckets on the end timestamp keep updates rare but correct drift
	// after seeks; play/pause/track changes change the signature instantly.
	sig := fmt.Sprintf("%s|%s|%v|%d", in.Title, in.Artist, in.Paused, end/10000)
	return sig, activity
}

func handshake(c io.ReadWriteCloser) error {
	hb, err := json.Marshal(map[string]any{"v": 1, "client_id": clientID})
	if err != nil {
		return err
	}
	if err := writeFrame(c, opHandshake, hb); err != nil {
		return err
	}
	_, _, err = readFrame(c) // READY frame; content not needed
	return err
}

func sendActivity(c io.Writer, activity any) error {
	payload, err := json.Marshal(map[string]any{
		"cmd": "SET_ACTIVITY",
		"args": map[string]any{
			"pid":      os.Getpid(),
			"activity": activity,
		},
		"nonce": fmt.Sprintf("%d", time.Now().UnixNano()),
	})
	if err != nil {
		return err
	}
	return writeFrame(c, opFrame, payload)
}

// drain keeps reading frames so Discord's side never blocks; it marks the
// connection dead when the read fails.
func drain(c io.ReadWriteCloser) {
	for {
		if _, _, err := readFrame(c); err != nil {
			atomic.StoreInt32(&dead, 1)
			return
		}
	}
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
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return op, payload, nil
}
