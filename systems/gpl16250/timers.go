package gpl16250

import "math/bits"

// SystemClockHz is the processor clock the firmware has selected.
func (b *Bus) SystemClockHz() uint64 {
	cc := b.mm(0x7807)
	src := uint64(12000000)
	if cc&0x4000 != 0 {
		src = 32768
	} else if cc&0x8000 != 0 {
		src = uint64(b.mm(0x7817)&0x007f) * 3000000
	}
	src >>= cc & 7
	if src < 1 {
		src = 1
	}
	return src
}

// accumulateSourceTicks advances a fractional clock by elapsed system cycles.
func accumulateSourceTicks(phase *uint64, elapsed, sourceHz, clockHz uint64) uint64 {
	if sourceHz == 0 || elapsed == 0 {
		return 0
	}
	hi, lo := bits.Mul64(elapsed, sourceHz)
	lo, c := bits.Add64(lo, *phase, 0)
	hi += c
	q, r := bits.Div64(hi, lo, clockHz)
	*phase = r
	return q
}

func cyclesUntilSourceTicks(ticks, phase, sourceHz, clockHz uint64) uint64 {
	if ticks == 0 || sourceHz == 0 {
		return none64
	}
	hi, lo := bits.Mul64(ticks, clockHz)
	if hi == 0 && lo <= phase {
		return 1
	}
	lo, bw := bits.Sub64(lo, phase, 0)
	hi -= bw
	lo, c := bits.Add64(lo, sourceHz-1, 0)
	hi += c
	q, _ := bits.Div64(hi, lo, sourceHz)
	return q
}

func rescale(phase *uint64, newHz, oldHz uint64) {
	hi, lo := bits.Mul64(*phase, newHz)
	*phase, _ = bits.Div64(hi, lo, oldHz)
}

func (b *Bus) watchdogPeriodCycles(ctrl uint16) uint64 {
	hz := b.SystemClockHz()
	switch ctrl & 7 {
	case 0:
		return hz * 2
	case 1:
		return hz
	case 2:
		return hz / 2
	case 3:
		return hz / 4
	case 4, 6:
		return hz / 8
	case 5, 7:
		return hz * 125 / 2
	}
	return hz
}

// ---- MBA application hand-off ----

// ConfigureMBAApplication arms recognition of an .MBA application entry.
func (b *Bus) ConfigureMBAApplication(entry uint32, armWatchdog bool) {
	b.mbaAppEntryPinned = true
	b.observeMBAApplicationEntry(entry)
	if !armWatchdog {
		b.mbaWatchdogEntry = none32
		b.mbaWatchdogHandoffPending = false
		return
	}
	b.mbaWatchdogEntry = entry & addrMask
	b.mbaWatchdogHandoffPending = true
}

func (b *Bus) observeMBAApplicationEntry(entry uint32) {
	b.mbaAppEntry = entry & addrMask
	b.mbaAppHandoffPending = true
	b.mbaAppActive = false
	b.mbaEntryStackValid = false
}

func (b *Bus) maybeBeginMBAApplication(pc, stack uint32) {
	if !b.mbaAppHandoffPending || pc&addrMask != b.mbaAppEntry {
		return
	}
	b.mbaAppHandoffPending = false
	b.mbaAppActive = true
	b.mbaEntryStackValid = true
	b.mbaEntryStackAddress = stack & addrMask
	b.mbaLaunchCount++
}

func (b *Bus) maybeArmMBAWatchdogHandoff(pc, _ uint32) {
	if !b.mbaWatchdogHandoffPending || pc&addrMask != b.mbaWatchdogEntry {
		return
	}
	b.mbaWatchdogHandoffPending = false
	b.Write(0x780a, 0x8000)
}

func (b *Bus) mbaEntryReturnStack(stack uint32) bool {
	return b.mbaAppActive && b.mbaEntryStackValid && stack&addrMask == b.mbaEntryStackAddress
}

