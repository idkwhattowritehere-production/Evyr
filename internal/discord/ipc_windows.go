//go:build windows

package discord

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// dialIPC connects to the local Discord named pipe (instances 0..9).
func dialIPC() (io.ReadWriteCloser, error) {
	for i := 0; i < 10; i++ {
		f, err := os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
		if err == nil {
			return f, nil
		}
	}
	return nil, errors.New("discord IPC pipe not found")
}
