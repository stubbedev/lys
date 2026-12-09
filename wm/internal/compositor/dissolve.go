package compositor

import "time"

const dissolveStartSlack = 100 * time.Millisecond

func dissolveStart(asked, frame time.Duration) time.Duration {
	if frame-asked > dissolveStartSlack {
		return asked
	}
	return frame
}
