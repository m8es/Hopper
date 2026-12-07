package gpl16250

// ppuJobCycles is how long a frame-base PPU render takes.
const ppuJobCycles = 160000

func (b *Bus) writeAudioCtrl(addr uint32, v uint16) {
	old := b.mm(addr)
	stored := v & 0x7fff &^ 0x0200
	stored |= old & 0x8000
	if v&0x8000 != 0 {
		stored &^= 0x8000
	}
	b.setMM(addr, stored)
}

func (b *Bus) writeAudioFIFO(addr uint32, v uint16, level *uint8, fifo *[]uint16, ctrlAddr uint32) {
	if v&0x0100 != 0 {
		*level = 0
		*fifo = (*fifo)[:0]
		b.orMM(ctrlAddr, 0x8000)
	}
	var underrun uint16
	if v&0x0100 == 0 {
		underrun = b.mm(addr) & 0x4000
	}
	b.setMM(addr, underrun|v&0x00f0)
}

func (b *Bus) writeAudioData(addr uint32, v uint16, level *uint8, fifo *[]uint16, ctrlAddr uint32) {
	b.setMM(addr, v)
	if *level < 16 {
		*fifo = append(*fifo, v)
		*level++
	}
	if *level != 0 {
		b.clrMM(ctrlAddr, 0x8000)
	}
}

func (b *Bus) writeSPUControl(addr uint32, v uint16) {
	off := addr & 0x1f
	if off == 0x04 || off == 0x05 {
		b.updatePeriodicEvents(true)
	}
	reg := &b.MMIO[addr-mmioBase]
	bank := uint32(0)
	if addr >= 0x7ba0 {
		bank = 1
	}
	switch off {
	case 0x00:
		rising := v &^ *reg
		*reg = v
		for bit := uint32(0); bit < 16; bit++ {
			if rising&(1<<bit) != 0 {
				b.SPUStartSeq[bank*16+bit]++
			}
		}
	case 0x0b:
		en, st := uint32(0x7b80), uint32(0x7b8f)
		if bank == 1 {
			en, st = 0x7ba0, 0x7baf
		}
		*reg &^= v
		b.clrMM(en, v)
		b.clrMM(st, v)
	case 0x03, 0x17:
		*reg &^= v
	case 0x0f:
	case 0x04:
		*reg = v & 0x07ff
		b.lastSPUBeatCycles = b.Cycles
		b.spuBeatPhase = 0
		b.spuBeatElapsedTicks = 0
	case 0x05:
		status := *reg & 0x4000
		*reg = v&^0x4000 | status&^v
		b.lastSPUBeatCycles = b.Cycles
		b.spuBeatPhase = 0
		b.spuBeatElapsedTicks = 0
	default:
		*reg = v
	}
}

func (b *Bus) usbDMAUpdateAck(packets uint32) {
	b.setMM(0x7a52, uint16(packets))
	b.setMM(0x7a53, uint16((packets>>16)&7))
}

