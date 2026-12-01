//go:build linux

package media

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	busName    = "org.mpris.MediaPlayer2.navidrome-tui"
	objectPath = "/org/mpris/MediaPlayer2"
	ifaceRoot  = "org.mpris.MediaPlayer2"
	ifacePlay  = "org.mpris.MediaPlayer2.Player"
)

// Start exposes an MPRIS2 player on the session bus so desktop environments
// (GNOME, KDE, etc.) can control playback and show track info.
func Start(getState func() State, cb func(action string)) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return
	}
	p := &mprisPlayer{getState: getState, cb: cb}
	methodMap := map[string]string{"SeekRelative": "Seek"}
	if err := conn.ExportWithMap(p, methodMap, dbus.ObjectPath(objectPath), ifaceRoot); err != nil {
		return
	}
	if err := conn.ExportWithMap(p, methodMap, dbus.ObjectPath(objectPath), ifacePlay); err != nil {
		return
	}
	reply, err := conn.RequestName(busName, dbus.NameFlagReplaceExisting)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		return
	}
}

type mprisPlayer struct {
	getState func() State
	cb       func(action string)
}

func (p *mprisPlayer) Raise() *dbus.Error              { return nil }
func (p *mprisPlayer) Quit() *dbus.Error               { return nil }
func (p *mprisPlayer) CanQuit() bool                   { return false }
func (p *mprisPlayer) CanRaise() bool                  { return false }
func (p *mprisPlayer) HasTrackList() bool              { return false }
func (p *mprisPlayer) DesktopEntry() string            { return "navidrome-tui" }
func (p *mprisPlayer) Identity() string                { return "Navidrome TUI" }
func (p *mprisPlayer) Fullscreen() (bool, *dbus.Error) { return false, nil }
func (p *mprisPlayer) SupportedMimeTypes() []string    { return nil }
func (p *mprisPlayer) SupportedUriSchemes() []string   { return nil }

func (p *mprisPlayer) Play() *dbus.Error      { p.cb("play"); return nil }
func (p *mprisPlayer) Pause() *dbus.Error     { p.cb("pause"); return nil }
func (p *mprisPlayer) PlayPause() *dbus.Error { p.cb("playpause"); return nil }
func (p *mprisPlayer) Next() *dbus.Error      { p.cb("next"); return nil }
func (p *mprisPlayer) Previous() *dbus.Error  { p.cb("prev"); return nil }
func (p *mprisPlayer) Stop() *dbus.Error      { p.cb("stop"); return nil }
func (p *mprisPlayer) CanPlay() bool          { return true }
func (p *mprisPlayer) CanPause() bool         { return true }
func (p *mprisPlayer) CanSeek() bool          { return true }
func (p *mprisPlayer) CanControl() bool       { return true }
func (p *mprisPlayer) CanGoNext() bool        { return true }
func (p *mprisPlayer) CanGoPrevious() bool    { return true }

func (p *mprisPlayer) SeekRelative(offsetMicros int64) *dbus.Error { return nil }

func (p *mprisPlayer) SetPosition(trackID dbus.ObjectPath, posMicros int64) *dbus.Error {
	return nil
}

func (p *mprisPlayer) PlaybackStatus() string {
	st := p.getState()
	if st.Playing && !st.Paused {
		return "Playing"
	}
	if st.Playing {
		return "Paused"
	}
	return "Stopped"
}

func (p *mprisPlayer) LoopStatus() string   { return "None" }
func (p *mprisPlayer) Shuffle() bool        { return false }
func (p *mprisPlayer) Volume() float64      { return 1.0 }
func (p *mprisPlayer) Rate() float64        { return 1.0 }
func (p *mprisPlayer) MaximumRate() float64 { return 1.0 }
func (p *mprisPlayer) MinimumRate() float64 { return 1.0 }
func (p *mprisPlayer) Position() int64 {
	return int64(p.getState().Position / time.Microsecond)
}

func (p *mprisPlayer) Metadata() map[string]dbus.Variant {
	st := p.getState()
	md := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath(objectPath + "/" + trackSlug(st))),
		"xesam:title":   dbus.MakeVariant(st.Title),
		"xesam:artist":  dbus.MakeVariant([]string{st.Artist}),
		"xesam:album":   dbus.MakeVariant(st.Album),
		"mpris:length":  dbus.MakeVariant(int64(st.Duration / time.Microsecond)),
	}
	if st.ArtURL != "" {
		md["mpris:artUrl"] = dbus.MakeVariant(st.ArtURL)
	}
	return md
}

func trackSlug(st State) string {
	h := fnv32a(st.Title + st.Artist)
	return strconv.FormatUint(uint64(h), 16)
}

func fnv32a(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func (p *mprisPlayer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != ifacePlay && iface != ifaceRoot {
		return nil, dbus.MakeFailedError(errors.New(fmt.Sprintf("unknown interface %s", iface)))
	}
	props := map[string]dbus.Variant{}
	if iface == ifaceRoot {
		props["CanQuit"] = dbus.MakeVariant(p.CanQuit())
		props["CanRaise"] = dbus.MakeVariant(p.CanRaise())
		props["HasTrackList"] = dbus.MakeVariant(p.HasTrackList())
		props["Identity"] = dbus.MakeVariant(p.Identity())
		props["DesktopEntry"] = dbus.MakeVariant(p.DesktopEntry())
		props["SupportedUriSchemes"] = dbus.MakeVariant(p.SupportedUriSchemes())
		props["SupportedMimeTypes"] = dbus.MakeVariant(p.SupportedMimeTypes())
		return props, nil
	}
	props["PlaybackStatus"] = dbus.MakeVariant(p.PlaybackStatus())
	props["LoopStatus"] = dbus.MakeVariant(p.LoopStatus())
	props["Rate"] = dbus.MakeVariant(p.Rate())
	props["Shuffle"] = dbus.MakeVariant(p.Shuffle())
	props["Volume"] = dbus.MakeVariant(p.Volume())
	props["Position"] = dbus.MakeVariant(p.Position())
	props["MinimumRate"] = dbus.MakeVariant(p.MinimumRate())
	props["MaximumRate"] = dbus.MakeVariant(p.MaximumRate())
	props["CanPlay"] = dbus.MakeVariant(p.CanPlay())
	props["CanPause"] = dbus.MakeVariant(p.CanPause())
	props["CanSeek"] = dbus.MakeVariant(p.CanSeek())
	props["CanControl"] = dbus.MakeVariant(p.CanControl())
	props["CanGoNext"] = dbus.MakeVariant(p.CanGoNext())
	props["CanGoPrevious"] = dbus.MakeVariant(p.CanGoPrevious())
	props["Metadata"] = dbus.MakeVariant(p.Metadata())
	return props, nil
}

func (p *mprisPlayer) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	props, err := p.GetAll(iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	if v, ok := props[prop]; ok {
		return v, nil
	}
	return dbus.Variant{}, dbus.MakeFailedError(errors.New(fmt.Sprintf("unknown property %s", prop)))
}

func (p *mprisPlayer) Set(iface, prop string, val dbus.Variant) *dbus.Error {
	return nil
}
