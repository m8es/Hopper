package nes

import "math"

// blip turns the steps of the APU's output, which fall on any CPU cycle,
// into 32 kHz samples without the false tones that picking or averaging
// values gives: each step goes in as a short filtered pulse, and adding
// the pulses up gives the smoothed step.

const (
	blipTaps   = 16
	blipPhases = 64
	blipSize   = 1024 // samples kept if nobody takes them
)

type blip struct {
	at    int64 // time since the first sample still kept, in 1/(CPUHz) samples
	pulse [blipSize + blipTaps]float32
	level float64 // the sum of the pulses so far
	hp    float64 // high-pass state (the console's output capacitors)
	hpIn  float64
}

// blipKernel is a windowed sinc cutting off at about 14 kHz, for each
// place of a step between two samples; each adds up to 1.
var blipKernel [blipPhases][blipTaps]float32

func init() {
	const cut = 0.88 // of half the sample rate
	for p := range blipKernel {
		var k [blipTaps]float64
		sum := 0.0
		for i := range k {
			x := float64(i) - blipTaps/2 + 1 - (float64(p)+0.5)/blipPhases
			w := x / (blipTaps / 2)
			if w <= -1 || w >= 1 {
				continue
			}
			s := cut
			if x != 0 {
				s = math.Sin(math.Pi*x*cut) / (math.Pi * x)
			}
			k[i] = s * (0.42 + 0.5*math.Cos(math.Pi*w) + 0.08*math.Cos(2*math.Pi*w))
			sum += k[i]
		}
		for i := range k {
			blipKernel[p][i] = float32(k[i] / sum)
		}
	}
}

// add puts in a step of the given height at the time now.
func (b *blip) add(d float64) {
	i := b.at / CPUHz
	if i >= blipSize {
		b.shift(i - blipSize + 1)
		if i = b.at / CPUHz; i >= blipSize {
			b.at = b.at%CPUHz + (blipSize-1)*CPUHz
			i = blipSize - 1
		}
	}
	k := &blipKernel[(b.at-i*CPUHz)*blipPhases/CPUHz]
	at := b.pulse[i : i+blipTaps]
	for j := range k {
		at[j] += k[j] * float32(d)
	}
}

// shift drops the oldest n samples.
func (b *blip) shift(n int64) {
	n = min(n, blipSize)
	for _, v := range b.pulse[:n] {
		b.level += float64(v)
	}
	copy(b.pulse[:], b.pulse[n:])
	clear(b.pulse[int64(len(b.pulse))-n:])
	b.at -= n * CPUHz
}

// take adds the samples that are complete to dst.
func (b *blip) take(dst []int16) []int16 {
	n := min(b.at/CPUHz, blipSize)
	level := b.level
	for _, v := range b.pulse[:n] {
		level += float64(v)
		// a gentle high-pass takes away the DC (about 37 Hz)
		b.hp = 0.993 * (b.hp + level - b.hpIn)
		b.hpIn = level
		dst = append(dst, int16(max(-32768, min(32767, b.hp*40000))))
	}
	b.shift(n)
	if b.at >= CPUHz { // nobody took the sound for long
		b.at %= CPUHz
	}
	return dst
}
