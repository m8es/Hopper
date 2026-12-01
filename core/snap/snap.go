// Package snap copies the complete state of a tree of Go values to and from
// bytes. It walks structs with reflection, including unexported fields, so a
// device model does not need hand-written save code and cannot forget a
// field. Functions, interfaces and channels are left alone (they are wiring,
// not state), as are fields the caller names.
//
// Decoding writes into an existing tree: wiring stays connected, values are
// replaced. A pointer that was nil when saved becomes nil; one that was set
// is decoded into the existing target, or a new one if there is none.
package snap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"reflect"
	"unsafe"
)

// Codec holds the rules for one kind of tree.
type Codec struct {
	// Skip lists fields to leave out, as "StructType.field".
	Skip map[string]bool
	// Transient lists fields, as "StructType.field", that are left out and
	// also not counted in their struct's size for the signature: caches
	// added at the end of a struct without changing what states it can
	// load. Such a field must be the struct's last, and the struct's size
	// must already be a multiple of the field's alignment.
	Transient map[string]bool
	// SkipTypes lists pointer target type names (as "pkg.Type") that are
	// back-references and must not be followed.
	SkipTypes map[string]bool
}

func (c *Codec) skipField(t reflect.Type, f reflect.StructField) bool {
	if c.Skip[t.Name()+"."+f.Name] || c.Transient[t.Name()+"."+f.Name] {
		return true
	}
	switch f.Type.Kind() {
	case reflect.Func, reflect.Interface, reflect.Chan, reflect.UnsafePointer, reflect.Uintptr:
		return true
	case reflect.Ptr:
		return c.SkipTypes[f.Type.Elem().String()]
	}
	return false
}

// transientBytes is how much of t's size is Transient fields, its own or
// those of structs it holds by value.
func (c *Codec) transientBytes(t reflect.Type) uintptr {
	switch t.Kind() {
	case reflect.Array:
		return uintptr(t.Len()) * c.transientBytes(t.Elem())
	case reflect.Struct:
		var n uintptr
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if c.Transient[t.Name()+"."+f.Name] {
				n += f.Type.Size()
			} else {
				n += c.transientBytes(f.Type)
			}
		}
		return n
	}
	return 0
}

// Signature identifies the layout of v's type tree. States are only valid
// for the exact layout they were saved from.
func (c *Codec) Signature(v interface{}) uint64 {
	h := fnv.New64a()
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		fmt.Fprintf(h, "%s:%d;", t.Kind(), t.Size()-c.transientBytes(t))
		switch t.Kind() {
		case reflect.Ptr, reflect.Slice, reflect.Array:
			if t.Kind() == reflect.Array {
				fmt.Fprintf(h, "[%d]", t.Len())
			}
			walk(t.Elem())
		case reflect.Map:
			walk(t.Key())
			walk(t.Elem())
		case reflect.Struct:
			if seen[t] {
				return
			}
			seen[t] = true
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				if c.skipField(t, f) {
					continue
				}
				fmt.Fprintf(h, "%s ", f.Name)
				walk(f.Type)
			}
		}
	}
	walk(reflect.TypeOf(v))
	return h.Sum64()
}

// Encode appends the state of *ptr to buf.
func (c *Codec) Encode(buf []byte, ptr interface{}) []byte {
	e := &enc{c: c, b: buf}
	e.value(reflect.ValueOf(ptr).Elem())
	return e.b
}

// Decode restores *ptr from data written by Encode and returns what is left.
// If the data is damaged, *ptr is put back as it was before the call, so a
// bad state file leaves a running machine untouched.
func (c *Codec) Decode(data []byte, ptr interface{}) (rest []byte, err error) {
	backup := c.Encode(nil, ptr)
	if rest, err = c.decode(data, ptr); err != nil {
		if _, e := c.decode(backup, ptr); e != nil {
			panic(e) // what Encode just wrote always decodes
		}
	}
	return rest, err
}

