// Package polltest tells a test when a goroutine waits on the runtime's
// poller: a read parked there, unlike one blocked in a system call, ends
// when its file closes.
package polltest

import (
	"reflect"
	"runtime"
	"strings"
)

// pollWait is the frame of a goroutine parked on the poller.
const pollWait = "internal/poll.runtime_pollWait("

// Parked is whether a goroutine waits on the poller with fn, a function
// or a method expression, on its stack. It panics when fn is no function.
func Parked(fn any) bool {
	frame := "\n" + runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name() + "("
	for stack := range strings.SplitSeq(stacks(), "\n\n") {
		if strings.Contains(stack, pollWait) && strings.Contains(stack, frame) {
			return true
		}
	}
	return false
}

func stacks() string {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return string(buf[:n])
		}
		buf = make([]byte, 2*len(buf))
	}
}
