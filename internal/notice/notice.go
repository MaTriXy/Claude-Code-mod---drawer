// notice.go — a drawing that says why there is no drawing.
//
// The old answer to a fence that would not draw was to leave the source
// showing. That is honest and it is readable, and it is also silent about
// the one thing the reader wants: whether this is source because somebody
// asked for source, or because something failed. A window three columns
// too narrow and a graph with a typo in it looked identical.
//
// So the failure gets drawn too, over the source, in the same fence.

package notice

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/sureffi/drawer/internal/grid"
)

// noticeChrome is the border and padding a notice spends on itself.
const noticeChrome = 4

// Draw renders a bordered box carrying reason, sized for a w by h region.
// Returns nil when there is not enough room to say anything — a notice too
// small to read is worse than the source it replaced.
func Draw(reason string, w, h int) []string {
	if h < 3 || w < 24 {
		return nil
	}
	inner := w - noticeChrome
	if inner > 72 {
		inner = 72
	}
	body := wrapWords(reason, inner)
	if len(body) > h-2 {
		body = body[:h-2]
	}
	if len(body) == 0 {
		return nil
	}
	width := 0
	for _, l := range body {
		if n := grid.Cells(l); n > width {
			width = n
		}
	}
	const title = " no diagram "
	if n := grid.Cells(title); width < n {
		width = n
	}

	rows := make([]string, 0, len(body)+2)
	top := "╭" + title + strings.Repeat("─", width-grid.Cells(title)+2) + "╮"
	rows = append(rows, top)
	for _, l := range body {
		rows = append(rows, "│ "+l+strings.Repeat(" ", width-grid.Cells(l))+" │")
	}
	rows = append(rows, "╰"+strings.Repeat("─", width+2)+"╯")
	return rows
}

// wrapWords breaks a reason at spaces, measured in cells rather than
// bytes — the reasons carry × and box glyphs.
func wrapWords(s string, width int) []string {
	if width < 8 {
		return nil
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case grid.Cells(line)+1+grid.Cells(word) <= width:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// Reason says why a fence is not a picture, from the error that stopped
// it, in terms the reader can act on. Nothing is laid out again to find
// out: the error is what failed, and the drawing that failed is the one it
// is about.
//
// A deadline is said as one. A door that refused on the deadline has read
// nothing and has nothing to say about the source, and reporting it as
// graphviz could not read this sends a reader hunting a typo in a fence
// that is fine.
//
// graphviz's own words for a syntax error carry a line number, and it is
// not the fence's: the parser counts on from what the process read
// before. Measured on go-graphviz v0.2.10, a dangling edge whose brace
// closes on line 3 is "syntax error in line 3 near '}'" read first and
// "in line 4" read after a graph that laid out; a hook asks graphviz about
// a fence line by line as it streams, so the number moved with where the
// deltas fell. It is dropped and the rest of the sentence kept.
//
// Anything else is the error's own first line: the errors a picture fails
// with are written to be read (pixel.Cut, drawPixels).
func Reason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "the layout ran out of time"
	}
	s := firstLine(err.Error())
	switch {
	case strings.HasPrefix(s, "syntax error"):
		return "graphviz could not read this: " + lineNumber.ReplaceAllString(s, "")
	case s == "no graph in source":
		return "no graph in this fence"
	}
	return s
}

// lineNumber is graphviz's "in line N", which is not the fence's line.
var lineNumber = regexp.MustCompile(` in line [0-9]+`)

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