func (b *Bus) noteMBAApplicationReturn(uint32) {
	if !b.mbaAppActive {
		return
	}
	b.mbaAppActive = false
	b.mbaEntryStackValid = false
	b.mbaReturnCount++
	b.mbaAppHandoffPending = b.mbaAppEntry != none32
	b.mbaWatchdogHandoffPending = b.mbaWatchdogEntry != none32 && b.mbaWatchdogEntry == b.mbaAppEntry
}

// ---- timers ----

func (b *Bus) timerSourceAHz(ctrl uint16, clockHz uint64) uint64 {
	switch ctrl & 0xf {
	case 0:
		return clockHz / 2
	case 1:
		return clockHz / 256
	case 2:
		return 32768
	case 3:
		return 8192
	case 4:
		return 4096
	}
	return 0
}

func (b *Bus) timerSourceBHz(ctrl uint16) uint64 {
	switch (ctrl >> 4) & 7 {
	case 0:
		return 2048
	case 1:
		return 1024
	case 2:
		return 256
	case 3:
		tbb := b.mm(0x78b1)
		if tbb&0x2000 == 0 {
			return 0
		}
		return [4]uint64{8, 16, 32, 64}[tbb&3]
	case 4:
		tba := b.mm(0x78b0)
		if tba&0x2000 == 0 {
			return 0
		}
		return [4]uint64{0, 1, 2, 4}[tba&3]
	}
	return 0
}

func (b *Bus) timerEffectiveHz(ctrl uint16, clockHz uint64) uint64 {
	a, s := ctrl&0xf, (ctrl>>4)&7
	if a == 8 || s == 5 {
		return 0
	}
	if a == 5 {
		return b.timerSourceBHz(ctrl)
	}
	return b.timerSourceAHz(ctrl, clockHz)
}

func (b *Bus) refreshTimerAnyEnabled() {
	b.timerAnyEnabled = b.mm(0x78c0)&0x2000 != 0 || b.mm(0x78c8)&0x2000 != 0 ||
		b.mm(0x78d0)&0x2000 != 0 || b.mm(0x78d8)&0x2000 != 0
}

var (
	timerCtrl    = [4]uint32{0x78c0, 0x78c8, 0x78d0, 0x78d8}
	timerPreload = [4]uint32{0x78c2, 0x78ca, 0x78d2, 0x78da}
	timerUpcount = [4]uint32{0x78c4, 0x78cc, 0x78d4, 0x78dc}
	timebaseHz   = [3][4]uint64{{0, 1, 2, 4}, {8, 16, 32, 64}, {128, 256, 512, 1024}}
	schedulerHz  = [8]uint64{16, 32, 64, 128, 256, 512, 1024, 2048}
)

func (b *Bus) scheduleNextPeriodicEvent(clockHz uint64) {
	next := b.nextVideoEdgeCycles
	considerDelta := func(d uint64) {
		if d == none64 {
			return
		}
		if d < 1 {
			d = 1
		}
		due := b.Cycles + d
		if next == 0 || due < next {
			next = due
		}
	}
	considerAbs := func(due uint64) {
		if due == 0 || due <= b.Cycles {
			return
		}
		if next == 0 || due < next {
			next = due
		}
	}
	if b.adcManualPending {
		considerAbs(b.adcManualDueCycles)
	}
	if b.watchdogEnabled {
		considerAbs(b.watchdogExpireCycles)
	}
	if b.usbDeviceEnabledCycle != none64 && !b.usbSuspendLatched {
		considerAbs(b.usbDeviceEnabledCycle + 4096)
	}
	spuCounter := b.mm(0x7b85)
	spuBase := uint64(b.mm(0x7b84) & 0x07ff)
	if spuCounter&0xc000 == 0x8000 && spuBase != 0 {
		count := uint64(spuCounter & 0x3fff)
		if count == 0 {
			count = 1
		}
		req := spuBase * count * 4
		if b.spuBeatElapsedTicks < req {
			considerDelta(cyclesUntilSourceTicks(req-b.spuBeatElapsedTicks, b.spuBeatPhase, 281250, clockHz))
		}
	}
	for i := range timerCtrl {
		ctrl := b.mm(timerCtrl[i])
		if ctrl&0xa000 != 0x2000 {
			continue
		}
		hz := b.timerEffectiveHz(ctrl, clockHz)
		remaining := 0x10000 - uint64(b.mm(timerUpcount[i]))
		considerDelta(cyclesUntilSourceTicks(remaining, b.timerPhase[i], hz, clockHz))
	}
	for i := range b.timebasePhase {
		ctrl := b.mm(0x78b0 + uint32(i))
		if ctrl&0xa000 != 0x2000 {
			continue
		}
		considerDelta(cyclesUntilSourceTicks(1, b.timebasePhase[i], timebaseHz[i][ctrl&3], clockHz))
	}
	rtc := b.mm(0x7934)
	if rtc&0x8000 != 0 {
		considerDelta(cyclesUntilSourceTicks(1, b.rtcPhase, 1, clockHz))
	}
	if rtc&0x0100 != 0 && b.mm(0x7935)&0x0100 == 0 {
		considerDelta(cyclesUntilSourceTicks(1, b.schedulerPhase, schedulerHz[rtc&7], clockHz))
	}
	b.nextPeriodicEventCycles = next
}

