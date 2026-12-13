package prores

// Plane is plane for the tests outside the package.
type Plane = plane

// Observe has d give f each block's levels as it decodes them.
func Observe(d *Decoder, f func(p Plane, bottom bool, x, y int, levels *[64]int32)) { d.observe = f }
