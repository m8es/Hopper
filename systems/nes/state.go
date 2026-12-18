package nes

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"unsafe"
)

// Save states: the machine, its cartridge board and its CPU, walked field
// by field in a fixed order (fields tagged state:"-", pointers, the ROMs
// and the sound not yet taken are left out). A state is for the build
// that wrote it and the same cartridge.

const stateMagic = "HOPPER-NES-1"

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
	return []reflect.Value{reflect.ValueOf(m).Elem(), reflect.ValueOf(m.Board).Elem(), reflect.ValueOf(m.CPU).Elem()}
}

// ReadState reads a state WriteState wrote into the machine; on an error
// the machine is left as it was.
func (m *Machine) ReadState(r io.Reader) error {
	br := bufio.NewReader(r)
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != stateMagic {
		return errors.New("not an NES save state")
	}
	cp, board, cpu := *m, *m.Board, *m.CPU
	cp.Board, cp.CPU = &board, &cpu
	cp.APU.samples = nil
	fn := func(v reflect.Value) error { return get(br, v) }
	for _, v := range cp.parts() {
		if err := walk(v, fn); err != nil {
			return err
		}
	}
	board.PRG = m.Board.PRG
	if !board.CHRRAM {
		board.CHR = m.Board.CHR
	}
	*m.Board = board
	*m.CPU = cpu
	cp.Board, cp.CPU = m.Board, m.CPU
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
			if sf.Name == "CHR" && t == reflect.TypeOf(Board{}) && !v.FieldByName("CHRRAM").Bool() {
				continue // character ROM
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
		if v.Type().Elem().Kind() != reflect.Uint8 {
			return errors.New("save state: cannot write a slice of " + v.Type().Elem().String())
		}
		binary.LittleEndian.PutUint64(b[:], uint64(v.Len()))
		w.Write(b[:])
		_, err := w.Write(v.Bytes())
		return err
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
		if u > 1<<20 {
			return errors.New("save state: damaged")
		}
		buf := make([]byte, u)
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		v.SetBytes(buf)
	default:
		return errors.New("save state: cannot read " + v.Kind().String())
	}
	return nil
}