func (b *Bus) updatePeriodicEvents(force bool) {
	if !force && b.nextPeriodicEventCycles != 0 && b.Cycles < b.nextPeriodicEventCycles {
		return
	}
	if b.lastPeriodicUpdate == b.Cycles {
		return
	}
	b.lastPeriodicUpdate = b.Cycles
	if b.adcManualPending && b.Cycles >= b.adcManualDueCycles {
		b.adcManualPending = false
		var sample uint16
		switch {
		case b.adcManualChannel == 0:
			sample = b.BatteryADC
		case b.TouchPressed && b.adcManualChannel == 3:
			sample = b.TouchADCX
		case b.TouchPressed && b.adcManualChannel == 2:
			sample = b.TouchADCY
		}
		if v, ok := b.panel1ADC(b.adcManualChannel); ok {
			sample = v
		}
		b.adcManualData = sample << 4
		b.orMM(0x7961, 0x8080)
	}
	clockHz := b.SystemClockHz()
	if b.periodicClockHz == 0 {
		b.periodicClockHz = clockHz
	} else if b.periodicClockHz != clockHz {
		old := b.periodicClockHz
		for i := range b.timerPhase {
			rescale(&b.timerPhase[i], clockHz, old)
		}
		for i := range b.timebasePhase {
			rescale(&b.timebasePhase[i], clockHz, old)
		}
		rescale(&b.schedulerPhase, clockHz, old)
		rescale(&b.spuBeatPhase, clockHz, old)
		b.periodicClockHz = clockHz
	}

	if b.lastSPUBeatCycles == none64 {
		b.lastSPUBeatCycles = b.Cycles
	}
	beatElapsed := b.Cycles - b.lastSPUBeatCycles
	b.lastSPUBeatCycles = b.Cycles
	counter := b.mm(0x7b85)
	base := b.mm(0x7b84) & 0x07ff
	if counter&0x8000 == 0 || counter&0x4000 != 0 || base == 0 {
		b.spuBeatPhase = 0
		b.spuBeatElapsedTicks = 0
	} else {
		b.spuBeatElapsedTicks += accumulateSourceTicks(&b.spuBeatPhase, beatElapsed, 281250, clockHz)
		count := uint64(counter & 0x3fff)
		if count == 0 {
			count = 1
		}
		if b.spuBeatElapsedTicks >= uint64(base)*count*4 {
			b.orMM(0x7b85, 0x4000)
			b.spuBeatPhase = 0
			b.spuBeatElapsedTicks = 0
		}
	}

	if b.timerAnyEnabled {
		if b.lastTimerCycles == none64 {
			b.lastTimerCycles = b.Cycles
		}
		elapsed := b.Cycles - b.lastTimerCycles
		if elapsed != 0 {
			b.lastTimerCycles = b.Cycles
			for i := range timerCtrl {
				ctrl := b.mm(timerCtrl[i])
				if ctrl&0x2000 == 0 {
					continue
				}
				inc := accumulateSourceTicks(&b.timerPhase[i], elapsed, b.timerEffectiveHz(ctrl, clockHz), clockHz)
				if inc == 0 {
					continue
				}
				count := uint64(b.mm(timerUpcount[i])) + inc
				if count >= 0x10000 {
					preload := uint64(b.mm(timerPreload[i]))
					period := 0x10000 - preload
					if period < 1 {
						period = 1
					}
					count = preload + (count-0x10000)%period
					b.orMM(timerCtrl[i], 0x8000)
				}
				b.setMM(timerUpcount[i], uint16(count))
			}
		}
	} else {
		b.lastTimerCycles = b.Cycles
	}

	if b.lastTimebaseCycles == none64 {
		b.lastTimebaseCycles = b.Cycles
	}
	tbElapsed := b.Cycles - b.lastTimebaseCycles
	b.lastTimebaseCycles = b.Cycles
	for i := range b.timebasePhase {
		a := 0x78b0 + uint32(i)
		ctrl := b.mm(a)
		if ctrl&0x2000 == 0 {
			continue
		}
		if accumulateSourceTicks(&b.timebasePhase[i], tbElapsed, timebaseHz[i][ctrl&3], clockHz) != 0 {
			b.orMM(a, 0x8000)
		}
	}

	if b.lastSchedulerCycles == none64 {
		b.lastSchedulerCycles = b.Cycles
	}
	schedElapsed := b.Cycles - b.lastSchedulerCycles
	b.lastSchedulerCycles = b.Cycles
	rtc := b.mm(0x7934)
	if b.lastRTCCycles == none64 {
		b.lastRTCCycles = b.Cycles
	}
	rtcElapsed := b.Cycles - b.lastRTCCycles
	b.lastRTCCycles = b.Cycles
	if rtc&0x8000 != 0 {
		if secs := accumulateSourceTicks(&b.rtcPhase, rtcElapsed, 1, clockHz); secs != 0 {
			total := uint64(b.mm(0x7920)%60) + secs
			minCarry := total / 60
			b.setMM(0x7920, uint16(total%60))
			b.orMM(0x7935, 0x0002)
			if minCarry != 0 {
				total = uint64(b.mm(0x7921)%60) + minCarry
				hourCarry := total / 60
				b.setMM(0x7921, uint16(total%60))
				b.orMM(0x7935, 0x0004)
				if hourCarry != 0 {
					b.setMM(0x7922, uint16((uint64(b.mm(0x7922)%24)+hourCarry)%24))
					b.orMM(0x7935, 0x0008)
				}
			}
			if rtc&0x0400 != 0 && b.mm(0x7920) == b.mm(0x7924) && b.mm(0x7921) == b.mm(0x7925) && b.mm(0x7922) == b.mm(0x7926) {
				b.orMM(0x7935, 0x0400)
			}
		}
	} else {
		b.rtcPhase = 0
	}
	if rtc&0x0100 != 0 {
		if accumulateSourceTicks(&b.schedulerPhase, schedElapsed, schedulerHz[rtc&7], clockHz) != 0 {
			b.orMM(0x7935, 0x0100)
		}
	} else {
		b.schedulerPhase = 0
	}
	b.updateVideoEdges()
	if b.usbDeviceEnabledCycle != none64 && !b.usbSuspendLatched && b.Cycles-b.usbDeviceEnabledCycle >= 4096 {
		b.orMM(0x7a3a, 0x0020)
		b.usbSuspendLatched = true
	}
	if b.watchdogEnabled && b.watchdogExpireCycles != 0 && b.Cycles >= b.watchdogExpireCycles {
		b.watchdogEnabled = false
		b.watchdogExpireCycles = 0
		b.orMM(0x7806, 0x0010)
		b.SystemResetRequested = true
		b.SystemResetPreserveMem = b.watchdogResetCPUOnly
	}
	b.scheduleNextPeriodicEvent(clockHz)
}

