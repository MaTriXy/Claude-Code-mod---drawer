// send_linux_test.go — the laws that each escape is one write(2) and that
// the deadline is kept between them, on a real pty. Linux alone: the pty
// is opened through /dev/ptmx's ioctls and the writes are counted in
// /proc.

package pixel

import (
	"context"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// pty is a pseudo-terminal: the master to read what reached the screen,
// and the path of the tty a picture is written to.
func pty(t *testing.T) (*os.File, string) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skipf("no pty number: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("pty would not unlock: %v", err)
	}
	// raw, so the line discipline hands the bytes over as they were written
	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty slave: %v", err)
	}
	// held open to the end: a master whose last slave closed reads EIO
	t.Cleanup(func() { slave.Close() })
	tio, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err == nil {
		tio.Oflag &^= unix.OPOST
		unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, tio)
	}
	return m, "/dev/pts/" + strconv.Itoa(n)
}

// syscw is how many write calls this thread has made.
func syscw(t *testing.T) int {
	b, err := os.ReadFile("/proc/thread-self/io")
	if err != nil {
		t.Skipf("no per-thread io count here: %v", err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "syscw: "); ok {
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	t.Skip("no syscw in /proc/thread-self/io")
	return 0
}

// Each escape is one write(2), however many times bigger the picture is
// than the tty's buffer. Linux holds a tty's write lock across one write
// call, so claude's own frames cannot land inside an escape; Go's os.File
// makes a tty non-blocking and splits a long write — measured, 600 KB went
// out in 47 calls — and every split is a gap. A 600 KB picture is what a
// paletted 120-node graph comes to; this one goes through a real pty, read
// at the far end as a terminal reads it, and arrives whole.
func TestEachEscapeIsOneWriteToTheTTY(t *testing.T) {
	m, tty := pty(t)
	png := pseudoPNG(600 << 10)
	escs := transmit(png, 1<<24|7, 40, 20)
	want := strings.Join(escs, "")
	got := make(chan []byte, 1)
	go func() {
		b := make([]byte, 0, len(want))
		buf := make([]byte, 64<<10)
		for len(b) < len(want) {
			n, err := m.Read(buf)
			b = append(b, buf[:n]...)
			if err != nil && err != io.EOF {
				break
			}
		}
		got <- b
	}()
	// The writes are counted on the thread that makes them, so they are
	// made here, as Send's goroutine makes them.
	fd, err := unix.Open(tty, unix.O_WRONLY|unix.O_APPEND|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := syscw(t)
	ok := writeEach(t.Context(), fd, escs, abort)
	calls := syscw(t) - before
	if !ok {
		t.Fatal("the escapes would not go to a pty")
	}
	if calls != len(escs) {
		t.Errorf("%d escapes went out in %d write calls, want one each", len(escs), calls)
	}
	if b := <-got; string(b) != want {
		t.Errorf("%d bytes reached the screen, want the %d sent, in order", len(b), len(want))
	}
}

// A terminal that reads slowly does not hold the hook past its deadline:
// the picture stops between two escapes, the transfer is ended with the
// empty last chunk, and Send says no, so a notice says so. A writer
// standing in for claude writes a frame every few milliseconds throughout,
// and every frame lands between two whole escapes, never inside one. The
// far end reads 4 KB every 10 ms, a link at about 400 KB/s, against 800 KB
// of base64.
func TestASlowTerminalIsLeftAtTheDeadline(t *testing.T) {
	m, tty := pty(t)
	png := pseudoPNG(600 << 10)
	escs := transmit(png, 1<<24|7, 40, 20)
	read := make(chan []byte, 1)
	stop := make(chan struct{})
	// The master is blocking (pty took its Fd), so a read is asked for
	// only where poll says one is there.
	readSome := func(b, buf []byte, wait int) ([]byte, bool) {
		p := []unix.PollFd{{Fd: int32(m.Fd()), Events: unix.POLLIN}}
		if n, _ := unix.Poll(p, wait); n < 1 {
			return b, false
		}
		n, err := m.Read(buf)
		return append(b, buf[:max(n, 0)]...), err == nil
	}
	go func() {
		var b []byte
		buf := make([]byte, 4<<10)
		for {
			select {
			case <-stop:
				for more := true; more; {
					b, more = readSome(b, buf, 200)
				}
				read <- b
				return
			case <-time.After(10 * time.Millisecond):
			}
			b, _ = readSome(b, buf, 0)
		}
	}()
	claude, err := os.OpenFile(tty, os.O_WRONLY|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer claude.Close()
	frames := make(chan struct{})
	go func() {
		defer close(frames)
		for {
			select {
			case <-stop:
				return
			case <-time.After(3 * time.Millisecond):
				claude.Write([]byte("\x1b[1;1Hframe"))
			}
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	ok := Send(ctx, tty, png, 1<<24|7, 40, 20, nil)
	took := time.Since(start)
	close(stop)
	<-frames
	b := string(<-read)
	if ok {
		t.Fatal("Send said a picture went out that the terminal never took whole")
	}
	if took > 300*time.Millisecond+abortWait+200*time.Millisecond {
		t.Errorf("Send took %v against a 300 ms deadline", took)
	}
	sent, frame := 0, 0
	for b != "" {
		if rest, ok := strings.CutPrefix(b, "\x1b[1;1Hframe"); ok {
			b, frame = rest, frame+1
			continue
		}
		if sent < len(escs) && strings.HasPrefix(b, escs[sent]) {
			b, sent = b[len(escs[sent]):], sent+1
			continue
		}
		if rest, ok := strings.CutPrefix(b, abort); ok && sent > 0 && rest == strings.Repeat("\x1b[1;1Hframe", strings.Count(rest, "frame")) {
			b = ""
			sent = -sent
			continue
		}
		t.Fatalf("after %d whole escapes and %d frames the screen got %.60q", sent, frame, b)
	}
	if sent >= 0 || -sent >= len(escs) || frame == 0 {
		t.Errorf("%d escapes of %d, ended %v, %d frames between them; want some, then the end of the transfer, with frames between", -sent, len(escs), sent < 0, frame)
	}
}

// A terminal that has stopped reading does not hold the hook past its
// deadline either. Its pty says there is room while there is a byte of it,
// and a whole escape written there sleeps in the kernel for good: the pty
// here is filled until a write would not go, 1 KB is read off it once, and
// nothing reads it again. Send says no by the deadline and the two
// abortWaits after it, and the write it left asleep goes when the pty does.
func TestATerminalThatStoppedReadingIsLeftAtTheDeadline(t *testing.T) {
	m, tty := pty(t)
	fill, err := unix.Open(tty, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{4 << 10, 1} {
		junk := make([]byte, size)
		for {
			if n, err := unix.Write(fill, junk); err != nil || n < len(junk) {
				break
			}
		}
	}
	unix.Close(fill)
	if _, err := m.Read(make([]byte, 1<<10)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	ok := Send(ctx, tty, pseudoPNG(600<<10), 1<<24|7, 40, 20, nil)
	took := time.Since(start)
	if ok {
		t.Fatal("Send said a picture went out to a terminal that read none of it")
	}
	if most := 300*time.Millisecond + 2*abortWait + 200*time.Millisecond; took > most {
		t.Errorf("Send took %v against a 300 ms deadline, want at most %v", took, most)
	}
}
