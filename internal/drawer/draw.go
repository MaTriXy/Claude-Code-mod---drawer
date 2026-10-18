// draw.go — the hook draws, and hands CC a finished picture.
//
// This is the whole output path. A ```dot fence goes
// in; what comes back is a fence labelled text holding the drawing, and CC
// lays it out as ordinary code-block text: leading spaces kept, ANSI colour
// kept, every unusual glyph kept. All of that was measured through the
// display wire on CC 2.1.257 before this file was written, and the shape
// below is exactly what survived.
//
// The fence is labelled text. Claude Code 2.1.280 and later colours a
// fence that names no language like inline code: every run that is not a
// space, in its `permission` colour, over whatever the rows asked for —
// measured on 2.1.283, the dim structure and the uncoloured labels of a
// glyph drawing came out in that colour, and only the strokes a graph
// coloured kept theirs. A fence that names a language goes to the
// highlighter instead, and `text` is a language it knows and colours
// nothing in: the rows come out as they went in.
//
// What a fence becomes is the place's (hookForm): a picture wherever one
// reaches; box drawing where none does (wall.go); the fence as it arrived
// where there is no screen; and wherever the module draws the live turn —
// the main thread outside tmux with its mark (term.Module), a background
// job forced to draw Images — the fence left for the module. A picture that fails for a reason a
// picture cannot fix — a DOT syntax error, the deadline, a tmux pane that
// will not pass it — is a notice over the source, in the same fence, where
// the notice fits: notice.Draw wants 24 columns. Box drawing does not stand
// in for it.
//
// A drawing the hook made cannot be right after a resize: CC keeps what a
// hook returned and re-wraps it without asking again. So where the module
// draws — a picture reaches the screen and the module left its mark — the
// hook steps aside on the main thread too, and the module's Image is laid
// out again at each width. Behind tmux the hook still draws the live turn,
// and that drawing shreds narrower and comes back when the window does.

package drawer

import (
	"context"
	"strings"

	"github.com/sureffi/drawer/internal/notice"
	"github.com/sureffi/drawer/internal/term"
)

// drawBlock turns one graph's source into the rows that replace its
// fence, or nil to leave the fence exactly as it arrived (drawFence).
func (r run) drawBlock(ctx context.Context, src string, width int) []string {
	return r.drawFence(ctx, "dot", src, width)
}

// drawFence turns one fence source, in the language its tag names, into
// the rows that replace it, or nil to leave the fence exactly as it
// arrived. A picture that will not draw still says why: the notice rides
// above the source, so a typo and a narrow window stop looking alike.
// SVG has no box drawing (pixel's svg.go), so behind the wall an svg is
// that notice too.
func (r run) drawFence(ctx context.Context, tag, src string, width int) []string {
	if width <= 0 {
		width = 100
	}
	switch r.hookForm() {
	case formSource, formModule:
		return nil
	case formGlyphs:
		if tag != "dot" {
			if rows := noticeOver(noGlyphs, src, width); rows != nil {
				return fenced(rows)
			}
			return nil
		}
		if rows, _ := glyphRows(ctx, src, width); rows != nil {
			return fenced(rows)
		}
		return nil
	}
	rows, err := r.drawPixels(ctx, tag, src, width)
	if err != nil {
		rows = noticeOver(notice.Reason(err), src, width)
	}
	if rows == nil {
		return nil
	}
	return fenced(rows)
}

// noticeOver is the notice that says why, with the source under it, or nil
// where not even a notice fits. One fence in, one fence out is the law the
// oracle holds the wire to, so the two share the fence: a reader gets both
// the reason and the DOT it was about.
func noticeOver(reason, src string, width int) []string {
	box := notice.Draw(reason, width, 8)
	if box == nil {
		return nil
	}
	rows := append(box, "")
	return append(rows, strings.Split(strings.TrimSuffix(src, "\n"), "\n")...)
}