func (b *Bus) writeMMIO(addr uint32, v uint16) {
	b.irq.ok, b.irq.csOK, b.irq.codeOK = false, false, false
	// Any peripheral write can change a deadline; recompute it afterwards.
	defer func() { b.nextPeriodicEventCycles = 0 }()

	switch {
	case addr >= 0x7100 && addr <= 0x71ff:
		if b.mm(0x707e)&1 != 0 {
			b.TX3[addr-0x7100] = v
		} else {
			b.RowScroll[addr-0x7100] = v
		}
		return
	case addr >= 0x7200 && addr <= 0x72ff:
		if b.mm(0x707e)&1 != 0 {
			b.TX3[0x100+addr-0x7200] = v
		} else {
			b.RowZoom[addr-0x7200] = v
		}
		return
	case addr >= 0x7300 && addr <= 0x73ff:
		bank := uint32(b.mm(0x703a)&0x000c) << 6
		b.Palette[(addr-0x7300)|bank] = v
		return
	case addr >= 0x7400 && addr <= 0x77ff:
		var bank uint32
		if b.mm(0x707e)&1 != 0 {
			bank = 0x400
		}
		b.Sprites[(addr-0x7400)|bank] = v
		return
	}

	switch addr {
	case 0x7a31:
		if v&0x0800 != 0 {
			b.usbEP0, b.usbBulkIn, b.usbIntIn = b.usbEP0[:0], b.usbBulkIn[:0], b.usbIntIn[:0]
			b.setMM(0x7a37, 0)
		}
		b.setMM(addr, b.mm(addr)&0x01ff|v&0x0600)
		if v&0x0600 != 0 {
			b.usbDMAProgrammed = (uint32(b.mm(0x7a51)&0x00ff)<<16 | uint32(b.mm(0x7a50))) * 2
			b.usbDMATransferred = 0
			b.usbDMAUpdateAck((b.usbDMAProgrammed + 63) / 64)
		}
		return
	case 0x7a52:
		b.setMM(0x7a50, 0)
		b.setMM(0x7a51, 0)
		b.usbDMAProgrammed, b.usbDMATransferred = 0, 0
		b.usbDMAUpdateAck(0)
		return
	case 0x7a59:
		if v&1 != 0 {
			b.clrMM(addr, 1)
		}
		if v&2 != 0 {
			b.orMM(addr, 2)
		}
		if v&4 != 0 {
			b.clrMM(addr, 2)
		}
		return
	case 0x7a33:
		if len(b.usbEP0) < 8 {
			b.usbEP0 = append(b.usbEP0, uint8(v))
		}
		if len(b.usbEP0) == 8 && b.mm(0x7a3d)&2 != 0 {
			b.orMM(0x7a37, 0x0010)
		}
		return
	case 0x7a34:
		if len(b.usbBulkIn) < 64 {
			b.usbBulkIn = append(b.usbBulkIn, uint8(v))
		}
		if len(b.usbBulkIn) == 64 && b.mm(0x7a3d)&4 != 0 {
			b.orMM(0x7a37, 0x0100)
		}
		return
	case 0x7a36:
		if len(b.usbIntIn) < 8 {
			b.usbIntIn = append(b.usbIntIn, uint8(v))
		}
		if len(b.usbIntIn) == 8 && b.mm(0x7a3d)&0x10 != 0 {
			b.orMM(0x7a37, 0x4000)
		}
		return
	case 0x7a37:
		ev := b.mm(addr)
		ev &^= v & 0xb6ad
		ev |= v & 0x4952
		b.setMM(addr, ev)
		return
	case 0x7a3c:
		b.clrMM(addr, v)
		return
	case 0x7a3f:
		if v&1 != 0 {
			b.usbEP0 = b.usbEP0[:0]
		}
		if v&2 != 0 {
			b.usbBulkIn = b.usbBulkIn[:0]
		}
		if v&8 != 0 {
			b.usbIntIn = b.usbIntIn[:0]
		}
		return
	case 0x7a40:
		for bit, clr := range [6]uint16{0x0002, 0x0010, 0x0040, 0x0200, 0x0800, 0x4000} {
			if v&(1<<bit) != 0 {
				b.clrMM(0x7a37, clr)
			}
		}
		return
	case 0x7a41, 0x7a42, 0x7a43, 0x7a44, 0x7a45, 0x7a46, 0x7a47, 0x7a48, 0x7a49, 0x7a4a, 0x7a54:
		return
	case 0x7063:
		if v&1 != 0 {
			b.clrMM(addr, 1)
			b.clrMM(0x705a, 2)
		}
		b.clrMM(addr, v&^1)
		return
	case 0x79e7, 0x7a3a, 0x7abf:
		b.clrMM(addr, v)
		return
	case 0x7963:
		b.setMM(addr, v&^0xb01f)
		return
	case 0x7965:
		b.setMM(addr, v&^0x9000)
		return
	case 0x780a:
		b.setMM(addr, v)
		if v&0x8000 != 0 {
			b.watchdogEnabled = true
			b.watchdogResetCPUOnly = v&0x4000 != 0
			b.watchdogExpireCycles = b.Cycles + b.watchdogPeriodCycles(v)
		} else {
			b.watchdogEnabled = false
			b.watchdogResetCPUOnly = false
			b.watchdogExpireCycles = 0
		}
		return
	case 0x7806:
		b.clrMM(addr, v)
		return
	case 0x780b:
		b.setMM(addr, v)
		if v == 0xa005 {
			b.watchdogExpireCycles = 0
			if b.watchdogEnabled {
				b.watchdogExpireCycles = b.Cycles + b.watchdogPeriodCycles(b.mm(0x780a))
			}
		} else {
			b.SystemResetRequested = true
			b.SystemResetPreserveMem = true
		}
		return
	case 0x707c:
		b.setMM(addr, v&^0x8000)
		if v&1 != 0 {
			b.PPUGoPending = true
			b.PPUGoDueCycles = b.Cycles + ppuJobCycles
		}
		return
	case 0x7961:
		stored := v &^ 0x80c0
		if v&0x8000 == 0 {
			stored |= b.mm(addr) & 0x8000
		}
		if v&0x0040 != 0 {
			b.adcManualPending = true
			b.adcManualChannel = uint8(v & 7)
			b.adcManualDueCycles = b.Cycles + adcConversionCycles(b.mm(0x7960))
		} else {
			stored |= b.mm(addr) & 0x0080
		}
		b.setMM(addr, stored)
		return
	case 0x78a0, 0x78a1, 0x78a3:
		b.clrMM(addr, v)
		if addr == 0x78a0 && v&4 != 0 {
			b.clrMM(0x7abf, 0x000f)
		}
		if addr == 0x78a1 {
			for i, bit := range [4]uint16{0x1000, 0x2000, 0x4000, 0x8000} {
				if v&bit != 0 {
					b.clrMM(timerCtrl[i], 0x8000)
				}
			}
			if v&0x0400 != 0 {
				b.clrMM(0x78b2, 0x8000)
			}
			if v&0x0004 != 0 {
				b.clrMM(0x7935, 0x050f)
			}
		}
		if addr == 0x78a3 && v&4 != 0 {
			b.clrMM(0x7b85, 0x4000)
			b.lastSPUBeatCycles = b.Cycles
			b.spuBeatPhase = 0
			b.spuBeatElapsedTicks = 0
		}
		return
	case 0x78a2, 0x78a4, 0x78a5, 0x78a6, 0x78a7, 0x78a8:
		b.setMM(addr, v)
		return
	case 0x78b0, 0x78b1, 0x78b2:
		b.updatePeriodicEvents(true)
		old := b.mm(addr)
		if v&0x8000 != 0 {
			b.clrMM(0x78a1, [3]uint16{0x0100, 0x0200, 0x0400}[addr-0x78b0])
		}
		stored := v&0x7fff | old&0x8000
		if v&0x8000 != 0 {
			stored &^= 0x8000
		}
		b.setMM(addr, stored)
		if (old^stored)&0x3fff != 0 {
			b.timebasePhase[addr-0x78b0] = 0
		}
		return
	case 0x78b8:
		if v == 0x5555 {
			b.lastTimebaseCycles = b.Cycles
			b.timebasePhase = [3]uint64{}
		}
		b.setMM(addr, v)
		return
	case 0x7935:
		b.clrMM(addr, v)
		if b.mm(addr)&0x050f == 0 {
			b.clrMM(0x78a1, 0x0004)
		}
		return
	case 0x7934, 0x7936:
		if addr == 0x7934 {
			b.updatePeriodicEvents(true)
			b.schedulerPhase = 0
		}
		b.setMM(addr, v)
		return
	case 0x7920, 0x7921, 0x7922, 0x7924, 0x7925, 0x7926:
		b.updatePeriodicEvents(true)
		switch addr {
		case 0x7920, 0x7924, 0x7921, 0x7925:
			v %= 60
		default:
			v %= 24
		}
		b.setMM(addr, v)
		if addr <= 0x7922 {
			b.rtcPhase = 0
		}
		return
	case 0x78c0, 0x78c8, 0x78d0, 0x78d8, 0x78e0, 0x78e8:
		b.updatePeriodicEvents(true)
		old := b.mm(addr)
		if v&0x8000 != 0 && addr <= 0x78d8 {
			b.clrMM(0x78a1, 0x1000<<((addr-0x78c0)/8))
		}
		stored := v&0x7fff | old&0x8000
		if v&0x8000 != 0 {
			stored &^= 0x8000
		}
		b.setMM(addr, stored)
		if addr <= 0x78d8 {
			idx := (addr - 0x78c0) / 8
			if (old^stored)&0x3fff != 0 {
				b.timerPhase[idx] = 0
			}
			if old&0x2000 == 0 && stored&0x2000 != 0 {
				b.setMM(addr+4, b.mm(addr+2))
			}
			b.refreshTimerAnyEnabled()
		}
		return
	case 0x78f0, 0x78f8:
		if addr == 0x78f8 && (b.mm(addr)^v)&0x1c00 != 0 {
			b.AudioSharedFIFONextB = false
		}
		b.writeAudioCtrl(addr, v)
		return
	case 0x78f1:
		b.setMM(addr, v)
		chb := b.mm(0x78f8)
		if chb&0x1800 == 0x1800 {
			switch {
			case chb&0x0400 != 0:
				b.writeAudioData(0x78f1, v, &b.AudioFIFOLevelA, &b.AudioFIFOA, 0x78f0)
				b.writeAudioData(0x78f9, v, &b.AudioFIFOLevelB, &b.AudioFIFOB, 0x78f8)
			case b.AudioSharedFIFONextB:
				b.writeAudioData(0x78f9, v, &b.AudioFIFOLevelB, &b.AudioFIFOB, 0x78f8)
				b.AudioSharedFIFONextB = false
			default:
				b.writeAudioData(0x78f1, v, &b.AudioFIFOLevelA, &b.AudioFIFOA, 0x78f0)
				b.AudioSharedFIFONextB = true
			}
		} else {
			b.AudioSharedFIFONextB = false
			b.writeAudioData(addr, v, &b.AudioFIFOLevelA, &b.AudioFIFOA, 0x78f0)
		}
		return
	case 0x78f9:
		b.writeAudioData(addr, v, &b.AudioFIFOLevelB, &b.AudioFIFOB, 0x78f8)
		return
	case 0x78f2:
		if v&0x0100 != 0 {
			b.AudioSharedFIFONextB = false
		}
		b.writeAudioFIFO(addr, v, &b.AudioFIFOLevelA, &b.AudioFIFOA, 0x78f0)
		return
	case 0x78fa:
		b.writeAudioFIFO(addr, v, &b.AudioFIFOLevelB, &b.AudioFIFOB, 0x78f8)
		return
	case 0x78fb, 0x78fc, 0x78fd, 0x78fe, 0x78ff:
		b.setMM(addr, v)
		return
	case 0x7807, 0x7817:
		b.updatePeriodicEvents(true)
		b.setMM(addr, v)
		b.ClockChangeGeneration++
		return
	case 0x7038:
		return
	}
	if addr >= 0x7b80 && addr <= 0x7bbf {
		b.writeSPUControl(addr, v)
		return
	}
	if (addr == 0x7a80 || addr == 0x7a88 || addr == 0x7a90 || addr == 0x7a98) && v&0x0200 != 0 {
		b.setMM(addr, 0)
		return
	}

	b.setMM(addr, v)
	if addr >= 0x7820 && addr <= 0x7823 {
		b.cartDirty = true
	}
	if addr == 0x7050 || addr == 0x7051 || addr == 0x7054 || addr == 0x7055 {
		b.nextVideoEdgeCycles = 0
	}
	switch addr {
	case 0x7860, 0x7868, 0x7870, 0x7878, 0x7880:
		b.setMM(addr+1, v) // the buffer register mirrors the data latch
	}
	if addr >= 0x7878 && addr <= 0x787b {
		b.updatePowerLatch(addr)
	}
	if addr >= 0x7880 && addr <= 0x7883 {
		b.updateAccelerometerI2C()
	}
	switch addr {
	case 0x7072:
		b.runVideoDMA()
	case 0x7850:
		b.NAND.Ctrl = v
		b.NAND.recalc()
	case 0x7851:
		b.NAND.Command = v
		b.NAND.Cursor = 0
		b.NAND.recalc()
		switch v {
		case 0xd0:
			b.NAND.eraseSelectedBlock()
		case 0x10, 0x80:
			b.NAND.Status = 0x40
		}
	case 0x7852:
		b.NAND.AddrLow = v
		b.NAND.Cursor = 0
		b.NAND.recalc()
	case 0x7853:
		b.NAND.AddrHigh = v
		b.NAND.Cursor = 0
		b.NAND.recalc()
	case 0x7854:
		b.NAND.writeData(v)
	case 0x7855:
		b.NAND.DMAIntCtrl = v
		b.NAND.recalc()
	case 0x7856:
		b.NAND.Type = v
		b.NAND.recalc()
	case 0x7803, 0x7804, 0x7805, 0x7808, 0x780c, 0x780d, 0x7810:
		b.clrMM(addr, 0xffc0) // only the low six bits are kept
	case 0x7942:
		b.SPI.writeTX(v)
		if b.spiRx < 8 {
			b.spiRx++
		}
	case 0x7869:
		b.SPI.setChipSelect(v&0x0010 == 0)
	case 0x7a80, 0x7a88, 0x7a90, 0x7a98,
		0x7a81, 0x7a82, 0x7a83, 0x7a84, 0x7a85, 0x7a86, 0x7a87,
		0x7a89, 0x7a8a, 0x7a8b, 0x7a8c, 0x7a8d, 0x7a8e, 0x7a8f,
		0x7a91, 0x7a92, 0x7a93, 0x7a94, 0x7a95, 0x7a96, 0x7a97,
		0x7a99, 0x7a9a, 0x7a9b, 0x7a9c, 0x7a9d, 0x7a9e, 0x7a9f:
		b.maybeRunDMA(addr)
	case 0x7a30:
		if v != 0 && b.usbDeviceEnabledCycle == none64 {
			b.usbDeviceEnabledCycle = b.Cycles
			b.usbSuspendLatched = false
		} else if v == 0 {
			b.usbDeviceEnabledCycle = none64
			b.usbSuspendLatched = false
			b.usbEP0, b.usbBulkIn, b.usbIntIn = b.usbEP0[:0], b.usbBulkIn[:0], b.usbIntIn[:0]
			b.setMM(0x7a3a, 0)
		}
	case 0x780e:
		if v == 0xa00a {
			b.SleepRequested = true
		}
	}
}