// ---- video timing ----

func (b *Bus) tftCyclesPerLine() uint64 {
	if b.TV != 0 {
		return max(1, b.SystemClockHz()/60/262)
	}
	h := uint64(b.mm(0x7055))
	if h == 0 {
		h = 1024
	}
	return h * (uint64(b.mm(0x7050)&0x000e)>>1 + 1)
}

func (b *Bus) tftTotalLines() uint64 {
	if b.TV != 0 {
		return 262
	}
	if f := uint64(b.mm(0x7051)); f != 0 {
		return f + 1
	}
	return 262
}

func (b *Bus) tftScanline() uint32 {
	return uint32((b.Cycles / b.tftCyclesPerLine()) % b.tftTotalLines())
}

func (b *Bus) scheduleNextVideoEdge() {
	cpl, lines := b.tftCyclesPerLine(), b.tftTotalLines()
	frame := cpl * lines
	pos := b.Cycles % frame
	cmp := uint64(b.mm(0x7054)) % lines * cpl
	if b.TV != 0 {
		cmp = 240 * cpl
	}
	toWrap := frame - pos
	var toCmp uint64
	if cmp > pos {
		toCmp = cmp - pos
	} else {
		toCmp = frame - pos + cmp
	}
	if toCmp == 0 {
		toCmp = frame
	}
	if toCmp < toWrap {
		toWrap = toCmp
	}
	b.nextVideoEdgeCycles = b.Cycles + toWrap
}

