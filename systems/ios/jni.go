package ios

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
)

// A small Java for Android apps' native code: the JavaVM and JNIEnv
// function tables, objects as Go values behind handles, and Java methods
// as Go functions (javaMethods). A method nobody wrote returns 0 or null,
// and is logged once.

// jobj is a Java object.
type jobj struct {
	cls    string         // its class, as "java/lang/String"
	val    any            // string, []byte, []int32, []float32, []uint32 (object array), *jmethod...
	fields map[string]any // fields that were set
}

// jmethod is a method or field ID.
type jmethod struct {
	cls, name, sig string
	static         bool
}

// jcall is what a Java method gets: its object, its arguments and the VM.
type jcall struct {
	m    *Machine
	this *jobj
	args []uint64 // each argument, 64-bit for J and D
	sig  string
}

func (c *jcall) Obj(i int) *jobj      { return c.m.jni.obj(uint32(c.args[i])) }
func (c *jcall) Str(i int) string     { return c.m.jni.str(uint32(c.args[i])) }
func (c *jcall) Int(i int) int32      { return int32(c.args[i]) }
func (c *jcall) Float(i int) float32  { return math.Float32frombits(uint32(c.args[i])) }
func (c *jcall) Bool(i int) bool      { return c.args[i] != 0 }
func (c *jcall) New(v *jobj) uint64   { return uint64(c.m.jni.ref(v)) }
func (c *jcall) Str2(s string) uint64 { return uint64(c.m.jni.newString(s)) }

// javaMethods are the Java methods (and fields, with sig "field:<type>")
// written in Go, by "class.name(sig)". Others are found by "*.name(sig)".
var javaMethods = map[string]func(c *jcall) uint64{}

// jniState is the Java side of a machine.
type jniState struct {
	objs    []*jobj // handle n is objs[n-1]
	handles map[*jobj]uint32
	ids     []*jmethod
	idIdx   map[string]uint32
	natives map[string]uint32 // "class.name(sig)" -> native function
	vm, env uint32            // JavaVM* and JNIEnv* in guest memory
	logged  map[string]bool
	statics map[string]any // static fields that were set
}

const jniHandleBase = 0x10000 // handles: small numbers that are never valid memory

func (j *jniState) ref(o *jobj) uint32 {
	if o == nil {
		return 0
	}
	if h, ok := j.handles[o]; ok {
		return h
	}
	j.objs = append(j.objs, o)
	h := uint32(jniHandleBase + len(j.objs))
	j.handles[o] = h
	return h
}

func (j *jniState) obj(h uint32) *jobj {
	i := int(h) - jniHandleBase - 1
	if i < 0 || i >= len(j.objs) {
		return nil
	}
	return j.objs[i]
}

func (j *jniState) str(h uint32) string {
	if o := j.obj(h); o != nil {
		if s, ok := o.val.(string); ok {
			return s
		}
	}
	return ""
}

func (j *jniState) newString(s string) uint32 { return j.ref(&jobj{cls: "java/lang/String", val: s}) }

// class is the object standing for a class (one per name).
func (j *jniState) class(name string) uint32 {
	k := "class:" + name
	if h, ok := j.idIdx[k]; ok {
		return h
	}
	h := j.ref(&jobj{cls: "java/lang/Class", val: name})
	j.idIdx[k] = h
	return h
}

func (j *jniState) methodID(cls, name, sig string, static bool) uint32 {
	k := fmt.Sprintf("%s.%s%s/%v", cls, name, sig, static)
	if id, ok := j.idIdx[k]; ok {
		return id
	}
	j.ids = append(j.ids, &jmethod{cls, name, sig, static})
	id := uint32(0x20000 + len(j.ids))
	j.idIdx[k] = id
	return id
}

func (j *jniState) method(id uint32) *jmethod {
	i := int(id) - 0x20000 - 1
	if i < 0 || i >= len(j.ids) {
		return nil
	}
	return j.ids[i]
}

