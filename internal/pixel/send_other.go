//go:build !linux

// send_other.go — the write as it is, where Linux's tty lock is not the
// one in question.

package pixel

// signalsHeld runs write. macOS's tty write is not measured here, and
// nothing is held off it.
func signalsHeld(write func()) { write() }
