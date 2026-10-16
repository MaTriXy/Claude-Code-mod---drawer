// list_test.go — laws for the -list door: the rail on every row, the
// styles read out of the inline markdown, and the addresses that may ride
// a span.

package drawer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// listed lays a block out at the width with no ancestors, the pen
// dark's subtle; which pen Main picks is the door law's below.
func listed(t *testing.T, src string, width int) [][]span {
	t.Helper()
	return listLevel(strings.Split(src, "\n"), nil, width, inks{rail: "#505050", code: "suggestion"})
}

func rowText(row []span) string {
	var b strings.Builder
	for _, s := range row {
		b.WriteString(s.Text)
	}
	return b.String()
}

// The rail is the law: every row of the level begins with the hairline,
// a wrapped item's continuations included, and a nested level carries its
// ancestors' rails in front of its own.
func TestListRailStandsOnEveryRow(t *testing.T) {
	rows := listed(t, "- one two three four five six seven eight nine ten\n  - deep\n- next", 30)
	if len(rows) < 4 {
		t.Fatalf("got %d rows; want the item wrapped past one, the deep item and the next", len(rows))
	}
	deep := 0
	for i, row := range rows {
		if len(row) == 0 || row[0].Text != rail {
			t.Fatalf("row %d %q does not begin with the rail", i, rowText(row))
		}
		if row[0].Color != "#505050" {
			t.Fatalf("row %d rail is %q; want dark's subtle", i, row[0].Color)
		}
		if len(row) > 1 && row[1].Text == rail {
			deep++
			if !strings.Contains(rowText(row), "deep") {
				t.Fatalf("row %d carries two rails without the deep item: %q", i, rowText(row))
			}
		}
	}
	if deep != 1 {
		t.Fatalf("%d rows carry two rails; want the one deep row", deep)
	}
}

// A wrapped row hangs past its marker: the text column is the same on
// every row of the item.
func TestListWrapHangsPastTheMarker(t *testing.T) {
	rows := listed(t, "- alpha beta gamma delta epsilon zeta eta theta", 24)
	if len(rows) < 2 {
		t.Fatalf("got %d rows; want a wrap", len(rows))
	}
	if !strings.HasPrefix(rowText(rows[0]), rail+bullet+" alpha") {
		t.Fatalf("first row is %q", rowText(rows[0]))
	}
	if !strings.HasPrefix(rowText(rows[1]), rail+"  ") {
		t.Fatalf("second row is %q; want the hang", rowText(rows[1]))
	}
}

// Inline markdown becomes the spans' own styles; the markup characters
// are spent.
func TestListInlineStyles(t *testing.T) {
	rows := listed(t, "- a **bold** and `code` and ~~gone~~ and *lean* end", 100)
	if len(rows) != 1 {
		t.Fatalf("got %d rows; want 1", len(rows))
	}
	var bold, code, strike, italic bool
	for _, s := range rows[0] {
		bold = bold || (s.Bold && s.Text == "bold")
		code = code || (s.Color == "suggestion" && s.Text == "code")
		strike = strike || (s.Strike && s.Text == "gone")
		italic = italic || (s.Italic && s.Text == "lean")
	}
	if !bold || !code || !strike || !italic {
		t.Fatalf("styles missing in %+v", rows[0])
	}
	if text := rowText(rows[0]); strings.ContainsAny(text, "*`~") {
		t.Fatalf("markup left in %q", text)
	}
}

// A link rides its span as the address the module draws a Link from; an
// address the engine's validator would refuse stays in the text instead,
// because a bad href costs the whole tree.
func TestListLinks(t *testing.T) {
	rows := listed(t, "- see [docs](https://example.com/d) and [bad](javascript:x)", 100)
	if len(rows) != 1 {
		t.Fatalf("got %d rows; want 1", len(rows))
	}
	var linked bool
	for _, s := range rows[0] {
		if s.Href == "https://example.com/d" && s.Text == "docs" {
			linked = true
		}
		if s.Href != "" && s.Href != "https://example.com/d" {
			t.Fatalf("an unsafe address rides a span: %+v", s)
		}
	}
	if !linked {
		t.Fatalf("no linked span in %+v", rows[0])
	}
	if !strings.Contains(rowText(rows[0]), "bad (javascript:x)") {
		t.Fatalf("the unsafe link's text is gone from %q", rowText(rows[0]))
	}
}

// A fence inside an item is literal: its lines dim, a marker inside it
// never an item of its own.
func TestListFenceInsideAnItemIsLiteral(t *testing.T) {
	rows := listed(t, "- flow:\n  ```text\n  - not a marker\n  ```\n- done", 60)
	var fenced, dashed int
	for _, row := range rows {
		text := rowText(row)
		if strings.Contains(text, "- not a marker") {
			fenced++
			if last := row[len(row)-1]; !last.Dim {
				t.Fatalf("the fence's line is not dim: %+v", row)
			}
		}
		if strings.HasPrefix(text, rail+bullet+" ") {
			dashed++
		}
	}
	if fenced != 1 {
		t.Fatalf("the fence's line appears %d times", fenced)
	}
	if dashed != 2 {
		t.Fatalf("%d items; want flow: and done alone", dashed)
	}
}

// The doors paint from the theme in force: a -theme file's graph
// fontcolor is the hairline, its node fill the block rail, and a leading
// ~/ is the reader's home — the three edges a dotfiles theme stands on,
// where settings.json's env is literal and the tree is shared across
// usernames.
func TestListDoorsSpeakTheThemeFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DRAWER_THEME", "")
	rice := "graph [fontcolor=\"#6fe3d6\"]\nnode [fillcolor=\"#0b1419\"]\n"
	if err := os.WriteFile(filepath.Join(home, "arch.dot"), []byte(rice), 0o644); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.CreateTemp(t.TempDir(), "list-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.WriteString("- a\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	was := os.Stdin
	os.Stdin = stdin
	defer func() { os.Stdin = was }()

	out := captured(t)
	if code := Main([]string{"-list", "-cols", "60", "-theme", "~/arch.dot"}); code != 0 {
		t.Fatalf("-list exited %d", code)
	}
	var el element
	if err := json.Unmarshal([]byte(out()), &el); err != nil {
		t.Fatal(err)
	}
	if len(el.Lines) == 0 || len(el.Lines[0]) == 0 || el.Lines[0][0].Color != "#6fe3d6" {
		t.Fatalf("the hairline is not the theme file's graph fontcolor: %+v", el.Lines)
	}

	out = captured(t)
	if code := Main([]string{"-rail", "-theme", filepath.Join(home, "arch.dot")}); code != 0 {
		t.Fatalf("-rail exited %d", code)
	}
	if said := out(); said != "#0b1419\n" {
		t.Fatalf("-rail said %q; want the theme file's node fill", said)
	}
}

// A blank line between items keeps the rail: the line runs the block's
// whole height, the way an editor draws a guide.
func TestListBlankRowsKeepTheRail(t *testing.T) {
	rows := listed(t, "- a\n\n- b", 40)
	if len(rows) != 3 {
		t.Fatalf("got %d rows; want item, blank, item", len(rows))
	}
	if len(rows[1]) != 1 || rows[1][0].Text != rail {
		t.Fatalf("the blank row is %+v; want the rail alone", rows[1])
	}
}
