package main

import (
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idkwhattowritehere-production/Evyr/internal/config"
	"github.com/idkwhattowritehere-production/Evyr/internal/discord"
	"github.com/idkwhattowritehere-production/Evyr/internal/media"
	"github.com/idkwhattowritehere-production/Evyr/internal/player"
	"github.com/idkwhattowritehere-production/Evyr/internal/subsonic"
	"github.com/idkwhattowritehere-production/Evyr/internal/ui"
	"github.com/idkwhattowritehere-production/Evyr/internal/update"
	"github.com/idkwhattowritehere-production/Evyr/internal/version"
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
	discord.SetEnabled(config.Bool(cfgPtr(cfg), true))
	discord.SetCoverEnabled(cfg != nil && config.Bool(cfg.DiscordCover, false))
	discord.SetCoverFetcher(app.CoverArtByKey)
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
			CoverKey: s.CoverKey,
		}
	})

	// Auto update check a few seconds after startup, so it never gets in
	// the way of the initial UI.
	if cfg == nil || config.Bool(cfg.AutoUpdate, true) {
		go func() {
			time.Sleep(3 * time.Second)
			if newer, ver, err := update.Check(version.Version); err == nil && newer {
				p.Send(ui.UpdateAvailMsg{Version: ver})
			}
		}()
	}

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	if pl != nil {
		pl.Close()
	}
	discord.Shutdown() // best-effort: remove the BETA cover-relay session
	if ui.CurrentThemeBG() != "" {
		fmt.Fprint(os.Stdout, "\x1b]111\x1b\\")
	}
}

// cfgPtr returns the config's Discord RPC toggle; a nil config keeps the default.
func cfgPtr(c *config.Config) *bool {
	if c == nil {
		return nil
	}
	return c.DiscordRPC
}