func (b *Bus) updateVideoEdges() {
	if b.nextVideoEdgeCycles != 0 && b.Cycles < b.nextVideoEdgeCycles {
		return
	}
	cpl, lines := b.tftCyclesPerLine(), b.tftTotalLines()
	frame := cpl * lines
	pos := b.Cycles % frame
	cmpLine := uint64(b.mm(0x7054)) % lines
	if b.TV != 0 {
		cmpLine = 240 // vertical blank
	}
	latest := cmpLine != 0 && pos >= cmpLine*cpl
	b.lastVideoScanline = uint32(pos / cpl)
	switch {
	case b.TV != 0 && latest:
		if b.mm(0x7090)&1 != 0 {
			b.cameraFrame()
		}
		b.orMM(0x7063, 0x0001)
		b.clrMM(0x7063, 0x0800)
		b.orMM(0x705a, 0x0002)
	case b.TV != 0:
		// TV boards: bit 11 comes at the start of the frame, and only
		// while 0x707F bit 7 is set (the newer JAKKS games' double
		// buffering, where they run their sound from it and keep the
		// vertical blank, bit 0, for the picture; their interrupt code
		// counts frames on bit 0 only while bit 7 is clear).
		if b.mm(0x707f)&0x0080 != 0 {
			b.orMM(0x7063, 0x0800)
		}
		b.clrMM(0x7063, 0x0001)
	case latest:
		b.orMM(0x7063, 0x0801)
		b.orMM(0x705a, 0x0002)
	default:
		b.clrMM(0x7063, 0x0801)
	}
	b.scheduleNextVideoEdge()
}

// ---- interrupt status ----

func (b *Bus) intStatus2() uint16 {
	var v uint16
	for i, bit := range [4]uint16{0x1000, 0x2000, 0x4000, 0x8000} {
		if b.mm(timerCtrl[i])&0x8000 != 0 {
			v |= bit
		}
	}
	if b.mm(0x78b0)&0x8000 != 0 {
		v |= 0x0100
	}
	if b.mm(0x78b1)&0x8000 != 0 {
		v |= 0x0200
	}
	if b.mm(0x78b2)&0x8000 != 0 {
		v |= 0x0400
	}
	if b.mm(0x7935)&0x050f != 0 {
		v |= 0x0004
	}
	return v
}

