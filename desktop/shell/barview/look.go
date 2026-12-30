package barview

// Look is how a module shows itself for what goes on in it, which its button alone
// shows: the style sheet of the button has a rule for each.
type Look uint8

const (
	// Plain is the look of the config.
	Plain Look = iota
	// Idle is quiet, as nothing goes on.
	Idle
	// Stale shows what was last known.
	Stale
	// Preparing begins in a moment.
	Preparing
	// Waiting waits for the user.
	Waiting
	// Warning lacks something the user can give it.
	Warning
	// Failed did not do what it is there for.
	Failed

	lookCount
)

// lookClasses are the classes of the button in each look.
var lookClasses = [lookCount]string{
	Idle: "idle", Stale: "stale", Preparing: "preparing", Waiting: "waiting", Warning: "warning", Failed: "failed",
}

// Looks are all there are.
func Looks() []Look {
	all := make([]Look, lookCount)
	for i := range all {
		all[i] = Look(i)
	}
	return all
}

// When is l while on, else Plain.
func (l Look) When(on bool) Look {
	if on {
		return l
	}
	return Plain
}

// String is the name of the look in the style sheet, "plain" without one.
func (l Look) String() string {
	if l == Plain {
		return "plain"
	}
	return lookClasses[l]
}

// SetLook has the button look so. A failure of
// SetFailure outlooks it.
func (b *Button) SetLook(l Look) {
	b.look = l
	b.showLook()
}

// Look is how the button looks.
func (b *Button) Look() Look {
	if b.failure != "" {
		return Failed
	}
	return b.look
}

func (b *Button) showLook() {
	shown := b.Look()
	for l := Plain + 1; l < lookCount; l++ {
		b.SetClass(lookClasses[l], l == shown)
	}
}
