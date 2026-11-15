//go:build unix

package e2e

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// stopped tells whether the process pid is stopped (Ctrl+Z's job control),
// where the system says so (Linux's /proc); and resumes it with SIGCONT.
func resumeIfStopped(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) == 0 || fields[0] != "T" {
		return false
	}
	syscall.Kill(pid, syscall.SIGCONT)
	return true
}