func (b *Bus) intStatus3() uint16 {
	var v uint16
	if b.mm(0x7b83)&b.mm(0x7b82) != 0 || b.mm(0x7ba3)&b.mm(0x7ba2) != 0 {
		v |= 1
	}
	if b.mm(0x7b97) != 0 || b.mm(0x7bb7) != 0 {
		v |= 2
	}
	if b.mm(0x7b85)&0xc000 == 0xc000 { // the beat's status, while its interrupt is on
		v |= 4
	}
	return v
}

func (b *Bus) intStatus1() uint16 {
	v := b.mm(0x78a0)
	if b.dmaIRQPending() {
		v |= 0x0004
	}
	if b.usbIRQ3Asserted() {
		v |= 0x0008
	}
	if b.mm(0x78f0)&0xc000 == 0xc000 {
		v |= 0x0010
	}
	if b.mm(0x78f8)&0xc000 == 0xc000 {
		v |= 0x0020
	}
	if b.mm(0x7961)&0x8000 != 0 {
		v |= 0x4000
	}
	return v
}

func (b *Bus) audioIRQ0Asserted() bool {
	p := b.mm(0x78a4)
	return (b.mm(0x78f0)&0xc000 == 0xc000 && p&0x0010 == 0) || (b.mm(0x78f8)&0xc000 == 0xc000 && p&0x0020 == 0)
}

func (b *Bus) audioFIQAsserted() bool {
	p := b.mm(0x78a4)
	a := b.mm(0x78f0)&0xc000 == 0xc000 && p&0x0010 != 0
	c := b.mm(0x78f8)&0xc000 == 0xc000 && p&0x0020 != 0
	spu := b.intStatus3()&b.mm(0x78a6)&7 != 0
	return a || c || spu || b.timerFIQ()
}

// timerFIQ is a timer interrupt routed to the FIQ by its 0x78a5 bit (the
// Disney Ultimotion game's timer C).
func (b *Bus) timerFIQ() bool {
	p2 := b.mm(0x78a5)
	for i := range timerCtrl {
		if b.mm(timerCtrl[i])&0xc000 == 0xc000 && p2&(0x1000<<i) != 0 {
			return true
		}
	}
	return false
}

func (b *Bus) adcIRQ1Asserted() bool {
	return b.mm(0x7961)&0xc000 == 0xc000 && b.mm(0x78a4)&0x4000 == 0
}

func (b *Bus) dmaIRQPending() bool {
	var en uint16
	for ch := uint32(0); ch < 4; ch++ {
		if b.mm(0x7a80+ch*8)&0x0100 != 0 {
			en |= 1 << ch
		}
	}
	return b.mm(0x7abf)&en&0xf != 0
}

func (b *Bus) dmaIRQ3Asserted() bool { return b.dmaIRQPending() && b.mm(0x78a4)&0x0004 == 0 }

func (b *Bus) videoIRQAsserted() bool {
	return b.mm(0x7062)&b.mm(0x7063) != 0 || b.cameraIRQ()
}

// cameraIRQ is the camera interface's frame interrupt (0x7063 bit 6),
// which follows the interface's own enable (0x7090 bit 0) rather than
// 0x7062 (Toy Story Mania leaves 0x7062 bit 6 clear and swaps its two
// picture buffers in that interrupt).
func (b *Bus) cameraIRQ() bool { return b.mm(0x7063)&0x0040 != 0 && b.mm(0x7090)&1 != 0 }

func (b *Bus) timerIRQ4Asserted() bool {
	if b.intStatus3()&7&^b.mm(0x78a6) != 0 {
		return true
	}
	p2 := b.mm(0x78a5)
	for i := range timerCtrl {
		if b.mm(timerCtrl[i])&0xc000 == 0xc000 && p2&(0x1000<<i) == 0 {
			return true
		}
	}
	return false
}

