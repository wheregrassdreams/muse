//go:build unix

package vaulthome

import "syscall"

// cpuSeconds is the CPU time the process has spent, in seconds: on every
// core, garbage collection and the tester's software rendering included.
// The kernel keeps it, so another process loading the machine does not
// change what a frame costs.
func cpuSeconds() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return float64(ru.Utime.Sec) + float64(ru.Utime.Usec)/1e6 +
		float64(ru.Stime.Sec) + float64(ru.Stime.Usec)/1e6
}
