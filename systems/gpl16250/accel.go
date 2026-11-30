package gpl16250

// Accelerometer is the MobiGo's BMA222E motion sensor on a bit-banged I2C bus.
type Accelerometer struct {
	Phase                                        uint8
	PrevSCL, PrevSDA, DriveSDALow                bool
	AddressExpected, ExpectingRegister, Selected bool
	ReadTransaction, AckSeen, SendAckReleased    bool
	HostAcked                                    bool
	ReceiveByte, BitCount, RegPointer, TXByte    uint8
	Regs                                         [0x40]uint8
	Left, Right, Up, Down                        bool
	X, Y, Z                                      int16
}

const (
	i2cIdle = iota
	i2cReceive
	i2cReceiveAck
	i2cSend
	i2cSendAck

	accelAddress = 0x18
	oneG         = 0x0400
)

func (a *Accelerometer) init() {
	a.Regs[0x00] = 0xf8
	a.Regs[0x0f] = 0x03
	a.Regs[0x10] = 0x0f
	a.Y = oneG
	a.resetBus()
}

func (a *Accelerometer) resetBus() {
	a.Phase = i2cIdle
	a.PrevSCL, a.PrevSDA = true, true
	a.DriveSDALow = false
	a.AddressExpected = true
	a.ExpectingRegister, a.Selected, a.ReadTransaction = false, false, false
	a.AckSeen, a.SendAckReleased, a.HostAcked = false, false, false
	a.ReceiveByte, a.BitCount = 0, 0
}

// SetDirection tilts the console: 0 left, 1 right, 2 up, 3 down.
func (a *Accelerometer) SetDirection(dir int, pressed bool) {
	switch dir {
	case 0:
		a.Left = pressed
	case 1:
		a.Right = pressed
	case 2:
		a.Up = pressed
	case 3:
		a.Down = pressed
	default:
		return
	}
	g := func(b bool) int16 {
		if b {
			return oneG
		}
		return 0
	}
	a.X = g(a.Right) - g(a.Left)
	a.Z = g(a.Up) - g(a.Down)
	a.Y = 0
	if a.X == 0 && a.Z == 0 {
		a.Y = oneG
	}
}

func (a *Accelerometer) sdaIsLow() bool { return a.DriveSDALow }

func axisByte(v int) uint8 {
	v /= 16
	if v < -128 {
		v = -128
	}
	if v > 127 {
		v = 127
	}
	return uint8(int8(v))
}

func (a *Accelerometer) readRegister(r uint8) uint8 {
	switch r {
	case 0x00:
		return 0xf8
	case 0x02, 0x04, 0x06:
		return 0
	case 0x03:
		return axisByte(-int(a.X))
	case 0x05:
		return axisByte(int(a.Y))
	case 0x07:
		return axisByte(-int(a.Z))
	}
	if int(r) < len(a.Regs) {
		return a.Regs[r]
	}
	return 0
}

func (a *Accelerometer) writeRegister(r, v uint8) {
	if int(r) < len(a.Regs) && r != 0 {
		a.Regs[r] = v
	}
}

func (a *Accelerometer) beginStart() {
	a.Phase = i2cReceive
	a.DriveSDALow = false
	a.AddressExpected = true
	a.Selected, a.ReadTransaction, a.AckSeen = false, false, false
	a.ReceiveByte, a.BitCount = 0, 0
}

func (a *Accelerometer) finishReceivedByte() {
	ack := a.Selected
	if a.AddressExpected {
		a.ReadTransaction = a.ReceiveByte&1 != 0
		a.Selected = a.ReceiveByte>>1 == accelAddress
		ack = a.Selected
		a.AddressExpected = false
		if a.Selected && !a.ReadTransaction {
			a.ExpectingRegister = true
		}
	} else if a.Selected && !a.ReadTransaction {
		if a.ExpectingRegister {
			a.RegPointer = a.ReceiveByte
			a.ExpectingRegister = false
		} else {
			a.writeRegister(a.RegPointer, a.ReceiveByte)
			a.RegPointer++
		}
	}
	a.Phase = i2cReceiveAck
	a.AckSeen = false
	a.DriveSDALow = ack
}

func (a *Accelerometer) prepareTransmit() {
	a.TXByte = a.readRegister(a.RegPointer)
	a.BitCount = 0
	a.Phase = i2cSend
	a.DriveSDALow = a.TXByte&0x80 == 0
}

func (a *Accelerometer) observe(scl, sda bool) {
	start := a.PrevSDA && !sda && scl
	stop := !a.PrevSDA && sda && scl
	if start {
		a.beginStart()
	} else if stop {
		a.Phase = i2cIdle
		a.DriveSDALow = false
		a.Selected = false
	}
	rising := !a.PrevSCL && scl
	falling := a.PrevSCL && !scl
	if !start && !stop && rising {
		switch {
		case a.Phase == i2cReceive:
			a.ReceiveByte = a.ReceiveByte<<1 | uint8(b2u(sda))
			a.BitCount++
			if a.BitCount == 8 {
				a.finishReceivedByte()
			}
		case a.Phase == i2cReceiveAck:
			a.AckSeen = true
		case a.Phase == i2cSend:
			a.BitCount++
			if a.BitCount == 8 {
				a.Phase = i2cSendAck
				a.SendAckReleased = false
			}
		case a.Phase == i2cSendAck && a.SendAckReleased:
			a.HostAcked = !sda
		}
	}
	if !start && !stop && falling {
		switch {
		case a.Phase == i2cReceiveAck && a.AckSeen:
			a.DriveSDALow = false
			a.ReceiveByte, a.BitCount = 0, 0
			switch {
			case !a.Selected:
				a.Phase = i2cIdle
			case a.ReadTransaction:
				a.prepareTransmit()
			default:
				a.Phase = i2cReceive
			}
		case a.Phase == i2cSend:
			a.DriveSDALow = a.TXByte&(0x80>>a.BitCount) == 0
		case a.Phase == i2cSendAck:
			switch {
			case !a.SendAckReleased:
				a.DriveSDALow = false
				a.SendAckReleased = true
				a.HostAcked = false
			case a.HostAcked:
				a.RegPointer++
				a.prepareTransmit()
			default:
				a.Phase = i2cIdle
			}
		}
	}
	a.PrevSCL = scl
	a.PrevSDA = sda
}
