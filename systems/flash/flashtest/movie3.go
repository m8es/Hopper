package flashtest

import (
	"bytes"
	"encoding/binary"
)

// Movie3 is a movie with an ActionScript 3 program, that looks for things in
//
//	var x:XML = new XML('<a><b c="1"/></a>');
//
// and keeps the answers: list is '@c' in x.b, node is '@c' in x.b[0], child is
// 'b' in x, and none is '@d' in x.b. Then it asks null for something, and
// doesn't catch the error.
func Movie3() []byte {
	list := func(all ...[]byte) []byte { // how many there are, and one more for the one at 0
		return append([]byte{byte(len(all) + 1)}, bytes.Join(all, nil)...)
	}
	text := func(s string) []byte { return append([]byte{byte(len(s))}, s...) }
	const ( // the names, by their places in the list below
		movieClip = iota + 1
		test
		xml
		b
		inList
		inNode
		child
		none
		index
	)
	name := func(space, s byte) []byte { return []byte{0x07, space, s} }
	const ( // what the program does
		pushNull                                  = 0x20
		pushByte, pushString, pushScope, popScope = 0x24, 0x2c, 0x30, 0x1d
		returnVoid, super, construct, newClass    = 0x47, 0x49, 0x4a, 0x58
		find, lex, scope, getProperty, in         = 0x5d, 0x60, 0x65, 0x66, 0xb4
		initProperty, this, setX, x               = 0x68, 0xd0, 0xd5, 0xd1
	)
	method := func(n byte, code ...byte) []byte {
		code = append([]byte{this, pushScope}, append(code, returnVoid)...)
		return append(append([]byte{n, 4, 2, 0, 4, byte(len(code))}, code...), 0, 0)
	}
	slot := func(n byte) []byte { return []byte{n, 0, 0, 0, 0} }
	abc := bytes.Join([][]byte{
		{16, 0, 46, 0}, {0, 0, 0}, // the version, and no numbers
		list(text(""), text("flash.display"), text("MovieClip"), text("Test"), text("XML"), text("b"),
			text("list"), text("node"), text("child"), text("none"), text("@c"), text("@d"), text(`<a><b c="1"/></a>`)),
		list([]byte{0x16, 1}, []byte{0x16, 2}),
		list([]byte{1, 1}),
		list(name(2, 3), name(1, 4), name(1, 5), name(1, 6), name(1, 7), name(1, 8), name(1, 9), name(1, 10), []byte{0x1b, 1}),
		{3}, make([]byte, 3*4), // three methods that take nothing
		{0}, // no notes
		{1, test, movieClip, 0, 0, 0, 4}, slot(inList), slot(inNode), slot(child), slot(none), {1, 0},
		{1, 2, 1, test, 4, 0, 0},
		{3},
		method(0, this, super, 0,
			find, xml, pushString, 13, construct, xml, 1, setX,
			this, pushString, 11, x, getProperty, b, in, initProperty, inList,
			this, pushString, 11, x, getProperty, b, pushByte, 0, getProperty, index, in, initProperty, inNode,
			this, pushString, 6, x, in, initProperty, child,
			this, pushString, 12, x, getProperty, b, in, initProperty, none,
			pushNull, getProperty, b),
		method(1),
		method(2, scope, 0, lex, movieClip, pushScope, lex, movieClip, newClass, 0, popScope, initProperty, test),
	}, nil)
	body := bytes.Join([][]byte{
		rect(0, 200, 0, 100), {0, 30}, u16(1),
		tag(69, []byte{8, 0, 0, 0}),
		tag(82, append([]byte{0, 0, 0, 0, 0}, abc...)),
		tag(76, append(append(u16(1), u16(0)...), "Test\x00"...)),
		tag(1, nil),
		tag(0, nil),
	}, nil)
	head := append([]byte("FWS\x0b"), binary.LittleEndian.AppendUint32(nil, uint32(8+len(body)))...)
	return append(head, body...)
}
