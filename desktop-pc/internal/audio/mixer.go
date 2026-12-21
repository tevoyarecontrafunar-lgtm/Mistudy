package audio

import (
	"bytes"
	"io"
	"sync"

	"github.com/ebitengine/oto/v3"
	mp3 "github.com/hajimehoshi/go-mp3"

	"mistudy-pc/assets"
	"mistudy-pc/internal/data"
)

type Event string

const (
	EventMove    Event = "move"
	EventCapture Event = "capture"
	EventSuccess Event = "success"
	EventError   Event = "error"
)

// Mixer decodes embedded MP3 assets to PCM once and plays them silently when no audio device exists.
type Mixer struct {
	mu       sync.Mutex
	ctx      *oto.Context
	samples  map[Event][]byte
	settings *data.DesktopSettings
	ready    bool
}

func NewMixer(settings *data.DesktopSettings) *Mixer {
	m := &Mixer{
		samples:  map[Event][]byte{},
		settings: settings,
	}
	files := map[Event]string{
		EventMove:    "sounds/Move.mp3",
		EventCapture: "sounds/Capture.mp3",
		EventSuccess: "sounds/success.mp3",
		EventError:   "sounds/error.mp3",
	}
	sampleRate := 44100
	for ev, path := range files {
		raw, err := assets.FS.ReadFile(path)
		if err != nil {
			continue
		}
		dec, err := mp3.NewDecoder(bytes.NewReader(raw))
		if err != nil {
			continue
		}
		if pcm, err := io.ReadAll(dec); err == nil && len(pcm) > 0 {
			m.samples[ev] = pcm
			sampleRate = dec.SampleRate()
		}
	}
	if len(m.samples) == 0 {
		return m
	}
	op := &oto.NewContextOptions{
		SampleRate:   sampleRate,
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
	}
	ctx, readyChan, err := oto.NewContext(op)
	if err != nil {
		// Headless/no-sound environment: silently degrade.
		return m
	}
	<-readyChan
	m.ctx = ctx
	m.ready = true
	return m
}

func (m *Mixer) channel(ev Event) data.SoundChannel {
	if m.settings == nil {
		return data.SoundChannel{Enabled: true, Volume: 0.75}
	}
	switch ev {
	case EventMove:
		return m.settings.SoundMove
	case EventCapture:
		return m.settings.SoundCapture
	case EventSuccess:
		return m.settings.SoundSuccess
	case EventError:
		return m.settings.SoundError
	default:
		return data.SoundChannel{Enabled: true, Volume: 0.75}
	}
}

func (m *Mixer) Play(ev Event) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if !m.ready || m.ctx == nil {
		m.mu.Unlock()
		return
	}
	pcm, ok := m.samples[ev]
	m.mu.Unlock()
	if !ok || len(pcm) == 0 {
		return
	}
	ch := m.channel(ev)
	if !ch.Enabled || ch.Volume <= 0.001 {
		return
	}
	go func(buf []byte, vol float64) {
		p := m.ctx.NewPlayer(bytes.NewReader(buf))
		if vol > 1.0 {
			vol = 1.0
		}
		p.SetVolume(vol)
		p.Play()
	}(pcm, ch.Volume)
}
