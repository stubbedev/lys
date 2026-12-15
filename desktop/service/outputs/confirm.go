package outputs

import "time"

// RevertAfter is how long a change waits to be kept before it reverts.
const RevertAfter = 15 * time.Second

// Clock is the time a Confirmation counts down by: now, and fn run once d
// has passed, which the stop it returns cancels. fn may run on any
// goroutine.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) (stop func() bool)
}

// Countdown is what a Confirmation runs on: the clock it counts by, the
// loop its callbacks and its methods run on, what shows the whole seconds
// left, and what reverts the change.
type Countdown struct {
	Clock  Clock
	Invoke func(func())
	Show   func(secondsLeft int64)
	Revert func()
}

// Confirmation is a change waiting to be kept: it reverts on its own once
// RevertAfter passes unless Keep comes first. It ends once, by Keep,
// Revert, Abandon or its deadline; its methods run on the Countdown's
// loop.
type Confirmation struct {
	countdown Countdown
	deadline  time.Time
	stop      func() bool
	ended     bool
}

// Start shows the seconds left at once and starts counting them down.
func (c Countdown) Start() *Confirmation {
	conf := &Confirmation{countdown: c, deadline: c.Clock.Now().Add(RevertAfter)}
	conf.tick()
	return conf
}

func (c *Confirmation) tick() {
	if c.ended {
		return
	}
	left := c.deadline.Sub(c.countdown.Clock.Now())
	if left <= 0 {
		c.Revert()
		return
	}
	c.countdown.Show(int64((left + time.Second - 1) / time.Second))
	c.stop = c.countdown.Clock.AfterFunc(min(left, time.Second), func() { c.countdown.Invoke(c.tick) })
}

func (c *Confirmation) end() bool {
	if c.ended {
		return false
	}
	c.ended = true
	if c.stop != nil {
		c.stop()
	}
	return true
}

// Keep keeps the change, false when the confirmation had already ended.
func (c *Confirmation) Keep() bool { return c.end() }

// Revert reverts the change now, false when the confirmation had already
// ended.
func (c *Confirmation) Revert() bool {
	if !c.end() {
		return false
	}
	c.countdown.Revert()
	return true
}

// Abandon ends the confirmation, neither keeping nor reverting the change.
func (c *Confirmation) Abandon() { c.end() }
