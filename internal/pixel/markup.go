// markup.go — a picture that arrives as SVG: pikchr's, in the theme, or
// the model's own markup, as written.
//
// Two fences end in markup. A ```pikchr fence is a picture language whose
// answer is SVG (internal/pikchr); a ```svg fence is the SVG itself. One
// painter serves both: resvg, in wasm (internal/svg). Neither has a cells
// form — markup is not a graph box drawing could route — so behind the
// wall each is a notice over its source.
//
// The cut is cut.go's arithmetic on a picture measured in CSS pixels
// rather than graphviz's points. Markup sets its own type, so its size is
// read from its text: 16 CSS pixels of type, CSS's medium and what pikchr
// writes, is set one glyph a cell, and a picture is as many columns as its
// width over cssGlyph whatever the cell, fewer where the window or a
// ceiling says so. The ceilings are cut.go's: 255 cells and 4096 pixels a
// side, and a PNG of 2 MiB.
//
// pikchr draws in black on nothing: every stroke and every word is
// rgb(0,0,0) unless the source named a colour. Its markup is drawer's to
// theme, never the model's source: black type takes the theme's text
// colour and every other black its stroke, so a pikchr stands on the
// terminal's ground as a graph does. A colour the source named stays,
// black included, which is the one thing that cannot be told apart. An
// ```svg fence is painted as written: its colours are the model's.

package pixel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"math"
	"regexp"
	"strings"

	"github.com/sureffi/drawer/internal/pikchr"
	"github.com/sureffi/drawer/internal/svg"
	"github.com/sureffi/drawer/internal/term"
	"github.com/sureffi/drawer/internal/theme"
	"golang.org/x/image/font/gofont/gomono"
)

// The fences that end in markup, by their label. A graph's is "".
const (
	TagPikchr = "pikchr"
	TagSVG    = "svg"
)

// cssGlyph is how wide one glyph of medium type is, in CSS pixels: 16 px
// at Go Mono's advance.
const cssGlyph = 16 * pxAdvance

// Markup is what a fence draws as: pikchr's SVG in the theme, or an SVG
// as it came.
func Markup(ctx context.Context, th *theme.Theme, tag, src string) (string, error) {
	switch tag {
	case TagPikchr:
		out, err := pikchr.SVG(ctx, src)
		if err != nil {
			return "", err
		}
		return inTheme(out, th), nil
	case TagSVG:
		return src, nil
	}
	return "", fmt.Errorf("no painter for a %q fence", tag)
}

// black is pikchr's every unnamed colour, as it writes it.
const black = "rgb(0,0,0)"

// blackOrText is a <text> element's opening tag, or a black anywhere else.
var blackOrText = regexp.MustCompile(`<text\b[^>]*>|rgb\(0,0,0\)`)

// inTheme is pikchr's markup with its black in the theme: in a <text>
// tag the text colour, anywhere else the stroke. A theme that names
// neither in a form markup carries leaves it black.
func inTheme(markup string, th *theme.Theme) string {
	if th == nil {
		return markup
	}
	stroke, text := th.Stroke(), th.Text()
	return blackOrText.ReplaceAllStringFunc(markup, func(m string) string {
		if strings.HasPrefix(m, "<text") {
			if text == "" {
				return m
			}
			return strings.ReplaceAll(m, black, text)
		}
		if stroke == "" {
			return m
		}
		return stroke
	})
}

// markupFaces is what markup is set in: the theme's font file where it names
// one that reads, then Go Mono, which every family a face lacks falls to.
func markupFaces(th *theme.Theme) [][]byte {
	if th != nil {
		if path := fontFile(th.Face()); path != "" {
			if b := readFont(path); b != nil {
				return [][]byte{b, gomono.TTF}
			}
		}
	}
	return [][]byte{gomono.TTF}
}

