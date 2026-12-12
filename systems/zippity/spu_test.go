package zippity

import "testing"

func TestSPUPlaysADPCM(t *testing.T) {
	m := testMachine()
	// a sound at halfword 0x8000: nibbles stepping up, then the end mark
	for i := 0; i < 64; i++ {
		m.RAM[0x10000+2*i], m.RAM[0x10000+2*i+1] = 0x44, 0x44
	}
	m.RAM[0x10000+128], m.RAM[0x10000+129] = 0xFF, 0xFF
	ch := uint32(3)
	m.Write(spuBase+0x1000+ch*64, 4, 0x8000)
	m.Write(spuBase+0x1000+ch*64+4, 4, 0x9000) // ADPCM, one shot
	m.Write(spuBase+0x1000+ch*64+12, 4, 0x407F)
	m.Write(spuBase+0x1000+ch*64+20, 4, 0x7F)
	m.Write(spuBase+0x1800+ch*64+16, 4, 0x7482) // 16 kHz
	m.Write(spuBase+0xE04, 4, 0x7F)
	m.Write(spuBase+0xE00, 4, 1<<ch)
	m.spuRun()
	pcm := m.TakeAudio()
	if len(pcm) != 533*4 && len(pcm) != 534*4 {
		t.Fatalf("%d bytes of sound", len(pcm))
	}
	peak := int16(0)
	for i := 0; i < len(pcm); i += 4 {
		peak = max(peak, int16(uint16(pcm[i])|uint16(pcm[i+1])<<8))
	}
	if peak <= 0 {
		t.Fatal("no sound")
	}
	// 256 samples at 16 kHz end within the frame: the channel switches off
	if m.Read(spuBase+0xE00, 4)&(1<<ch) != 0 {
		t.Fatal("channel still on after its end mark")
	}
}
