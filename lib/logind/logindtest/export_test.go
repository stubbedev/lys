package logindtest

func OnLidRead(l *Logind, read func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lidRead = read
}

// QueueLidSwitch is SwitchLid without the wait for its signal.
func QueueLidSwitch(l *Logind, closed bool) (sent <-chan error) { return l.queue(l.switching(closed)) }
