//go:build !windows

package discord

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
)

// dialIPC connects to the local Discord unix socket (instances 0..9),
// covering plain installs, snaps and flatpaks.
func dialIPC() (io.ReadWriteCloser, error) {
	dirs := []string{}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		dirs = append(dirs, d, filepath.Join(d, "snap.discord"),
			filepath.Join(d, "app", "com.discordapp.Discord"))
	}
	if uid := os.Getuid(); uid > 0 {
		dirs = append(dirs, fmt.Sprintf("/run/user/%d", uid))
	}
	dirs = append(dirs, os.TempDir())

	var failed error
	for _, dir := range dirs {
		for i := 0; i < 10; i++ {
			c, err := net.Dial("unix", filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i)))
			if err == nil {
				return c, nil
			}
		}
	}
	if failed != nil {
		return nil, failed
	}
	return nil, errors.New("discord IPC socket not found (is Discord running?)")
}
