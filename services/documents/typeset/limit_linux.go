package typeset

import "golang.org/x/sys/unix"

// limit caps the typesetter's address space at bytes, as soon as it's started: a document that would take more fails
// rather than taking the machine. Best effort: a process already gone has nothing to cap.
func limit(pid int, bytes uint64) {
	_ = unix.Prlimit(pid, unix.RLIMIT_AS, &unix.Rlimit{Cur: bytes, Max: bytes}, nil)
}
