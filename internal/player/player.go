package player

import (
	"context"
	"fmt"
	"io"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/hajimehoshi/go-mp3"
)

const (
	chunkFrames   = 4096
	bufferSeconds = 8
)

type State int

const (
	StateStopped State = iota
	StatePlaying
	StatePaused
)

type StreamOpener func(offsetSeconds int) (io.ReadCloser, error)

type Player struct {
	mu       sync.Mutex
	ctx      *malgo.AllocatedContext
	device   *malgo.Device
	buf      [][]int16
	open     StreamOpener
	cancel   context.CancelFunc
	decDone  chan struct{}
	playing  bool
	paused   bool
	volume   float64
	rate     int
	channels int
	basePos  time.Duration
	played   time.Duration
	eof      bool
	ended    bool
	onEnd    func()
}

func New(opener StreamOpener) (*Player, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("audio init failed: %w", err)
	}
	return &Player{ctx: ctx, open: opener, volume: 1.0}, nil
}

func (p *Player) SetOnEnd(fn func()) {
	p.mu.Lock()
	p.onEnd = fn
	p.mu.Unlock()
}

func (p *Player) stop() {
	p.mu.Lock()
	cancel := p.cancel
	done := p.decDone
	dev := p.device
	p.cancel = nil
	p.decDone = nil
	p.device = nil
	p.buf = nil
	p.playing = false
	p.paused = false
	p.eof = false
	p.ended = false // critical: otherwise onEnd never fires for the next track
	p.played = 0
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	if dev != nil {
		dev.Uninit()
	}
}

func (p *Player) Stop() {
	p.stop()
	p.mu.Lock()
	p.basePos = 0
	p.mu.Unlock()
}

func (p *Player) Play(opener StreamOpener, offset time.Duration) error {
	p.stop()

	rc, err := opener(int(offset.Seconds()))
	if err != nil {
		return err
	}
	dec, err := mp3.NewDecoder(rc)
	if err != nil {
		rc.Close()
		return fmt.Errorf("cannot decode stream: %w", err)
	}

	rate := dec.SampleRate()
	ctx, cancel := context.WithCancel(context.Background())

	devConfig := malgo.DefaultDeviceConfig(malgo.Playback)
	devConfig.Playback.Format = malgo.FormatS16
	devConfig.Playback.Channels = 2
	devConfig.SampleRate = uint32(rate)
	devConfig.PeriodSizeInMilliseconds = 20

	dev, err := malgo.InitDevice(p.ctx.Context, devConfig, malgo.DeviceCallbacks{Data: func(out, in []byte, frameCount uint32) {
		p.fill(out)
	}})
	if err != nil {
		cancel()
		rc.Close()
		return fmt.Errorf("audio device init failed: %w", err)
	}
	if err := dev.Start(); err != nil {
		dev.Uninit()
		cancel()
		rc.Close()
		return fmt.Errorf("audio device start failed: %w", err)
	}

	p.mu.Lock()
	p.rate = rate
	p.channels = 2
	p.basePos = offset
	p.playing = true
	p.paused = false
	p.eof = false
	p.cancel = cancel
	p.device = dev
	p.decDone = make(chan struct{})
	done := p.decDone
	p.mu.Unlock()

	go func() {
		defer close(done)
		p.decodeLoop(ctx, dec, rc)
	}()
	return nil
}

func (p *Player) decodeLoop(ctx context.Context, dec *mp3.Decoder, rc io.ReadCloser) {
	defer rc.Close()
	frameBytes := chunkFrames * 2 * 2
	tmp := make([]byte, frameBytes)
	maxChunks := int(dec.SampleRate())*bufferSeconds/chunkFrames + 1
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		n, err := io.ReadFull(dec, tmp)
		if n > 0 {
			chunk := make([]int16, n/2)
			src := unsafe.Slice((*int16)(unsafe.Pointer(&tmp[0])), n/2)
			copy(chunk, src)
			p.mu.Lock()
			if ctx.Err() != nil {
				p.mu.Unlock()
				return
			}
			p.buf = append(p.buf, chunk)
			full := len(p.buf) >= maxChunks
			p.mu.Unlock()
			for full {
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Millisecond):
				}
				p.mu.Lock()
				full = len(p.buf) >= maxChunks
				p.mu.Unlock()
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			p.mu.Lock()
			p.eof = true
			p.mu.Unlock()
			return
		}
		if err != nil {
			p.mu.Lock()
			p.eof = true
			p.mu.Unlock()
			return
		}
	}
}

