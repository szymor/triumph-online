package client

import (
	"encoding/binary"
	"math"
)

// The original's sounds differ a lot in loudness, and most drown out the music. So each of them is played more quietly,
// half way towards the quietest ones. Loud things stay louder than others, but not by as much.
const quietest = -23 // LUFS

// evenOut returns the volume, from 0 to 1, for an unpacked sound.
func evenOut(pcm []byte) float64 {
	loudest := 0.0
	for _, p := range powers(pcm) {
		loudest = max(loudest, p)
	}
	return math.Pow(10, min(0, (quietest-lufs(loudest))/2)/20)
}

func lufs(power float64) float64 { return 10*math.Log10(power) - 0.691 }

// powers measures how loud 16-bit stereo samples seem to the ear, as in ITU-R BS.1770: for each tenth of a second, the
// power of the 0.4 seconds that end there.
func powers(pcm []byte) []float64 {
	const step = sampleRate / 10
	var ears [2][2]filter
	for i := range ears {
		ears[i] = [2]filter{highShelf(), highPass()}
	}
	var last [4]float64
	var all []float64
	samples := len(pcm) / 4
	for start := 0; start < samples; start += step {
		sum := 0.0
		for n := start; n < min(start+step, samples); n++ {
			for i := range ears {
				v := float64(int16(binary.LittleEndian.Uint16(pcm[n*4+i*2:]))) / (1 << 15)
				v = ears[i][1].next(ears[i][0].next(v))
				sum += v * v
			}
		}
		last[len(all)%4] = sum / (4 * step)
		all = append(all, last[0]+last[1]+last[2]+last[3])
	}
	return all
}

// filter is a biquad.
type filter struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (f *filter) next(v float64) float64 {
	out := f.b0*v + f.z1
	f.z1 = f.b1*v - f.a1*out + f.z2
	f.z2 = f.b2*v - f.a2*out
	return out
}

// highShelf raises high notes, as the head does.
func highShelf() filter {
	const q = 0.7071752369554196
	k := math.Tan(math.Pi * 1681.974450955533 / sampleRate)
	high := math.Pow(10, 3.999843853973347/20)
	middle := math.Pow(high, 0.4996667741545416)
	a := 1 + k/q + k*k
	return filter{b0: (high + middle*k/q + k*k) / a, b1: 2 * (k*k - high) / a, b2: (high - middle*k/q + k*k) / a,
		a1: 2 * (k*k - 1) / a, a2: (1 - k/q + k*k) / a}
}

// highPass leaves out what is too low to be heard well.
func highPass() filter {
	const q = 0.5003270373238773
	k := math.Tan(math.Pi * 38.13547087602444 / sampleRate)
	a := 1 + k/q + k*k
	return filter{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a, a2: (1 - k/q + k*k) / a}
}
