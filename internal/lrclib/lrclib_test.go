package lrclib

import (
	"testing"
	"time"
)

func TestParseLRCSyncedLines(t *testing.T) {
	src := "[ar:Artist]\n[00:12.00]second\n[00:05.50]first\n[01:02.123]third\n"
	got := ParseLRC(src)
	if len(got) != 3 {
		t.Fatalf("expected 3 timed lines, got %d: %+v", len(got), got)
	}
	if got[0].Text != "first" || got[0].Time != 5500*time.Millisecond {
		t.Fatalf("line 0 wrong: %+v", got[0])
	}
	if got[1].Text != "second" || got[1].Time != 12*time.Second {
		t.Fatalf("line 1 wrong: %+v", got[1])
	}
	if got[2].Text != "third" || got[2].Time != 62*time.Second+123*time.Millisecond {
		t.Fatalf("line 2 wrong: %+v", got[2])
	}
}

func TestParseLRCMultipleStamps(t *testing.T) {
	src := "[00:10.00][01:30.00]chorus\n"
	got := ParseLRC(src)
	if len(got) != 2 {
		t.Fatalf("expected 2 lines from dual stamps, got %d", len(got))
	}
	if got[0].Time != 10*time.Second || got[1].Time != 90*time.Second {
		t.Fatalf("stamps wrong: %+v", got)
	}
	if got[0].Text != "chorus" || got[1].Text != "chorus" {
		t.Fatalf("text wrong: %+v", got)
	}
}

func TestParseLRCSkipsMetadata(t *testing.T) {
	src := "[ti:Song]\n[by:Someone]\n[offset:+500]\n[00:01.00]real\n"
	got := ParseLRC(src)
	if len(got) != 1 || got[0].Text != "real" {
		t.Fatalf("metadata lines should be skipped: %+v", got)
	}
}

func TestPlainLines(t *testing.T) {
	got := plainLines("first\n\n  second  \n\n")
	if len(got) != 2 {
		t.Fatalf("expected 2 plain lines, got %d", len(got))
	}
	if got[0].Text != "first" || got[0].Time != 0 {
		t.Fatalf("plain line wrong: %+v", got[0])
	}
	if got[1].Text != "second" {
		t.Fatalf("plain line 2 wrong: %+v", got[1])
	}
}
