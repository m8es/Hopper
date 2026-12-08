package vflash

// The controllers talk over the two UARTs. A packet is 0xFF, 0x01, N, then
// the payload as 16-bit words in 3 characters each (4 + 6 + 6 bits, each
// ORed with 0x40), then a checksum word (the sum of 01, N and the payload
// bytes). The joystick's report (N=6) holds the stick, two signed 8-bit
// values (bits 4-11 vertical, 13-20 horizontal, centre 0), and 16 keys
// (bits 22-37).

func joyEncode(payload []byte) []byte {
	n := len(payload)
	p := append([]byte{}, payload...)
	if len(p)%2 == 1 {
		p = append(p, 0)
	}
	sum := 1 + n
	for _, c := range payload {
		sum += int(c)
	}
	p = append(p, byte(sum), byte(sum>>8))
	out := []byte{0xff, 1, byte(n)}
	for i := 0; i < len(p); i += 2 {
		w := int(p[i]) | int(p[i+1])<<8
		out = append(out, byte(w&0xf|0x40), byte(w>>4&0x3f|0x40), byte(w>>10&0x3f|0x40))
	}
	return out
}

// joyReport is the stick (x, y: -128..127) and keys as the joystick sends
// them.
func joyReport(x, y, keys int) []byte {
	v, h := y, x
	return joyEncode([]byte{byte(v << 4), byte(v>>4&0xf | h<<5), byte(h>>3&0x1f | keys<<6), byte(keys >> 2), byte(keys >> 10 & 0x3f), 0})
}
