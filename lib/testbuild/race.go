//go:build race

package testbuild

// Race reports a build with the race detector.
const Race = true

// Sample is how many cases apart a test takes those it repeats on one goroutine:
// the race detector sees in one of them what it sees in all, at ten times the
// cost, and a build without it takes every one.
const Sample = 10
