package tools

// SetShellStream has the output of a call that runs show as it stands now.
func SetShellStream(callID, output string) {
	shellStreamsMu.Lock()
	defer shellStreamsMu.Unlock()
	s := shellStreams[callID]
	if s == nil {
		s = &shellStream{}
		shellStreams[callID] = s
	}
	if s.output != output {
		s.output = output
		s.version++
	}
}

// DropShellStream forgets the output of a call that ended.
func DropShellStream(callID string) {
	shellStreamsMu.Lock()
	defer shellStreamsMu.Unlock()
	delete(shellStreams, callID)
}
