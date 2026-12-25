package snes

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"unsafe"
)

// Save states: the machine, its cartridge board, its CPU and any extra
// chip (SA-1 and its CPU, Super FX, DSP-1, Cx4), walked field by field in a
// fixed order (fields tagged state:"-", pointers, the ROMs and the sound
// not yet taken are left out). A state is for the build that wrote it
// and the same cartridge.

const stateMagic = "HOPPER-SNES-1"

// WriteState writes the machine's state.
func (m *Machine) WriteState(w io.Writer) error {
	bw := bufio.NewWriter(w)
	bw.WriteString(stateMagic)
	fn := func(v reflect.Value) error { return put(bw, v) }
	for _, v := range m.parts() {
		if err := walk(v, fn); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// parts are the structs a state holds.
func (m *Machine) parts() []reflect.Value {
	p := []reflect.Value{reflect.ValueOf(m).Elem(), reflect.ValueOf(m.CPU).Elem()}
	if m.sa1 != nil {
		p = append(p, reflect.ValueOf(m.sa1).Elem(), reflect.ValueOf(m.sa1.cpu).Elem())
	}
	if m.gsu != nil {
		p = append(p, reflect.ValueOf(m.gsu).Elem())
	}
	if m.cx4 != nil {
		p = append(p, reflect.ValueOf(m.cx4).Elem())
	}
	if m.dsp != nil {
		p = append(p, reflect.ValueOf(m.dsp).Elem())
	}
	return p
}

// ReadState reads a state WriteState wrote into the machine; on an error
// the machine is left as it was.
func (m *Machine) ReadState(r io.Reader) error {
	br := bufio.NewReader(r)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != stateMagic {
		return errors.New("not a Super Nintendo save state")
	}
	cp, cpu := *m, *m.CPU
	cp.CPU = &cpu
	cp.APU.samples = nil
	// the chips are read into copies too, and kept only if all goes well
	if m.sa1 != nil {
		s, c := *m.sa1, *m.sa1.cpu
		s.cpu = &c
		cp.sa1 = &s
	}
	if m.gsu != nil {
		g := *m.gsu
		cp.gsu = &g
	}
	if m.cx4 != nil {
		x := *m.cx4
		cp.cx4 = &x
	}
	if m.dsp != nil {
		d := *m.dsp
		d.in = append([]int16(nil), d.in...)
		d.out = append([]uint16(nil), d.out...)
		cp.dsp = &d
	}
	fn := func(v reflect.Value) error { return get(br, v) }
	for _, v := range cp.parts() {
		if err := walk(v, fn); err != nil {
			return err
		}
	}
	*m.CPU = cpu
	cp.CPU = m.CPU
	if m.sa1 != nil {
		*m.sa1.cpu = *cp.sa1.cpu
		cp.sa1.cpu = m.sa1.cpu
		*m.sa1 = *cp.sa1
		cp.sa1 = m.sa1
	}
	if m.gsu != nil {
		*m.gsu = *cp.gsu
		cp.gsu = m.gsu
	}
	if m.cx4 != nil {
		*m.cx4 = *cp.cx4
		cp.cx4 = m.cx4
	}
	if m.dsp != nil {
		*m.dsp = *cp.dsp
		cp.dsp = m.dsp
	}
	*m = cp
	m.CPU.SetBus(m)
	return nil
}

func walk(v reflect.Value, fn func(reflect.Value) error) error {
	switch v.Kind() {
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			sf := t.Field(i)
			if sf.Tag.Get("state") == "-" {
				continue
			}
			f := v.Field(i)
			if !f.CanSet() {
				f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
			}
			switch f.Kind() {
			case reflect.Ptr, reflect.Func, reflect.Map, reflect.Interface:
				continue
			}
			if sf.Name == "samples" {
				continue
			}
			if sf.Name == "Frame" {
				continue // the picture: redrawn by the next frame
			}
			if err := walk(f, fn); err != nil {
				return err
			}
		}
		return nil
	case reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return fn(v)
		}
		for i := 0; i < v.Len(); i++ {
			if err := walk(v.Index(i), fn); err != nil {
				return err
			}
		}
		return nil
	}
	return fn(v)
}

func put(w *bufio.Writer, v reflect.Value) error {
	var b [8]byte
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			return w.WriteByte(1)
		}
		return w.WriteByte(0)
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		binary.LittleEndian.PutUint64(b[:], v.Uint())
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		binary.LittleEndian.PutUint64(b[:], uint64(v.Int()))
	case reflect.Float32, reflect.Float64:
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(v.Float()))
	case reflect.Array:
		buf := make([]byte, v.Len())
		reflect.Copy(reflect.ValueOf(buf), v)
		_, err := w.Write(buf)
		return err
	case reflect.Slice:
		binary.LittleEndian.PutUint64(b[:], uint64(v.Len()))
		w.Write(b[:])
		switch v.Type().Elem().Kind() {
		case reflect.Uint8:
			_, err := w.Write(v.Bytes())
			return err
		case reflect.Int16, reflect.Uint16:
			for i := 0; i < v.Len(); i++ {
				e := v.Index(i)
				var x uint64
				if e.Kind() == reflect.Int16 {
					x = uint64(e.Int())
				} else {
					x = e.Uint()
				}
				w.WriteByte(byte(x))
				w.WriteByte(byte(x >> 8))
			}
			return nil
		}
		return errors.New("save state: cannot write a slice of " + v.Type().Elem().String())
	default:
		return errors.New("save state: cannot write " + v.Kind().String())
	}
	_, err := w.Write(b[:])
	return err
}

func get(r *bufio.Reader, v reflect.Value) error {
	var b [8]byte
	switch v.Kind() {
	case reflect.Bool:
		c, err := r.ReadByte()
		v.SetBool(c != 0)
		return err
	case reflect.Array:
		buf := make([]byte, v.Len())
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		reflect.Copy(v, reflect.ValueOf(buf))
		return nil
	}
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return err
	}
	u := binary.LittleEndian.Uint64(b[:])
	switch v.Kind() {
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		v.SetUint(u)
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		v.SetInt(int64(u))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(math.Float64frombits(u))
	case reflect.Slice:
		if u > 1<<21 {
			return errors.New("save state: damaged")
		}
		switch v.Type().Elem().Kind() {
		case reflect.Uint8:
			buf := make([]byte, u)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			v.SetBytes(buf)
		case reflect.Int16, reflect.Uint16:
			buf := make([]byte, 2*u)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			sl := reflect.MakeSlice(v.Type(), int(u), int(u))
			for i := 0; i < int(u); i++ {
				x := uint16(buf[2*i]) | uint16(buf[2*i+1])<<8
				if sl.Index(i).Kind() == reflect.Int16 {
					sl.Index(i).SetInt(int64(int16(x)))
				} else {
					sl.Index(i).SetUint(uint64(x))
				}
			}
			v.Set(sl)
		default:
			return errors.New("save state: cannot read a slice of " + v.Type().Elem().String())
		}
	default:
		return errors.New("save state: cannot read " + v.Kind().String())
	}
	return nil
}
