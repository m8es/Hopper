package arcade

import (
	"encoding/binary"
	"errors"
	"strings"
)

// The CPS-2's encryption. The program ROMs hold words encrypted with a key
// of 64 bits that a battery keeps in the board; the processor gets them
// decrypted when it reads them as program, and as they are when it reads
// them as data. The cipher is two Feistel networks of four rounds: the first
// turns the low 16 bits of a word's address into a number that, with the
// key, makes the second's key, and the second decrypts the word.

// The bits of the word that are the right half and the left half on the way
// in, and the reverse on the way out.
var (
	cps2Half1 = [2][8]uint{{10, 4, 6, 7, 2, 13, 15, 14}, {0, 1, 3, 5, 8, 9, 11, 12}}
	cps2Half2 = [2][8]uint{{6, 0, 2, 13, 1, 4, 14, 7}, {3, 5, 9, 10, 8, 15, 12, 11}}
)

// cps2Net is one of the networks, its boxes unrolled.
type cps2Net struct {
	in    [4][4][256]uint8 // a half's bits as a box takes them
	out   [4][4][64]uint8  // a box's output in its place
	split [2][2][256]uint8 // a byte of the word to its bits of each half
	join  [2][256]uint16
}

func newCPS2Net(boxes *[4][4]cps2Box, half *[2][8]uint) *cps2Net {
	n := &cps2Net{}
	for r := range boxes {
		for i, b := range boxes[r] {
			for v := range 256 {
				for j, from := range b.in {
					if from >= 0 {
						n.in[r][i][v] |= uint8(v >> from & 1 << j)
					}
				}
			}
			for v := range 64 {
				o := b.table[v] - '0'
				n.out[r][i][v] = o&1<<b.out[0] | o>>1<<b.out[1]
			}
		}
	}
	for h := range 2 {
		for i, bit := range half[h] {
			for v := range 256 {
				n.split[h][bit>>3][v] |= uint8(v >> (bit & 7) & 1 << i)
				n.join[h][v] |= uint16(v>>i&1) << bit
			}
		}
	}
	return n
}

func (n *cps2Net) run(v uint16, key *[4]uint32) uint16 {
	half := func(h int) uint8 { return n.split[h][0][v&0xFF] | n.split[h][1][v>>8] }
	f := func(r int, v uint8) (o uint8) {
		for i := range 4 {
			o |= n.out[r][i][uint32(n.in[r][i][v])^key[r]>>(6*i)&0x3F]
		}
		return
	}
	r, l := half(0), half(1)
	l ^= f(0, r)
	r ^= f(1, l)
	l ^= f(2, r)
	r ^= f(3, l)
	return n.join[0][l] | n.join[1][r]
}

// cps2Expand makes the four rounds' keys of 24 bits. Boxes with fewer than
// six inputs have some of their key bits mixed again: again lists the round,
// the bit and where it goes.
func cps2Expand(key uint64, bits *[96]uint8, again [][3]uint) (k [4]uint32) {
	for i, b := range bits {
		k[i/24] |= uint32(key>>b&1) << (i % 24)
	}
	for _, a := range again {
		k[a[0]] ^= k[a[0]] >> a[1] & 1 << a[2]
	}
	return
}

// cps2Decrypt is the program as the processor runs it. Only the first limit
// bytes are encrypted.
func cps2Decrypt(rom []uint16, key [2]uint32, limit uint32) []uint16 {
	n1 := newCPS2Net(&cps2Boxes[0], &cps2Half1)
	n2 := newCPS2Net(&cps2Boxes[1], &cps2Half2)
	master := uint64(key[0]) | uint64(key[1])<<32
	k1 := cps2Expand(master, &cps2Key1, [][3]uint{
		{0, 1, 4}, {0, 2, 5}, {0, 8, 11}, {1, 0, 5}, {1, 8, 11}, {2, 1, 5}, {2, 8, 11}})
	code := append([]uint16(nil), rom...)
	end := min(len(rom), int(limit/2))
	for i := 0; i < 0x10000 && i < end; i++ {
		seed := n1.run(uint16(i), &k1)
		k := master
		for j, b := range cps2Spread {
			k ^= uint64(seed>>b&1) << j
		}
		k2 := cps2Expand(k, &cps2Key2, [][3]uint{
			{0, 0, 5}, {0, 6, 11}, {1, 0, 5}, {1, 1, 4}, {2, 2, 5}, {2, 3, 4}, {2, 7, 11}, {3, 1, 5}})
		for a := i; a < end; a += 0x10000 {
			code[a] = n2.run(rom[a], &k2)
		}
	}
	return code
}

// errNoKey: Hopper holds no keys of its own.
var errNoKey = errors.New("this CPS-2 game's program is encrypted, and its key isn't in the zip")

// cps2KeyFile reads the 20 bytes a board's battery keeps, as newer sets have
// them in a .key file: the key, the instruction that keeps the decryption
// going, and where the encrypted part ends.
func cps2KeyFile(b []byte) (key [2]uint32, limit uint32) {
	var w [10]uint32
	for i := range 160 {
		at := (317 - i) % 160
		w[i/16] = w[i/16]<<1 | uint32(b[at/8]>>(7-at%8)&1)
	}
	if w[9] == 0xFFFF { // a dead battery: nothing of the program is encrypted
		return key, 0
	}
	return [2]uint32{w[0]<<16 | w[1], w[2]<<16 | w[3]}, (^w[9]&0x3FF)<<14 + 0x4000
}

// Before the cipher was understood, sets came with a table for each program
// chip: what to XOR each word with to have it as the processor runs it. It
// is named like the chip, with an x more: sfxex.03c for sfxe.03c.

func cps2TableNames(chip string) string {
	l := strings.Split(chip, "|")
	for i, n := range l {
		a, b, _ := strings.Cut(n, ".")
		l[i] = a + "x." + b
	}
	return strings.Join(l, "|")
}

func cps2Table(rom []uint16, table []byte) []uint16 {
	code := append([]uint16(nil), rom...)
	for i := range min(len(code), len(table)/2) {
		code[i] ^= binary.BigEndian.Uint16(table[2*i:])
	}
	return code
}
