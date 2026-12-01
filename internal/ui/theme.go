package ui

import (
	"fmt"
	"math"
	"strconv"

	"github.com/charmbracelet/lipgloss"
)

const tileWidth = 24

type Theme struct {
	Name   string
	Accent string
	BG     string
	FG     string
	Dim    string
	Sel    string
}

var themes = []Theme{
	{Name: "spotify", Accent: "#1DB954", BG: "#121212", FG: "#ffffff", Dim: "#8a8f98", Sel: "#0f110f"},
	{Name: "gruvbox", Accent: "#fabd2f", BG: "#282828", FG: "#ebdbb2", Dim: "#928374", Sel: "#1d2021"},
	{Name: "dracula", Accent: "#bd93f9", BG: "#282a36", FG: "#f8f8f2", Dim: "#6272a4", Sel: "#1e2029"},
	{Name: "github", Accent: "#238636", BG: "#0d1117", FG: "#e6edf3", Dim: "#7d8590", Sel: "#0a0c10"},
	{Name: "everforest", Accent: "#a7c080", BG: "#2f383e", FG: "#d3c6aa", Dim: "#859289", Sel: "#272e33"},
	{Name: "material", Accent: "#80cbc4", BG: "#263238", FG: "#eceff1", Dim: "#78909c", Sel: "#1c262b"},
	{Name: "matrix", Accent: "#00ff41", BG: "#000000", FG: "#39ff6e", Dim: "#0a8f2c", Sel: "#003b0f"},
	{Name: "nord", Accent: "#88c0d0", BG: "#2e3440", FG: "#eceff4", Dim: "#7b88a1", Sel: "#242933"},
	{Name: "tokyonight", Accent: "#7aa2f7", BG: "#1a1b26", FG: "#c0caf5", Dim: "#565f89", Sel: "#16161e"},
}

var (
	accent       lipgloss.Color
	dimColor     lipgloss.Color
	dimStyle     lipgloss.Style
	accentStyle  lipgloss.Style
	errorStyle   lipgloss.Style
	selectedSty  lipgloss.Style
	titleStyle   lipgloss.Style
	headerStyle  lipgloss.Style
	playingStyle lipgloss.Style
	spinner      = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

func themeIndex(name string) int {
	for i, t := range themes {
		if t.Name == name {
			return i
		}
	}
	return 0
}

var currentThemeIdx int

func applyThemeIdxGlobal(i int) {
	currentThemeIdx = i
}

func applyTheme(t Theme) {
	accent = lipgloss.Color(t.Accent)
	dimColor = lipgloss.Color(t.Dim)
	dimStyle = lipgloss.NewStyle().Foreground(dimColor)
	accentStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8"))
	selectedSty = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Sel)).Background(accent).Bold(true)
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.FG))
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	playingStyle = lipgloss.NewStyle().Foreground(accent)
}

func init() {
	applyTheme(themes[0])
}

func CurrentThemeBG() string {
	return themes[themeIdxSafe()].BG
}

func themeIdxSafe() int { return currentThemeIdx }

var customTheme = Theme{Name: "custom", Accent: "#1DB954", BG: "#121212", FG: "#f2f2f2", Dim: "#8a8f98", Sel: "#0d0d0d"}

var bgOptions = []string{"#121212", "#000000", "#1a1b26", "#1e1e2e", "#282828", "#2e3440", "#2f383e", "#f5f5f5"}
var accentOptions = []string{"#1DB954", "#a7c080", "#88c0d0", "#7aa2f7", "#bd93f9", "#f38ba8", "#fabd2f", "#00ff41", "#ff6b6b", "#80cbc4"}

func init() {
	themes = append(themes, customTheme)
}

func hexRGB(hex string) (int, int, int, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF), true
}

func lum(hex string) float64 {
	r, g, b, ok := hexRGB(hex)
	if !ok {
		return 0
	}
	const lin = 1 / 12.92
	conv := func(c int) float64 {
		f := float64(c) / 255
		if f <= 0.04045 {
			return f * lin
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*conv(r) + 0.7152*conv(g) + 0.0722*conv(b)
}

func blend(a, b string, t float64) string {
	ar, ag, ab, ok1 := hexRGB(a)
	br, bg, bb, ok2 := hexRGB(b)
	if !ok1 || !ok2 {
		return a
	}
	mix := func(x, y int) int {
		return int(float64(x)*(1-t) + float64(y)*t)
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

// SetCustomColors rebuilds the custom theme around the chosen background and
// accent, applying readable foreground/dim/sel colors automatically.
func SetCustomColors(bg, accentHex string) {
	if lum(bg) < 0.5 {
		customTheme.FG = "#f2f2f2"
		customTheme.Dim = blend(bg, "#ffffff", 0.45)
	} else {
		customTheme.FG = "#1a1a1a"
		customTheme.Dim = blend(bg, "#000000", 0.45)
	}
	customTheme.BG = bg
	customTheme.Accent = accentHex
	customTheme.Sel = blend(bg, "#000000", 0.3)
	applyTheme(customTheme)
}

func CustomColors() (string, string) {
	return customTheme.BG, customTheme.Accent
}