// sigArgs lists a method signature's argument types: one letter each ('L'
// for objects and arrays).
func sigArgs(sig string) (args []byte, ret byte) {
	i := strings.IndexByte(sig, '(')
	if i < 0 {
		return nil, 'V'
	}
	for i++; i < len(sig) && sig[i] != ')'; i++ {
		switch sig[i] {
		case '[':
			for i < len(sig) && sig[i] == '[' {
				i++
			}
			if i < len(sig) && sig[i] == 'L' {
				i = i + strings.IndexByte(sig[i:], ';')
			}
			args = append(args, 'L')
		case 'L':
			i = i + strings.IndexByte(sig[i:], ';')
			args = append(args, 'L')
		default:
			args = append(args, sig[i])
		}
	}
	if j := strings.IndexByte(sig, ')'); j >= 0 && j+1 < len(sig) {
		ret = sig[j+1]
		if ret == '[' {
			ret = 'L'
		}
	}
	return args, ret
}

// invoke runs a Java method written in Go (or the default).
func (j *jniState) invoke(m *Machine, mt *jmethod, this *jobj, args []uint64) uint64 {
	cls := mt.cls
	if this != nil && !mt.static {
		cls = this.cls
	}
	if m.Trace {
		m.Log("android: java call %s.%s%s on %s", mt.cls, mt.name, mt.sig, cls)
	}
	for _, k := range []string{cls + "." + mt.name + mt.sig, mt.cls + "." + mt.name + mt.sig, "*." + mt.name + mt.sig} {
		if f := javaMethods[k]; f != nil {
			return f(&jcall{m: m, this: this, args: args, sig: mt.sig})
		}
	}
	// C#'s AndroidJavaObject asks for objects as java/lang/Object: the
	// same method with its real result type
	if i := strings.IndexByte(mt.sig, ')'); i >= 0 && strings.HasSuffix(mt.sig, "Ljava/lang/Object;") {
		for c := cls; c != ""; c = javaSupers[c] {
			if f := javaByParams(c + "." + mt.name + mt.sig[:i+1]); f != nil {
				return f(&jcall{m: m, this: this, args: args, sig: mt.sig})
			}
		}
		if f := javaByParams(mt.cls + "." + mt.name + mt.sig[:i+1]); f != nil {
			return f(&jcall{m: m, this: this, args: args, sig: mt.sig})
		}
	}
	// C# passes arguments typed as java/lang/Object too: a method of the
	// same name taking as many arguments
	if strings.Contains(mt.sig, "Ljava/lang/Object;") {
		n := len(args)
		for c := cls; c != ""; c = javaSupers[c] {
			if f := javaByArity(c+"."+mt.name+"(", n); f != nil {
				return f(&jcall{m: m, this: this, args: args, sig: mt.sig})
			}
		}
		if f := javaByArity("*."+mt.name+"(", n); f != nil {
			return f(&jcall{m: m, this: this, args: args, sig: mt.sig})
		}
	}
	// the app's own classes (SDKs, plugins): a method that gives an object
	// gives an object of its kind, so that the game carries on
	own := !strings.HasPrefix(mt.cls, "java/") && !strings.HasPrefix(mt.cls, "android/")
	if _, ret := sigArgs(mt.sig); own && ret == 'L' && !strings.HasSuffix(mt.sig, ")Ljava/lang/String;") {
		rc := mt.sig[strings.IndexByte(mt.sig, ')')+1:]
		rc = strings.TrimSuffix(strings.TrimPrefix(rc, "L"), ";")
		if rc == "java/lang/Object" {
			rc = mt.cls
		}
		if k := mt.cls + "." + mt.name + mt.sig; !j.logged[k] {
			j.logged[k] = true
			m.Log("android: java %s (not written: a new %s)", k, rc)
		}
		if mt.static && (mt.name == "instance" || mt.name == "getInstance" || mt.name == "sharedInstance") {
			k := "single:" + rc
			if h, ok := j.idIdx[k]; ok {
				return uint64(h)
			}
			h := j.ref(&jobj{cls: rc})
			j.idIdx[k] = h
			return uint64(h)
		}
		return uint64(j.ref(&jobj{cls: rc}))
	}
	if k := mt.cls + "." + mt.name + mt.sig; !j.logged[k] {
		j.logged[k] = true
		m.Log("android: java %s (not written: returns 0)", k)
	}
	return 0
}

