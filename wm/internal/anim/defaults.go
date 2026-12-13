package anim

var (
	moveSpring     = mustSpring(800, 54)
	openSpring     = mustSpring(700, 40)
	closeSpring    = mustSpring(900, 56)
	minimizeSpring = mustSpring(220, 30)
	switchSpring   = mustSpring(900, 60)
	layerInSpring  = mustSpring(800, 54)
	layerOutSpring = mustSpring(900, 58)
	fadeSpring     = mustSpring(800, 56)
)

func DefaultMotion() map[Event]Setting {
	return map[Event]Setting{
		WindowsMove:     {Shape: moveSpring},
		WindowsIn:       {Shape: openSpring, Style: &Style{Kind: Popin, Percent: 92}},
		WindowsOut:      {Shape: closeSpring, Style: &Style{Kind: Popin, Percent: 94}},
		WindowsMinimize: {Shape: minimizeSpring},
		Fade:            {Shape: fadeSpring},
		FadeOut:         {Shape: closeSpring},
		Workspaces:      {Shape: switchSpring},
		Scratchpad:      {Shape: switchSpring},
		LayersIn:        {Shape: layerInSpring, Style: &Style{Kind: FadeStyle}},
		LayersOut:       {Shape: layerOutSpring, Style: &Style{Kind: Popin, Percent: 108}},
		BorderAngle:     {Enabled: new(false)},
	}
}

func FrugalMotion() map[Event]Setting {
	m := DefaultMotion()
	m[Workspaces] = Setting{Enabled: new(false)}
	return m
}

func Over(set, motion map[Event]Setting) map[Event]Setting {
	out := make(map[Event]Setting, eventCount)
	var enabledSet, shapeSet, durationSet [eventCount]bool
	for _, e := range Events() {
		user, def := set[e], motion[e]
		p := events[e].parent
		enabledSet[e] = user.Enabled != nil || (e != Global && enabledSet[p])
		shapeSet[e] = user.Shape != nil || (e != Global && shapeSet[p])
		durationSet[e] = user.Duration != nil || (e != Global && durationSet[p])
		s := user
		if s.Enabled == nil && !enabledSet[e] {
			s.Enabled = def.Enabled
		}
		if s.Shape == nil && !shapeSet[e] {
			s.Shape = def.Shape
			if durationSet[e] {
				s.Shape = EaseOut
			}
		}
		if s.Style == nil {
			s.Style = def.Style
		}
		out[e] = s
	}
	return out
}

func MustResolve(motion map[Event]Setting) Table {
	t, errs := Resolve(FullMotion, motion)
	if len(errs) != 0 {
		panic(errs)
	}
	return t
}
