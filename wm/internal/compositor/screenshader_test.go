package compositor

import (
	"errors"
	"io/fs"
	"testing"
)

func TestAScreenShaderReadsItsFileThroughTheInjectedReader(t *testing.T) {
	var asked string
	c := &Compositor{readFile: func(path string) ([]byte, error) {
		asked = path
		return nil, fs.ErrNotExist
	}}
	s := c.loadShader("/etc/lys/tint.glsl")
	if asked != "/etc/lys/tint.glsl" {
		t.Errorf("the shader read %q, want its configured path", asked)
	}
	if !errors.Is(s.err, fs.ErrNotExist) || s.shader != nil {
		t.Errorf("a missing shader file gave %v and shader %v, want the read error and no shader", s.err, s.shader)
	}

	c.readFile = func(string) ([]byte, error) { return []byte("not a shader"), nil }
	if s := c.loadShader("/etc/lys/broken.glsl"); s.err == nil || s.shader != nil {
		t.Errorf("an uncompilable shader gave %v and shader %v, want a compile error and no shader", s.err, s.shader)
	}
}
