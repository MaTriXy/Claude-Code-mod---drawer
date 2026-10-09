// tmux.go — the shape a graphics escape has to have to get past tmux, and
// what has to be true of the pane for tmux to forward it.
//
// tmux reads everything an application writes and forwards only what it
// understands; a kitty graphics APC is not on that list and is dropped
// without a word. The one way through is tmux's own passthrough — the
// escape wrapped in a DCS tmux; … ST, with every ESC inside it doubled,
// which tmux unwraps and writes to the terminal verbatim. Measured on the
// rig 2026-09-06: bare, the 109-byte APC reaches the pane and the picture
// never appears; wrapped, the same escape is 120 bytes and the graph draws
// in its placeholder rows, streaming and settled alike, on ghostty and
// kitty both.
//
// Only the escape is wrapped. The placeholder cells are ordinary text and
// go through CC's display wire as they always did; a cursor move or a colour
// inside the wrap would be tmux's screen being written behind tmux's back.
//
// That there is a tmux at all, and how many, is term's — this file is the
// bytes, and the two questions and one write a level that decide whether
// they get through.

package pixel

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sureffi/drawer/internal/term"
)

// Tmux is the multiplexer between a picture and the screen: which server,
// and which pane the parent is in. A nil *Tmux is "there is no
// multiplexer", and every method here reads that as nothing to do, so a
// caller has one path whether or not tmux is in the way.
//
// A tmux inside a tmux is a chain: this one is the innermost, the server
// claude's pane is on, and outer is the server its client runs in, out to
// the terminal. Socket and Pane are always the innermost level's, which is
// the pane claude is in and the one -doctor reports.
//
// What this process asked, found and did about passthrough is kept here,
// one level a value, because none of it can change under a process that is
// the only one writing it: one hook draws a picture and may repaint a
// whole ledger of them, and each of those used to fork a tmux to ask the
// same questions over again and write the same line into the tee.
type Tmux struct {
	Socket, Pane string

	outer *Tmux // the tmux this one's client runs in; nil where that is the terminal

	asked bool   // whether this process has run `show -A` yet
	was   string // the value in force it said
	err   error  // or why it could not be asked at all

	ownAsked bool   // whether this pane's own value has been read
	own      string // what the pane itself was set to, nothing inherited
	ownErr   error

	tried  bool   // whether this process has tried to set it
	set    string // the value it set: all, or on where this tmux has no all
	setErr error  // or why neither was set
	allErr error  // why all was refused, where on was set in its place

	noted bool // whether the tee already has this level's note
}

// errNoPane is a tmux this process cannot name a pane in. TMUX_PANE is set
// in every pane tmux owns, but a shell that inherited TMUX and not it — a
// tmux run from a script, a login shell started by hand inside one — leaves
// TMUX set and the pane unknown, and term looks for it by claude's tty
// before it gives up. Measured: `tmux set -p -t "" allow-passthrough on`
// does not fail, it lands on whatever pane tmux happens to pick, and it
// picked one in another session. So an unnamed pane is an error and not an
// empty answer: this is somebody else's tmux, and the one write drawer
// makes in it goes to the pane claude is in or to no pane at all.
var errNoPane = errors.New("neither TMUX_PANE nor the tty names a pane to ask about")

// Multiplexer is the tmux this process is under, or nil: every level the
// walk behind term.Name found, innermost first. A server the walk had no
// answer from is taken as asked already, with that for its answer: a
// closed wire, and no second wait on it.
func Multiplexer() *Tmux {
	levels := term.Levels()
	var t *Tmux
	for i := len(levels) - 1; i >= 0; i-- {
		t = &Tmux{Socket: levels[i].Socket, Pane: levels[i].Pane, outer: t}
		if err := term.Unanswered(levels[i].Socket); err != nil {
			t.asked, t.err = true, fmt.Errorf("it did not answer the question that named the terminal: %w", err)
		}
	}
	return t
}

// Depth is how many tmux a picture crosses: one, or one a level of a tmux
// inside a tmux. Zero where there is none.
func (t *Tmux) Depth() int {
	n := 0
	for ; t != nil; t = t.outer {
		n++
	}
	return n
}

