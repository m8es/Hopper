package ios

import "encoding/binary"

// Unity's own audio on Android is FMOD, which plays through a Java class
// of its own (org.fmod.FMODAudioDevice): once started, a Java thread asks
// the native mixer for blocks of 16-bit stereo (fmodProcess into a direct
// ByteBuffer) and writes them to an AudioTrack. Hopper's mixer pulls the
// blocks instead, as emulated time passes.

const fmodDevice = "org/fmod/FMODAudioDevice"

// FMOD's info queries (fmodGetInfo)
const (
	fmodInfoSampleRate   = 0
	fmodInfoBufferLength = 1
	fmodInfoMixerRunning = 3
)

type fmodOut struct {
	rate, block int
	buf         uint32 // the guest block
	bb          uint32 // a direct ByteBuffer over it
	pending     []float32
	pos         float64 // in pending, in source frames
}

func init() {
	jm := javaMethods
	jm[fmodDevice+".start()V"] = func(c *jcall) uint64 {
		m := c.m
		var f *fmodOut
		info := func(k uint32) int {
			r, ok := m.CallNative(fmodDevice+".fmodGetInfo(I)I", 0, k)
			if !ok {
				return -1
			}
			return int(int32(r))
		}
		m.mix().addPull(0xF30D, func(n int, out []float32) {
			if f == nil {
				f = &fmodOut{rate: info(fmodInfoSampleRate), block: info(fmodInfoBufferLength)}
				if f.rate <= 0 {
					f.rate = 24000
				}
				if f.block <= 0 || f.block > 1<<16 {
					f.block = 1024
				}
				f.buf = m.malloc(uint32(f.block * 4))
				f.bb = m.jni.ref(&jobj{cls: "java/nio/DirectByteBuffer", val: [2]uint32{f.buf, uint32(f.block * 4)}})
			}
			step := float64(f.rate) / AudioRate
			need := int(float64(n)*step) + 2
			for len(f.pending)/2-int(f.pos) < need {
				if info(fmodInfoMixerRunning) == 0 {
					return
				}
				if _, ok := m.CallNative(fmodDevice+".fmodProcess(Ljava/nio/ByteBuffer;)I", 0, f.bb); !ok || m.Halt != "" {
					return
				}
				b := m.bytes(f.buf, uint32(f.block*4))
				for i := 0; i+3 < len(b); i += 4 {
					f.pending = append(f.pending,
						float32(int16(binary.LittleEndian.Uint16(b[i:])))/32768,
						float32(int16(binary.LittleEndian.Uint16(b[i+2:])))/32768)
				}
			}
			for i := 0; i < n; i++ {
				p := int(f.pos)
				a := f.pos - float64(p)
				l := f.pending[2*p] + (f.pending[2*p+2]-f.pending[2*p])*float32(a)
				r := f.pending[2*p+1] + (f.pending[2*p+3]-f.pending[2*p+1])*float32(a)
				out[2*i] += l
				out[2*i+1] += r
				f.pos += step
			}
			// drop what has been played
			if used := int(f.pos); used > 0 {
				f.pending = append(f.pending[:0], f.pending[2*used:]...)
				f.pos -= float64(used)
			}
		})
		return 0
	}
	jm[fmodDevice+".stop()V"] = func(c *jcall) uint64 {
		c.m.mix().removePull(0xF30D)
		return 0
	}
	jm[fmodDevice+".close()V"] = jm[fmodDevice+".stop()V"]
}
