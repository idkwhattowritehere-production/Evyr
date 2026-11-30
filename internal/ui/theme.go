package ui

import (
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
