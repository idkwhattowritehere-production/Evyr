package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/Evyr/internal/subsonic"
)

func mkSongs(n int) []subsonic.Song {
	songs := make([]subsonic.Song, n)
	for i := range songs {
		songs[i] = subsonic.Song{ID: string(rune('a' + i)), Title: strings.Repeat("t", i+1)}
	}
	return songs
}

// Bug fix: with shuffle on, playing any track must queue the WHOLE list
// (clicked track first, the rest shuffled) — not just the tail after it.
func TestShufflePlayQueuesWholeList(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.view = viewAlbumDetail
	a.songs = mkSongs(63)
	a.songCursor = 5
	a.shuffle = true

	_ = a.playFromList() // playQueue is a no-op without a player; the queue is what we verify
	if len(a.queue) != 63 {
		t.Fatalf("queue length = %d, want 63 (whole list)", len(a.queue))
	}
	if a.queue[0].ID != a.songs[5].ID {
		t.Fatalf("clicked track must play first, got %s", a.queue[0].ID)
	}
	seen := map[string]bool{}
	for _, s := range a.queue {
		if seen[s.ID] {
			t.Fatalf("duplicate track %s in queue", s.ID)
		}
		seen[s.ID] = true
	}
	// the rest must actually be shuffled, not just the tail after the click
	sameAsSource := true
	for i := 1; i < len(a.queue); i++ {
		want := a.songs[i-1].ID
		if i == 6 {
			want = a.songs[62].ID
		}
		if a.queue[i].ID != want {
			sameAsSource = false
			break
		}
	}
	if sameAsSource {
		t.Error("rest of the queue was not shuffled")
	}
}

// Without shuffle the old behavior stays: queue from the clicked track on.
func TestNoShuffleQueueKeepsTailBehavior(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.view = viewAlbumDetail
	a.songs = mkSongs(10)
	a.songCursor = 3
	_ = a.playFromList()
	if len(a.queue) != 7 {
		t.Fatalf("queue length = %d, want 7", len(a.queue))
	}
	if a.queue[0].ID != a.songs[3].ID {
		t.Fatalf("first queued = %s, want %s", a.queue[0].ID, a.songs[3].ID)
	}
}

func TestPlaylistButtonsRenderAndClick(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.view = viewAlbumDetail
	a.detailKind = "playlist"
	a.detailAlbum = &subsonic.Album{Title: "My playlist", Artist: "63 songs"}
	a.songs = mkSongs(63)
	a.width, a.height = 100, 30

	out := stripA(a.View())
	if !strings.Contains(out, "Play playlist") || !strings.Contains(out, "Shuffle and play") {
		t.Fatalf("playlist buttons missing from render:\n%s", out)
	}
	// buttons must not leak into album detail
	a.detailKind = "album"
	if strings.Contains(stripA(a.View()), "Shuffle and play") {
		t.Error("playlist buttons must not render in album detail")
	}
	a.detailKind = "playlist"

	lines := strings.Split(stripA(a.View()), "\n")

	// find the click rows registered for the two buttons
	var plClicks []click
	for _, c := range a.clicks {
		if c.kind == ckPlPlay || c.kind == ckPlShuffle {
			plClicks = append(plClicks, c)
		}
	}
	if len(plClicks) != 2 {
		t.Fatalf("expected 2 playlist button clicks, got %d", len(plClicks))
	}
	// the clicked row must actually contain the button text
	for _, c := range plClicks {
		if c.y0 >= len(lines) || !strings.Contains(lines[c.y0], "Play playlist") && !strings.Contains(lines[c.y0], "Shuffle and play") {
			t.Fatalf("click at row %d does not match a button row: %q", c.y0, lines[min(c.y0, len(lines)-1)])
		}
	}

	// "Play playlist" queues everything in order from the first track
	m, _ := a.dispatchClick(click{kind: ckPlPlay})
	_ = m
	if len(a.queue) != 63 || a.queue[0].ID != a.songs[0].ID {
		t.Fatalf("Play playlist: queue len=%d first=%s", len(a.queue), a.queue[0].ID)
	}

	// "Shuffle and play" queues everything shuffled and starts a random track
	m, _ = a.dispatchClick(click{kind: ckPlShuffle})
	_ = m
	if len(a.queue) != 63 {
		t.Fatalf("Shuffle and play: queue len = %d, want 63", len(a.queue))
	}
	if a.queuePos < 0 || a.queuePos >= len(a.queue) {
		t.Fatalf("queuePos %d out of range", a.queuePos)
	}
	if !a.paused {
		t.Log("player is nil so current is not set; queuePos only checked")
	}
	_ = tea.Quit // keep tea import used
}

// Bug: pressing `s` AFTER starting playback (queue built as a tail) must
// rebuild the queue from the FULL source list, not just shuffle the tail.
func TestToggleShuffleRebuildsFullList(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.view = viewAlbumDetail
	a.songs = mkSongs(63)
	// play track #40 with shuffle OFF -> queue is a 23-track tail
	a.songCursor = 40
	_ = a.playFromList()
	if len(a.queue) != 23 {
		t.Fatalf("precondition: queue len = %d, want 23", len(a.queue))
	}
	a.current = &a.songs[40] // playQueue is a no-op without a player; set it directly
	// now toggle shuffle on while track #40 plays
	a.toggleShuffle()
	if !a.shuffle {
		t.Fatal("shuffle flag must be on")
	}
	if len(a.queue) != 63 {
		t.Fatalf("after `s` queue len = %d, want 63 (whole playlist)", len(a.queue))
	}
	if a.queue[0].ID != a.songs[40].ID {
		t.Fatalf("current track must stay first, got %s", a.queue[0].ID)
	}
	seen := map[string]bool{}
	for _, s := range a.queue {
		if seen[s.ID] {
			t.Fatalf("duplicate %s", s.ID)
		}
		seen[s.ID] = true
	}
}

// "Shuffle and play" must also turn the global shuffle mode ON, so tracks
// picked later keep queueing the whole (shuffled) list.
func TestShuffleAndPlayEnablesShuffleMode(t *testing.T) {
	a := NewApp(nil, subsonic.New("http://localhost", "u", "p"), nil, nil)
	a.songs = mkSongs(63)
	a.shuffle = false
	m, _ := a.dispatchClick(click{kind: ckPlShuffle})
	_ = m
	if !a.shuffle {
		t.Fatal("Shuffle and play must enable shuffle mode")
	}
	if len(a.queue) != 63 || a.queuePos < 0 || a.queuePos >= 63 {
		t.Fatalf("queue len=%d pos=%d", len(a.queue), a.queuePos)
	}
	// picking any other track afterwards must still queue the whole list
	a.view = viewAlbumDetail
	a.songCursor = 10
	_ = a.playFromList()
	if len(a.queue) != 63 {
		t.Fatalf("queue after later pick = %d, want 63", len(a.queue))
	}
}

// toggling `s` with nothing playing just flips the flag (unchanged behavior)
func TestToggleShuffleIdle(t *testing.T) {
	a := NewApp(nil, nil, nil, nil)
	a.toggleShuffle()
	if !a.shuffle {
		t.Fatal("flag must flip with empty queue")
	}
	if len(a.queue) != 0 {
		t.Fatal("no queue should be built while idle")
	}
}
