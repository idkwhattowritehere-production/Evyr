package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	fieldURL = iota
	fieldUser
	fieldPass
	fieldCount
)

type loginForm struct {
	inputs  [fieldCount]textinput.Model
	focus   int
	editing bool
	err     string
	submit  bool
}

func newLogin(cfgURL, cfgUser string) loginForm {
	var f loginForm
	for i := range f.inputs {
		in := textinput.New()
		switch i {
		case fieldURL:
			in.Placeholder = "http://navidrome.example.com:4533"
			in.Prompt = "Server ▸ "
			if cfgURL != "" {
				in.SetValue(cfgURL)
			}
		case fieldUser:
			in.Placeholder = "username"
			in.Prompt = "User    ▸ "
			if cfgUser != "" {
				in.SetValue(cfgUser)
			}
		case fieldPass:
			in.Placeholder = "password"
			in.Prompt = "Pass    ▸ "
			in.EchoMode = textinput.EchoPassword
			in.EchoCharacter = '•'
		}
		f.inputs[i] = in
	}
	f.focusEditing(0)
	return f
}

func (f *loginForm) focusEditing(idx int) {
	f.editing = true
	f.focus = idx
	for i := range f.inputs {
		f.inputs[i].Blur()
	}
	f.inputs[idx].Focus()
}

func (f loginForm) focused() bool { return f.editing }

func (f loginForm) update(msg tea.Msg) (loginForm, tea.Cmd, bool) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "tab", "down":
			f.focusEditing((f.focus + 1) % fieldCount)
			return f, nil, true
		case "shift+tab", "up":
			f.focusEditing((f.focus + fieldCount - 1) % fieldCount)
			return f, nil, true
		case "esc":
			f.editing = false
			return f, nil, true
		case "enter":
			f.submit = true
			return f, nil, true
		}
	}
	var cmds []tea.Cmd
	for i := range f.inputs {
		var c tea.Cmd
		f.inputs[i], c = f.inputs[i].Update(msg)
		cmds = append(cmds, c)
	}
	return f, tea.Batch(cmds...), true
}

func (f *loginForm) view(width int) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(1, 3).
		Width(56)

	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#1DB954", Dark: "#1DB954"}).
		Render("♫  Navidrome TUI")
	sub := lipgloss.NewStyle().Foreground(dimColor).Render("Connect to your Navidrome / Subsonic server")

	var b strings.Builder
	b.WriteString(title + "\n" + sub + "\n\n")
	for i := range f.inputs {
		b.WriteString(f.inputs[i].View() + "\n")
	}
	if f.err != "" {
		b.WriteString("\n" + errorStyle.Render("✗ "+f.err))
	}
	if f.submit {
		b.WriteString("\n" + dimStyle.Render("Connecting…"))
	}
	b.WriteString("\n\n" + dimStyle.Render("tab/↑↓ move · enter connect · esc cancel"))
	return lipgloss.Place(width-4, 0, lipgloss.Center, lipgloss.Top, box.Render(b.String()))
}

func (f *loginForm) values() (url, user, pass string) {
	return strings.TrimSpace(f.inputs[fieldURL].Value()),
		strings.TrimSpace(f.inputs[fieldUser].Value()),
		f.inputs[fieldPass].Value()
}
