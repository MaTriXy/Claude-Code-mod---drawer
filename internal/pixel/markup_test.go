package pixel

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/sureffi/drawer/internal/term"
	"github.com/sureffi/drawer/internal/theme"
)

// pikchr draws in black; drawer puts its black in the theme, type in the
// text colour and every other line in the stroke, and leaves a colour the
// source named as it was named.
func TestAPikchrStandsInTheTheme(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	th, err := theme.Parse(t.Context(), `node [color="#d77757", fontcolor="#ffffff"]`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Markup(t.Context(), th, TagPikchr, "box \"a\"; arrow; circle \"b\" color red")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m, black) || !strings.Contains(m, "stroke:#d77757") || !strings.Contains(m, `fill="#ffffff"`) || !strings.Contains(m, "rgb(255,0,0)") {
		t.Errorf("not in the theme:\n%s", m)
	}
	if _, err := Markup(t.Context(), th, TagPikchr, "box \"a\"; arrow nowhere"); err == nil || !strings.HasPrefix(err.Error(), "pikchr could not read this") {
		t.Errorf("a typo said %v", err)
	}
}

// Markup is cut so medium type is one glyph a cell: a picture is its
// width over cssGlyph in columns, fewer where the window is narrower, and
// painted at exactly those columns.
func TestMarkupIsCutToItsType(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="480" height="96"><rect width="480" height="96" fill="#264"/></svg>`
	geom := term.Geom{CellW: 10, CellH: 20}
	for _, c := range []struct{ width, cols, rows int }{{100, 50, 5}, {20, 20, 2}} {
		b, p, err := CutMarkup(t.Context(), nil, TagSVG, src, c.width, geom)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if p.Cols != c.cols || p.Rows != c.rows || cfg.Width != c.cols*geom.CellW || p.Tag != TagSVG {
			t.Errorf("width %d: %dx%d cells, %d px, tag %q", c.width, p.Cols, p.Rows, cfg.Width, p.Tag)
		}
	}
	if _, _, err := CutMarkup(t.Context(), nil, TagSVG, "<svg><rect", 100, geom); err == nil || !strings.HasPrefix(err.Error(), "the SVG could not be read") {
		t.Errorf("a broken SVG said %v", err)
	}
}

// The same text in two languages is two pictures, and a graph's id is
// what it always was.
func TestAPicturesIDNamesItsLanguage(t *testing.T) {
	g := Picture{Src: "x", Cols: 4, Rows: 2}
	if g.ID() != ImageID("x", 4, 2) {
		t.Error("a graph's id moved")
	}
	if a, b := (Picture{Src: "x", Cols: 4, Rows: 2, Tag: TagSVG}).ID(), (Picture{Src: "x", Cols: 4, Rows: 2, Tag: TagPikchr}).ID(); a == b || a == g.ID() {
		t.Error("two languages share a name")
	}
}
