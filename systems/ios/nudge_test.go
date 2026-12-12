package ios

import (
	"strings"
	"testing"
)

// A vertex shader's main is wrapped to add hopper_nudge to its position;
// a fragment shader is left alone.
func TestNudgeShader(t *testing.T) {
	vs := "attribute vec4 p;\nvoid main ( void ) {\n gl_Position = p;\n}\n"
	got := nudgeShader(vs)
	if !strings.Contains(got, "void hopper_main()") || !strings.Contains(got, "gl_Position.xy += hopper_nudge * gl_Position.w") ||
		strings.Count(got, "void main()") != 1 {
		t.Fatalf("vertex shader not wrapped:\n%s", got)
	}
	fs := "precision mediump float;\nvoid main() { gl_FragColor = vec4(1.0); }\n"
	if nudgeShader(fs) != fs {
		t.Fatal("fragment shader changed")
	}
}