// jniNames is JNINativeInterface in order (233 entries in JNI 1.6).
var jniNames = func() []string {
	n := []string{"reserved0", "reserved1", "reserved2", "reserved3", "GetVersion", "DefineClass", "FindClass",
		"FromReflectedMethod", "FromReflectedField", "ToReflectedMethod", "GetSuperclass", "IsAssignableFrom",
		"ToReflectedField", "Throw", "ThrowNew", "ExceptionOccurred", "ExceptionDescribe", "ExceptionClear",
		"FatalError", "PushLocalFrame", "PopLocalFrame", "NewGlobalRef", "DeleteGlobalRef", "DeleteLocalRef",
		"IsSameObject", "NewLocalRef", "EnsureLocalCapacity", "AllocObject", "NewObject", "NewObjectV",
		"NewObjectA", "GetObjectClass", "IsInstanceOf", "GetMethodID"}
	types := []string{"Object", "Boolean", "Byte", "Char", "Short", "Int", "Long", "Float", "Double", "Void"}
	calls := func(prefix string) {
		for _, t := range types {
			n = append(n, prefix+t+"Method", prefix+t+"MethodV", prefix+t+"MethodA")
		}
	}
	fields := func(static string) {
		for _, t := range types[:9] {
			n = append(n, "Get"+static+t+"Field")
		}
		for _, t := range types[:9] {
			n = append(n, "Set"+static+t+"Field")
		}
	}
	calls("Call")
	calls("CallNonvirtual")
	n = append(n, "GetFieldID")
	fields("")
	n = append(n, "GetStaticMethodID")
	calls("CallStatic")
	n = append(n, "GetStaticFieldID")
	fields("Static")
	n = append(n, "NewString", "GetStringLength", "GetStringChars", "ReleaseStringChars", "NewStringUTF",
		"GetStringUTFLength", "GetStringUTFChars", "ReleaseStringUTFChars", "GetArrayLength", "NewObjectArray",
		"GetObjectArrayElement", "SetObjectArrayElement")
	prim := []string{"Boolean", "Byte", "Char", "Short", "Int", "Long", "Float", "Double"}
	for _, f := range []string{"New%sArray", "Get%sArrayElements", "Release%sArrayElements", "Get%sArrayRegion", "Set%sArrayRegion"} {
		for _, t := range prim {
			n = append(n, fmt.Sprintf(f, t))
		}
	}
	n = append(n, "RegisterNatives", "UnregisterNatives", "MonitorEnter", "MonitorExit", "GetJavaVM",
		"GetStringRegion", "GetStringUTFRegion", "GetPrimitiveArrayCritical", "ReleasePrimitiveArrayCritical",
		"GetStringCritical", "ReleaseStringCritical", "NewWeakGlobalRef", "DeleteWeakGlobalRef", "ExceptionCheck",
		"NewDirectByteBuffer", "GetDirectBufferAddress", "GetDirectBufferCapacity", "GetObjectRefType")
	return n
}()

// primitive array element sizes, by the letter in a type's name
var primSize = map[string]uint32{"Boolean": 1, "Byte": 1, "Char": 2, "Short": 2, "Int": 4, "Long": 8, "Float": 4, "Double": 8}

// newJNI builds the VM and environment tables in guest memory.
func (m *Machine) newJNI() {
	j := &jniState{handles: map[*jobj]uint32{}, idIdx: map[string]uint32{}, natives: map[string]uint32{},
		logged: map[string]bool{}, statics: map[string]any{}}
	m.jni = j
	// JNIEnv: a pointer to the table
	table := m.malloc(uint32(len(jniNames)) * 4)
	for i, name := range jniNames {
		m.w32(table+uint32(i)*4, m.stubFor("jni:"+name))
	}
	j.env = m.malloc(4)
	m.w32(j.env, table)
	// JavaVM: DestroyJavaVM, AttachCurrentThread, DetachCurrentThread,
	// GetEnv, AttachCurrentThreadAsDaemon after three reserved slots
	vmt := m.malloc(8 * 4)
	for i, name := range []string{"", "", "", "DestroyJavaVM", "AttachCurrentThread", "DetachCurrentThread", "GetEnv", "AttachCurrentThreadAsDaemon"} {
		if name != "" {
			m.w32(vmt+uint32(i)*4, m.stubFor("jvm:"+name))
		}
	}
	j.vm = m.malloc(4)
	m.w32(j.vm, vmt)
	reg := m.Register
	ret0 := func(m *Machine) { m.Ret(0) }
	reg("jvm:DestroyJavaVM", ret0)
	attach := func(m *Machine) { m.w32(m.Arg(1), j.env); m.Ret(0) }
	reg("jvm:AttachCurrentThread", attach)
	reg("jvm:AttachCurrentThreadAsDaemon", attach)
	reg("jvm:DetachCurrentThread", ret0)
	reg("jvm:GetEnv", func(m *Machine) { m.w32(m.Arg(1), j.env); m.Ret(0) })
	m.registerJNIEnv()
}

