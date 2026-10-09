// notice_test.go — laws for the notice: it says why, in the room it has,
// and where there is no room it says nothing at all.

package notice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/goccy/go-graphviz"
	"github.com/goccy/go-graphviz/cgraph"
	"github.com/sureffi/drawer/internal/grid"
	"github.com/sureffi/drawer/internal/layout"
)

// A source that will not draw says why, in the room it has: the reason
// is the error that stopped the picture, said for a reader.
func TestAFenceThatWillNotDrawSaysWhy(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"a deadline", context.DeadlineExceeded, "the layout ran out of time"},
		{"a deadline, wrapped", fmt.Errorf("cut: %w", context.Canceled), "the layout ran out of time"},
		{"no graph", errors.New("no graph in source"), "no graph in this fence"},
		{"the picture's own words", errors.New("3 columns is too narrow for a picture; it takes 4\nmore"), "3 columns is too narrow for a picture; it takes 4"},
	} {
		got := Reason(c.err)
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		rows := Draw(got, 40, 8)
		if rows == nil {
			t.Fatalf("%s: nothing drawn, and the reader learns nothing", c.name)
		}
		for _, r := range rows {
			if grid.Cells(r) > 40 {
				t.Fatalf("%s: notice is %d cells wide in 40 columns: %q", c.name, grid.Cells(r), r)
			}
		}
	}
}

// graphviz numbers a syntax error's line by what the process parsed
// before, not by the fence: the same source says line 3 read first and
// line 4 read after a graph that laid out, measured here, and a hook asks
// graphviz about a fence line by line as it streams. The number goes, and
// the words stay.
func TestASyntaxErrorCarriesNoLineNumber(t *testing.T) {
	const broken = "digraph {\n  a -> \n}\n"
	door := func(src string) error {
		return layout.Door(t.Context(), src, func(context.Context, *graphviz.Graphviz, *cgraph.Graph) error { return nil })
	}
	first := door(broken)
	if err := door("digraph {\n a -> b\n}\n"); err != nil {
		t.Fatal(err)
	}
	after := door(broken)
	if first == nil || after == nil {
		t.Fatal("graphviz read a graph with a dangling edge")
	}
	if first.Error() == after.Error() {
		t.Logf("graphviz said %q both times; the line did not drift on this build", first)
	}
	a, b := Reason(first), Reason(after)
	if a != b {
		t.Errorf("the same source gave %q and %q", a, b)
	}
	if !strings.HasPrefix(a, "graphviz could not read this: syntax error") || strings.Contains(a, "line") {
		t.Errorf("the reason is %q", a)
	}
}

// A notice too small to read is worse than the source it would cover, so
// there is a floor below which nothing is drawn at all.
func TestATinyRegionKeepsItsSource(t *testing.T) {
	if rows := Draw("needs 44 columns, this window has 12", 12, 6); rows != nil {
		t.Fatalf("drew a notice into 12 columns: %q", rows)
	}
	if rows := Draw("needs 44 columns", 60, 2); rows != nil {
		t.Fatalf("drew a notice into 2 rows: %q", rows)
	}
}
