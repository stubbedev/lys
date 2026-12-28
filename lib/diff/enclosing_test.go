package diff

import "testing"

func TestEnclosing(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"in a function", "x\n\nfunc a(b int) {\n\tone()\n\n\ttwo()\n}\n", "x\n\nfunc a(b int) {\n\tone()\n\n\tthree()\n}\n", "func a(b int)"},
		{"the function's own line", "func a() {\n\tone()\n}\n", "func b() {\n\tone()\n}\n", "func b()"},
		{"arguments on lines of their own", "func a(\n\tb int,\n) error {\n\tone()\n}\n", "func a(\n\tb int,\n) error {\n\ttwo()\n}\n", "func a"},
		{"a line that went", "def f(x):\n    one()\n    two()\n", "def f(x):\n    one()\n", "def f(x)"},
		{"after a function", "func a() {\n\tone()\n}\n\nvar x = 1\n", "func a() {\n\tone()\n}\n\nvar x = 2\n", ""},
		{"under a heading", "# Notes\n\n## Later ##\n\nfirst\nsecond\n", "# Notes\n\n## Later ##\n\nfirst\nthird\n", "Later"},
		{"a comment is no heading", "# set x\nx = 1\n", "# set x\nx = 2\n", ""},
		{"nothing known", "a\nb\n", "a\nc\n", ""},
		{"a new file", "", "a\n", ""},
		{"a file that went", "a\n", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Lines(tc.before, tc.after)
			if got := d.Enclosing(d.Hunks(3)[0]); got != tc.want {
				t.Errorf("enclosing = %q, want %q", got, tc.want)
			}
		})
	}
}
