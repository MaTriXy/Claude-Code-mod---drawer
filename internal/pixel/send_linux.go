// send_linux.go — a write to a tty that no signal cuts in two.

package pixel

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// signalsHeld runs write with this thread's signals blocked, all but the
// faults a bug raises. Linux's tty_write copies a long write over in 2048
// byte pieces under the tty's write lock and returns what it has copied
// when a signal is pending between two of them; the rest is a second
// write, and claude's frame can land between the two, inside an escape.
// Go signals its own threads to preempt them, and -race and the collector
// make that often: measured 2026-10-08, go test -race, 2 of 200 runs of
// TestEachEscapeIsOneWriteToTheTTY had a 4109-byte escape go out as 2048
// and the rest. A signal blocked here waits for the write, which is one
// escape long, and is taken when the mask comes back.
func signalsHeld(write func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var all, was unix.Sigset_t
	bits := int(unsafe.Sizeof(all.Val[0])) * 8
	for i := range all.Val {
		all.Val[i] = ^all.Val[i]
	}
	for _, s := range []unix.Signal{unix.SIGSEGV, unix.SIGBUS, unix.SIGFPE, unix.SIGILL, unix.SIGTRAP} {
		n := int(s) - 1
		all.Val[n/bits] &^= 1 << (n % bits)
	}
	if unix.PthreadSigmask(unix.SIG_BLOCK, &all, &was) != nil {
		write()
		return
	}
	defer unix.PthreadSigmask(unix.SIG_SETMASK, &was, nil)
	write()
}
