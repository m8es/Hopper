package ios

// OpenGL ES 2.0 entry points. Shader objects and uniforms are kept so
// apps that only probe ES 2 run; drawing with shaders is not done yet.

type glProgram struct {
	uniforms map[string]uint32
	attribs  map[string]uint32
	next     uint32
}

func registerGLES2(m *Machine, c func() *glCtx) {
	reg := m.Register
	programs := map[uint32]*glProgram{}
	var nextObj uint32 = 0x100
	reg("_glCreateShader", func(m *Machine) { nextObj++; m.Ret(nextObj) })
	reg("_glCreateProgram", func(m *Machine) {
		nextObj++
		programs[nextObj] = &glProgram{uniforms: map[string]uint32{}, attribs: map[string]uint32{}}
		m.Ret(nextObj)
	})
	for _, n := range []string{"_glShaderSource", "_glCompileShader", "_glAttachShader", "_glDetachShader", "_glDeleteShader",
		"_glLinkProgram", "_glUseProgram", "_glValidateProgram", "_glEnableVertexAttribArray", "_glDisableVertexAttribArray",
		"_glVertexAttribPointer", "_glVertexAttrib1f", "_glVertexAttrib2f", "_glVertexAttrib3f", "_glVertexAttrib4f",
		"_glVertexAttrib2fv", "_glVertexAttrib3fv", "_glVertexAttrib4fv", "_glUniform1f", "_glUniform2f", "_glUniform3f",
		"_glUniform4f", "_glUniform1i", "_glUniform2i", "_glUniform1fv", "_glUniform2fv", "_glUniform3fv", "_glUniform4fv",
		"_glUniform1iv", "_glUniform2iv", "_glUniform3iv", "_glUniform4iv", "_glUniformMatrix2fv", "_glUniformMatrix3fv",
		"_glUniformMatrix4fv", "_glReleaseShaderCompiler"} {
		reg(n, func(m *Machine) {})
	}
	reg("_glDeleteProgram", func(m *Machine) { delete(programs, m.Arg(0)) })
	reg("_glBindAttribLocation", func(m *Machine) {
		if p := programs[m.Arg(0)]; p != nil {
			p.attribs[m.cstring(m.Arg(2))] = m.Arg(1)
		}
	})
	loc := func(get func(p *glProgram) map[string]uint32) HostFunc {
		return func(m *Machine) {
			p := programs[m.Arg(0)]
			if p == nil {
				m.Ret(0xffffffff)
				return
			}
			mp := get(p)
			name := m.cstring(m.Arg(1))
			if v, ok := mp[name]; ok {
				m.Ret(v)
				return
			}
			p.next++
			mp[name] = p.next
			m.Ret(p.next)
		}
	}
	reg("_glGetUniformLocation", loc(func(p *glProgram) map[string]uint32 { return p.uniforms }))
	reg("_glGetAttribLocation", loc(func(p *glProgram) map[string]uint32 { return p.attribs }))
	iv := func(m *Machine) {
		v := uint32(0)
		switch m.Arg(1) {
		case 0x8B81, 0x8B82, 0x8B83, 0x8B4F: // compile / link / validate status, shader type ok
			v = 1
		}
		m.w32(m.Arg(2), v)
	}
	reg("_glGetShaderiv", iv)
	reg("_glGetProgramiv", iv)
	log := func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 0)
		}
		if m.Arg(3) != 0 && m.Arg(1) > 0 {
			m.w8(m.Arg(3), 0)
		}
	}
	reg("_glGetShaderInfoLog", log)
	reg("_glGetProgramInfoLog", log)
	reg("_glGetShaderSource", log)
	reg("_glGetActiveUniform", func(m *Machine) {
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), 0)
		}
		if m.Arg(6) != 0 && m.Arg(2) > 0 {
			m.w8(m.Arg(6), 0)
		}
	})
	reg("_glGetActiveAttrib", m.importFn("_glGetActiveUniform"))
	reg("_glGetVertexAttribiv", func(m *Machine) { m.w32(m.Arg(2), 0) })
	reg("_glIsProgram", func(m *Machine) { _, ok := programs[m.Arg(0)]; m.Ret(b2w(ok)) })
}

func (m *Machine) gl2Draw(g *glCtx, mode uint32, idx []int) {
	m.logOnce("gl: OpenGL ES 2 drawing is not supported yet")
}
