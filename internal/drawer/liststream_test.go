package drawer

import (
	"strings"
	"testing"
)

// stubRows stands in for the door: one row a line, so a law can read
// which lines a drawing stood for.
func stubRows(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "|" + l
	}
	return out
}

func streamed(chunks []string) string {
	var ls listState
	var b strings.Builder
	for i, c := range chunks {
		b.WriteString(streamLists(c, i == len(chunks)-1, &ls, stubRows))
	}
	return b.String()
}

// A list is its rows in one ```text fence, the prose around it as it came,
// the blank lines after it given back; a marker inside a fence is code; a
// fence inside an item gives the list back from that item on.
func TestAListIsDrawnInPlace(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"a list between prose",
			"intro\n- a\n  wraps\n- b\n\nafter\n",
			"intro\n```text\n|- a\n|  wraps\n|- b\n```\n\nafter\n"},
		{"a loose list, a level under",
			"- a\n\n- b\n  - c\n",
			"```text\n|- a\n|\n|- b\n|  - c\n```\n"},
		{"a marker in a fence",
			"```text\n- not a list\n```\n",
			"```text\n- not a list\n```\n"},
		{"a fence inside an item",
			"- a\n- b\n  ```text\n  - x\n  ```\n- c\nafter\n",
			"```text\n|- a\n```\n- b\n  ```text\n  - x\n  ```\n- c\nafter\n"},
		{"a message that ends in a list",
			"- a\n- b",
			"```text\n|- a\n|- b\n```\n"},
	} {
		if got := streamed([]string{c.in}); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// Where the deltas fell does not move a row: every cut of the stream in
// two shows what the whole did.
func TestAListIsTheSameWhereverTheDeltasFell(t *testing.T) {
	in := "say:\n- one **b**\n  two\n\n- three\n  - four\n\n```text\n- q\n```\n1. x\n2) y\nend"
	whole := streamed([]string{in})
	for i := 1; i < len(in); i++ {
		if got := streamed([]string{in[:i], in[i:]}); got != whole {
			t.Fatalf("cut at %d:\n got %q\nwant %q", i, got, whole)
		}
	}
}

// Each item is on screen once it is whole: at the next marker or a blank
// line, before the list ends.
func TestAnItemShowsWhenItIsWhole(t *testing.T) {
	var ls listState
	if got := streamLists("- a\n  more\n", false, &ls, stubRows); got != "" {
		t.Errorf("an item still open showed %q", got)
	}
	if got := streamLists("- b\n", false, &ls, stubRows); got != "```text\n|- a\n|  more\n" {
		t.Errorf("the next marker showed %q", got)
	}
	if got := streamLists("\n", false, &ls, stubRows); got != "|- b\n" {
		t.Errorf("a blank line showed %q", got)
	}
}

// The rows the hook writes are the door's, styles as SGR: a code span in
// the theme's suggestion colour, the bold marker, every style turned off
// after its run.
func TestTheRowsAreTheDoorsInSGR(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // Claude Code's dark theme, no custom one over it
	rows := listDrawing(80, inks{rail: "#505050", marker: "#d77757", code: "suggestion"})([]string{"- a `x` **b**"})
	if len(rows) != 1 {
		t.Fatalf("rows: %q", rows)
	}
	want := "  \x1b[1;38;2;215;119;87m▪ \x1b[22;39ma \x1b[38;2;177;185;249mx\x1b[39m \x1b[1mb\x1b[22m"
	if rows[0] != want {
		t.Errorf("row:\n got %q\nwant %q", rows[0], want)
	}
}