func (b *Bus) irq6Asserted() bool {
	if b.intStatus2()&0x0400 != 0 && b.mm(0x78b2)&0x6000 == 0x6000 {
		return true
	}
	return b.mm(0x7935)&b.mm(0x7936)&0x050f != 0
}

// Fixed offsets into MMIO for the interrupt check, which runs after every
// instruction.
const (
	oTimerA = 0x78c0 - mmioBase
	oTimerB = 0x78c8 - mmioBase
	oTimerC = 0x78d0 - mmioBase
	oTimerD = 0x78d8 - mmioBase
	oTBA    = 0x78b0 - mmioBase
	oTBB    = 0x78b1 - mmioBase
	oTBC    = 0x78b2 - mmioBase
	oRTCSt  = 0x7935 - mmioBase
	oRTCEn  = 0x7936 - mmioBase
	oPri1   = 0x78a4 - mmioBase
	oPri2   = 0x78a5 - mmioBase
	oPri3   = 0x78a6 - mmioBase
	oChA    = 0x78f0 - mmioBase
	oChB    = 0x78f8 - mmioBase
	oMADC   = 0x7961 - mmioBase
	oDMA0   = 0x7a80 - mmioBase
	oDMAInt = 0x7abf - mmioBase
	oUSBF   = 0x7a3a - mmioBase
	oUSBE   = 0x7a39 - mmioBase
	oUSBF2  = 0x7a3c - mmioBase
	oUSBE2  = 0x7a3b - mmioBase
	oUSBDMA = 0x7a59 - mmioBase
	oVidEn  = 0x7062 - mmioBase
	oVidSt  = 0x7063 - mmioBase
	oSPU1a  = 0x7b82 - mmioBase
	oSPU1b  = 0x7b83 - mmioBase
	oSPU2a  = 0x7ba2 - mmioBase
	oSPU2b  = 0x7ba3 - mmioBase
	oSPUe1  = 0x7b97 - mmioBase
	oSPUe2  = 0x7bb7 - mmioBase
	oBeat   = 0x7b85 - mmioBase
)

// spuStatus is intStatus3 read through fixed offsets.
func spuStatus(r *[0x1000]uint16) uint16 {
	var v uint16
	if r[oSPU1b]&r[oSPU1a] != 0 || r[oSPU2b]&r[oSPU2a] != 0 {
		v |= 1
	}
	if r[oSPUe1] != 0 || r[oSPUe2] != 0 {
		v |= 2
	}
	// The beat counter's interrupt (bit 15 on, bit 14 its status). A game
	// may switch the beat off with its status still set (Cars 2 on the
	// MobiGo does, while loading): the interrupt must stop then, or it
	// fires after every instruction.
	if r[oBeat]&0xc000 == 0xc000 {
		v |= 4
	}
	return v
}

// fastFIQ is audioFIQAsserted.
func (b *Bus) fastFIQ() bool {
	r := &b.MMIO
	p := r[oPri1]
	return (r[oChA]&0xc000 == 0xc000 && p&0x0010 != 0) ||
		(r[oChB]&0xc000 == 0xc000 && p&0x0020 != 0) ||
		spuStatus(r)&r[oPri3]&7 != 0 ||
		r[oPri2]&0xf000 != 0 && b.timerFIQ()
}