func (c *Codec) decode(data []byte, ptr interface{}) (rest []byte, err error) {
	d := &dec{c: c, b: data}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("state data is damaged: %v", r)
		}
	}()
	d.value(reflect.ValueOf(ptr).Elem())
	return d.b, nil
}

// open makes an unexported field readable and writable.
func open(v reflect.Value) reflect.Value {
	if v.CanSet() {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

type enc struct {
	c *Codec
	b []byte
}

func (e *enc) u64(v uint64) { e.b = binary.LittleEndian.AppendUint64(e.b, v) }

func (e *enc) value(v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			e.b = append(e.b, 1)
		} else {
			e.b = append(e.b, 0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.u64(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		e.u64(v.Uint())
	case reflect.Float32, reflect.Float64:
		e.u64(math.Float64bits(v.Float()))
	case reflect.String:
		e.u64(uint64(v.Len()))
		e.b = append(e.b, v.String()...)
	case reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			e.b = append(e.b, unsafe.Slice((*byte)(unsafe.Pointer(v.UnsafeAddr())), v.Len())...)
			return
		}
		if v.Len() > 0 && e.nums(v.Type().Elem().Kind(), unsafe.Pointer(v.UnsafeAddr()), v.Len()) {
			return
		}
		for i := 0; i < v.Len(); i++ {
			e.value(v.Index(i))
		}
	case reflect.Slice:
		if v.IsNil() {
			e.u64(math.MaxUint64)
			return
		}
		e.u64(uint64(v.Len()))
		if v.Type().Elem().Kind() == reflect.Uint8 {
			e.b = append(e.b, v.Bytes()...)
			return
		}
		if v.Len() > 0 && e.nums(v.Type().Elem().Kind(), v.UnsafePointer(), v.Len()) {
			return
		}
		for i := 0; i < v.Len(); i++ {
			e.value(v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() {
			e.u64(math.MaxUint64)
			return
		}
		e.u64(uint64(v.Len()))
		it := v.MapRange()
		for it.Next() {
			k := reflect.New(v.Type().Key()).Elem()
			k.Set(it.Key())
			e.value(k)
			el := reflect.New(v.Type().Elem()).Elem()
			el.Set(it.Value())
			e.value(el)
		}
	case reflect.Ptr:
		if v.IsNil() {
			e.b = append(e.b, 0)
			return
		}
		e.b = append(e.b, 1)
		e.value(v.Elem())
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			if e.c.skipField(t, t.Field(i)) {
				continue
			}
			e.value(open(v.Field(i)))
		}
	}
}

// nums writes n numbers starting at p exactly as value would one by one
// (eight bytes each), without going through reflection for each: machine
// memories are millions of them. It reports false for kinds it leaves to
// value.
func (e *enc) nums(k reflect.Kind, p unsafe.Pointer, n int) bool {
	at := len(e.b)
	grow := func() []byte {
		e.b = append(e.b, make([]byte, 8*n)...)
		return e.b[at:]
	}
	switch k {
	case reflect.Uint16:
		o := grow()
		for i, x := range unsafe.Slice((*uint16)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], uint64(x))
		}
	case reflect.Int16:
		o := grow()
		for i, x := range unsafe.Slice((*int16)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], uint64(int64(x)))
		}
	case reflect.Uint32:
		o := grow()
		for i, x := range unsafe.Slice((*uint32)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], uint64(x))
		}
	case reflect.Int32:
		o := grow()
		for i, x := range unsafe.Slice((*int32)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], uint64(int64(x)))
		}
	case reflect.Uint64:
		o := grow()
		for i, x := range unsafe.Slice((*uint64)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], x)
		}
	case reflect.Int64:
		o := grow()
		for i, x := range unsafe.Slice((*int64)(p), n) {
			binary.LittleEndian.PutUint64(o[8*i:], uint64(x))
		}
	default:
		return false
	}
	return true
}

