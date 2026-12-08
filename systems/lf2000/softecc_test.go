package lf2000

import (
	"math/rand"
	"testing"
)

// softECCRef is the plain form of softECC.
func softECCRef(d []byte) [3]byte {
	var rp [16]byte
	var par byte
	for i := 0; i < 256; i++ {
		b := d[i]
		par ^= b
		if eccParity[b] != 0 {
			for k := uint(0); k < 8; k++ {
				rp[2*k+(uint(i)>>k&1)] ^= 1
			}
		}
	}
	var lo, hi byte
	for k := uint(0); k < 8; k++ {
		lo |= rp[k] << k
		hi |= rp[8+k] << k
	}
	c2 := eccParity[par&0xf0]<<7 | eccParity[par&0x0f]<<6 | eccParity[par&0xcc]<<5 |
		eccParity[par&0x33]<<4 | eccParity[par&0xaa]<<3 | eccParity[par&0x55]<<2
	return [3]byte{^hi, ^lo, ^c2&^3 | 3}
}

func TestSoftECCFast(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	b := make([]byte, 256)
	for n := 0; n < 2000; n++ {
		r.Read(b)
		switch n % 9 {
		case 0:
			clear(b)
		case 1:
			for i := range b {
				b[i] = 0xff
			}
		}
		if got, want := softECC(b), softECCRef(b); got != want {
			t.Fatalf("block %d: %x, want %x", n, got, want)
		}
	}
}
