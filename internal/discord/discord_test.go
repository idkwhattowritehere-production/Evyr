package discord

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeDiscord emulates the Discord desktop IPC server over a unix socket.
type fakeDiscord struct {
	t      *testing.T
	ln     net.Listener
	mu     sync.Mutex
	frames []frame
	reject bool // answer handshake with CLOSE instead of READY
}

type frame struct {
	Op      int
	Payload map[string]any
}

func startFake(t *testing.T, reject bool) *fakeDiscord {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "discord-ipc-0"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeDiscord{t: t, ln: ln, reject: reject}
	go f.serve()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeDiscord) serve() {
	c, err := f.ln.Accept()
	if err != nil {
		return
	}
	r := bufio.NewReader(c)
	for {
		op, payload, err := readFrame(r)
		if err != nil {
			return
		}
		var m map[string]any
		_ = json.Unmarshal(payload, &m)
		f.mu.Lock()
		f.frames = append(f.frames, frame{Op: op, Payload: m})
		f.mu.Unlock()
		switch op {
		case opHandshake:
			if f.reject {
				body, _ := json.Marshal(map[string]any{
					"code":    4000,
					"message": "Invalid Client ID",
				})
				writeFrame(c, opClose, body)
				return
			}
			ready, _ := json.Marshal(map[string]any{
				"cmd": "DISPATCH", "evt": "READY", "nonce": nil,
				"data": map[string]any{"v": 1,
					"user": map[string]any{"id": "1", "username": "t"}},
			})
			writeFrame(c, opFrame, ready)
		case opFrame:
			nonce, _ := m["nonce"].(string)
			ack, _ := json.Marshal(map[string]any{
				"cmd": "SET_ACTIVITY", "evt": nil, "nonce": nonce,
				"data": map[string]any{},
			})
			writeFrame(c, opFrame, ack)
		}
	}
}

func (f *fakeDiscord) lastActivity() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.frames) - 1; i >= 0; i-- {
		if f.frames[i].Op == 1 {
			args, _ := f.frames[i].Payload["args"].(map[string]any)
			act, _ := args["activity"].(map[string]any)
			return act
		}
	}
	return nil
}

func (f *fakeDiscord) activityCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, fr := range f.frames {
		if fr.Op == 1 {
			n++
		}
	}
	return n
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func TestEndToEndPresence(t *testing.T) {
	oldTick := tickInterval
	tickInterval = 30 * time.Millisecond
	defer func() { tickInterval = oldTick }()

	fd := startFake(t, false)

	info := Info{
		Playing: true, Title: "Song A", Artist: "Artist B", Album: "Album C",
		Duration: 200 * time.Second, Position: 10 * time.Second,
	}
	Start(func() Info { return info })
	defer func() { getFn = nil }()

	waitFor(t, 5*time.Second, func() bool { return fd.activityCount() > 0 })

	act := fd.lastActivity()
	if act == nil {
		t.Fatal("no activity sent")
	}
	if act["name"] != "Evyr" {
		t.Errorf("name = %v", act["name"])
	}
	if act["type"] != float64(2) {
		t.Errorf("type = %v", act["type"])
	}
	if act["details"] != "Song A" {
		t.Errorf("details = %v", act["details"])
	}
	if act["state"] != "Artist B" {
		t.Errorf("state = %v", act["state"])
	}
	assets, _ := act["assets"].(map[string]any)
	if assets == nil || assets["large_image"] != "icon" {
		t.Errorf("assets = %v", act["assets"])
	}
	if assets["small_image"] != "play" || assets["small_text"] != "Playing" {
		t.Errorf("small asset while playing = %v/%v", assets["small_image"], assets["small_text"])
	}
	btns, _ := act["buttons"].([]any)
	if len(btns) != 1 {
		t.Fatalf("buttons = %v", act["buttons"])
	}
	b0, _ := btns[0].(map[string]any)
	if b0["label"] != "Get Evyr" || b0["url"] == "" {
		t.Errorf("button = %v", b0)
	}
	ts, _ := act["timestamps"].(map[string]any)
	if ts == nil || ts["end"] == nil {
		t.Errorf("timestamps = %v", act["timestamps"])
	}
	// the profile progress bar requires both start and end
	if ts == nil || ts["start"] == nil {
		t.Errorf("playing activity must carry a start timestamp: %v", act["timestamps"])
	}
}

func TestHandshakeRejected(t *testing.T) {
	oldTick := tickInterval
	tickInterval = 30 * time.Millisecond
	defer func() { tickInterval = oldTick }()

	fd := startFake(t, true)
	Start(func() Info { return Info{Playing: true, Title: "x"} })
	defer func() { getFn = nil }()

	// The loop must keep retrying, never getting stuck, and log the rejection.
	waitFor(t, 3*time.Second, func() bool { return fd.activityCount() == 0 })
}

func TestPausedOmitsTimestamps(t *testing.T) {
	sig, act := buildActivity(Info{Playing: true, Paused: true, Title: "T", Artist: "A"})
	if act == nil {
		t.Fatal("nil activity while paused")
	}
	m := act.(map[string]any)
	if _, ok := m["timestamps"]; ok {
		t.Error("paused activity must not carry timestamps")
	}
	if sig == "off" {
		t.Error("paused with a track should still have a signature")
	}
	assets := m["assets"].(map[string]any)
	if assets["small_image"] != "pause" || assets["small_text"] != "Paused" {
		t.Errorf("small asset while paused = %v/%v", assets["small_image"], assets["small_text"])
	}
}

func TestIdleClears(t *testing.T) {
	sig, act := buildActivity(Info{})
	if sig != "off" || act != nil {
		t.Errorf("idle: sig=%q act=%v", sig, act)
	}
}

// Make sure the payload matches what a real client sends (string nonce etc).
func TestSendActivityShape(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c2.Close()
	done := make(chan frame, 1)
	go func() {
		hdr := make([]byte, 8)
		if _, err := io.ReadFull(c2, hdr); err != nil {
			return
		}
		n := binary.LittleEndian.Uint32(hdr[4:8])
		p := make([]byte, n)
		_, _ = io.ReadFull(c2, p)
		var m map[string]any
		_ = json.Unmarshal(p, &m)
		// ACK with the same nonce, like the real Discord client.
		ack, _ := json.Marshal(map[string]any{
			"cmd": "SET_ACTIVITY", "evt": nil, "nonce": m["nonce"],
			"data": map[string]any{},
		})
		writeFrame(c2, opFrame, ack)
		done <- frame{Op: int(binary.LittleEndian.Uint32(hdr[0:4])), Payload: m}
	}()
	if err := sendActivity(c1, map[string]any{"name": "x"}); err != nil {
		t.Fatal(err)
	}
	fr := <-done
	if fr.Op != 1 {
		t.Errorf("op = %d", fr.Op)
	}
	if fr.Payload["cmd"] != "SET_ACTIVITY" {
		t.Errorf("cmd = %v", fr.Payload["cmd"])
	}
	if _, ok := fr.Payload["nonce"].(string); !ok {
		t.Errorf("nonce = %v (want string)", fr.Payload["nonce"])
	}
	args, _ := fr.Payload["args"].(map[string]any)
	if args == nil {
		t.Fatal("no args")
	}
	if pid, ok := args["pid"].(float64); !ok || int(pid) != os.Getpid() {
		t.Errorf("pid = %v", args["pid"])
	}
}