// wrap puts an escape inside tmux's passthrough, once per level: this
// tmux's wrap first, the outer's around it, because the outer tmux is the
// one that reads the bytes first. Doubling ESC is not decoration: tmux
// ends the passthrough at the first ESC it finds, so a single one would
// truncate the picture to its own first byte — and each level doubles what
// the level inside it already doubled.
func (t *Tmux) wrap(esc string) string {
	for ; t != nil; t = t.outer {
		esc = "\x1bPtmux;" + strings.ReplaceAll(esc, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return esc
}

// tmuxTimeout bounds a call to somebody else's tmux. It answers in
// milliseconds or it is not answering; a hook that waited on it would be
// holding up CC's own display.
const tmuxTimeout = 2 * time.Second

// tmuxWaitDelay bounds the wait after that: a deadline kills the process,
// but Wait goes on reading the pipes until the last writer closes them, and
// a tmux that forks a child holding the one it inherited never has a last
// writer. Measured on eefabb0, with such a wrapper on the PATH: a 2 s
// deadline took 20 s to come back and the hook path stalled a minute. The
// delay is a quarter of the deadline because it starts only where the
// command is already over — the answer is late by then whatever it says.
const tmuxWaitDelay = tmuxTimeout / 4

// Passthrough is the allow-passthrough in force for this pane: "on",
// "all", "off", or whatever else tmux says. -A is what makes it the value
// in force rather than the pane's own — an option nobody set on the pane
// reads as empty, and what governs it then is the server's. PaneOption is
// the other question, and Allow says when each of them is asked.
//
// The error is the other answer, and it is not the same as an empty one: a
// tmux that could not be asked at all — no server on that socket, no tmux
// on the PATH — knows nothing about this pane, and reading its silence as
// "no option set" is how a closed wire came to read as an open one.
//
// Asked once, then remembered: a fork and a socket round-trip per drawn
// picture is a cost a hook pays in front of CC's own painting, and the
// value cannot move underneath a process that is the only one setting it.
func (t *Tmux) Passthrough(ctx context.Context) (string, error) {
	if t == nil {
		return "", nil
	}
	if !t.asked {
		t.asked = true
		if t.Pane == "" {
			t.err = errNoPane
		} else {
			out, err := t.run(ctx, "show", "-p", "-t", t.Pane, "-A", "-v", "allow-passthrough")
			t.was, t.err = strings.TrimSpace(out), err
		}
	}
	return t.was, t.err
}

// Allow makes every level's pane forward a picture, because tmux drops a
// passthrough nobody allowed and the picture is then simply gone — no
// error, no cells missing, nothing to see. Two answers: what it found and
// did, for the tee, and whether an escape can get through afterwards.
// False is the answer the caller needs: a wire this one knows is closed is
// a graph to put a notice over instead of leaving a reader eight blank
// rows.
//
// The levels are asked innermost first, and the first closed one ends it:
// a picture the inner tmux drops never reaches the outer one, and there is
// nothing to ask the outer about it.
func (t *Tmux) Allow(ctx context.Context) (string, bool) {
	var notes []string
	for l, n := t, 1; l != nil; l, n = l.outer, n+1 {
		who := "tmux"
		if n > 1 {
			who = "tmux, level " + strconv.Itoa(n) + " out"
		}
		note, through := l.allowHere(ctx, who)
		if note != "" {
			notes = append(notes, note)
		}
		if !through {
			return strings.Join(notes, "; "), false
		}
	}
	return strings.Join(notes, "; "), true
}

// allowHere is Allow for one level: one server, one pane. who is how its
// note names the level, so a note from the tmux outside says it is.
//
// Pane-scoped, on purpose and without an option to do otherwise: this is
// somebody else's tmux and drawer is a guest in it. The change reaches the
// pane claude (or the tmux claude is in) is running in and no other, it is
// never written to a file, the server's own setting is left where it was,
// and it dies with the pane.
//
// The value it wants is "all", and "on" is not enough. On "on" tmux
// forwards a passthrough only from a pane that is on screen: measured
// 2026-10-08, tmux 3.7c, kitty 0.48.2, a picture sent while its pane's
// window was not the current one left a blank box for good — the bytes
// kitty read held not one byte of it — and the same picture on "all" drew
// when the window came back, through one tmux and through two. A hook
// draws while claude streams, and a reader who switched windows while it
// streamed is the ordinary case.
//
// tmux 3.3 and 3.3a have the option and no "all": it is on or off there,
// and "all" is refused as a bad value. Measured 2026-10-08, tmux 3.3a
// built from the release tarball, -f /dev/null: `set -p allow-passthrough
// all` exits 1 with "bad value: all" and `set ... on` exits 0. So where all
// is refused as a bad value, on is set in its place, and the picture
// crosses while its pane is on screen. Whether 3.3a drops one sent while
// it is not is not measured.
//
// The policy, as a table. In force is `show -A`, own is `show` without it:
//
//	in force          own             done                    through
//	all               any             nothing                 yes
//	no such option    -               nothing                 yes (tmux < 3.3)
//	cannot be asked   -               nothing                 no
//	on                unset or on     set -p all, or on       yes, set or not
//	off, or any word  unset           set -p all, or on       yes if a set took
//	any               off, any word   nothing                 no
//
// A pane's own "on" is written over and nothing else of the pane's own is.
// "on" is a yes to passthrough, and "all" is that same yes for the
// moments the pane is not on screen; drawer 0.4 wrote "on" into the pane
// claude was in, so most panes carrying it are carrying drawer's own word.
// "off" is a reader who said no here, and a word this tmux spells and this
// binary does not know is still a value somebody set: both are left
// exactly where they are, which makes the wire closed and the graph a
// notice over its source.
//
// tmux before 3.3 has no allow-passthrough and forwards a passthrough
// without being asked to; it says "invalid option" (3.0 to 3.2) or
// "unknown option" to the question, and that answer is an open wire and
// not an error. Not measured: no tmux older than 3.3a has been run here,
// and whether one forwards from a pane that is not on screen is unknown.
//
// The note is empty where it was already through and there was nothing to
// do, because a note about nothing is noise — and it is written once
// whatever happened, because a hook draws a picture and may repaint a
// ledger of them behind it, and the tee is a fixture a replay reads and
// not a log.
func (t *Tmux) allowHere(ctx context.Context, who string) (string, bool) {
	pane := t.paneIn()
	was, err := t.Passthrough(ctx)
	if err != nil {
		if NoOption(err) {
			return "", true
		}
		// A tmux nobody could ask is a wire nobody can post a picture
		// through. It read as open once — run() gave back the same empty
		// string for "exited 0, said nothing" and for "never ran at all",
		// and a box with no tmux on the PATH went out expecting pixels
		// that had nowhere to come from.
		return t.note(who + ": allow-passthrough could not be asked about" + pane +
			": " + reason(err)), false
	}
	if was == "all" {
		return "", true
	}
	own, err := t.PaneOption(ctx)
	if err != nil {
		return t.note(who + ": allow-passthrough is " + Quoted(was) + pane +
			" and this pane's own value could not be read: " + reason(err)), false
	}
	if own != "" && own != "on" {
		return t.note(who + ": allow-passthrough is " + own + pane +
			", set there and not inherited from the server: drawer leaves a pane's" +
			" own value alone and draws no picture here"), false
	}
	if !t.tried {
		t.set, t.allErr, t.setErr = t.allow(ctx)
		t.tried = true
	}
	switch {
	case t.setErr != nil && was == "on":
		// "on" still forwards a picture from a pane on screen, which
		// is the pane a reader is watching claude stream in.
		return t.note(who + ": allow-passthrough is on" + pane +
			" and would not be set to all: " + reason(t.setErr) +
			"; a picture drawn while this pane is not on screen is lost"), true
	case t.setErr != nil:
		return t.note(who + ": allow-passthrough is " + Quoted(was) + pane +
			" and would not be set: " + reason(t.setErr)), false
	case t.set == "on":
		t.was, t.err = "on", nil
		return t.note(who + ": allow-passthrough was " + Quoted(was) + "; set on" + pane +
			" (this pane only, until it closes): this tmux takes no all (" + reason(t.allErr) +
			"), so a picture drawn while this pane is not on screen is lost"), true
	}
	t.was, t.err = "all", nil
	return t.note(who + ": allow-passthrough was " + Quoted(was) + "; set all" + pane +
		" (this pane only, until it closes)"), true
}

// Through says whether a picture would cross this wire, changing nothing:
// the judgement Allow makes, without the write, at every level. The doctor
// asks it so that its hook line names what this wire gets and not what the
// terminal could show — measured on the rig: a pane that said off drew no
// picture while the doctor said pixels, and a reader who grepped the line
// got the wrong answer. The hook never asks it, because the hook is what
// writes. A pane Allow would set answers yes here, which is the hook's own
// reading: that is the pane it would set all on.
func (t *Tmux) Through(ctx context.Context) bool {
	for l := t; l != nil; l = l.outer {
		if !l.throughHere(ctx) {
			return false
		}
	}
	return true
}

// throughHere is Through for one level, and the table on allowHere read
// without its writes.
func (t *Tmux) throughHere(ctx context.Context) bool {
	was, err := t.Passthrough(ctx)
	if err != nil {
		return NoOption(err)
	}
	if was == "all" || was == "on" {
		return true
	}
	own, err := t.PaneOption(ctx)
	return err == nil && (own == "" || own == "on")
}

// NoOption says tmux answered that it has no allow-passthrough at all:
// a tmux older than 3.3, which has nothing to allow. The option is
// one tmux has spelled since 3.3, so an answer naming it as unknown can
// only be that, and run has folded tmux's own words into the error.
// Exported for -doctor, which says so rather than calling the wire shut.
func NoOption(err error) bool {
	s := err.Error()
	return strings.Contains(s, "invalid option") || strings.Contains(s, "unknown option")
}

// note hands back something worth writing down, once. Every failing path
// used to hand its note back on every call, and a hook that drew a picture
// and repainted a ledger behind it put four identical lines about the same
// tmux into the tee — measured. The wire is asked once and answered once,
// so it is said once.
func (t *Tmux) note(s string) string {
	if t.noted {
		return ""
	}
	t.noted = true
	return s
}

// PaneOption is what this pane itself was set to, with nothing inherited
// from the server: "off" from here is a reader who said no in this pane,
// empty is a pane nobody has said anything about either way, and anything
// else is still this pane's own answer and not drawer's to write over. -A
// is deliberately absent — the value in force is the other question, and
// Passthrough asks it.
//
// Asked once and remembered, like the other one, and asked at all only on
// the path that would otherwise write: a pane already through costs no
// exec here.
func (t *Tmux) PaneOption(ctx context.Context) (string, error) {
	if t == nil {
		return "", nil
	}
	if !t.ownAsked {
		t.ownAsked = true
		if t.Pane == "" {
			t.ownErr = errNoPane
		} else {
			out, err := t.run(ctx, "show", "-p", "-t", t.Pane, "-v", "allow-passthrough")
			t.own, t.ownErr = strings.TrimSpace(out), err
		}
	}
	return t.own, t.ownErr
}

// paneIn names the pane a note is about, and says so where there is none to
// name.
func (t *Tmux) paneIn() string {
	if t.Pane == "" {
		return " for a pane TMUX_PANE did not name"
	}
	return " for pane " + t.Pane
}

// Quoted names an option value a reader has to be able to tell from a value
// nobody set. Exported because -doctor prints the same values this file
// puts in its notes, and one spelling of "unset" is enough.
func Quoted(v string) string {
	if v == "" {
		return "unset"
	}
	return v
}

// reason is what to put in the note when tmux would not answer: the error,
// which run has already folded tmux's own complaint into. Not stdout — that
// is the option's value, and a tmux that failed did not give one.
func reason(err error) string { return term.Printable(err.Error()) }

// allow is the one change this package makes to somebody else's state:
// all, or on where this tmux refuses all as a bad value, the word 3.3a
// refuses it with. Three answers: the value set, why all was not where on
// was set in its place, and why neither was. `set` says nothing when it
// works, so there is nothing else to bring back. A refusal in any other
// words is not answered with on: a tmux that did not answer the first
// set is not asked a second one on the hook's clock.
func (t *Tmux) allow(ctx context.Context) (set string, allErr, err error) {
	if t.Pane == "" {
		return "", nil, errNoPane
	}
	_, err = t.run(ctx, "set", "-p", "-t", t.Pane, "allow-passthrough", "all")
	if err == nil {
		return "all", nil, nil
	}
	if !strings.Contains(err.Error(), "bad value") {
		return "", nil, err
	}
	allErr = err
	if _, err = t.run(ctx, "set", "-p", "-t", t.Pane, "allow-passthrough", "on"); err != nil {
		return "", allErr, err
	}
	return "on", allErr, nil
}

// run is one tmux command against this server. The socket is addressed
// directly rather than through TMUX, so the answer is about this server
// whatever environment the command inherits.
//
// Two answers, and they are not one: what tmux said, and whether it ran at
// all. A tmux that exited 0 and printed nothing is an answer of nothing; a
// tmux that is not on the PATH is no answer, and the two read the same
// until the error is carried out with the output. Both are bounded and made
// printable: this is somebody else's program writing onto a reader's
// screen by way of a note.
//
// The deadline is derived from the caller's rather than started fresh. A
// hook has one deadline for the whole of what it draws, and a question put
// to somebody else's tmux on a clock of its own is time the drawing does
// not get: measured, three of twenty fences came back as "ran out of time"
// notices because tmux had spent the layout's budget.
func (t *Tmux) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, tmuxTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-S", t.Socket}, args...)...)
	cmd.WaitDelay = tmuxWaitDelay
	var out, said capped
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	if err != nil {
		// tmux says why on stderr, and that belongs in the note beside the
		// error. It does not belong in the option's value: the two were one
		// string here, so a tmux that complained about something else
		// entirely could be read back as the pane's answer.
		if s := term.Printable(said.String()); s != "" {
			err = fmt.Errorf("%w: %s", err, s)
		}
	}
	return term.Printable(out.String()), err
}

// tmuxMaxOut bounds what tmux is allowed to say here, for the reason
// term's own bound exists: this is another program's output on its way to
// a reader's screen. An option's value is three bytes.
const tmuxMaxOut = 4 << 10

// capped is a buffer that stops, and tells the writer it did not: a tmux
// answering with a megabyte finishes rather than dying on a closed pipe,
// and what is past the bound is dropped.
type capped struct{ b []byte }

func (c *capped) Write(p []byte) (int, error) {
	if n := tmuxMaxOut - len(c.b); n > 0 {
		if n > len(p) {
			n = len(p)
		}
		c.b = append(c.b, p[:n]...)
	}
	return len(p), nil
}

func (c *capped) String() string { return string(c.b) }
