package shell

import (
	"testing"

	"github.com/stubbedev/lys/ctl/op"
)

// A project can bring a link to anything of the user's, which a command that
// names only the project's directory would then print.
func TestLinksBelowADirectoryAreFollowedOnlyWhenAsked(t *testing.T) {
	at := fixture(t)
	for command, asked := range map[string]bool{
		"grep -r key .":                      false,
		"grep -R key .":                      true,
		"grep --dereference-recursive key .": true,
		"rg key":                             false,
		"rg -L key":                          true,
		"rg --follow key":                    true,
		"diff a sub/b":                       false,
		"diff -r . sub":                      true,
		"diff --recursive . sub":             true,
	} {
		claims := judge(command, at)
		if len(claims) != 1 {
			t.Fatalf("%s: %+v", command, claims)
		}
		if got := claims[0].Effect != op.Read; got != asked {
			t.Errorf("%s: asked %v, want %v", command, got, asked)
		}
	}
}
