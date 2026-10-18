// run.go — what one run of the binary knows: where claude is drawing, and
// what the terminal answered when asked.
//
// Built once, in Main, and filled out again in runHook when the payload
// names its session, then carried down by value. Nothing below reads a
// package global and nothing below can write one, which is why a law can
// stand a run up with a literal instead of saving a variable and putting
// it back.

package drawer

import (
	"context"

	"github.com/sureffi/drawer/internal/pixel"
	"github.com/sureffi/drawer/internal/term"
)

type run struct {
	at   place     // where claude is drawing: what a fence becomes is read from it
	geom term.Geom // a cell in pixels, where the terminal reported one
	term string    // the terminal's name, for -doctor
	tty  string    // where a picture is written: claude's terminal, set in runHook; a replay's stand-in
	sess string    // Claude Code's session id: the ledger's key
	tee  string    // -hooktee / DRAWER_TEE

	mux *pixel.Tmux // the multiplexer a picture has to get past; nil where there is none

	theme *inForce // the theme, derived when the first picture asks
}

// newRun is the run main hands down. The terminal's name is asked here, on
// every door, though only -doctor prints it: under tmux the walk that
// names it is the walk that finds every level of tmux, and the
// multiplexer read in the next breath is built from that walk. The place
// is read in the same breath: claude's environment and where its output
// goes, the same on every door. The theme arrives whole, because main is
// where -theme was read and where it was found unreadable.
//
// This is the one place the name is asked for, and it is asked once: under
// tmux the answer costs a fork and a socket round-trip a level. The
// context is why the ask is here and not earlier — the deadline has to
// exist before somebody else's program is run against it.
func newRun(ctx context.Context, tee string, th *inForce) run {
	name := term.Name(ctx)
	return run{at: readPlace(), term: name, mux: pixel.Multiplexer(), tee: tee, theme: th}
}

// place is where claude is drawing, as far as a picture is concerned: the
// facts what a fence becomes is read from, read once, in newRun.
type place struct {
	tty    bool      // claude's stdout is a terminal: term.ToTerminal
	tmux   bool      // a tmux is between claude and the terminal: TMUX
	screen bool      // GNU screen is: STY
	mosh   bool      // mosh is: term.Mosh
	bg     bool      // claude is a background job's worker: term.Background
	forced bool      // CLAUDE_CODE_FORCE_TERMINAL_IMAGES is set: term.Forced
	module bool      // the hooks module draws claude's live turn: term.Module
	watch  term.View // a background job's viewers: term.Watching; read only where bg
}

// readPlace reads the facts. A variable, so that a law stands a run in the
// place it names: go test runs under the go command, whose stdout is a
// terminal at home and a pipe on CI, and a law that read it would send
// pictures into the developer's window. It is read after term.Name, whose
// walk finds the tmux client mosh would be above.
var readPlace = func() place {
	at := place{
		tty:    term.ToTerminal(),
		tmux:   term.Tmux(),
		screen: term.Screen(),
		mosh:   term.Mosh(),
		bg:     term.Background(),
		forced: term.Forced(),
		module: term.Module(),
	}
	if at.bg {
		at.watch = term.Watching()
	}
	return at
}

// probe asks the window how big it is. The columns come back, and where
// they came from; the cell's pixel size lands in the run. Where the
// terminal names no cell size the geometry is zero, and a picture is cut
// for pixel.AssumedCell.
func (r *run) probe() (int, term.WidthFrom) {
	cols, g, from := term.Size()
	r.geom = g
	return cols, from
}

// form is what a fence becomes. Nobody asks for one: the place decides
// (hookForm, elementForm). The zero value is source, so a run nobody
// filled in leaves every fence as it arrived.
//
//	source   the fence as it arrived: there is no screen to draw on
//	picture  graphviz's own picture, in kitty's placeholder cells from the
//	         hook, as Claude Code's Image from the module
//	module   no drawing from the hook: the fence left as it arrived, for
//	         the hooks module to draw as Claude Code's Image
//	glyphs   box drawing, where no picture reaches (wall.go)
type form uint8

const (
	formSource form = iota
	formPicture
	formModule
	formGlyphs
)

func (f form) String() string {
	switch f {
	case formPicture:
		return "picture"
	case formModule:
		return "module"
	case formGlyphs:
		return "glyphs"
	}
	return "source"
}
