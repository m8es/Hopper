package lf1000

import (
	"math/bits"
	"math/rand"
	"testing"
)

// hammingRef is the plain form of the line parities HammingECC computes.
func hammingRef(block []byte) [3]byte {
	var rp [16]uint8
	var all byte
	for i := 0; i < 256; i++ {
		b := block[i]
		all ^= b
		p := uint8(bits.OnesCount8(b) & 1)
		for bit := 0; bit < 8; bit++ {
			if i>>bit&1 == 0 {
				rp[2*bit] ^= p
			} else {
				rp[2*bit+1] ^= p
			}
		}
	}
	inv := func(v byte) byte { return byte(bits.OnesCount8(v)&1) ^ 1 }
	var lo, hi byte
	for k := 0; k < 8; k++ {
		lo |= (rp[k] ^ 1) << k
		hi |= (rp[8+k] ^ 1) << k
	}
	c2 := inv(all&0xf0)<<7 | inv(all&0x0f)<<6 | inv(all&0xcc)<<5 | inv(all&0x33)<<4 |
		inv(all&0xaa)<<3 | inv(all&0x55)<<2 | 3
	return [3]byte{hi, lo, c2}
}

// The fast form matches the plain one on random, blank and erased blocks.
func TestHammingECCFast(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	b := make([]byte, 256)
	for n := 0; n < 2000; n++ {
		r.Read(b)
		if n%7 == 0 {
			clear(b)
		}
		if n%11 == 0 {
			for i := range b {
				b[i] = 0xff
			}
		}
		if got, want := HammingECC(b), hammingRef(b); got != want {
			t.Fatalf("block %d: %x, want %x", n, got, want)
		}
	}
}

func BenchmarkHammingECC(b *testing.B) {
	blk := make([]byte, 256)
	rand.New(rand.NewSource(2)).Read(blk)
	for i := 0; i < b.N; i++ {
		HammingECC(blk)
	}
}
