package daemon

// logoRequests are the logos asked for off the frame loop, by scale: true
// while one is on its way and false once it failed. looping says the frame
// loop runs, so a logo is rasterized off it rather than by the first frame
// that needs it.
type logoRequests struct {
	looping bool
	asked   map[int]bool
}

// request says whether a screen at scale, whose logo the renderer lacks, can
// be drawn now, and whether its logo is to be asked for.
func (l *logoRequests) request(scale int) (ready, ask bool) {
	pending, asked := l.asked[scale]
	if asked {
		return !pending, false
	}
	if l.asked == nil {
		l.asked = map[int]bool{}
	}
	l.asked[scale] = true
	return false, true
}

// arrived ends the request for scale's logo, which failed or is ready.
func (l *logoRequests) arrived(scale int, failed bool) {
	if failed {
		l.asked[scale] = false
		return
	}
	delete(l.asked, scale)
}
