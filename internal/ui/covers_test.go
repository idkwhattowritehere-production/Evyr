package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func testPNG(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestRenderCover(t *testing.T) {
	data := testPNG(64, 64, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	art, ok := renderCover(data, 8)
	if !ok {
		t.Fatal("renderCover failed")
	}
	rows := strings.Split(art, "\n")
	if len(rows) != 4 {
		t.Fatalf("expected 4 rows for cols=8, got %d", len(rows))
	}
	if !strings.Contains(art, "▀") {
		t.Fatal("expected half-block glyphs")
	}
	if !strings.Contains(art, "\x1b[38;2;255;0;0m") {
		t.Fatal("expected truecolor red foreground")
	}
}

func TestRenderCoverInvalid(t *testing.T) {
	if _, ok := renderCover([]byte("not an image"), 8); ok {
		t.Fatal("expected failure for invalid data")
	}
}

func TestPlaceholderCover(t *testing.T) {
	p := placeholderCover("al-1", 10)
	rows := strings.Split(p, "\n")
	if len(rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(rows))
	}
}
