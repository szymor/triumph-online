package client

import (
	"bytes"
	"io"
	"io/fs"
	"log"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"github.com/szymor/triumph-online/assets"
)

const (
	sampleRate  = 44100
	soundVolume = 0.5
	musicVolume = 0.4
	maxVoices   = 24
)

type sound struct {
	ctx    *audio.Context
	pcm    map[string][]byte
	voices []*audio.Player
	music  *audio.Player
	muted  bool
}

func newSound() *sound {
	return &sound{ctx: audio.NewContext(sampleRate), pcm: map[string][]byte{}}
}

// play starts a sound effect. A sound that cannot be read is logged once and then ignored.
func (s *sound) play(name string) {
	pcm, known := s.pcm[name]
	if !known {
		var err error
		if pcm, err = decode(name); err != nil {
			log.Printf("sound %s: %v", name, err)
		}
		s.pcm[name] = pcm
	}
	live := s.voices[:0]
	for _, v := range s.voices {
		if v.IsPlaying() {
			live = append(live, v)
		}
	}
	s.voices = live
	if len(pcm) == 0 || s.muted || len(live) >= maxVoices {
		return
	}
	p := s.ctx.NewPlayerFromBytes(pcm)
	p.SetVolume(soundVolume)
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

// playMusic replaces the current music. The browser version has none.
func (s *sound) playMusic(name string, loop bool) {
	s.stopMusic()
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
	s.setVolume()
	s.music.Play()
}

func (s *sound) stopMusic() {
	if s.music != nil {
		s.music.Close()
		s.music = nil
	}
}

func (s *sound) setVolume() {
	if s.music == nil {
		return
	}
	if s.muted {
		s.music.SetVolume(0)
	} else {
		s.music.SetVolume(musicVolume)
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