func (d *dec) nums(k reflect.Kind, p unsafe.Pointer, n int) bool {
	switch k {
	case reflect.Uint16, reflect.Int16, reflect.Uint32, reflect.Int32, reflect.Uint64, reflect.Int64:
	default:
		return false
	}
	in := d.b[:8*n] // panics, as value would, if the data runs out
	switch k {
	case reflect.Uint16:
		for i := range unsafe.Slice((*uint16)(p), n) {
			unsafe.Slice((*uint16)(p), n)[i] = uint16(binary.LittleEndian.Uint64(in[8*i:]))
		}
	case reflect.Int16:
		for i := range unsafe.Slice((*int16)(p), n) {
			unsafe.Slice((*int16)(p), n)[i] = int16(binary.LittleEndian.Uint64(in[8*i:]))
		}
	case reflect.Uint32:
		for i := range unsafe.Slice((*uint32)(p), n) {
			unsafe.Slice((*uint32)(p), n)[i] = uint32(binary.LittleEndian.Uint64(in[8*i:]))
		}
	case reflect.Int32:
		for i := range unsafe.Slice((*int32)(p), n) {
			unsafe.Slice((*int32)(p), n)[i] = int32(binary.LittleEndian.Uint64(in[8*i:]))
		}
	case reflect.Uint64:
		for i := range unsafe.Slice((*uint64)(p), n) {
			unsafe.Slice((*uint64)(p), n)[i] = binary.LittleEndian.Uint64(in[8*i:])
		}
	case reflect.Int64:
		for i := range unsafe.Slice((*int64)(p), n) {
			unsafe.Slice((*int64)(p), n)[i] = int64(binary.LittleEndian.Uint64(in[8*i:]))
		}
	}
	d.b = d.b[8*n:]
	return true
}

type dec struct {
	c *Codec
	b []byte
}

func (d *dec) u64() uint64 {
	v := binary.LittleEndian.Uint64(d.b)
	d.b = d.b[8:]
	return v
}

func (d *dec) n() (int, bool) {
	v := d.u64()
	if v == math.MaxUint64 {
		return 0, true
	}
	if v > uint64(len(d.b))+1<<20 {
		panic(errors.New("length out of range"))
	}
	return int(v), false
}

func (d *dec) value(v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(d.b[0] != 0)
		d.b = d.b[1:]
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(d.u64()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(d.u64())
	case reflect.Float32, reflect.Float64:
		v.SetFloat(math.Float64frombits(d.u64()))
	case reflect.String:
		n, _ := d.n()
		v.SetString(string(d.b[:n]))
		d.b = d.b[n:]
	case reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			copy(unsafe.Slice((*byte)(unsafe.Pointer(v.UnsafeAddr())), v.Len()), d.b[:v.Len()])
			d.b = d.b[v.Len():]
			return
		}
		if v.Len() > 0 && d.nums(v.Type().Elem().Kind(), unsafe.Pointer(v.UnsafeAddr()), v.Len()) {
			return
		}
		for i := 0; i < v.Len(); i++ {
			d.value(v.Index(i))
		}
	case reflect.Slice:
		n, isNil := d.n()
		if isNil {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		s := reflect.MakeSlice(v.Type(), n, n)
		if v.Type().Elem().Kind() == reflect.Uint8 {
			copy(s.Bytes(), d.b[:n])
			d.b = d.b[n:]
		} else if n == 0 || !d.nums(v.Type().Elem().Kind(), s.UnsafePointer(), n) {
			for i := 0; i < n; i++ {
				d.value(s.Index(i))
			}
		}
		v.Set(s)
	case reflect.Map:
		n, isNil := d.n()
		if isNil {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		m := reflect.MakeMapWithSize(v.Type(), n)
		for i := 0; i < n; i++ {
			k := reflect.New(v.Type().Key()).Elem()
			d.value(k)
			el := reflect.New(v.Type().Elem()).Elem()
			d.value(el)
			m.SetMapIndex(k, el)
		}
		v.Set(m)
	case reflect.Ptr:
		set := d.b[0] != 0
		d.b = d.b[1:]
		if !set {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		d.value(v.Elem())
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			if d.c.skipField(t, t.Field(i)) {
				continue
			}
			d.value(open(v.Field(i)))
		}
	}
}
