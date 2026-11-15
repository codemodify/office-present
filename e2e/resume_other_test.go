//go:build !unix

package e2e

// resumeIfStopped: no job control here.
func resumeIfStopped(int) bool { return false }
