package ios

// Odds and ends: 64-bit integer ↔ floating point helpers from the
// compiler runtime, Core Motion with the device lying still, and a few
// Foundation formatter details.

import "math"

func init() { extraRegistrations = append(extraRegistrations, registerMisc2) }

func registerMisc2(m *Machine) {
	o := m.objc
	auto := o.autorelease
	reg := m.Register
	i64 := func(m *Machine) int64 { return int64(uint64(m.Arg(0)) | uint64(m.Arg(1))<<32) }
	u64 := func(m *Machine) uint64 { return uint64(m.Arg(0)) | uint64(m.Arg(1))<<32 }
	// atomics: only one thread runs at a time, so plain memory will do
	add32 := func(m *Machine) {
		p := m.Arg(1)
		v := m.r32(p) + m.Arg(0)
		m.w32(p, v)
		m.Ret(v)
	}
	reg("_OSAtomicAdd32", add32)
	reg("_OSAtomicAdd32Barrier", add32)
	inc := func(d uint32) HostFunc {
		return func(m *Machine) { v := m.r32(m.Arg(0)) + d; m.w32(m.Arg(0), v); m.Ret(v) }
	}
	reg("_OSAtomicIncrement32", inc(1))
	reg("_OSAtomicIncrement32Barrier", inc(1))
	reg("_OSAtomicDecrement32", inc(0xffffffff))
	reg("_OSAtomicDecrement32Barrier", inc(0xffffffff))
	cas := func(m *Machine) {
		if m.r32(m.Arg(2)) == m.Arg(0) {
			m.w32(m.Arg(2), m.Arg(1))
			m.Ret(1)
			return
		}
		m.Ret(0)
	}
	for _, n := range []string{"_OSAtomicCompareAndSwap32", "_OSAtomicCompareAndSwap32Barrier", "_OSAtomicCompareAndSwapInt",
		"_OSAtomicCompareAndSwapIntBarrier", "_OSAtomicCompareAndSwapPtr", "_OSAtomicCompareAndSwapPtrBarrier",
		"_OSAtomicCompareAndSwapLong", "_OSAtomicCompareAndSwapLongBarrier"} {
		reg(n, cas)
	}
	reg("_OSMemoryBarrier", func(m *Machine) {})
	reg("_pthread_condattr_init", func(m *Machine) { m.Ret(0) })
	reg("_pthread_condattr_destroy", func(m *Machine) { m.Ret(0) })
	reg("_pthread_getschedparam", func(m *Machine) {
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), 1) // SCHED_OTHER
		}
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 31)
		}
		m.Ret(0)
	})
	if m.Android == nil { // Darwin's (Android's are in android_libc.go)
		reg("_pthread_setschedparam", func(m *Machine) { m.Ret(0) })
		reg("_sched_get_priority_min", func(m *Machine) { m.Ret(15) })
		reg("_sched_get_priority_max", func(m *Machine) { m.Ret(47) })
	}
	reg("___floatdisf", func(m *Machine) { m.RetF(float32(i64(m))) })
	reg("___floatdidf", func(m *Machine) { m.RetD(float64(i64(m))) })
	reg("___floatundisf", func(m *Machine) { m.RetF(float32(u64(m))) })
	reg("___floatundidf", func(m *Machine) { m.RetD(float64(u64(m))) })
	reg("___fixsfdi", func(m *Machine) { m.Ret64(uint64(int64(m.ArgF(0)))) })
	reg("___fixdfdi", func(m *Machine) { m.Ret64(uint64(int64(m.ArgD(0)))) })
	reg("___fixunssfdi", func(m *Machine) {
		f := m.ArgF(0)
		if f < 0 {
			f = 0
		}
		m.Ret64(uint64(f))
	})
	reg("___fixunsdfdi", func(m *Machine) { m.Ret64(uint64(math.Max(0, m.ArgD(0)))) })

	// Core Motion: available, and the device lies flat and still
	mm := o.defineHost("CMMotionManager", "NSObject", 4)
	accel := o.defineHost("CMAccelerometerData", "NSObject", 4)
	gyro := o.defineHost("CMGyroData", "NSObject", 4)
	att := o.defineHost("CMAttitude", "NSObject", 4)
	dm := o.defineHost("CMDeviceMotion", "NSObject", 4)
	for _, s := range []string{"setAccelerometerUpdateInterval:", "setGyroUpdateInterval:", "setDeviceMotionUpdateInterval:",
		"setMagnetometerUpdateInterval:", "startAccelerometerUpdates", "stopAccelerometerUpdates", "startGyroUpdates",
		"stopGyroUpdates", "startDeviceMotionUpdates", "stopDeviceMotionUpdates", "startMagnetometerUpdates",
		"stopMagnetometerUpdates", "startAccelerometerUpdatesToQueue:withHandler:", "startGyroUpdatesToQueue:withHandler:",
		"startDeviceMotionUpdatesToQueue:withHandler:", "startDeviceMotionUpdatesUsingReferenceFrame:"} {
		mm.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	for _, s := range []string{"isAccelerometerAvailable", "isGyroAvailable", "isDeviceMotionAvailable",
		"isAccelerometerActive", "isGyroActive", "isDeviceMotionActive"} {
		mm.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	}
	mm.inst["isMagnetometerAvailable"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	newObj := func(h *hostClass) uint32 { return auto(o.alloc(h.cls)) }
	mm.inst["accelerometerData"] = func(m *Machine, self, sel uint32) { m.Ret(newObj(accel)) }
	mm.inst["gyroData"] = func(m *Machine, self, sel uint32) { m.Ret(newObj(gyro)) }
	mm.inst["deviceMotion"] = func(m *Machine, self, sel uint32) { m.Ret(newObj(dm)) }
	// CMAcceleration {x, y, z} doubles: 24 bytes, returned through r0's buffer
	accel.inst["acceleration"] = func(m *Machine, self, sel uint32) {
		if b := m.stretBuf; b != 0 {
			for i, v := range []float64{0, 0, -1} {
				m.w64(b+uint32(8*i), math.Float64bits(v))
			}
		}
	}
	gyro.inst["rotationRate"] = func(m *Machine, self, sel uint32) {
		if b := m.stretBuf; b != 0 {
			for i := 0; i < 3; i++ {
				m.w64(b+uint32(8*i), 0)
			}
		}
	}
	dm.inst["gravity"] = accel.inst["acceleration"]
	dm.inst["userAcceleration"] = gyro.inst["rotationRate"]
	dm.inst["rotationRate"] = gyro.inst["rotationRate"]
	dm.inst["attitude"] = func(m *Machine, self, sel uint32) { m.Ret(newObj(att)) }
	for _, s := range []string{"roll", "pitch", "yaw"} {
		att.inst[s] = func(m *Machine, self, sel uint32) { m.RetD(0) }
	}
	// CMQuaternion {x, y, z, w} doubles, through r0's buffer: no rotation
	att.inst["quaternion"] = func(m *Machine, self, sel uint32) {
		if b := m.stretBuf; b != 0 {
			for i, v := range []float64{0, 0, 0, 1} {
				m.w64(b+uint32(8*i), math.Float64bits(v))
			}
		}
	}
	// CMRotationMatrix: 3x3 doubles, the identity
	att.inst["rotationMatrix"] = func(m *Machine, self, sel uint32) {
		if b := m.stretBuf; b != 0 {
			for i := 0; i < 9; i++ {
				v := 0.0
				if i%4 == 0 {
					v = 1
				}
				m.w64(b+uint32(8*i), math.Float64bits(v))
			}
		}
	}
	for _, h := range []*hostClass{accel, gyro, dm} {
		h.inst["timestamp"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	}

	// formatters' currency
	nf := o.defineHost("NSNumberFormatter", "NSObject", 4)
	nf.inst["currencyCode"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("USD"))) }
	nf.inst["currencySymbol"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newString("$"))) }
	nf.inst["internationalCurrencySymbol"] = nf.inst["currencyCode"]
	if oq := o.defineHost("NSOperationQueue", "NSObject", 4); oq != nil {
		oq.inst["maxConcurrentOperationCount"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	}
}
