// send.go — the picture itself, down the parent's tty, round Claude Code.
//
// CC strips graphics escapes out of what a hook returns, so the picture
// does not go home with the cells: the hook writes it straight to the
// terminal claude is drawing on, through the parent's tty, and hands back
// only the placeholder cells, which are text. Where tmux is in the way the
// escape is wrapped in its passthrough, once per level — tmux.go.
//
// The bytes go in the escape, not in a file the escape names: a terminal
// that cannot see a file on this side draws a blank box. Measured
// 2026-10-08, kitty 0.48.2, a hook on the far side of ssh sent t=t and the
// box stayed empty; t=d drew. The escape is the shape CC sends its own
// Image in, read from the 2.1.293 binary: a=T,U=1,q=2,f=100 and the id and
// the box on the first chunk, the base64 in 4096-character chunks, m=1 on
// every chunk but the last, and only m and q after the first.
//
// Size is no bar on the way through. Measured 2026-10-08, tmux 3.7c: a
// 584 KB PNG, 191 chunks, drew through kitty 0.48.2 -> tmux -> tmux and
// through ghostty 1.3.1 -> tmux -> tmux with both windows hidden while it
// was sent, and through one tmux while the pane beside it poured out
// base64 as fast as cat could.

package pixel

import (
	"context"
	"encoding/base64"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// chunk is kitty's limit on the base64 one escape may carry, and the size
// CC cuts at. A multiple of four, so every chunk but the last decodes on
// its own, which kitty requires.
const chunk = 4096

// Send hands the terminal the picture: the PNG, under id, to stand in a
// block of cols by rows placeholder cells. kitty and ghostty fit it into
// that block keeping its aspect and centred, measured on both, so a cell
// size that was guessed gives the right picture and only its type size can
// be off.
//
// mux is the multiplexer between here and the screen, nil where there is
// none: under tmux every chunk is wrapped in tmux's passthrough, at every
// level, which is the only shape that reaches the terminal at all. One
// chunk is one passthrough, so no passthrough is bigger than a chunk; tmux
// writes a reset of its own after each (SGR 0, cursor modes, a cursor
// move), so those land between the chunks, and kitty and ghostty both put
// the picture together across them — read off the bytes kitty got,
// measured 2026-10-08. The cells are not wrapped and never come near this
// function — they are text, and they go home through CC's display wire.
//
// A picture whose deadline has already passed is not sent. The cells that
// would name it are not going out either, so the escape would leave an
// image in the terminal that nothing on screen ever points at. A deadline
// that passes while it is being sent stops it between two chunks, and the
// transfer is ended with an empty last chunk (abort) where the terminal
// still takes a write: false, and the caller says so over the source.
func Send(ctx context.Context, tty string, png []byte, id uint32, cols, rows int, mux *Tmux) bool {
	if ctx.Err() != nil || len(png) == 0 {
		return false
	}
	escs := transmit(png, id, cols, rows)
	for i, esc := range escs {
		escs[i] = mux.wrap(esc)
	}
	return writeEscapes(ctx, tty, escs, mux.wrap(abort))
}

// transmit is the picture as kitty graphics escapes, one a chunk. One
// chunk is one escape with no m at all, which is what CC sends for a
// picture that small.
func transmit(png []byte, id uint32, cols, rows int) []string {
	data := base64.StdEncoding.EncodeToString(png)
	keys := "a=T,U=1,q=2,f=100,t=d,i=" + strconv.FormatUint(uint64(id), 10) +
		",c=" + strconv.Itoa(cols) + ",r=" + strconv.Itoa(rows)
	if len(data) <= chunk {
		return []string{"\x1b_G" + keys + ";" + data + "\x1b\\"}
	}
	out := make([]string, 0, (len(data)+chunk-1)/chunk)
	for at := 0; at < len(data); at += chunk {
		end := min(at+chunk, len(data))
		m := "m=1"
		if end == len(data) {
			m = "m=0"
		}
		head := m + ",q=2"
		if at == 0 {
			head = keys + "," + m
		}
		out = append(out, "\x1b_G"+head+";"+data[at:end]+"\x1b\\")
	}
	return out
}

// abort is the last chunk of a transfer, empty: what ends one the deadline
// cut short. Measured 2026-10-08, kitty 0.48.2 and ghostty 1.3.1: three
// chunks of a picture, a line of text, then this; neither drew the
// picture, ghostty logged "deflate: truncated input", neither answered on
// the tty at q=2, and the next picture drew.
const abort = "\x1b_Gm=0,q=2;\x1b\\"

// abortWait is how long the end of a cut-short transfer may wait for room
// on the tty, past the deadline that cut it: the terminal is not reading,
// and a transfer left open is one the next picture's first chunk lands in.
const abortWait = 500 * time.Millisecond

// writeEscapes puts each escape on the tty in one write(2), and looks at
// the deadline between them. Linux holds a tty's write lock across every
// chunk of one write call, so claude's own frames land between two escapes
// and never inside one. kitty and ghostty both put a picture together
// across them: measured 2026-10-08, kitty 0.48.2 and ghostty 1.3.1, a
// 105-chunk transfer with a cursor save, a move, a coloured line and a
// restore between every two chunks drew whole. The picture is not one
// write: one write holds claude's frames back for as long as the terminal
// takes to read all of it, and a terminal across a slow link takes as long
// as it takes — measured, 600 KB in one write to a pty read at 100 KB/s
// returned 19.7 s past a 1 s deadline, and a writer standing in for claude
// waited the 19.7 s.
//
// That is why this is not an os.File: Go opens a tty non-blocking and
// finishes a long write in as many calls as the buffer takes, each one a
// gap claude can write into, in the middle of an escape — measured
// 2026-10-08, 600 KB through an os.File on a pty went out in 47 write
// calls, the descriptor O_NONBLOCK. A descriptor opened here is blocking,
// and one call is one call, which only a signal can cut short (signalsHeld
// says how that is kept from happening). Before each one the tty is polled
// for room, so the deadline is not spent inside a write that cannot start.
//
// Room is a byte, not an escape: a pty says POLLOUT while it has any room
// at all, and a write of a whole chunk to a terminal that has stopped
// reading then sleeps in the kernel, where neither the deadline nor a
// signal reaches it. Measured 2026-10-08, Linux 7.2: a pty filled until a
// non-blocking write would not take a byte, 1 KB read off the master once
// and never again, and a picture written there escape by escape on the
// caller's thread was still asleep when the test was stopped 8 s on, four
// runs of four (TestATerminalThatStoppedReadingIsLeftAtTheDeadline is that
// pty). So the writes go on a goroutine of their own, and the deadline is
// kept beside them: a write still asleep twice abortWait past it — once
// for the escape it is in, once for the end of the transfer — is left
// there, Send says no, and the process ending takes the write with it.
//
// Append, which a tty does anyway and a file standing in for one in a law
// does not. No controlling terminal is taken: a hook is not a session that
// owns one.
func writeEscapes(ctx context.Context, tty string, escs []string, end string) bool {
	fd, err := unix.Open(tty, unix.O_WRONLY|unix.O_APPEND|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	done := make(chan bool, 1)
	go func() {
		ok := writeEach(ctx, fd, escs, end)
		unix.Close(fd)
		done <- ok
	}()
	select {
	case ok := <-done:
		return ok
	case <-ctx.Done():
	}
	late := time.NewTimer(2 * abortWait)
	defer late.Stop()
	select {
	case ok := <-done:
		return ok
	case <-late.C:
		return false
	}
}

// writeEach is the escapes on fd, one write(2) each, and where the
// deadline stops them after the first, the end of the transfer.
func writeEach(ctx context.Context, fd int, escs []string, end string) bool {
	for i, esc := range escs {
		if room(ctx, fd) && writeAll(fd, esc) {
			continue
		}
		if i > 0 {
			wait, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortWait)
			if room(wait, fd) {
				writeAll(fd, end)
			}
			cancel()
		}
		return false
	}
	return true
}

// room waits for the tty to take a write, as long as the deadline lets it.
// A tty that hung up has no room.
func room(ctx context.Context, fd int) bool {
	for ctx.Err() == nil {
		wait := 100 * time.Millisecond
		if d, ok := ctx.Deadline(); ok {
			wait = min(wait, time.Until(d))
		}
		p := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		n, err := unix.Poll(p, max(int(wait/time.Millisecond), 1))
		switch {
		case err == unix.EINTR, err == nil && n == 0:
			continue
		case err != nil, p[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0:
			return false
		case p[0].Revents&unix.POLLOUT != 0:
			return true
		}
	}
	return false
}

// writeAll is one escape in one write(2), with signals held off it, and
// the rest of it where something cut that short all the same.
func writeAll(fd int, s string) bool {
	p := []byte(s)
	ok := true
	signalsHeld(func() {
		for len(p) > 0 {
			n, err := unix.Write(fd, p)
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				ok = false
				return
			}
			p = p[n:]
		}
	})
	return ok
}
