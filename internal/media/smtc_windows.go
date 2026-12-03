//go:build windows

package media

import (
	"io"
	nethttp "net/http"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Pure-Go Windows System Media Transport Controls (SMTC) integration.
//
// The app registers itself as a system media source: Windows shows it in the
// volume flyout / media overlay with play/pause, next, prev, stop buttons,
// track title/artist/album and a seek bar, and routes hardware media keys to
// it while it plays.
//
// This talks to WinRT directly over the ABI (vtable calls into combase.dll),
// no cgo and no C++/WinRT needed. Interface GUIDs and vtable slot order match
// the Windows.Media metadata (verified against windows-rs generated bindings
// and the vgmplay-libvgm SMTC backend).

var (
	combase             = syscall.NewLazyDLL("combase.dll")
	procRoInitialize    = combase.NewProc("RoInitialize")
	procRoGetActFactory = combase.NewProc("RoGetActivationFactory")
	procCreateString    = combase.NewProc("WindowsCreateString")
	procDeleteString    = combase.NewProc("WindowsDeleteString")
	procGetConsoleWnd   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")
	procGetModuleFile   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleFileNameW")

	shell32            = syscall.NewLazyDLL("shell32.dll")
	procSetAUMID       = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procSHCreateMemStr = syscall.NewLazyDLL("shlwapi.dll").NewProc("SHCreateMemStream")
	procCreateRAStream = syscall.NewLazyDLL("shcore.dll").NewProc("CreateRandomAccessStreamOverStream")

	user32SMTC        = syscall.NewLazyDLL("user32.dll")
	procRegisterClass = user32SMTC.NewProc("RegisterClassW")
	procCreateWindow  = user32SMTC.NewProc("CreateWindowExW")
	procDefWndProc    = user32SMTC.NewProc("DefWindowProcW")

	artHTTP = &nethttp.Client{Timeout: 10 * time.Second}
)

// WinRT interface IIDs (Windows.Media).
var (
	iidSMTC        = windows.GUID{Data1: 0x99fa3ff4, Data2: 0x1742, Data3: 0x42a6, Data4: [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	iidSMTC2       = windows.GUID{Data1: 0xea98d2f6, Data2: 0x7f3c, Data3: 0x4af2, Data4: [8]byte{0xa5, 0x86, 0x72, 0x88, 0x98, 0x08, 0xef, 0xb1}}
	iidInterop     = windows.GUID{Data1: 0xddb0472d, Data2: 0xc911, Data3: 0x4a1f, Data4: [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidMusicProps  = windows.GUID{Data1: 0x6bbf0c59, Data2: 0xd0a0, Data3: 0x4d26, Data4: [8]byte{0x92, 0xa0, 0xf9, 0x78, 0xe1, 0xd1, 0x8e, 0x7b}}
	iidMusicProps2 = windows.GUID{Data1: 0x00368462, Data2: 0x97d3, Data3: 0x44b9, Data4: [8]byte{0xb0, 0x0f, 0x00, 0x8a, 0xfc, 0xef, 0xaf, 0x18}}
	iidTimeline    = windows.GUID{Data1: 0x5125316a, Data2: 0xc3a2, Data3: 0x475b, Data4: [8]byte{0x85, 0x07, 0x93, 0x53, 0x4d, 0xc8, 0x8f, 0x15}}
	iidActivate    = windows.GUID{Data1: 0x00000035, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIUnknown    = windows.GUID{Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	// WinRT delegates are IUnknown-derived; Windows QIs handlers for these.
	iidAgile  = windows.GUID{Data1: 0x94ea2b94, Data2: 0xe9cc, Data3: 0x49e0, Data4: [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	iidTypeEv = windows.GUID{Data1: 0x0557e996, Data2: 0x7b23, Data3: 0x5bae, Data4: [8]byte{0xaa, 0x81, 0xea, 0x0d, 0x67, 0x11, 0x43, 0xa4}}
	// Thumbnail support.
	iidRASRef = windows.GUID{Data1: 0x857309dc, Data2: 0x3fbf, Data3: 0x4e7d, Data4: [8]byte{0x98, 0x6f, 0xef, 0x3b, 0x1a, 0x07, 0xa9, 0x64}}
	iidRAS    = windows.GUID{Data1: 0x905a0fe1, Data2: 0xbc53, Data3: 0x11df, Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda}}
)

// MediaPlaybackStatus (per Windows.Media metadata: Closed 0, Changing 1,
// Stopped 2, Playing 3, Paused 4).
const (
	pbStopped = 2
	pbPlaying = 3
	pbPaused  = 4
)

// SystemMediaTransportControlsButton (Play 0, Pause 1, Stop 2, Record 3,
// FastForward 4, Rewind 5, Next 6, Previous 7).
const (
	btnPlay  = 0
	btnPause = 1
	btnStop  = 2
	btnNext  = 6
	btnPrev  = 7
)

type smtcClient struct {
	smtc      uintptr // ISystemMediaTransportControls
	smtc2     uintptr // ISystemMediaTransportControls2 (timeline)
	upd       uintptr // ISystemMediaTransportControlsDisplayUpdater
	music     uintptr // IMusicDisplayProperties
	music2    uintptr // IMusicDisplayProperties2 (album title)
	props     uintptr // ISystemMediaTransportControlsTimelineProperties
	thumb     uintptr // IRandomAccessStreamReference (kept alive)
	dummyWnd  uintptr
	lastKey   string
	lastArt   string
	artFail   int
	lastPos   time.Duration
	lastStat  int
	initState bool
}

var (
	smtc       smtcClient
	smtcGetSt  func() State
	smtcCb     func(action string)
	delegateRc int32
)

// smtcStart registers the app with SMTC. Returns true when the app is now a
// system media source (in that case global hotkeys must NOT be registered,
// because the OS routes media keys through SMTC instead).
func smtcStart(getState func() State, cb func(action string)) bool {
	if err := combase.Load(); err != nil {
		return false
	}

	// Give the process an AppUserModelID and register a friendly name for
	// it BEFORE any window/COM work: the media flyout resolves the app
	// label through HKCU\Software\Classes\AppUserModelId\<AUMID>, and the
	// shell only honors the AUMID set before the first window exists.
	if aumid, err := syscall.UTF16PtrFromString("evyr.tui"); err == nil {
		procSetAUMID.Call(uintptr(unsafe.Pointer(aumid)))
	}
	registerAUMIDName()

	hwnd := smtcWindow()
	if hwnd == 0 {
		return false
	}
	smtcGetSt = getState
	smtcCb = cb

	ok := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// RO_INIT_MULTITHREADED; S_FALSE / RPC_E_CHANGED_MODE are fine too.
		procRoInitialize.Call(1)

		if !smtcInit(hwnd) {
			ok <- false
			return
		}
		ok <- true

		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			smtcTick()
		}
	}()
	return <-ok
}

// smtcInit performs the one-time registration. All slot numbers below are
// vtable offsets (6 = first method after IInspectable).
func smtcInit(hwnd uintptr) bool {
	cls := newHStr("Windows.Media.SystemMediaTransportControls")
	if cls == 0 {
		return false
	}
	defer delHStr(cls)

	var interop uintptr
	hr, _, _ := procRoGetActFactory.Call(cls,
		uintptr(unsafe.Pointer(&iidInterop)), uintptr(unsafe.Pointer(&interop)))
	if !okHR(hr) || interop == 0 {
		return false
	}

	var c uintptr
	if !okHR(vcall(interop, 6, hwnd, uintptr(unsafe.Pointer(&iidSMTC)), uintptr(unsafe.Pointer(&c)))) || c == 0 {
		return false
	}
	smtc.smtc = c

	// Enable SMTC and the buttons we support.
	vcall(c, 11, 1) // SetIsEnabled(true)
	vcall(c, 13, 1) // SetIsPlayEnabled(true)
	vcall(c, 15, 1) // SetIsStopEnabled(true)
	vcall(c, 17, 1) // SetIsPauseEnabled(true)
	vcall(c, 25, 1) // SetIsPreviousEnabled(true)
	vcall(c, 27, 1) // SetIsNextEnabled(true)

	var upd uintptr
	if !okHR(vcall(c, 8, uintptr(unsafe.Pointer(&upd)))) || upd == 0 {
		return false
	}
	smtc.upd = upd
	vcall(upd, 7, 1) // SetType(MediaPlaybackType_Music)

	var music uintptr
	if !okHR(vcall(upd, 12, uintptr(unsafe.Pointer(&music)))) || music == 0 {
		return false
	}
	smtc.music = music

	var music2 uintptr
	if okHR(vcall(music, 0, uintptr(unsafe.Pointer(&iidMusicProps2)), uintptr(unsafe.Pointer(&music2)))) {
		smtc.music2 = music2
	}

	var smtc2 uintptr
	if okHR(vcall(c, 0, uintptr(unsafe.Pointer(&iidSMTC2)), uintptr(unsafe.Pointer(&smtc2)))) {
		smtc.smtc2 = smtc2
		smtc.props = smtcCreateTimeline()
	}

	var token int64
	// smtcHandler must live at package level: Windows stores the delegate
	// pointer at registration and fires it later — a stack-allocated object
	// would dangle and crash on the first button press.
	if !okHR(vcall(c, 32, uintptr(unsafe.Pointer(&smtcHandler)),
		uintptr(unsafe.Pointer(&token)))) {
		// Avoid leaving a half-registered ("Unknown app", stuck) SMTC
		// entry behind; fall back to global hotkeys instead.
		vcall(c, 11, 0) // SetIsEnabled(false)
		return false
	}

	smtc.initState = true
	smtcTick() // initial metadata/status push
	return true
}

func smtcTick() {
	if !smtc.initState || smtcGetSt == nil {
		return
	}
	st := smtcGetSt()

	key := st.Title + "\x00" + st.Artist + "\x00" + st.Album
	if key != smtc.lastKey {
		smtc.lastKey = key
		smtc.lastArt = st.ArtURL
		smtc.artFail = 0
		if st.Title != "" {
			smtcSetMetadata(st)
		}
		smtc.lastPos = 0 // position belongs to the new track
	} else if smtc.artFail > 0 && smtc.artFail%20 == 0 && st.ArtURL != "" {
		// Cover fetch failed earlier: retry every ~10s.
		smtcSetMetadata(st)
	}

	status := pbStopped
	if st.Playing && !st.Paused {
		status = pbPlaying
	} else if st.Playing {
		status = pbPaused
	}
	if status != smtc.lastStat {
		smtc.lastStat = status
		vcall(smtc.smtc, 7, uintptr(status)) // SetPlaybackStatus
	}

	if smtc.props != 0 && st.Duration > 0 && (st.Position != smtc.lastPos) {
		smtcUpdateTimeline(st.Position, st.Duration)
		smtc.lastPos = st.Position
	}
}

func smtcSetMetadata(st State) {
	if st.ArtURL != "" {
		smtcSetThumbnail(st.ArtURL)
	}
	setStr := func(slot int, s string) {
		h := newHStr(s)
		if h == 0 {
			return
		}
		vcall(smtc.music, slot, h)
		delHStr(h)
	}
	setStr(7, st.Title)   // SetTitle
	setStr(11, st.Artist) // SetArtist
	setStr(9, st.Album)   // SetAlbumArtist
	if smtc.music2 != 0 {
		h := newHStr(st.Album)
		if h != 0 {
			vcall(smtc.music2, 7, h) // SetAlbumTitle
			delHStr(h)
		}
	}
	vcall(smtc.upd, 17) // Update
}

// smtcSetThumbnail downloads the cover art and attaches it to the SMTC
// metadata (the image shown in the volume flyout / media overlay). The
// RandomAccessStreamReference is kept alive in smtc.thumb until replaced.
func smtcSetThumbnail(url string) {
	if smtc.upd == 0 {
		return
	}
	resp, err := artHTTP.Get(url)
	if err != nil {
		smtc.artFail++
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil || len(data) == 0 || resp.StatusCode != nethttp.StatusOK {
		smtc.artFail++
		return
	}
	// IStream over the in-memory bytes (shlwapi).
	mem, _, _ := procSHCreateMemStr.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if mem == 0 {
		smtc.artFail++
		return
	}
	defer vcall(mem, 2) // Release IStream
	// Wrap it as an IRandomAccessStream (shcore).
	var ras uintptr
	hr, _, _ := procCreateRAStream.Call(mem, 0, // BSOS_DEFAULT
		uintptr(unsafe.Pointer(&iidRAS)), uintptr(unsafe.Pointer(&ras)))
	if !okHR(hr) || ras == 0 {
		smtc.artFail++
		return
	}
	defer vcall(ras, 2) // Release

	cls := newHStr("Windows.Storage.Streams.RandomAccessStreamReference")
	if cls == 0 {
		smtc.artFail++
		return
	}
	defer delHStr(cls)
	var statics uintptr
	hr2, _, _ := procRoGetActFactory.Call(cls,
		uintptr(unsafe.Pointer(&iidRASRef)), uintptr(unsafe.Pointer(&statics)))
	if !okHR(hr2) || statics == 0 {
		smtc.artFail++
		return
	}
	defer vcall(statics, 2) // Release factory

	var ref uintptr
	if !okHR(vcall(statics, 8, ras, uintptr(unsafe.Pointer(&ref)))) || ref == 0 { // CreateFromStream
		smtc.artFail++
		return
	}
	vcall(smtc.upd, 11, ref) // put_Thumbnail
	if smtc.thumb != 0 {
		vcall(smtc.thumb, 2) // Release previous reference
	}
	smtc.thumb = ref
	smtc.artFail = 0
}

func smtcCreateTimeline() uintptr {
	cls := newHStr("Windows.Media.SystemMediaTransportControlsTimelineProperties")
	if cls == 0 {
		return 0
	}
	defer delHStr(cls)

	var factory uintptr
	hr, _, _ := procRoGetActFactory.Call(cls,
		uintptr(unsafe.Pointer(&iidActivate)), uintptr(unsafe.Pointer(&factory)))
	if !okHR(hr) || factory == 0 {
		return 0
	}
	var insp uintptr
	if !okHR(vcall(factory, 6, uintptr(unsafe.Pointer(&insp)))) || insp == 0 {
		return 0
	}
	var props uintptr
	if okHR(vcall(insp, 0, uintptr(unsafe.Pointer(&iidTimeline)), uintptr(unsafe.Pointer(&props)))) {
		return props
	}
	return 0
}

func smtcUpdateTimeline(pos, dur time.Duration) {
	if smtc.smtc2 == 0 || smtc.props == 0 {
		return
	}
	ticks := func(d time.Duration) uintptr {
		if d < 0 {
			return 0
		}
		return uintptr(d.Nanoseconds() / 100) // TimeSpan: 100ns units
	}
	vcall(smtc.props, 7, ticks(0))    // SetStartTime
	vcall(smtc.props, 9, ticks(dur))  // SetEndTime
	vcall(smtc.props, 11, ticks(0))   // SetMinSeekTime
	vcall(smtc.props, 13, ticks(dur)) // SetMaxSeekTime
	vcall(smtc.props, 15, ticks(pos)) // SetPosition
	vcall(smtc.smtc2, 12, smtc.props) // UpdateTimelineProperties
}

// --- COM/WinRT ABI helpers ---

func okHR(hr uintptr) bool { return int32(hr) >= 0 }

func vtbl(obj uintptr, slot int) uintptr {
	return *(*uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj)) +
		uintptr(slot)*unsafe.Sizeof(uintptr(0))))
}

func vcall(obj uintptr, slot int, args ...uintptr) uintptr {
	r1, _, _ := syscall.SyscallN(vtbl(obj, slot), append([]uintptr{obj}, args...)...)
	return r1
}

func newHStr(s string) uintptr {
	encoded := utf16.Encode([]rune(s))
	var p *uint16
	if len(encoded) > 0 {
		var err error
		p, err = syscall.UTF16PtrFromString(s)
		if err != nil {
			return 0
		}
	} else {
		encoded = []uint16{0}
		p = &encoded[0]
	}
	var h uintptr
	hr, _, _ := procCreateString.Call(uintptr(unsafe.Pointer(p)), uintptr(len(encoded)),
		uintptr(unsafe.Pointer(&h)))
	if !okHR(hr) {
		return 0
	}
	return h
}

func delHStr(h uintptr) {
	if h != 0 {
		procDeleteString.Call(h)
	}
}

// --- ButtonPressed event delegate (a hand-rolled COM object) ---
//
// WinRT event delegates derive from IUnknown only: the vtable is
// QueryInterface, AddRef, Release, Invoke (Invoke at slot 3).

// smtcHandler is the singleton delegate object; it must outlive smtcInit
// because Windows keeps the pointer and invokes it on button presses.
var smtcHandler = eventHandler{vt: &delegateVtbl[0]}

var delegateVtbl = [4]uintptr{
	syscall.NewCallback(delegateQueryInterface),
	syscall.NewCallback(delegateAddRef),
	syscall.NewCallback(delegateRelease),
	syscall.NewCallback(smtcInvoke),
}

type eventHandler struct{ vt *uintptr }

func delegateQueryInterface(this, riid, out uintptr) uintptr {
	const eNoInterface = uintptr(0x80004002) // E_NOINTERFACE
	if out == 0 {
		return eNoInterface
	}
	if riid != 0 {
		iid := (*windows.GUID)(unsafe.Pointer(riid))
		if *iid == iidIUnknown || *iid == iidAgile || *iid == iidTypeEv {
			*(*uintptr)(unsafe.Pointer(out)) = this
			atomic.AddInt32(&delegateRc, 1)
			return 0
		}
	}
	*(*uintptr)(unsafe.Pointer(out)) = 0
	return eNoInterface
}

func delegateAddRef(this uintptr) uintptr  { return uintptr(atomic.AddInt32(&delegateRc, 1)) }
func delegateRelease(this uintptr) uintptr { return uintptr(atomic.AddInt32(&delegateRc, -1)) }

func smtcInvoke(this, sender, args uintptr) uintptr {
	if args == 0 || smtcCb == nil {
		return 0
	}
	var btn int32
	vcall(args, 6, uintptr(unsafe.Pointer(&btn))) // get_Button
	var act string
	switch btn {
	case btnPlay:
		act = "play"
	case btnPause:
		act = "pause"
	case btnStop:
		act = "stop"
	case btnNext:
		act = "next"
	case btnPrev:
		act = "prev"
	default:
		return 0
	}
	smtcCb(act)
	return 0
}

// registerAUMIDName writes the friendly app name (and icon) for the
// evyr.tui AUMID. The shell reads the NAMED value "DisplayName" here
// when labeling the app in the media flyout; the default (unnamed) value
// alone is only honored for toast notifications, which is why v0.1.10 still
// showed "Unknown app".
func registerAUMIDName() {
	// Remove the pre-rebrand identity so it doesn't linger in the flyout.
	_ = registry.DeleteKey(registry.CURRENT_USER,
		`Software\Classes\AppUserModelId\navidrome.tui`)

	k, _, err := registry.CreateKey(registry.CURRENT_USER,
		`Software\Classes\AppUserModelId\evyr.tui`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("DisplayName", "Evyr")
	_ = k.SetStringValue("", "Evyr") // default value kept for toasts
	if exe := exePath(); exe != "" {
		_ = k.SetStringValue("IconUri", exe)
	}
}

// exePath returns the full path of the running executable.
func exePath() string {
	buf := make([]uint16, 512)
	n, _, _ := procGetModuleFile.Call(0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) >= len(buf) {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// --- window selection ---

// smtcWindow returns the HWND to attach SMTC to: the console window, or a
// hidden fallback window when there is no console (e.g. ConPTY/Windows
// Terminal returns NULL from GetConsoleWindow).
func smtcWindow() uintptr {
	r, _, _ := procGetConsoleWnd.Call()
	if r != 0 {
		return r
	}
	if smtc.dummyWnd != 0 {
		return smtc.dummyWnd
	}
	type wndClassW struct {
		style         uint32
		lpfnWndProc   uintptr
		cbClsExtra    int32
		cbWndExtra    int32
		hInstance     uintptr
		hIcon         uintptr
		hCursor       uintptr
		hbrBackground uintptr
		lpszMenuName  uintptr
		lpszClassName uintptr
	}
	cls, err := syscall.UTF16PtrFromString("evyr-media")
	if err != nil {
		return 0
	}
	wc := wndClassW{lpfnWndProc: procDefWndProc.Addr(), lpszClassName: uintptr(unsafe.Pointer(cls))}
	atom, _, _ := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return 0
	}
	title, _ := syscall.UTF16PtrFromString("evyr")
	wnd, _, _ := procCreateWindow.Call(0, uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(title)), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	smtc.dummyWnd = wnd
	return wnd
}