// readArgs reads a Java call's arguments: kind 0 from the registers and
// stack after `from` (C varargs: floats were promoted to double), 1 from a
// va_list, 2 from a jvalue array.
func (m *Machine) readArgs(sig string, kind int, from int) []uint64 {
	types, _ := sigArgs(sig)
	out := make([]uint64, len(types))
	switch kind {
	case 2:
		p := m.Arg(from)
		for i, t := range types {
			v := m.r64(p + uint32(i)*8)
			switch t {
			case 'J', 'D':
			case 'Z', 'B':
				v &= 0xff
			case 'C', 'S':
				v &= 0xffff
			default:
				v &= 0xffffffff
			}
			out[i] = v
		}
		return out
	}
	va := &varargs{m: m, idx: from}
	if kind == 1 {
		va = &varargs{m: m, va: m.Arg(from)}
	}
	for i, t := range types {
		switch t {
		case 'J':
			out[i] = va.dword()
		case 'D':
			out[i] = va.dword()
		case 'F': // promoted to double through "..." and va_list
			out[i] = uint64(math.Float32bits(float32(math.Float64frombits(va.dword()))))
		default:
			out[i] = uint64(va.word())
		}
	}
	return out
}

// retJava hands a Java result back in r0 (and r1).
func (m *Machine) retJava(ret byte, v uint64) {
	switch ret {
	case 'J', 'D':
		m.Ret64(v)
	default:
		m.Ret(uint32(v))
	}
}

