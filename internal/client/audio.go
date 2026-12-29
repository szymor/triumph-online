package client

import (
	"bytes"
	"io"
	"io/fs"
	"log"
	"path"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"github.com/szymor/triumph-online/assets"
)

const (
	sampleRate = 44100
	maxVoices  = 24
)

type sound struct {
	ctx    *audio.Context // nil without sound
	voices []*audio.Player
	music  *audio.Player
	tune   string  // the name of the music
	sounds float64 // volumes, from 0 to 1
	tunes  float64
}

func newSound(silent bool) *sound {
	if silent {
		return &sound{}
	}
	ctx := audio.CurrentContext() // there can only be one
	if ctx == nil {
		ctx = audio.NewContext(sampleRate)
	}
	effects.start.Do(func() { go unpackSounds() })
	return &sound{ctx: ctx}
}

// effects are the unpacked sounds. Unpacking takes so long that a battle would stand still for it, especially in a
// browser, so all of it happens in the background as soon as the program starts.
var effects struct {
	start   sync.Once
	mu      sync.Mutex
	pcm     map[string][]byte
	volumes map[string]float64 // that make them fit together
}

// effect returns a sound and its volume. If it is not ready yet, or unpacking it in the background has failed, that happens now.
func effect(name string) ([]byte, float64) {
	effects.mu.Lock()
	pcm, known := effects.pcm[name]
	volume := effects.volumes[name]
	effects.mu.Unlock()
	if known {
		return pcm, volume
	}
	pcm, err := decode(name)
	if err != nil {
		log.Printf("sound %s: %v", name, err)
	}
	return pcm, keepEffect(name, pcm)
}

func keepEffect(name string, pcm []byte) float64 {
	volume := evenOut(pcm)
	effects.mu.Lock()
	defer effects.mu.Unlock()
	if effects.pcm == nil {
		effects.pcm, effects.volumes = map[string][]byte{}, map[string]float64{}
	}
	effects.pcm[name], effects.volumes[name] = pcm, volume
	return volume
}

func soundNames() []string {
	files, _ := fs.Glob(assets.Sounds, "sounds/*.ogg") // the pattern is right, so there is no error
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = strings.TrimSuffix(path.Base(f), ".ogg")
	}
	return names
}

// play starts a sound effect. A sound that cannot be read is logged once and then ignored.
func (s *sound) play(name string) {
	if s.ctx == nil {
		return
	}
	pcm, volume := effect(name)
	live := s.voices[:0]
	for _, v := range s.voices {
		if v.IsPlaying() {
			live = append(live, v)
		}
	}
	s.voices = live
	if len(pcm) == 0 || s.sounds == 0 || len(live) >= maxVoices {
		return
	}
	p := s.ctx.NewPlayerFromBytes(pcm)
	p.SetVolume(s.sounds * volume)
	p.Play()
	s.voices = append(s.voices, p)
}

func decode(name string) ([]byte, error) {
	data, err := assets.Sounds.ReadFile("sounds/" + name + ".ogg")
	if err != nil {
		return nil, err
	}
	stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(stream)
}

// playMusic replaces the current music, unless it is the same. The browser version has none.
func (s *sound) playMusic(name string, loop bool) {
	if s.ctx == nil {
		return
	}
	if s.music != nil && s.tune == name {
		s.music.Play()
		return
	}
	s.stopMusic()
	s.tune = name
	data, err := fs.ReadFile(assets.Music, "music/"+name+".ogg")
	if err != nil {
		return
	}
	stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
	if err != nil {
		log.Printf("music %s: %v", name, err)
		return
	}
	var src io.Reader = stream
	if loop {
		src = audio.NewInfiniteLoop(stream, stream.Length())
	}
	if s.music, err = s.ctx.NewPlayer(src); err != nil {
		log.Printf("music %s: %v", name, err)
		s.music = nil
		return
	}
	s.music.SetVolume(s.tunes)
	s.music.Play()
}

func (s *sound) stopMusic() {
	if s.music != nil {
		s.music.Close()
		s.music = nil
	}
}

// setVolume takes volumes from 0 to maxVolume.
func (s *sound) setVolume(sounds, music int, muted bool) {
	s.sounds, s.tunes = float64(sounds)/maxVolume, float64(music)/maxVolume
	if muted {
		s.sounds, s.tunes = 0, 0
	}
	if s.music != nil {
		s.music.SetVolume(s.tunes)
	}
}

// pause holds or continues the music.
func (s *sound) pause(paused bool) {
	if s.music == nil {
		return
	}
	if paused {
		s.music.Pause()
	} else {
		s.music.Play()
	}
}
