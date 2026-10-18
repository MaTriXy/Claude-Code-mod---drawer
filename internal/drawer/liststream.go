// liststream.go — a list drawn in the live turn, as it streams.
//
// The -list door draws a list for the hooks module, which is asked only
// once a message is complete (measured 2026-10-18, CC 2.1.302). So the
// display hook draws it as the reply streams: each item, once it is whole,
// as the rows the door makes, in a ```text fence that stays open until
// the list ends, the spans' styles written as SGR. The transcript keeps
// the markdown; at the message's end the module draws the list again from
// it, at the width there is then (hooks/render.tsx).
//
// It runs on what the fence transducer displays, so a fence it meets is
// one the reader sees: passed through at the margin, lines quoting a
// marker included, and inside an item the end of the drawing: the rows
// already on screen close and the rest of the list goes on as it came.
//
// A list is cut as the module cuts one (cutLists): it opens at a marker
// and holds further markers, continuation lines indented two or more, and
// blank lines a later list line reclaims; anything else ends it, and the
// blank lines before that go back as they came. An item is whole at the
// next marker, at a blank line, or where the list ends. The rows of the
// items so far are the first rows of the items after (listLevel), so each
// whole item adds its rows under the ones on screen.

package drawer

import (
	"strconv"
	"strings"

	"github.com/sureffi/drawer/internal/theme"
)

// listState is what one delta's process leaves the next about a list.
type listState struct {
	Carry   string   `json:"carry,omitempty"`   // an incomplete line
	Fence   string   `json:"fence,omitempty"`   // the run of a fence passing through
	In      bool     `json:"in,omitempty"`      // a list is being read
	Spoiled bool     `json:"spoiled,omitempty"` // a fence inside an item: the rest as it came
	Held    []string `json:"held,omitempty"`    // lines of the list not drawn yet, newlines kept
	Block   []string `json:"block,omitempty"`   // lines of the list drawn
	Rows    int      `json:"rows,omitempty"`    // rows on screen
	Open    bool     `json:"open,omitempty"`    // the ```text fence is open
}

// listsHere says the hook draws lists: where it draws pictures on the main
// thread outside tmux, the place the module draws them again at the end.
// Behind tmux, in a job, and behind the wall no module redraws them, and a
// list there is Claude Code's.
func (r run) listsHere() bool {
	return r.hookForm() == formPicture && !r.at.bg && !r.at.tmux
}

// streamLists is the list transducer: one stretch of displayed text in,
// what is shown in its place out. draw lays out a list's lines as rows.
func streamLists(text string, final bool, ls *listState, draw func([]string) []string) string {
	var out strings.Builder
	ls.Carry += text
	for {
		i := strings.IndexByte(ls.Carry, '\n')
		var line string
		switch {
		case i >= 0:
			line, ls.Carry = ls.Carry[:i+1], ls.Carry[i+1:]
		case final && ls.Carry != "":
			line, ls.Carry = ls.Carry, ""
		default:
			if final {
				ls.end(&out, draw)
			}
			return out.String()
		}
		ls.line(line, &out, draw)
	}
}

// line takes one whole line.
func (ls *listState) line(raw string, out *strings.Builder, draw func([]string) []string) {
	t := strings.TrimRight(raw, "\r\n")
	if ls.Fence != "" {
		out.WriteString(raw)
		if closesFence(ls.Fence, t) {
			ls.Fence = ""
		}
		return
	}
	if !ls.In {
		if run := fenceRun(t); run != "" {
			ls.Fence = run
			out.WriteString(raw)
			return
		}
		if listMarker.MatchString(t) {
			ls.In, ls.Held = true, []string{raw}
			return
		}
		out.WriteString(raw)
		return
	}
	blank := strings.TrimSpace(t) == ""
	marker := listMarker.MatchString(t)
	inside := leading(t) >= 2
	if ls.Spoiled {
		if blank || marker || inside {
			out.WriteString(raw)
			ls.Fence = fenceRun(t)
			return
		}
		*ls = listState{}
		ls.line(raw, out, draw)
		return
	}
	switch {
	case blank:
		ls.Held = append(ls.Held, raw)
		ls.flush(out, draw)
	case fenceRun(t) != "" && inside:
		ls.spoil(raw, fenceRun(t), out)
	case marker:
		ls.flush(out, draw)
		ls.Held = append(ls.Held, raw)
	case inside:
		ls.Held = append(ls.Held, raw)
	default:
		ls.end(out, draw)
		ls.line(raw, out, draw)
	}
}