func (p *Player) fill(out []byte) {
	dst := unsafe.Slice((*int16)(unsafe.Pointer(&out[0])), len(out)/2)
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.playing || p.paused {
		for i := range dst {
			dst[i] = 0
		}
		return
	}
	written := 0
	for written < len(dst) && len(p.buf) > 0 {
		chunk := p.buf[0]
		take := len(dst) - written
		if take > len(chunk) {
			take = len(chunk)
		}
		copy(dst[written:written+take], chunk[:take])
		if p.volume < 0.999 {
			for i := written; i < written+take; i++ {
				v := float64(dst[i]) * p.volume
				if v > math.MaxInt16 {
					v = math.MaxInt16
				} else if v < math.MinInt16 {
					v = math.MinInt16
				}
				dst[i] = int16(v)
			}
		}
		written += take
		if take == len(chunk) {
			p.buf = p.buf[1:]
		} else {
			p.buf[0] = chunk[take:]
		}
	}
	if written < len(dst) {
		for i := written; i < len(dst); i++ {
			dst[i] = 0
		}
	}
	if p.channels > 0 && p.rate > 0 {
		frames := written / p.channels
		p.played += time.Duration(frames) * time.Second / time.Duration(p.rate)
	}
	if len(p.buf) == 0 && p.eof && !p.ended {
		p.ended = true
		if fn := p.onEnd; fn != nil {
			go fn()
		}
	}
}

func (p *Player) Pause() {
	p.mu.Lock()
	if p.playing {
		p.paused = true
	}
	p.mu.Unlock()
}

func (p *Player) Resume() {
	p.mu.Lock()
	if p.playing && p.paused {
		p.paused = false
		if p.device != nil {
			p.device.Start()
		}
	}
	p.mu.Unlock()
}

func (p *Player) Toggle() (paused bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.playing {
		return false
	}
	if p.paused {
		p.paused = false
		if p.device != nil {
			p.device.Start()
		}
		return false
	}
	p.paused = true
	return true
}

func (p *Player) SetVolume(f float64) {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	p.mu.Lock()
	p.volume = f
	p.mu.Unlock()
}

func (p *Player) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing && !p.paused {
		return p.basePos + p.played
	}
	return p.basePos + p.played
}

func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.playing {
		return StateStopped
	}
	if p.paused {
		return StatePaused
	}
	return StatePlaying
}

func (p *Player) Close() {
	p.stop()
	if p.ctx != nil {
		p.ctx.Uninit()
		p.ctx.Free()
	}
}

type mp3SyncReader struct {
	rc      io.ReadCloser
	left    []byte
	pending []byte
	scanned bool
	err     error
}

func NewMP3SyncReader(rc io.ReadCloser) io.ReadCloser {
	return &mp3SyncReader{rc: rc}
}

func (s *mp3SyncReader) Read(p []byte) (int, error) {
	if !s.scanned {
		for {
			if i := findSync(s.pending); i >= 0 {
				s.left = s.pending[i:]
				s.pending = nil
				s.scanned = true
				break
			}
			if len(s.pending) > 3 {
				s.pending = s.pending[len(s.pending)-3:]
			}
			if s.err != nil {
				s.scanned = true
				if len(s.left) == 0 && len(s.pending) > 0 {
					s.left = s.pending
					s.pending = nil
				}
				break
			}
			chunk := make([]byte, 8192)
			n, err := s.rc.Read(chunk)
			s.pending = append(s.pending, chunk[:n]...)
			if err != nil {
				s.err = err
			}
		}
	}
	if len(s.left) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		return s.rc.Read(p)
	}
	n := copy(p, s.left)
	s.left = s.left[n:]
	return n, nil
}

func (s *mp3SyncReader) Close() error { return s.rc.Close() }

func findSync(b []byte) int {
	for i := 0; i+1 < len(b); i++ {
		if b[i] == 0xFF && b[i+1]&0xE0 == 0xE0 {
			return i
		}
	}
	return -1
}
