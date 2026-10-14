package fence

import (
	"strings"
	"testing"
)

// A fence labelled pikchr or svg is ours by its label, and emit is asked
// about it with st.Fence naming its language. dot and graphviz are a
// graph's, as before.
func TestAFenceIsDrawnInTheLanguageItsLabelNames(t *testing.T) {
	for _, c := range []struct{ open, tag string }{
		{"```pikchr", "pikchr"}, {"```svg", "svg"}, {"~~~SVG", "svg"}, {"```dot", "dot"}, {"```graphviz", "dot"},
	} {
		var st State
		asked := ""
		closer := c.open[:3]
		out := Stream(t.Context(), c.open+"\nbody\n"+closer+"\n", true, &st, func(string, int) []string {
			asked = st.Fence.Tag()
			return []string{"drawn"}
		})
		if asked != c.tag || out != "drawn\n" {
			t.Errorf("%s: drawn as %q, out %q", c.open, asked, out)
		}
	}
}

// pikchr cannot say a source is finished, so a ```pikchr fence is drawn at
// its closer and nowhere before it; a reply that ends without one gives
// the fence back as it came.
func TestAPikchrIsDrawnAtItsCloser(t *testing.T) {
	var st State
	drew := 0
	emit := func(string, int) []string { drew++; return []string{"drawn"} }
	if out := Stream(t.Context(), "```pikchr\nbox \"a\"\narrow\n", false, &st, emit); out != "" || drew != 0 {
		t.Fatalf("drawn before its closer: %q, %d", out, drew)
	}
	if out := Stream(t.Context(), "box \"b\"\n```\nafter\n", true, &st, emit); out != "drawn\nafter\n" || drew != 1 {
		t.Errorf("at its closer: %q, %d", out, drew)
	}

	var cut State
	in := "```pikchr\nbox \"a\"\narrow\n"
	if out := Stream(t.Context(), in, true, &cut, emit); out != in {
		t.Errorf("a pikchr cut off was not given back: %q", out)
	}
}

// An svg is finished when its root element closes, and is drawn there, as
// a graph is when graphviz reads it: the closer that follows is owed to
// the drawing.
func TestAnSVGIsDrawnWhenItsRootCloses(t *testing.T) {
	var st State
	var src string
	emit := func(s string, _ int) []string { src = s; return []string{"drawn"} }
	deltas := []string{"```svg\n<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"10\" height=\"10\">\n", "<rect width=\"4\" height=\"4\"/>\n", "</svg>\n", "```\nafter\n"}
	var out strings.Builder
	for i, d := range deltas {
		got := Stream(t.Context(), d, i == len(deltas)-1, &st, emit)
		if i < 2 && got != "" {
			t.Fatalf("delta %d drew an svg still open: %q", i, got)
		}
		out.WriteString(got)
	}
	if out.String() != "drawn\nafter\n" || !strings.HasSuffix(src, "</svg>") {
		t.Errorf("out %q, source %q", out.String(), src)
	}
}

// Finished is one element, closed, and nothing after it but space.
func TestWholeElement(t *testing.T) {
	for src, want := range map[string]bool{
		"<svg></svg>":                true,
		"<svg>\n<g/>\n</svg>\n \n":   true,
		"<!-- a --><svg/><!-- b -->": true,
		"<svg><g></svg>":             false,
		"<svg>":                      false,
		"<svg/>text":                 false,
		"<svg/><svg/>":               false,
		"":                           false,
	} {
		if got := wholeElement(src); got != want {
			t.Errorf("%q: %v, want %v", src, got, want)
		}
	}
}