func (m *Machine) registerJNIEnv() {
	j := m.jni
	reg := m.Register
	ret0 := func(m *Machine) { m.Ret(0) }
	retArg := func(i int) HostFunc { return func(m *Machine) { m.Ret(m.Arg(i)) } }
	reg("jni:GetVersion", func(m *Machine) { m.Ret(0x10006) })
	reg("jni:FindClass", func(m *Machine) { m.Ret(j.class(m.cstring(m.Arg(1)))) })
	reg("jni:GetSuperclass", func(m *Machine) { m.Ret(j.class("java/lang/Object")) })
	reg("jni:IsAssignableFrom", func(m *Machine) { m.Ret(1) })
	reg("jni:Throw", ret0)
	reg("jni:ThrowNew", func(m *Machine) {
		m.Log("android: java exception thrown by native code: %s", m.cstring(m.Arg(2)))
		m.Ret(0)
	})
	reg("jni:ExceptionOccurred", ret0)
	reg("jni:ExceptionDescribe", ret0)
	reg("jni:ExceptionClear", ret0)
	reg("jni:ExceptionCheck", ret0)
	reg("jni:FatalError", func(m *Machine) { m.stop("Java fatal error: " + m.cstring(m.Arg(1))) })
	reg("jni:PushLocalFrame", ret0)
	reg("jni:PopLocalFrame", retArg(1))
	reg("jni:NewGlobalRef", retArg(1))
	reg("jni:NewLocalRef", retArg(1))
	reg("jni:NewWeakGlobalRef", retArg(1))
	reg("jni:DeleteGlobalRef", ret0)
	reg("jni:DeleteLocalRef", ret0)
	reg("jni:DeleteWeakGlobalRef", ret0)
	reg("jni:EnsureLocalCapacity", ret0)
	reg("jni:GetObjectRefType", func(m *Machine) { m.Ret(2) })
	reg("jni:IsSameObject", func(m *Machine) { m.Ret(b2u(m.Arg(1) == m.Arg(2))) })
	reg("jni:MonitorEnter", ret0)
	reg("jni:MonitorExit", ret0)
	reg("jni:GetJavaVM", func(m *Machine) { m.w32(m.Arg(1), j.vm); m.Ret(0) })
	reg("jni:GetObjectClass", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			m.Ret(j.class(o.cls))
			return
		}
		m.Ret(j.class("java/lang/Object"))
	})
	reg("jni:IsInstanceOf", func(m *Machine) {
		o, c := j.obj(m.Arg(1)), j.obj(m.Arg(2))
		m.Ret(b2u(o != nil && c != nil && (c.val == o.cls || javaInstanceOf(o.cls, c.val.(string)))))
	})
	clsName := func(h uint32) string {
		if o := j.obj(h); o != nil {
			if s, ok := o.val.(string); ok && o.cls == "java/lang/Class" {
				return s
			}
		}
		return "?"
	}
	reg("jni:GetMethodID", func(m *Machine) {
		m.Ret(j.methodID(clsName(m.Arg(1)), m.cstring(m.Arg(2)), m.cstring(m.Arg(3)), false))
	})
	reg("jni:GetStaticMethodID", func(m *Machine) {
		m.Ret(j.methodID(clsName(m.Arg(1)), m.cstring(m.Arg(2)), m.cstring(m.Arg(3)), true))
	})
	reg("jni:GetFieldID", func(m *Machine) {
		m.Ret(j.methodID(clsName(m.Arg(1)), m.cstring(m.Arg(2)), "field:"+m.cstring(m.Arg(3)), false))
	})
	reg("jni:GetStaticFieldID", func(m *Machine) {
		m.Ret(j.methodID(clsName(m.Arg(1)), m.cstring(m.Arg(2)), "field:"+m.cstring(m.Arg(3)), true))
	})
	reg("jni:FromReflectedMethod", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if mt, ok := o.val.(*jmethod); ok && mt != nil {
				m.Ret(j.methodID(mt.cls, mt.name, mt.sig, mt.static))
				return
			}
		}
		m.Ret(0)
	})
	reg("jni:FromReflectedField", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if mt, ok := o.val.(*jmethod); ok && mt != nil {
				m.Ret(j.methodID(mt.cls, mt.name, mt.sig, mt.static))
				return
			}
		}
		m.Ret(0)
	})
	reg("jni:ToReflectedField", func(m *Machine) { m.Ret(j.ref(&jobj{cls: "java/lang/reflect/Field", val: j.method(m.Arg(2))})) })
	reg("jni:ToReflectedMethod", func(m *Machine) { m.Ret(j.ref(&jobj{cls: "java/lang/reflect/Method", val: j.method(m.Arg(2))})) })

	// calls: Call<T>Method, CallNonvirtual<T>Method (one more argument: the
	// class), CallStatic<T>Method, NewObject
	types := map[string]byte{"Object": 'L', "Boolean": 'Z', "Byte": 'B', "Char": 'C', "Short": 'S', "Int": 'I', "Long": 'J', "Float": 'F', "Double": 'D', "Void": 'V'}
	for t, letter := range types {
		letter := letter
		for kind, suf := range []string{"", "V", "A"} {
			kind := kind
			reg("jni:Call"+t+"Method"+suf, func(m *Machine) {
				mt := j.method(m.Arg(2))
				if mt == nil {
					m.Ret64(0)
					return
				}
				o := j.obj(m.Arg(1))
				if o == nil && m.Trace {
					m.Log("android: java call on bad handle %#x", m.Arg(1))
				}
				m.retJava(letter, j.invoke(m, mt, o, m.readArgs(mt.sig, kind, 3)))
			})
			reg("jni:CallNonvirtual"+t+"Method"+suf, func(m *Machine) {
				mt := j.method(m.Arg(3))
				if mt == nil {
					m.Ret64(0)
					return
				}
				m.retJava(letter, j.invoke(m, mt, j.obj(m.Arg(1)), m.readArgs(mt.sig, kind, 4)))
			})
			reg("jni:CallStatic"+t+"Method"+suf, func(m *Machine) {
				mt := j.method(m.Arg(2))
				if mt == nil {
					m.Ret64(0)
					return
				}
				m.retJava(letter, j.invoke(m, mt, nil, m.readArgs(mt.sig, kind, 3)))
			})
		}
	}
	for kind, suf := range []string{"", "V", "A"} {
		kind := kind
		reg("jni:NewObject"+suf, func(m *Machine) {
			mt := j.method(m.Arg(2))
			cls := clsName(m.Arg(1))
			o := &jobj{cls: cls}
			if mt != nil {
				c := &jcall{m: m, this: o, args: m.readArgs(mt.sig, kind, 3), sig: mt.sig}
				if f := javaMethods[cls+".<init>"+mt.sig]; f != nil {
					f(c)
				} else if !j.logged["new "+cls+mt.sig] {
					j.logged["new "+cls+mt.sig] = true
					m.Log("android: java new %s%s (not written: an empty object)", cls, mt.sig)
				}
			}
			m.Ret(j.ref(o))
		})
	}
	reg("jni:AllocObject", func(m *Machine) { m.Ret(j.ref(&jobj{cls: clsName(m.Arg(1))})) })

	// fields: Go getters by "class.name(field:type)", else what was set
	getField := func(m *Machine, mt *jmethod, o *jobj) uint64 {
		if mt == nil {
			return 0
		}
		for _, k := range []string{mt.cls + "." + mt.name + "(" + mt.sig + ")", mt.cls + "." + mt.name + mt.sig, "*." + mt.name + mt.sig} {
			if f := javaMethods[k]; f != nil {
				return f(&jcall{m: m, this: o, sig: mt.sig})
			}
		}
		var v any
		if mt.static {
			v = j.statics[mt.cls+"."+mt.name]
			if v == nil {
				switch c := javaStatics[mt.cls+"."+mt.name].(type) {
				case string:
					v = uint64(j.newString(c))
					j.statics[mt.cls+"."+mt.name] = v
				case int32:
					v = uint64(uint32(c))
				}
			}
		} else if o != nil && o.fields != nil {
			v = o.fields[mt.name]
		}
		if v == nil {
			if k := "field " + mt.cls + "." + mt.name; !j.logged[k] {
				j.logged[k] = true
				m.Log("android: java field %s.%s %s (not written: 0)", mt.cls, mt.name, mt.sig)
			}
			return 0
		}
		return v.(uint64)
	}
	setField := func(m *Machine, mt *jmethod, o *jobj, v uint64) {
		if mt == nil {
			return
		}
		if mt.static {
			j.statics[mt.cls+"."+mt.name] = v
			return
		}
		if o != nil {
			if o.fields == nil {
				o.fields = map[string]any{}
			}
			o.fields[mt.name] = v
		}
	}
	for t, letter := range types {
		if t == "Void" {
			continue
		}
		letter := letter
		reg("jni:Get"+t+"Field", func(m *Machine) { m.retJava(letter, getField(m, j.method(m.Arg(2)), j.obj(m.Arg(1)))) })
		reg("jni:GetStatic"+t+"Field", func(m *Machine) { m.retJava(letter, getField(m, j.method(m.Arg(2)), nil)) })
		wide := letter == 'J' || letter == 'D'
		reg("jni:Set"+t+"Field", func(m *Machine) {
			v := uint64(m.Arg(3))
			if wide { // env, obj, fieldID in r0-r2: the 64-bit value goes on the stack
				v = uint64(m.Arg(4)) | uint64(m.Arg(5))<<32
			}
			setField(m, j.method(m.Arg(2)), j.obj(m.Arg(1)), v)
			m.Ret(0)
		})
		reg("jni:SetStatic"+t+"Field", func(m *Machine) {
			v := uint64(m.Arg(3))
			if wide {
				v = uint64(m.Arg(4)) | uint64(m.Arg(5))<<32
			}
			setField(m, j.method(m.Arg(2)), nil, v)
			m.Ret(0)
		})
	}

	// strings
	reg("jni:NewStringUTF", func(m *Machine) {
		if m.Arg(1) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(j.newString(m.cstring(m.Arg(1))))
	})
	reg("jni:NewString", func(m *Machine) {
		p, n := m.Arg(1), m.Arg(2)
		u := make([]uint16, n)
		for i := range u {
			u[i] = m.r16(p + uint32(i)*2)
		}
		m.Ret(j.newString(string(utf16.Decode(u))))
	})
	reg("jni:GetStringUTFChars", func(m *Machine) {
		if c := m.Arg(2); c != 0 {
			m.w8(c, 1)
		}
		m.Ret(m.newCString(j.str(m.Arg(1))))
	})
	reg("jni:ReleaseStringUTFChars", func(m *Machine) { m.free(m.Arg(2)); m.Ret(0) })
	reg("jni:GetStringUTFLength", func(m *Machine) { m.Ret(uint32(len(j.str(m.Arg(1))))) })
	reg("jni:GetStringLength", func(m *Machine) { m.Ret(uint32(len(utf16.Encode([]rune(j.str(m.Arg(1))))))) })
	chars := func(m *Machine) {
		u := utf16.Encode([]rune(j.str(m.Arg(1))))
		p := m.malloc(uint32(len(u))*2 + 2)
		for i, c := range u {
			m.w16(p+uint32(i)*2, c)
		}
		if c := m.Arg(2); c != 0 {
			m.w8(c, 1)
		}
		m.Ret(p)
	}
	reg("jni:GetStringChars", chars)
	reg("jni:GetStringCritical", chars)
	reg("jni:ReleaseStringChars", func(m *Machine) { m.free(m.Arg(2)); m.Ret(0) })
	reg("jni:ReleaseStringCritical", func(m *Machine) { m.free(m.Arg(2)); m.Ret(0) })
	reg("jni:GetStringRegion", func(m *Machine) {
		u := utf16.Encode([]rune(j.str(m.Arg(1))))
		start, n, d := m.Arg(2), m.Arg(3), m.Arg(4)
		for i := uint32(0); i < n && int(start+i) < len(u); i++ {
			m.w16(d+i*2, u[start+i])
		}
		m.Ret(0)
	})
	reg("jni:GetStringUTFRegion", func(m *Machine) {
		r := []rune(j.str(m.Arg(1)))
		start, n, d := int(m.Arg(2)), int(m.Arg(3)), m.Arg(4)
		if start > len(r) {
			start = len(r)
		}
		s := string(r[start:min(len(r), start+n)])
		copy(m.bytes(d, uint32(len(s))+1), s+"\x00")
		m.Ret(0)
	})

	// arrays: primitive ones are Go byte slices of the element size
	reg("jni:GetArrayLength", func(m *Machine) {
		o := j.obj(m.Arg(1))
		if o == nil {
			m.Ret(0)
			return
		}
		switch v := o.val.(type) {
		case []uint32:
			m.Ret(uint32(len(v)))
		case jarray:
			m.Ret(uint32(len(v.b)) / v.size)
		default:
			m.Ret(0)
		}
	})
	reg("jni:NewObjectArray", func(m *Machine) {
		n, init := m.Arg(1), m.Arg(3)
		a := make([]uint32, n)
		for i := range a {
			a[i] = init
		}
		m.Ret(j.ref(&jobj{cls: "[L" + clsName(m.Arg(2)) + ";", val: a}))
	})
	reg("jni:GetObjectArrayElement", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if a, ok := o.val.([]uint32); ok && int(m.Arg(2)) < len(a) {
				m.Ret(a[m.Arg(2)])
				return
			}
		}
		m.Ret(0)
	})
	reg("jni:SetObjectArrayElement", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if a, ok := o.val.([]uint32); ok && int(m.Arg(2)) < len(a) {
				a[m.Arg(2)] = m.Arg(3)
			}
		}
		m.Ret(0)
	})
	for t, size := range primSize {
		size := size
		reg("jni:New"+t+"Array", func(m *Machine) {
			m.Ret(j.ref(&jobj{cls: "[" + string(types[t]), val: jarray{make([]byte, m.Arg(1)*size), size}}))
		})
		// elements: a copy in guest memory, written back on release
		reg("jni:Get"+t+"ArrayElements", func(m *Machine) {
			o := j.obj(m.Arg(1))
			a, ok := o.val.(jarray)
			if o == nil || !ok {
				m.Ret(0)
				return
			}
			p := m.malloc(uint32(len(a.b)) + 8)
			copy(m.bytes(p, uint32(len(a.b))), a.b)
			if c := m.Arg(2); c != 0 {
				m.w8(c, 1)
			}
			m.Ret(p)
		})
		reg("jni:Release"+t+"ArrayElements", func(m *Machine) {
			o := j.obj(m.Arg(1))
			if a, ok := o.val.(jarray); o != nil && ok && m.Arg(3) != 2 { // not JNI_ABORT
				copy(a.b, m.bytes(m.Arg(2), uint32(len(a.b))))
			}
			if m.Arg(3) != 1 { // not JNI_COMMIT
				m.free(m.Arg(2))
			}
			m.Ret(0)
		})
		reg("jni:Get"+t+"ArrayRegion", func(m *Machine) {
			o := j.obj(m.Arg(1))
			if a, ok := o.val.(jarray); o != nil && ok {
				s, n := m.Arg(2)*size, m.Arg(3)*size
				if int(s+n) <= len(a.b) {
					copy(m.bytes(m.Arg(4), n), a.b[s:s+n])
				}
			}
			m.Ret(0)
		})
		reg("jni:Set"+t+"ArrayRegion", func(m *Machine) {
			o := j.obj(m.Arg(1))
			if a, ok := o.val.(jarray); o != nil && ok {
				s, n := m.Arg(2)*size, m.Arg(3)*size
				if int(s+n) <= len(a.b) {
					copy(a.b[s:s+n], m.bytes(m.Arg(4), n))
				}
			}
			m.Ret(0)
		})
	}
	reg("jni:GetPrimitiveArrayCritical", m.importFn("jni:GetByteArrayElements"))
	reg("jni:ReleasePrimitiveArrayCritical", m.importFn("jni:ReleaseByteArrayElements"))
	reg("jni:NewDirectByteBuffer", func(m *Machine) {
		m.Ret(j.ref(&jobj{cls: "java/nio/DirectByteBuffer", val: [2]uint32{m.Arg(1), m.Arg(2)}}))
	})
	reg("jni:GetDirectBufferAddress", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if v, ok := o.val.([2]uint32); ok {
				m.Ret(v[0])
				return
			}
		}
		m.Ret(0)
	})
	reg("jni:GetDirectBufferCapacity", func(m *Machine) {
		if o := j.obj(m.Arg(1)); o != nil {
			if v, ok := o.val.([2]uint32); ok {
				m.Ret64(uint64(v[1]))
				return
			}
		}
		m.Ret64(^uint64(0))
	})

	// natives: JNINativeMethod {name, signature, fnPtr}
	reg("jni:RegisterNatives", func(m *Machine) {
		cls := clsName(m.Arg(1))
		p, n := m.Arg(2), m.Arg(3)
		for i := uint32(0); i < n; i++ {
			e := p + i*12
			k := cls + "." + m.cstring(m.r32(e)) + m.cstring(m.r32(e+4))
			j.natives[k] = m.r32(e + 8)
		}
		m.Ret(0)
	})
	reg("jni:UnregisterNatives", ret0)
	for _, n := range jniNames {
		if _, ok := m.importIdx["jni:"+n]; !ok || m.imports[m.importIdx["jni:"+n]].fn == nil {
			name := n
			reg("jni:"+n, func(m *Machine) { m.stop("JNI " + name + " is not written") })
		}
	}
}

