package client

import (
	"bytes"
	"io"
	"io/fs"
	"math"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"github.com/szymor/triumph-online/assets"
)

// TestMeter compares with the reference of BS.1770: a full tone of 997 Hz in one channel has -3.01 LUFS.
func TestMeter(t *testing.T) {
	pcm := make([]byte, 4*sampleRate)
	for n := range sampleRate {
		v := int16(math.Sin(2*math.Pi*997*float64(n)/sampleRate) * math.MaxInt16)
		pcm[4*n], pcm[4*n+1] = byte(v), byte(v>>8)
	}
	all := powers(pcm)
	if got := lufs(all[len(all)-1]); math.Abs(got+3.01) > 0.05 {
		t.Errorf("the reference tone has %.2f LUFS", got)
	}
	if v := evenOut(make([]byte, 4000)); v != 1 {
		t.Errorf("silence has volume %v", v)
	}
}

// TestSoundsAreEven keeps sounds from being far too loud or too quiet, also new ones.
func TestSoundsAreEven(t *testing.T) {
	for _, name := range soundNames() {
		pcm, err := decode(name)
		if err != nil {
			t.Fatal(err)
		}
		volume, loudest := evenOut(pcm), 0.0
		for _, p := range powers(pcm) {
			loudest = max(loudest, p)
		}
		now := lufs(loudest * volume * volume)
		t.Logf("%-20s %6.1f, played at %6.1f", name, lufs(loudest), now)
		if now < -25 || now > -11 {
			t.Errorf("%s is played at %.1f LUFS", name, now)
		}
	}
}

// TestMusicIsEven checks that every track is as loud as the others.
func TestMusicIsEven(t *testing.T) {
	files, err := fs.Glob(assets.Music, "music/*.ogg")
	if err != nil || len(files) == 0 {
		t.Fatalf("no music: %v", err)
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(strings.TrimPrefix(f, "music/"), ".ogg"), func(t *testing.T) {
			t.Parallel()
			data, err := fs.ReadFile(assets.Music, f)
			if err != nil {
				t.Fatal(err)
			}
			stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			var all []float64
			part := make([]byte, 40*sampleRate) // 10 seconds. The meter starts anew for each, which hardly matters
			for {
				n, err := io.ReadFull(stream, part)
				all = append(all, powers(part[:n])...)
				if err != nil {
					break
				}
			}
			if got := integrated(all); math.Abs(got+20) > 0.7 {
				t.Errorf("%.1f LUFS instead of -20", got)
			}
		})
	}
}

// integrated is the loudness of a whole track, without its pauses.
func integrated(all []float64) float64 {
	mean := func(least float64) float64 {
		sum, n := 0.0, 0
		for _, p := range all {
			if p > 0 && lufs(p) > least {
				sum += p
				n++
			}
		}
		return lufs(sum / float64(n))
	}
	return mean(mean(-70) - 10)
}
