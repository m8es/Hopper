// Package flashtest makes a small Flash movie for tests, so that they need
// no game.
package flashtest

import (
	"bytes"
	"encoding/binary"
)

type bitWriter struct {
	b []byte
	n uint
}

func (w *bitWriter) put(v int, bits uint) {
	for i := int(bits) - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[len(w.b)-1] |= byte(v>>uint(i)&1) << (7 - w.n%8)
		w.n++
	}
}

func rect(x0, x1, y0, y1 int) []byte {
	var w bitWriter
	w.put(16, 5)
	for _, v := range []int{x0, x1, y0, y1} {
		w.put(v*20, 16)
	}
	return w.b
}

func u16(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }

func tag(code int, body []byte) []byte {
	return append(append(u16(code<<6|63), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

// Steps of the movie's program.
const (
	multiply = 0x0c
	pop      = 0x17
	getVar   = 0x1c
	setVar   = 0x1d
	add      = 0x47
	get      = 0x4e
	set      = 0x4f
	or       = 0x61
	call     = 0x52
	create   = 0x40
)

func program(steps ...any) []byte {
	var out []byte
	for _, s := range steps {
		var v []byte
		switch s := s.(type) {
		case byte:
			out = append(out, s)
			continue
		case string:
			v = append(append([]byte{0}, s...), 0)
		case int:
			v = binary.LittleEndian.AppendUint32([]byte{7}, uint32(s))
		}
		out = append(append(append(out, 0x96), u16(len(v))...), v...)
	}
	return append(out, 0)
}

// Movie is 200 by 100 pixels, white, at 30 frames a second. It has a red
// square of 20 by 20 pixels called box at 10, 40, which goes 5 pixels to the
// right in each frame that the right arrow key is down. n counts its frames,
// and is kept from one run to the next.
func Movie() []byte {
	const square = 1
	var edges bitWriter
	edges.put(1, 4) // a bit to choose between fills
	edges.put(0, 4)
	edges.put(0b000101, 6) // go to a place, and take a fill
	edges.put(1, 5)
	edges.put(0, 1)
	edges.put(0, 1)
	edges.put(1, 1)
	for _, e := range [][2]int{{0, 20}, {1, 20}, {0, -20}, {1, -20}} {
		edges.put(0b11, 2) // a straight line
		edges.put(9, 4)    // of 11 bits
		edges.put(e[0], 2) // across or down
		edges.put(e[1]*20&(1<<11-1), 11)
	}
	edges.put(0, 6)
	shape := bytes.Join([][]byte{u16(square), rect(0, 20, 0, 20), {1, 0, 255, 0, 0}, {0}, edges.b}, nil)

	var at bitWriter
	at.put(0, 2) // neither scaled nor turned
	at.put(16, 5)
	at.put(10*20, 16)
	at.put(40*20, 16)
	place := bytes.Join([][]byte{{0x26}, u16(1), u16(square), at.b, []byte("box\x00")}, nil)
	// a shape itself has no name for the program: a clip around it does
	clip := bytes.Join([][]byte{u16(2), u16(1), tag(26, bytes.Join([][]byte{{0x06}, u16(1), u16(square), {0}}, nil)), tag(1, nil), tag(0, nil)}, nil)
	copy(place[3:], u16(2))

	so := []any{"t", 1, "SharedObject", byte(getVar), "getLocal", byte(call)}
	start := program(append(append([]any{"so"}, so...), byte(setVar),
		"n", "so", byte(getVar), "data", byte(get), "n", byte(get), 0, byte(or), byte(setVar))...)
	frame := program(
		"n", "n", byte(getVar), 1, byte(add), byte(setVar),
		"so", byte(getVar), "data", byte(get), "n", "n", byte(getVar), byte(set),
		"box", byte(getVar), "_x",
		"box", byte(getVar), "_x", byte(get),
		39, 1, "Key", byte(getVar), "isDown", byte(call), 5, byte(multiply),
		byte(add), byte(set),
	)
	loop := []byte{0x81, 2, 0, 1, 0, 0} // back to the second frame, and
	loop = append(loop[:5:5], 0x06, 0)  // go on playing

	body := bytes.Join([][]byte{
		rect(0, 200, 0, 100), {0, 30}, u16(3),
		tag(9, []byte{255, 255, 255}),
		tag(2, shape), tag(39, clip), tag(26, place),
		tag(12, start), tag(1, nil),
		tag(1, nil),
		tag(12, append(frame[:len(frame)-1:len(frame)-1], loop...)), tag(1, nil),
		tag(0, nil),
	}, nil)
	head := append([]byte("FWS\x08"), binary.LittleEndian.AppendUint32(nil, uint32(8+len(body)))...)
	return append(head, body...)
}

// Sound is a movie that loads beep.mp3 as the sound s.
func Sound() []byte {
	body := bytes.Join([][]byte{
		rect(0, 200, 0, 100), {0, 30}, u16(1),
		tag(12, program("s", 0, "Sound", byte(create), byte(setVar),
			0, "beep.mp3", 2, "s", byte(getVar), "loadSound", byte(call), byte(pop))),
		tag(1, nil), tag(0, nil),
	}, nil)
	head := append([]byte("FWS\x08"), binary.LittleEndian.AppendUint32(nil, uint32(8+len(body)))...)
	return append(head, body...)
}

// Silence is an MP3 of so many frames, 1152 samples each at 44100 a second.
func Silence(frames int) []byte {
	return bytes.Repeat(append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...), frames)
}
