package main

import (
	"encoding/binary"
	"math"
)

const sampleRate = 22050

type note struct{ f0, f1, dur, gap float64 }

// synthWAV builds a small, quiet bird call from frequency sweeps.
func synthWAV(snd Sound) []byte {
	var notes []note
	switch snd {
	case SndHappy:
		notes = []note{{2100, 3200, 0.08, 0.04}, {2500, 3600, 0.09, 0.03}, {3300, 2600, 0.12, 0}}
	case SndSurprise:
		notes = []note{{1800, 3800, 0.13, 0}}
	case SndSleepy:
		notes = []note{{2000, 1400, 0.22, 0}}
	default:
		notes = []note{{2600, 3100, 0.07, 0.05}, {2900, 2300, 0.10, 0}}
	}
	var pcm []int16
	for _, n := range notes {
		count := int(n.dur * sampleRate)
		phase := 0.0
		for i := 0; i < count; i++ {
			k := float64(i) / float64(count)
			freq := n.f0 + (n.f1-n.f0)*k + 90*math.Sin(k*n.dur*2*math.Pi*38)
			phase += 2 * math.Pi * freq / sampleRate
			env := math.Pow(math.Sin(math.Pi*k), 0.8)
			v := (math.Sin(phase) + 0.25*math.Sin(2*phase)) * env * 0.14
			pcm = append(pcm, int16(v*32767))
		}
		pcm = append(pcm, make([]int16, int(n.gap*sampleRate))...)
	}
	size := len(pcm) * 2
	out := make([]byte, 44+size)
	le := binary.LittleEndian
	copy(out, "RIFF")
	le.PutUint32(out[4:], uint32(36+size))
	copy(out[8:], "WAVEfmt ")
	le.PutUint32(out[16:], 16)
	le.PutUint16(out[20:], 1)
	le.PutUint16(out[22:], 1)
	le.PutUint32(out[24:], sampleRate)
	le.PutUint32(out[28:], sampleRate*2)
	le.PutUint16(out[32:], 2)
	le.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	le.PutUint32(out[40:], uint32(size))
	for i, v := range pcm {
		le.PutUint16(out[44+i*2:], uint16(v))
	}
	return out
}
