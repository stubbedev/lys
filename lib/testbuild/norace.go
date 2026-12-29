//go:build !race

package testbuild

// Race reports a build with the race detector.
const Race = false

// Sample is how many cases apart a test takes those it repeats on one goroutine:
// every one, without the race detector.
const Sample = 1