// jarray is a primitive Java array.
type jarray struct {
	b    []byte
	size uint32
}

// javaInstanceOf reports whether class sub is (or extends) super, for the
// classes Go objects stand for.
func javaInstanceOf(sub, super string) bool {
	if super == "java/lang/Object" {
		return true
	}
	return javaSupers[sub] == super || javaSupers[sub] != "" && javaInstanceOf(javaSupers[sub], super)
}

var javaSupers = map[string]string{}

// CallNative calls a native method registered by the app, as Java would:
// "class.name(sig)" and its arguments after (env, this-or-class).
func (m *Machine) CallNative(key string, this uint32, args ...uint32) (uint32, bool) {
	fn := m.jni.natives[key]
	if fn == 0 {
		return 0, false
	}
	if this == 0 {
		this = m.jni.class(key[:strings.LastIndexByte(key[:strings.IndexByte(key, '(')], '.')])
	}
	r, _ := m.Call(fn, append([]uint32{m.jni.env, this}, args...)...)
	return r, true
}

// javaByParams finds a Go Java method by class, name and parameters, with
// any result type.
func javaByParams(prefix string) func(c *jcall) uint64 {
	if f, ok := javaParamIdx[prefix]; ok {
		return f
	}
	var found func(c *jcall) uint64
	for k, f := range javaMethods {
		if strings.HasPrefix(k, prefix) && !strings.Contains(k[len(prefix):], "(") {
			found = f
			break
		}
	}
	javaParamIdx[prefix] = found
	return found
}

var javaParamIdx = map[string]func(c *jcall) uint64{}

// javaByArity finds a Go Java method by class and name with n arguments.
func javaByArity(prefix string, n int) func(c *jcall) uint64 {
	for k, f := range javaMethods {
		if strings.HasPrefix(k, prefix) {
			if a, _ := sigArgs(k[len(prefix)-1:]); len(a) == n {
				return f
			}
		}
	}
	return nil
}