// CutMarkup is Cut for a fence that ends in markup: the picture for a
// block of cells, and the cut that says how to draw it again. A picture
// heavier than MaxPNG is cut again fewer columns, as lighten does.
func CutMarkup(ctx context.Context, th *theme.Theme, tag, src string, width int, geom term.Geom) ([]byte, Picture, error) {
	if !geom.OK() {
		geom = AssumedCell
	}
	width = min(width, MaxCols)
	if width < minCols {
		return nil, Picture{}, fmt.Errorf("%d columns is too narrow for a picture; it takes %d", width, minCols)
	}
	if err := ctx.Err(); err != nil {
		return nil, Picture{}, err
	}
	markup, err := Markup(ctx, th, tag, src)
	if err != nil {
		return nil, Picture{}, err
	}
	fs := markupFaces(th)
	w, h, err := svg.Size(ctx, markup, fs...)
	if err != nil {
		return nil, Picture{}, err
	}
	cols := min(max(int(math.Ceil(w/cssGlyph)), minCols), width, MaxSide/geom.CellW)
	for {
		c, pw, ph, rows, err := markupBlock(w, h, cols, geom)
		if err != nil {
			return nil, Picture{}, err
		}
		b, err := paintMarkup(ctx, markup, pw, ph, fs)
		if err != nil {
			return nil, Picture{}, err
		}
		p := Picture{Src: src, Cols: c, Rows: rows, Geom: geom, Tag: tag}
		if len(b) <= MaxPNG {
			return b, p, nil
		}
		cols = min(c-1, int(float64(c)*math.Sqrt(float64(MaxPNG)/float64(len(b)))))
	}
}

// FitMarkup paints a markup picture again at the cut it was drawn at, in
// the theme in force: the ledger's repaint after a theme switch.
func FitMarkup(ctx context.Context, th *theme.Theme, p Picture) ([]byte, error) {
	markup, err := Markup(ctx, th, p.Tag, p.Src)
	if err != nil {
		return nil, err
	}
	fs := markupFaces(th)
	w, h, err := svg.Size(ctx, markup, fs...)
	if err != nil {
		return nil, err
	}
	c, pw, ph, rows, err := markupBlock(w, h, p.Cols, p.Geom)
	if err != nil {
		return nil, err
	}
	if c != p.Cols || rows != p.Rows {
		return nil, errors.New("the picture no longer fits its cut")
	}
	b, err := paintMarkup(ctx, markup, pw, ph, fs)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxPNG {
		return nil, fmt.Errorf("%d bytes of PNG; the ceiling is %d", len(b), MaxPNG)
	}
	return b, nil
}

// markupBlock is the block a w×h CSS-pixel picture stands in at no more
// than cols columns: the columns, the pixels it is painted at, and the
// rows they take. The width is whole columns; a picture too tall for
// MaxRows or MaxSide at that width is a column narrower, until it fits or
// is under minCols.
func markupBlock(w, h float64, cols int, geom term.Geom) (c, pw, ph, rows int, err error) {
	for c = cols; c >= minCols; c-- {
		pw = c * geom.CellW
		ph = max(int(math.Round(h*float64(pw)/w)), 1)
		rows = (ph + geom.CellH - 1) / geom.CellH
		if pw <= MaxSide && ph <= MaxSide && rows <= MaxRows {
			return c, pw, ph, rows, nil
		}
	}
	return 0, 0, 0, 0, fmt.Errorf("too tall for a picture: under %d columns at %d rows and %d px a side", minCols, MaxRows, MaxSide)
}

// paintMarkup is the markup painted at pw×ph and encoded as paintPNG
// encodes: full colour, or paletted where full colour is over MaxPNG.
func paintMarkup(ctx context.Context, markup string, pw, ph int, fs [][]byte) ([]byte, error) {
	im, err := svg.Paint(ctx, markup, pw, ph, fs...)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		return nil, err
	}
	if buf.Len() <= MaxPNG {
		return buf.Bytes(), nil
	}
	buf.Reset()
	if err := png.Encode(&buf, paletted(im)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
