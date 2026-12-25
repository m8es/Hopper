package gba

import (
	"bytes"
	"testing"
)

// arm is a cartridge that runs these instructions.
func arm(name string, code ...uint32) []byte {
	b := make([]byte, 0x200)
	copy(b, []byte{0x2E, 0, 0, 0xEA})
	b[0xB2] = 0x96
	for i, c := range code {
		le.PutUint32(b[0xC0+i*4:], c)
	}
	copy(b[0x1F0:], name)
	return b
}

// It turns the picture on in bitmap mode, counts frames into the first
// pixel and keeps the count in the battery's memory.
var counter = []uint32{
	0xE3A00301, // mov r0, #0x04000000
	0xE3A01B01, // mov r1, #0x400
	0xE3811003, // orr r1, r1, #3
	0xE1C010B0, // strh r1, [r0]
	0xE3A02406, // mov r2, #0x06000000
	0xE3A0340E, // mov r3, #0x0E000000
	0xE3A04000, // mov r4, #0
	0xE1D010B6, // loop: ldrh r1, [r0, #6]
	0xE35100A0, // cmp r1, #160
	0x1AFFFFFC, // bne loop
	0xE2844001, // add r4, r4, #1
	0xE1C240B0, // strh r4, [r2]
	0xE5C34005, // strb r4, [r3, #5]
	0xE1D010B6, // out: ldrh r1, [r0, #6]
	0xE35100A0, // cmp r1, #160
	0x0AFFFFFC, // beq out
	0xEAFFFFF5, // b loop
}

func TestRuns(t *testing.T) {
	m, err := New(arm("SRAM_V113", counter...))
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		m.RunFrame()
	}
	n := le.Uint16(m.VRAM[:])
	if n < 8 || n > 10 || m.Save[5] != byte(n) || !m.SaveUsed {
		t.Fatalf("counted %d frames of 10, kept %d", n, m.Save[5])
	}
	var a, b bytes.Buffer
	m.WriteState(&a)
	from := append([]byte(nil), a.Bytes()...)
	for range 7 {
		m.RunFrame()
	}
	m.WriteState(&b)
	want := append([]byte(nil), b.Bytes()...)
	o, _ := New(arm("SRAM_V113", counter...))
	if err := o.ReadState(bytes.NewReader(from)); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		o.RunFrame()
	}
	b.Reset()
	o.WriteState(&b)
	if !bytes.Equal(b.Bytes(), want) {
		t.Error("a loaded state runs differently")
	}
	if o.ReadState(bytes.NewReader(from[:len(from)/2])) == nil {
		t.Error("half a state was taken")
	}
	b.Reset()
	o.WriteState(&b)
	if !bytes.Equal(b.Bytes(), want) {
		t.Error("a bad state changed something")
	}
}

// The commands a flash chip and an EEPROM take.
func TestSaves(t *testing.T) {
	m, _ := New(arm("FLASH1M_V102"))
	w := func(a uint32, v byte) { m.pakWrite(0x0E000000+a, v) }
	cmd := func(c byte) { w(0x5555, 0xAA); w(0x2AAA, 0x55); w(0x5555, c) }
	if len(m.Save) != 0x20000 {
		t.Fatalf("a flash chip of %d bytes", len(m.Save))
	}
	wait := func() { m.Clock = max(m.Clock, m.Pak.Busy) }
	cmd(0x90)
	id := m.pakRead(0x0E000000)
	cmd(0xF0)
	if id == 0xFF || m.pakRead(0x0E000000) != 0xFF {
		t.Error("it doesn't say who made it")
	}
	cmd(0xB0)
	w(0, 1)
	cmd(0xA0)
	w(0x1234, 0x5A)
	if v := m.pakRead(0x0E001234); v&0x80 == 0 || v&0x20 != 0 {
		t.Errorf("at work it says %x", v)
	}
	wait()
	if m.Save[0x11234] != 0x5A || m.pakRead(0x0E001234) != 0x5A {
		t.Error("a byte wasn't written in the second bank")
	}
	cmd(0x80)
	w(0x5555, 0xAA)
	w(0x2AAA, 0x55)
	w(0x1000, 0x30)
	if m.Save[0x11234] != 0xFF {
		t.Error("a sector wasn't erased")
	}
}

// The library asks an EEPROM of no known size for something too short to be
// a command; what it sends next is a new one.
func TestEEPROM(t *testing.T) {
	m, _ := New(arm("EEPROM_V120"))
	send := func(bits ...uint16) {
		m.eepromBegin(uint32(len(bits)), 0x02000000, 0x0D000000)
		for _, b := range bits {
			m.eepromSend(b)
		}
	}
	send(1, 1, 0)
	w := []uint16{1, 0, 0, 0, 0, 0, 1, 0} // write block 2
	for i := range 64 {
		w = append(w, uint16(uint64(0xC0DE00000000BEEF)>>(63-i)&1))
	}
	send(append(w, 0)...)
	if m.eepromGet() != 0 {
		t.Error("written in no time")
	}
	m.Clock = m.Pak.EEReady
	if m.eepromGet() != 1 {
		t.Error("never written")
	}
	send(1, 1, 0, 0, 0, 0, 1, 0, 0)
	var got uint64
	for range 68 {
		got = got<<1 | uint64(m.eepromGet())
	}
	if got != 0xC0DE00000000BEEF || m.Save[16] != 0xC0 {
		t.Errorf("read back %x", got)
	}
}

// A game that doesn't name its memory, or names too many.
func TestSaveKinds(t *testing.T) {
	for _, c := range []struct {
		names string
		kind  byte
	}{{"", SaveAny}, {"SRAM_V113   EEPROM_V122", SaveEEPROM}, {"SRAM_V113   FLASH_V12", SaveNone}, {"FLASH512_V131", SaveFlash64}} {
		b := arm("")
		copy(b[0x180:], c.names)
		m, _ := New(b)
		if m.Pak.Kind != c.kind {
			t.Errorf("%q: kind %d, should be %d", c.names, m.Pak.Kind, c.kind)
		}
	}
	m, _ := New(arm("", counter...))
	if len(m.Kept()) != 0 {
		t.Error("something is kept before anything was written")
	}
	for range 4 {
		m.RunFrame()
	}
	k := m.Kept()
	if m.Pak.Kind != SaveSRAM || len(k) != 0x8000 || k[5] == 0xFF {
		t.Errorf("written memory wasn't found: kind %d, %d bytes", m.Pak.Kind, len(k))
	}
	o, _ := New(arm("", counter...))
	o.Restore(k)
	if o.Pak.Kind != SaveSRAM || o.Save[5] != k[5] {
		t.Error("it wasn't put back")
	}
}