// flush draws the whole items held: every line up to the last that is not
// blank. The blank lines after it wait for what comes next.
func (ls *listState) flush(out *strings.Builder, draw func([]string) []string) {
	n := len(ls.Held)
	for n > 0 && strings.TrimSpace(ls.Held[n-1]) == "" {
		n--
	}
	if n == 0 {
		return
	}
	ls.Block = append(ls.Block, ls.Held[:n]...)
	ls.Held = append([]string(nil), ls.Held[n:]...)
	lines := make([]string, len(ls.Block))
	for i, l := range ls.Block {
		lines[i] = strings.TrimRight(l, "\r\n")
	}
	rows := draw(lines)
	if len(rows) <= ls.Rows {
		return
	}
	if !ls.Open {
		out.WriteString(fenceOpen + "\n")
		ls.Open = true
	}
	for _, row := range rows[ls.Rows:] {
		out.WriteString(row + "\n")
	}
	ls.Rows = len(rows)
}

// end ends the list: its last items drawn, the fence closed, the blank
// lines after it as they came.
func (ls *listState) end(out *strings.Builder, draw func([]string) []string) {
	if ls.In && !ls.Spoiled {
		ls.flush(out, draw)
		if ls.Open {
			out.WriteString(fenceTick + "\n")
		}
		for _, h := range ls.Held {
			out.WriteString(h)
		}
	}
	carry := ls.Carry
	*ls = listState{Carry: carry}
}

// spoil gives a list with a fence inside an item back as it came, from the
// item the fence is in: the rows on screen close, and the rest of the list
// streams through.
func (ls *listState) spoil(raw, run string, out *strings.Builder) {
	if ls.Open {
		out.WriteString(fenceTick + "\n")
	}
	for _, h := range ls.Held {
		out.WriteString(h)
	}
	out.WriteString(raw)
	carry := ls.Carry
	*ls = listState{Carry: carry, In: true, Spoiled: true, Fence: run}
}

// fenceRun is the run that opens a fence on this line, or "": the module's
// openerOf, where a backtick run with a backtick after it is no fence.
func fenceRun(line string) string {
	m := listFence.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	if m[1][0] == '`' && strings.Contains(strings.TrimLeft(line, " \t")[len(m[1]):], "`") {
		return ""
	}
	return m[1]
}

// listInks is the list's paint in the hook: the theme file's where one
// read, Claude Code's own where none was named.
func (r run) listInks() inks {
	if r.theme != nil && r.theme.file != "" && r.theme.readErr == nil {
		return listInks(r.theme.th)
	}
	return listInks(nil)
}

// listDrawing is the draw the hook hands streamLists: the door's rows at
// the window's width, each written as SGR runs.
func listDrawing(width int, pen inks) func([]string) []string {
	return func(lines []string) []string {
		rows := listLevel(lines, nil, width, pen)
		out := make([]string, len(rows))
		for i, row := range rows {
			out[i] = sgrRow(row)
		}
		return out
	}
}

// sgrRow writes one row of spans as text with escapes: the styles the
// module draws a Text in, each turned off after its run. A colour Claude
// Code names is written as the hex of the theme in force.
func sgrRow(row []span) string {
	var b strings.Builder
	for _, s := range row {
		var on, off []string
		if s.Bold {
			on, off = append(on, "1"), append(off, "22")
		}
		if s.Dim {
			on, off = append(on, "2"), append(off, "22")
		}
		if s.Italic {
			on, off = append(on, "3"), append(off, "23")
		}
		if s.Strike {
			on, off = append(on, "9"), append(off, "29")
		}
		if c := sgrColour(s.Color); c != "" && strings.TrimSpace(s.Text) != "" {
			on, off = append(on, c), append(off, "39")
		}
		if len(on) == 0 {
			b.WriteString(s.Text)
			continue
		}
		b.WriteString("\x1b[" + strings.Join(on, ";") + "m" + s.Text + "\x1b[" + strings.Join(off, ";") + "m")
	}
	return b.String()
}

// sgrColour is a span's colour as SGR's 38;2;r;g;b, or "" for the terminal's
// own text.
func sgrColour(c string) string {
	if c == "suggestion" {
		c = theme.Suggestion()
	}
	if len(c) != 7 || c[0] != '#' {
		return ""
	}
	v, err := strconv.ParseUint(c[1:], 16, 32)
	if err != nil {
		return ""
	}
	return "38;2;" + strconv.Itoa(int(v>>16)) + ";" + strconv.Itoa(int(v>>8&0xff)) + ";" + strconv.Itoa(int(v&0xff))
}