// noGlyphs is why an svg is its source behind the wall: there is no
// picture here, and SVG has no box drawing.
const noGlyphs = "no picture reaches this screen, and svg has no box drawing"

// The fence a drawing is handed back in: opened as text, closed bare.
const (
	fenceOpen = "```text"
	fenceTick = "```"
)

// fenced wraps rows in the fence: verbatim, monospace, no caption.
func fenced(rows []string) []string {
	out := make([]string, 0, len(rows)+2)
	out = append(out, fenceOpen)
	out = append(out, rows...)
	out = append(out, fenceTick)
	return out
}

// hookForm answers what the display hook makes of a fence. The place
// decides, and nothing about the terminal itself does: drawer is for kitty
// and ghostty, and a cell size the terminal did not name is cut for
// pixel.AssumedCell, which both of them fit into the box keeping its
// aspect.
//
//	stdout not the terminal                  source
//	GNU screen, or mosh                      glyphs
//	the main thread:
//	  the module draws, no tmux              module
//	  otherwise                              picture
//	a background job:
//	  images forced                          module
//	  a viewer behind tmux, screen or mosh   glyphs
//	  nobody watching                        glyphs
//	anything else                            picture
//
// A stdout that is not the terminal is `claude -p > file` or a pipe: the
// escape and the placeholders would be written into the file where the
// source was (measured, 2.1.293), and a pipe is text for a program, so the
// fence stays as the model wrote it. Under screen drawer has no
// passthrough to wrap the escape in, and mosh passes none (term.Mosh).
// tmux in front of claude is not on the table: its wire is asked about in
// drawPixels, and a closed one is a notice there.
//
// On the main thread the module draws where it left its mark and Claude
// Code draws its Image: no tmux, and screen and mosh are glyphs above. Its
// Image is laid out again at every width, where the hook's drawing is
// re-wrapped. Where no module left a mark — a build that loads none, a
// session that is not interactive, a plugin installed mid-session — the
// hook draws the live turn as before, and behind tmux it draws it too.
//
// A background job is a worker on a pty CC's bg-pty-host owns, and
// `claude attach` copies its bytes to a window. Measured 2026-10-08, CC
// 2.1.293, kitty 0.48.2: the hook's picture draws live there and is a
// blank box after attaching from a fresh window, which never saw the
// escape; CC's own Image, forced, draws in the attached window and is sent
// again on a fresh attach. So where CC is forced to draw one, the hook
// leaves every fence as it arrived, whoever is watching, and the module
// draws it: an Image, or the glyphs for a viewer no Image reaches
// (elementForm). Not forced, CC draws no Image in a job and the hook's
// picture is the one there is, for whoever is watching as it streams;
// with nobody watching it is a blank box for everyone who attaches later,
// and the glyphs are drawn instead. Neither route reaches a viewer behind
// tmux, screen or mosh: the worker cannot see that viewer's tmux to wrap
// for it, and CC writes its Image bare, which tmux eats into its status
// line (measured, 2.1.293, tmux 3.7c). There the glyphs are drawn too.
//
// The viewers come and go while a reply streams, and every delta is a
// process of its own that reads them again (term.Watching). So the
// viewers decide nothing until a fence is drawn: a forced job's form does
// not read them at all, and every form that does holds the fence the same
// way and is asked when it closes. A form that turned from held to left
// mid-fence would drop the text held so far. A window that attaches after
// the hook drew is not asked about.
//
// Everything the judgement needs is in the place, so it can be read — and
// tested — without a terminal anywhere near it.
func hookForm(at place) form {
	switch {
	case !at.tty:
		return formSource
	case at.screen, at.mosh:
		return formGlyphs
	case !at.bg && at.module && !at.tmux:
		return formModule
	case !at.bg:
		return formPicture
	case at.forced:
		return formModule
	case at.watch == term.ViewBehind, at.watch == term.ViewNobody:
		return formGlyphs
	}
	return formPicture
}

func (r run) hookForm() form {
	return hookForm(r.at)
}
