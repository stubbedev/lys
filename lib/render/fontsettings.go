package render

// WithVariations returns f instantiated at vs, as Typeface.WithVariations
// and Chain.WithVariations do, keeping the spacing f shapes under.
func WithVariations(f Font, vs ...Variation) Font { return f.withVariations(vs) }

// WithFeatureSpec returns f shaping with the OpenType features in spec
// on, as Typeface.WithFeatureSpec and Chain.WithFeatureSpec do, keeping
// the spacing f shapes under.
func WithFeatureSpec(f Font, spec string) Font { return f.withFeatureSpec(spec) }

// Loaded implements Font.
func (t *Typeface) Loaded() bool { return t != nil }

// Primary implements Font: a typeface is its own.
func (t *Typeface) Primary() *Typeface { return t }

// FallsBack implements Font: a typeface has no fallback faces.
func (t *Typeface) FallsBack() bool { return false }

// PrewarmText implements Font: a typeface has no fallback faces.
func (t *Typeface) PrewarmText(string) {}

func (t *Typeface) withVariations(vs []Variation) Font { return t.WithVariations(vs...) }

func (t *Typeface) withFeatureSpec(spec string) Font { return t.WithFeatureSpec(spec) }

// Loaded implements Font.
func (c *Chain) Loaded() bool { return c != nil }

// Family implements Font: the primary face's.
func (c *Chain) Family() string { return c.Primary().Family() }

// FallsBack implements Font.
func (c *Chain) FallsBack() bool { return c.fallback != nil }

func (c *Chain) withVariations(vs []Variation) Font { return c.WithVariations(vs...) }

func (c *Chain) withFeatureSpec(spec string) Font { return c.WithFeatureSpec(spec) }

func (f spaced) Loaded() bool { return true }

func (f spaced) Family() string { return f.font.Family() }

func (f spaced) Primary() *Typeface { return f.font.Primary() }

func (f spaced) FallsBack() bool { return f.font.FallsBack() }

func (f spaced) PrewarmText(s string) { f.font.PrewarmText(s) }

func (f spaced) withVariations(vs []Variation) Font {
	return WithSpacing(f.font.withVariations(vs), f.sp)
}

func (f spaced) withFeatureSpec(spec string) Font {
	return WithSpacing(f.font.withFeatureSpec(spec), f.sp)
}
