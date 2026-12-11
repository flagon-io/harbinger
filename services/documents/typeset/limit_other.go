//go:build !linux

package typeset

// limit caps the typesetter's memory where the system lets a process do it to another: on Linux alone, where the
// API runs. Elsewhere (a laptop), the deadline bounds it.
func limit(int, uint64) {}