// fastIRQLine is the CPU's pendingIRQLine: the highest-priority asserted
// interrupt line, or -1.
func (b *Bus) fastIRQLine() int {
	r := &b.MMIO
	p := r[oPri1]
	if (r[oChA]&0xc000 == 0xc000 && p&0x0010 == 0) || (r[oChB]&0xc000 == 0xc000 && p&0x0020 == 0) {
		return 0
	}
	if r[oMADC]&0xc000 == 0xc000 && p&0x4000 == 0 {
		return 1
	}
	var en uint16
	if r[oDMA0]&0x0100 != 0 {
		en |= 1
	}
	if r[oDMA0+8]&0x0100 != 0 {
		en |= 2
	}
	if r[oDMA0+16]&0x0100 != 0 {
		en |= 4
	}
	if r[oDMA0+24]&0x0100 != 0 {
		en |= 8
	}
	if r[oDMAInt]&en&0xf != 0 && p&0x0004 == 0 {
		return 3
	}
	if (r[oUSBF]&r[oUSBE] != 0 || r[oUSBF2]&r[oUSBE2] != 0 || r[oUSBDMA]&3 == 3) && p&0x0008 == 0 {
		return 3
	}
	if spuStatus(r)&7&^r[oPri3] != 0 {
		return 4
	}
	p2 := r[oPri2]
	if (r[oTimerA]&0xc000 == 0xc000 && p2&0x1000 == 0) || (r[oTimerB]&0xc000 == 0xc000 && p2&0x2000 == 0) ||
		(r[oTimerC]&0xc000 == 0xc000 && p2&0x4000 == 0) || (r[oTimerD]&0xc000 == 0xc000 && p2&0x8000 == 0) {
		return 4
	}
	if r[oVidEn]&r[oVidSt] != 0 || r[oVidSt]&0x0040 != 0 && b.cameraIRQ() {
		return 5
	}
	if r[oTBC]&0x8000 != 0 && r[oTBC]&0x6000 == 0x6000 {
		return 6
	}
	if r[oRTCSt]&r[oRTCEn]&0x050f != 0 {
		return 6
	}
	return -1
}

// SetAimMove holds (or releases) a direction for the blaster: the light
// gun games (Toy Story Mania) watch their blaster's two infrared lights
// with a small camera, and Hopper draws those lights where the pad steers
// the aim (dx, dy in screen directions).
func (b *Bus) SetAimMove(dx, dy int) {
	b.aim[2], b.aim[3] = int32(dx), int32(dy)
}

// SetAim puts the blaster's lights at camera pixel x, y (the mouse).
func (b *Bus) SetAim(x, y int) {
	b.aim = [4]int32{int32(x), int32(y), 0, 0}
}

// CameraOn reports whether the camera interface is running (the light gun
// games).
func (b *Bus) CameraOn() bool { return b.TV != 0 && b.mm(0x7090)&1 != 0 }

// cameraFrame writes one picture from the camera interface (0x7090 bit 0
// on; 0x709F:0x709E the buffer, 0x70A1 words a row, 0x70A2 rows, two 8-bit
// pixels a word, the left one in the low byte) and raises its interrupt
// (0x7063 bit 6). The picture is dark with the blaster's two lights side by
// side; Toy Story Mania's tracker (0x5FA15) wants two, and the camera sees
// the room mirrored, so steering left moves them right in the picture.
func (b *Bus) cameraFrame() {
	base := uint32(b.mm(0x709f))<<16 | uint32(b.mm(0x709e))
	words, rows := int32(b.mm(0x70a1)), int32(b.mm(0x70a2))
	if words <= 0 || words > 0x100 || rows <= 0 || rows > 0x200 {
		return
	}
	w := words * 2
	const sep, r2 = 10, 9 // half the lights' distance; their radius squared
	if b.aim[0] == 0 && b.aim[1] == 0 {
		b.aim[0], b.aim[1] = w/2, rows/2
	}
	b.aim[0] = clampAim(b.aim[0]+b.aim[2], sep+3, w-sep-3)
	b.aim[1] = clampAim(b.aim[1]+b.aim[3], 3, rows-3)
	pix := func(x, y int32) uint16 {
		dy := y - b.aim[1]
		for _, cx := range [2]int32{b.aim[0] - sep, b.aim[0] + sep} {
			if dx := x - cx; dx*dx+dy*dy <= r2 {
				return 0xff
			}
		}
		return 0x10
	}
	for y := int32(0); y < rows; y++ {
		for x := int32(0); x < words; x++ {
			b.dmaWrite(base+uint32(y*words+x), pix(2*x+1, y)<<8|pix(2*x, y))
		}
	}
	b.orMM(0x7063, 0x0040)
}

func clampAim(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
