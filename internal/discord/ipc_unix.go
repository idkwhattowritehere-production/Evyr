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

// dialIPC connects to the local Discord unix socket (instances 0..9).
func dialIPC() (io.ReadWriteCloser, error) {
	dirs := []string{}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		dirs = append(dirs, d)
	}
	if uid := os.Getuid(); uid > 0 {
		dirs = append(dirs, fmt.Sprintf("/run/user/%d", uid))
	}
	dirs = append(dirs, os.TempDir())

	for _, dir := range dirs {
		for i := 0; i < 10; i++ {
			c, err := net.Dial("unix", filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i)))
			if err == nil {
				return c, nil
			}
		}
	}
	return nil, errors.New("discord IPC socket not found")
}
