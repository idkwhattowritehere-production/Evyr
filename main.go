package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/navidrome-tui/internal/config"
	"github.com/idkwhattowritehere-production/navidrome-tui/internal/discord"
	"github.com/idkwhattowritehere-production/navidrome-tui/internal/media"
	"github.com/idkwhattowritehere-production/navidrome-tui/internal/player"
	"github.com/idkwhattowritehere-production/navidrome-tui/internal/subsonic"
	"github.com/idkwhattowritehere-production/navidrome-tui/internal/ui"
)

func main() {
	cfg, _ := config.Load()

	var client *subsonic.Client
	if cfg != nil && cfg.ServerURL != "" && cfg.Username != "" && cfg.Password != "" {
		client = subsonic.New(cfg.ServerURL, cfg.Username, cfg.Password)
	}

	pl, initErr := player.New(nil)

	app := ui.NewApp(cfg, client, pl, initErr)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	app.SetProgram(p)
	media.Start(app.MediaState, func(action string) {
		p.Send(ui.MediaMsg(action))
	})
	discord.Start(func() discord.Info {
		s := app.MediaState()
		return discord.Info{
			Playing:  s.Playing,
			Paused:   s.Paused,
			Title:    s.Title,
			Artist:   s.Artist,
			Album:    s.Album,
			Duration: s.Duration,
			Position: s.Position,
		}
	})

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	if pl != nil {
		pl.Close()
	}
	if ui.CurrentThemeBG() != "" {
		fmt.Fprint(os.Stdout, "\x1b]111\x1b\\")
	}
}
