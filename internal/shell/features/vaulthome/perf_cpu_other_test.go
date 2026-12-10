//go:build !unix

package vaulthome

// cpuSeconds is not available on this platform: the benchmarks report the
// wall time of their frames alone.
func cpuSeconds() float64 { return 0 }
