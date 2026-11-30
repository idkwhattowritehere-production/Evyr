package ui

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/image/draw"
)

func renderCover(data []byte, cols int) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	rows := cols / 2
	b := src.Bounds()
	if b.Dx() < 4 || b.Dy() < 4 {
		return "", false
	}
	dst := image.NewRGBA(image.Rect(0, 0, cols, rows*2))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	var sb strings.Builder
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			top := colorAt(dst, x, y*2)
			bot := colorAt(dst, x, y*2+1)
			sb.WriteString(cell(top, bot))
		}
		if y < rows-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String(), true
}

func cell(top, bot color.Color) string {
	tr, tg, tb, _ := top.RGBA()
	br, bg, bb, _ := bot.RGBA()
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀\x1b[0m",
		tr>>8, tg>>8, tb>>8, br>>8, bg>>8, bb>>8)
}

func colorAt(img *image.RGBA, x, y int) color.Color {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return color.Black
	}
	i := img.PixOffset(x, y)
	return color.RGBA{R: img.Pix[i], G: img.Pix[i+1], B: img.Pix[i+2], A: 255}
}

func placeholderCover(seed string, cols int) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	hue := int(h.Sum32() % 360)
	rows := cols / 2
	var out []string
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			f := float64(y) / float64(rows) * 0.35
			r, g, b := hsl(hue, 0.45, 0.18+f)
			out = append(out, fmt.Sprintf("\x1b[48;2;%d;%d;%dm \x1b[0m", r, g, b))
		}
		if y < rows-1 {
			out = append(out, "\n")
		}
	}
	s := ""
	for _, part := range out {
		s += part
	}
	return s
}

func hsl(h int, s, l float64) (int, int, int) {
	c := (1 - abs(2*l-1)) * s
	x := c * (1 - abs(float64(h%120)/60.0-1))
	m := l - c/2
	r, g, b := 0.0, 0.0, 0.0
	switch hh := float64(h) / 60; {
	case hh < 1:
		r, g, b = c, x, 0
	case hh < 2:
		r, g, b = x, c, 0
	case hh < 3:
		r, g, b = 0, c, x
	case hh < 4:
		r, g, b = 0, x, c
	case hh < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return int((r + m) * 255), int((g + m) * 255), int((b + m) * 255)
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func fits(s string, w int) string { return lipgloss.NewStyle().MaxWidth(w).Render(s) }

func substrANSI(s string, start, width int) string {
	var b strings.Builder
	vis := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			b.WriteRune(r)
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			b.WriteRune(r)
			continue
		}
		if vis >= start && vis < start+width {
			b.WriteRune(r)
		}
		vis++
	}
	return b.String()
}

func truncateANSI(s string, width int) string {
	return substrANSI(s, 0, width)
}

func cropCover(art string, cols, rows int) string {
	lines := strings.Split(art, "\n")
	if len(lines) == 0 {
		return art
	}
	if rows > len(lines) {
		rows = len(lines)
	}
	rowStart := (len(lines) - rows) / 2
	colStart := (tileWidth - cols) / 2
	if colStart < 0 {
		colStart = 0
	}
	var out []string
	for _, line := range lines[rowStart : rowStart+rows] {
		out = append(out, truncateANSI(substrANSI(line, colStart, cols), cols))
	}
	return strings.Join(out, "\n")
}

var placeholderCache = map[string]string{}

func cachedPlaceholder(seed string, cols int) string {
	if s, ok := placeholderCache[seed]; ok {
		return s
	}
	s := placeholderCover(seed, cols)
	placeholderCache[seed] = s
	return s
}

func joinRow(cells []string, gap string) string {
	if len(cells) == 0 {
		return ""
	}
	maxLines := 0
	widths := make([][]int, len(cells))
	split := make([][]string, len(cells))
	for i, c := range cells {
		lines := strings.Split(c, "\n")
		split[i] = lines
		if len(lines) > maxLines {
			maxLines = len(lines)
		}
		ws := make([]int, len(lines))
		for j, l := range lines {
			ws[j] = lipgloss.Width(l)
		}
		widths[i] = ws
	}
	maxW := make([]int, len(cells))
	for i := range cells {
		for _, w := range widths[i] {
			if w > maxW[i] {
				maxW[i] = w
			}
		}
	}
	var out []string
	for j := 0; j < maxLines; j++ {
		var parts []string
		for i := range cells {
			var line string
			w := 0
			if j < len(split[i]) {
				line = split[i][j]
				w = widths[i][j]
			}
			if pad := maxW[i] - w; pad > 0 {
				line += strings.Repeat(" ", pad)
			}
			parts = append(parts, line)
		}
		out = append(out, strings.Join(parts, gap))
	}
	return strings.Join(out, "\n")
}
