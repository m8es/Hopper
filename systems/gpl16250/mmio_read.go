package gpl16250

func (b *Bus) readAudioFIFO(addr uint32, level uint8) uint16 {
	status := b.mm(addr)&0x40f0 | uint16(level&0x0f)
	if level >= 16 {
		status |= 0x8000
	}
	return status
}

func (b *Bus) usbTransceiverEnabled() bool { return b.mm(0x7a30)&0x000a == 0x000a }

func (b *Bus) readMMIO(addr uint32) uint16 {
	b.updatePeriodicEvents(true)
	switch {
	case addr >= 0x7100 && addr <= 0x71ff:
		if b.mm(0x707e)&1 != 0 {
			return b.TX3[addr-0x7100]
		}
		return b.RowScroll[addr-0x7100]
	case addr >= 0x7200 && addr <= 0x72ff:
		if b.mm(0x707e)&1 != 0 {
			return b.TX3[0x100+addr-0x7200]
		}
		return b.RowZoom[addr-0x7200]
	case addr >= 0x7300 && addr <= 0x73ff:
		bank := uint32(b.mm(0x703a)&0x000c) << 6
		return b.Palette[(addr-0x7300)|bank]
	case addr >= 0x7400 && addr <= 0x77ff:
		var bank uint32
		if b.mm(0x707e)&1 != 0 {
			bank = 0x400
		}
		return b.Sprites[(addr-0x7400)|bank]
	}
	switch addr {
	case 0x7038:
		return uint16(b.tftScanline())
	case 0x7051:
		return 0x03ff
	case 0x7052, 0x7056, 0x705b, 0x705c:
		return b.mm(addr) | 0x0001
	case 0x7072:
		return 0
	case 0x707c:
		v := b.mm(addr)
		if !b.PPUGoPending {
			v |= 0x8000
		}
		return v
	case 0x70e0:
		return uint16((b.Cycles*1103515245 + 12345) & 0x7fff)
	case 0x7850:
		return b.mm(addr) | 0x8000
	case 0x7854:
		return b.NAND.readData()
	case 0x784e, 0x784f, 0x785e, 0x785f:
		return 0x03ff
	case 0x7870:
		return b.gpioPadRead(addr, b.GPIOCInput)
	case 0x7880:
		return b.gpioPadRead(addr, b.panel1GPIO(b.motionAdjustedGPIOE(b.touchAdjustedGPIOE(b.GPIOEInput))))
	case 0x7860:
		return b.gpioPadRead(addr, b.matrixAdjustedInput(addr, b.GPIOAInput))
	case 0x7868:
		return b.gpioPadRead(addr, b.matrixAdjustedInput(addr, b.GPIOBInput))
	case 0x7878:
		return b.gpioPadRead(addr, b.GPIODInput)
	case 0x7a32: // USB: no host connected
		v := b.mm(addr) &^ 0x0003
		if b.usbTransceiverEnabled() {
			v |= 0x0003
		}
		return v
	case 0x7a33:
		if len(b.usbEP0) == 0 {
			return 0
		}
		v := b.usbEP0[0]
		b.usbEP0 = b.usbEP0[1:]
		return uint16(v)
	case 0x7a35, 0x7a42, 0x7a45:
		return 0 // no host: the bulk-out FIFO stays empty
	case 0x7a41:
		return uint16(len(b.usbEP0) & 0x0f)
	case 0x7a43:
		return uint16(len(b.usbEP0)&7) << 3
	case 0x7a44:
		return uint16(len(b.usbBulkIn)&0xff) << 8
	case 0x7a38:
		flags := b.mm(0x7a3a)
		var g uint16
		if flags&0x007f != 0 {
			g |= 0x0001
		}
		if flags&0x0180 != 0 {
			g |= 0x0002
		}
		if flags&0x0600 != 0 {
			g |= 0x0004
		}
		if flags&0x1800 != 0 {
			g |= 0x0008
		}
		if flags&0xe000 != 0 {
			g |= 0x0010
		}
		if b.mm(0x7a3c) != 0 {
			g |= 0x0020
		}
		return g
	case 0x78a0:
		return b.intStatus1()
	case 0x78a1:
		return b.intStatus2()
	case 0x78a3:
		return b.intStatus3()
	case 0x780f:
		cc := b.mm(0x7807)
		if cc&0x4000 != 0 {
			return 3
		}
		if cc&0x8000 != 0 {
			return 2
		}
		return 1
	case 0x7819:
		return b.mm(addr) &^ 0x0002
	case 0x78f2:
		return b.readAudioFIFO(addr, b.AudioFIFOLevelA)
	case 0x78fa:
		return b.readAudioFIFO(addr, b.AudioFIFOLevelB)
	case 0x7941, 0x7943:
		return 0x0007
	case 0x7944:
		if b.spiRx > 0 {
			b.spiRx--
		}
		return b.SPI.readRX()
	case 0x7945:
		if b.TV != 0 { // SPI: idle (bit 0), transmitter ready (bit 1), a byte received (bit 2)
			if b.spiRx > 0 {
				return 0x0007
			}
			return 0x0003
		}
		return 0
	case 0x7962:
		return b.adcManualData
	case 0x7963:
		return b.mm(addr) &^ 0xb01f
	case 0x7964:
		return b.adcAutoData
	case 0x7965:
		return b.mm(addr) &^ 0x9000
	}
	return b.mm(addr)
}
