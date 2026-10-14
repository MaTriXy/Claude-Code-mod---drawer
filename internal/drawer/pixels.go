// pixels.go — real pixels from inside the hook.
//
// A program that owns the terminal's output can stream a picture's bytes
// through what it writes. A hook has no such stream: what it returns is text, and
// CC's display wire strips a graphics escape out of that text without a
// word — measured, the transmission simply was not there on the other
// side. The placeholder cells, on the other hand, ride through untouched:
// U+10EEEE with its diacritics and a 256-colour foreground came out byte
// for byte and counted as one column each.
//
// So the two halves of a picture travel by two different roads: the cells
// home through CC, the pixels down the parent's own tty — and, under tmux,
// through tmux's passthrough, which is the only door that wire has. The
// pixels go as bytes in the escape, one write(2) a chunk, so a terminal
// across ssh gets them and claude's own frames do not land inside one
// (pixel.Send).

package drawer

import (
	"context"
	"errors"

	"github.com/sureffi/drawer/internal/pixel"
)

// drawPixels is the picture: the rows that show it, or why there are none.
// hookForm has already read the place; what is left to fail is the cut,
// the tmux wire, and the write, and each says so in words a notice can
// carry.
func (r run) drawPixels(ctx context.Context, tag, src string, width int) ([]string, error) {
	png, p, err := r.cut(ctx, tag, src, width)
	if err != nil {
		return nil, err
	}
	id := p.ID()
	// tmux drops a passthrough nobody allowed, and a dropped picture looks
	// exactly like no picture: the cells arrive and stay empty. Ask for it
	// before the escape goes out, say so where a note can be read, and where
	// the answer is no, say that over the source: a block of blank rows says
	// nothing.
	//
	// The layout is done by now, so a deadline that passes from here on is
	// tmux's or the terminal's, and is said as theirs: notice.Reason would
	// say the layout ran out of time.
	note, through := r.mux.Allow(ctx)
	r.teeNote(note)
	if !through {
		if ctx.Err() != nil {
			return nil, errLateWire
		}
		return nil, errClosedWire
	}
	if !pixel.Send(ctx, r.tty, png, id, p.Cols, p.Rows, r.mux) {
		if ctx.Err() != nil {
			return nil, errLateSend
		}
		return nil, errUnsent
	}
	r.recordPicture(ctx, p)
	return pixel.PlaceholderRows(id, p.Cols, p.Rows), nil
}

// cut is the picture for a fence in its language: graphviz's for a
// graph, the markup painter's for pikchr and svg.
func (r run) cut(ctx context.Context, tag, src string, width int) ([]byte, pixel.Picture, error) {
	if tag == "dot" {
		return pixel.Cut(ctx, r.theme.get(ctx), src, width, r.geom)
	}
	return pixel.CutMarkup(ctx, r.theme.get(ctx), tag, src, width, r.geom)
}

// The ways a cut picture fails to reach the terminal.
var (
	errClosedWire = errors.New("tmux will not pass a picture from this pane; drawer -doctor says why")
	errLateWire   = errors.New("tmux did not answer in time")
	errUnsent     = errors.New("the terminal did not take the picture")
	errLateSend   = errors.New("the terminal did not take the picture in time")
)
