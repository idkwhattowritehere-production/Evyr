//go:build windows

package media

import (
	"syscall"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procRegisterHotK = user32.NewProc("RegisterHotKey")
	procGetMessage   = user32.NewProc("GetMessageW")
)

const (
	modNoRepeat     = 0x4000
	wmHotkey        = 0x0312
	vkPlayPause     = 0xB3
	vkNextTrack     = 0xB0
	vkPrevTrack     = 0xB1
	vkStop          = 0xB2
	hotkeyPlayPause = 1
	hotkeyNext      = 2
	hotkeyPrev      = 3
	hotkeyStop      = 4
)

// Start integrates the app with the OS media system.
//
// On Windows it first tries full System Media Transport Controls (SMTC):
// the app then appears as a media source in the volume flyout / media
// overlay with working buttons, track info and a seek bar, and the OS routes
// hardware media keys to it. If SMTC is unavailable (very old Windows,
// restricted session), it falls back to plain global media-key hotkeys.
func Start(getState func() State, cb func(action string)) {
	if smtcStart(getState, cb) {
		return
	}
	go hotkeyLoop(cb)
}

// hotkeyLoop registers global media-key hotkeys (play/pause, next, prev,
// stop) and calls cb with the corresponding action when they are pressed.
func hotkeyLoop(cb func(action string)) {
	hotkeys := []struct {
		id  int
		vk  uintptr
		act string
	}{
		{hotkeyPlayPause, vkPlayPause, "playpause"},
		{hotkeyNext, vkNextTrack, "next"},
		{hotkeyPrev, vkPrevTrack, "prev"},
		{hotkeyStop, vkStop, "stop"},
	}
	actions := make(map[uintptr]string)
	for _, hk := range hotkeys {
		r, _, _ := procRegisterHotK.Call(0, uintptr(hk.id), 0, hk.vk, modNoRepeat)
		if r != 0 {
			actions[uintptr(hk.id)] = hk.act
		}
	}
	if len(actions) == 0 {
		return
	}
	type msg struct {
		hwnd    uintptr
		message uint32
		wParam  uintptr
		lParam  uintptr
		time    uint32
		pt      struct{ x, y int32 }
	}
	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			return
		}
		if m.message == wmHotkey {
			if act, ok := actions[m.wParam]; ok {
				cb(act)
			}
		}
	}
}