func (b *Bus) runVideoDMA() {
	src := uint32(b.mm(0x7070))
	dst := uint32(b.mm(0x7071) & 0x03ff)
	size := uint32(b.mm(0x7072) & 0x03ff)
	for i := uint32(0); i <= size && dst+i < 0x400; i++ {
		b.Write(0x7400+dst+i, b.Read(src+i))
	}
	b.setMM(0x7072, 0)
	if b.mm(0x7062)&0x0004 != 0 {
		b.orMM(0x7063, 0x0004)
	}
}

func (b *Bus) maybeRunDMA(written uint32) {
	ch := (written - 0x7a80) / 8
	if ch >= 4 {
		return
	}
	base := 0x7a80 + ch*8
	ctrl := b.mm(base)
	// addresses are 24 bits (beyond the CPU's 22, into the TV boards'
	// 32 MB of SDRAM); the upper bits of the high words are not address
	// (the JAKKS NAND loaders set 0x3000 there)
	src := uint32(b.mm(base+1)) | uint32(b.mm(base+4)&0xff)<<16
	dst := uint32(b.mm(base+2)) | uint32(b.mm(base+5)&0xff)<<16
	count := uint32(b.mm(base+3)) | uint32(b.mm(base+6))<<16
	if ctrl&1 == 0 || count == 0 {
		return
	}
	sel := (b.mm(0x7abe) >> (ch * 4)) & 0x0f
	if ctrl&4 != 0 && sel == 0 && (src&0xffff == 0x7a35 || dst&0xffff == 0x7a34) {
		return // USB endpoint DMA waits for host packets
	}
	var srcDelta, dstDelta int32
	switch ctrl & 0x00a0 {
	case 0:
		srcDelta = 1
	case 0x20:
		srcDelta = -1
	}
	switch ctrl & 0x0050 {
	case 0:
		dstDelta = 1
	case 0x10:
		dstDelta = -1
	}
	srcByte := ctrl&0x1000 != 0
	dstByte := ctrl&0x2000 != 0
	isIO := func(a uint32) bool { return a >= mmioBase && a <= mmioEnd }

	curSrc, curDst := src, dst
	srcHigh, dstHigh := false, false
	for i := uint32(0); i < count; i++ {
		sw := b.dmaRead(curSrc)
		val := sw
		if srcByte {
			if isIO(curSrc) {
				val = sw & 0xff
			} else if srcHigh {
				val = sw >> 8 & 0xff
			} else {
				val = sw & 0xff
			}
		} else if dstByte {
			if dstHigh {
				val = sw >> 8 & 0xff
			} else {
				val = sw & 0xff
			}
		}
		wroteHigh := dstHigh
		merge := func() {
			old := b.dmaRead(curDst)
			if dstHigh {
				b.dmaWrite(curDst, old&0x00ff|(val&0xff)<<8)
			} else {
				b.dmaWrite(curDst, old&0xff00|val&0xff)
			}
		}
		switch {
		case dstByte:
			if isIO(curDst) {
				b.dmaWrite(curDst, val&0xff)
			} else {
				merge()
			}
		case srcByte:
			merge()
		default:
			b.dmaWrite(curDst, val)
		}

		switch {
		case !srcByte && dstByte:
			if wroteHigh {
				curSrc = uint32(int32(curSrc) + srcDelta)
			}
		case srcByte && curSrc == 0x7854:
		case srcByte && !isIO(curSrc):
			srcHigh = !srcHigh
			if !srcHigh {
				curSrc = uint32(int32(curSrc) + srcDelta)
			}
		default:
			curSrc = uint32(int32(curSrc) + srcDelta)
		}
		if srcByte != dstByte {
			dstHigh = !dstHigh
			if !dstHigh {
				curDst = uint32(int32(curDst) + dstDelta)
			}
		} else {
			curDst = uint32(int32(curDst) + dstDelta)
		}
	}
	b.orMM(0x7abf, 1<<ch)
	b.setMM(base+1, uint16(curSrc))
	b.setMM(base+4, uint16(curSrc>>16))
	b.setMM(base+2, uint16(curDst))
	b.setMM(base+5, uint16(curDst>>16))
	b.setMM(base+3, 0)
	b.setMM(base+6, 0)
	b.setMM(base, ctrl&^3)

	if !dstByte && count == 320*240 && dst >= csBase {
		b.lastFramebufferBase = dst
		b.lastFramebufferValid = true
	}
	if !dstByte && count >= 0x10 {
		read32 := func(a uint32) uint32 { return uint32(b.dmaRead(a)) | uint32(b.dmaRead(a+1))<<16 }
		if read32(dst) == 0x675f4d62 && read32(dst+2) == 0x61514d62 { // "bM_gbMQa"
			entry := read32(dst+0x0a) & addrMask
			if entry != 0 && entry != b.mbaAppEntry {
				if !b.mbaAppEntryPinned {
					b.observeMBAApplicationEntry(entry)
				} else if b.mbaAppActive {
					b.mbaAppEntryPinned = false
					if b.mbaWatchdogEntry != none32 {
						b.Write(0x780a, 0)
					}
					b.mbaWatchdogEntry = none32
					b.mbaWatchdogHandoffPending = false
					b.observeMBAApplicationEntry(entry)
				}
			}
		}
	}
}
