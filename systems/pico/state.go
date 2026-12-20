package pico

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"unsafe"
)

// Save states: the whole machine, walked field by field (pointers to
// itself are skipped), in a fixed order, so a state is only for the build
// that wrote it and the same cartridge.

const stateMagic = "HOPPER-PICO-1"

// WriteState writes the machine's state (the cartridge image is not
// written: a state is for the same cartridge).
func (m *Machine) WriteState(w io.Writer) error {
	bw := bufio.NewWriter(w)
	bw.WriteString(stateMagic)
	fn := func(v reflect.Value) error { return put(bw, v) }
	if err := walk(reflect.ValueOf(m).Elem(), fn); err != nil {
		return err
	}
	if err := walk(reflect.ValueOf(m.CPU).Elem(), fn); err != nil {
		return err
	}
	return bw.Flush()
}

// ReadState reads a state WriteState wrote into the machine.
func (m *Machine) ReadState(r io.Reader) error {
	br := bufio.NewReader(r)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != stateMagic {
		return errors.New("not a Sega Pico save state")
	}
	cp := *m // a failed read must not leave a half-restored machine
	cpu := *m.CPU
	fn := func(v reflect.Value) error { return get(br, v) }
	if err := walk(reflect.ValueOf(&cp).Elem(), fn); err != nil {
		return err
	}
	if err := walk(reflect.ValueOf(&cpu).Elem(), fn); err != nil {
		return err
	}
	rom, unk := m.ROM, m.Unknown
	*m = cp
	m.ROM, m.Unknown = rom, unk
	*m.CPU = cpu
	m.CPU.SetBus(m)
	m.CPU.Ack = m.ack
	return nil
}

// walk calls fn on every number, bool, array and slice of the state.
func walk(v reflect.Value, fn func(reflect.Value) error) error {
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
			}
			if f.Kind() == reflect.Ptr || f.Kind() == reflect.Func || f.Kind() == reflect.Map || f.Kind() == reflect.Interface {
				continue
			}
			if v.Type().Field(i).Name == "ROM" {
				continue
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
	case reflect.Array: // bytes
		buf := make([]byte, v.Len())
		reflect.Copy(reflect.ValueOf(buf), v)
		_, err := w.Write(buf)
		return err
	case reflect.Slice:
		binary.LittleEndian.PutUint64(b[:], uint64(v.Len()))
		w.Write(b[:])
		if v.Type().Elem().Kind() == reflect.Uint8 {
			_, err := w.Write(v.Bytes())
			return err
		}
		for i := 0; i < v.Len(); i++ {
			if err := walk(v.Index(i), func(e reflect.Value) error { return put(w, e) }); err != nil {
				return err
			}
		}
		return nil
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
		if u > 64<<20 {
			return errors.New("save state: damaged")
		}
		n := int(u)
		if v.Type().Elem().Kind() == reflect.Uint8 {
			buf := make([]byte, n)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			v.SetBytes(buf)
			return nil
		}
		s := reflect.MakeSlice(v.Type(), n, n)
		for i := 0; i < n; i++ {
			if err := walk(s.Index(i), func(e reflect.Value) error { return get(r, e) }); err != nil {
				return err
			}
		}
		v.Set(s)
	default:
		return errors.New("save state: cannot read " + v.Kind().String())
	}
	return nil
}
