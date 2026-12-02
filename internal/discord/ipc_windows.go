//go:build windows

package discord

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
)

// dialIPC connects to the local Discord named pipe (instances 0..9).
//
// FILE_FLAG_OVERLAPPED is required: without it the handle is synchronous and
// Go cannot apply deadlines (the handshake/ACK timeouts would hang forever if
// Discord ever stops answering).
func dialIPC() (io.ReadWriteCloser, error) {
	var failed error
	for i := 0; i < 10; i++ {
		name := `\\.\pipe\discord-ipc-` + strconv.Itoa(i)
		f, err := os.OpenFile(name, os.O_RDWR|syscall.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return f, nil
		}
		if failed == nil && !errors.Is(err, os.ErrNotExist) {
			failed = fmt.Errorf("open %s: %w", name, err)
		}
	}
	if failed != nil {
		return nil, failed
	}
	return nil, errors.New("discord IPC pipe not found (is Discord running?)")
}
