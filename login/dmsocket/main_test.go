package dmsocket_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/isolation"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheSocketTestsPassUnderATMPDIRTooLongForASocket(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), strings.Repeat("a-temporary-directory-deeper-than-any-socket-path-may-be-", 2))
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	socketTests := []string{"TestSendNamesTheRefusal", "TestARefusalBeforeTheRequestIsReadStillReachesTheCaller", "TestAFailedSendWithoutAnAnswerSaysSo", "TestSendWithoutADaemon"}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^("+strings.Join(socketTests, "|")+")$", "-test.count=1", "-test.v")
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{isolation.Env, "TMPDIR", "GOTMPDIR"}, key)
	}), "TMPDIR="+tmp, "GOTMPDIR="+tmp)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the socket tests under TMPDIR=%s: %v\n%s", tmp, err, out)
	}
	for _, name := range socketTests {
		if !strings.Contains(string(out), "--- PASS: "+name) {
			t.Errorf("%s did not pass under TMPDIR=%s:\n%s", name, tmp, out)
		}
	}
}
