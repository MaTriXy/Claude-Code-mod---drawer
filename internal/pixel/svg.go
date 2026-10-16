// svg.go — a picture that arrives as SVG: the model's own markup, painted
// as written.
//
// An ```svg fence is the SVG itself, painted by resvg in wasm
// (internal/svg). It has no cells form — markup is not a graph box
// drawing could route — so behind the wall it is a notice over its
// source.
//
// The cut is cut.go's arithmetic on a picture measured in CSS pixels
// rather than graphviz's points. SVG sets its own type, so its size is
// read from its text: 16 CSS pixels of type, CSS's medium, is set one
// glyph a cell, and a picture is as many columns as its width over
// cssGlyph whatever the cell, fewer where the window or a ceiling says
// so. The ceilings are cut.go's: 255 cells and 4096 pixels a side, and a
// PNG of 2 MiB. Its colours are the model's: the theme gives it only its
// face.

package pixel

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"math"

	"github.com/sureffi/drawer/internal/svg"
	"github.com/sureffi/drawer/internal/term"
	"github.com/sureffi/drawer/internal/theme"
	"golang.org/x/image/font/gofont/gomono"
)

// TagSVG is an svg fence's label, as a Picture carries it. A graph's is "".
const TagSVG = "svg"

// cssGlyph is how wide one glyph of medium type is, in CSS pixels: 16 px
// at Go Mono's advance.
const cssGlyph = 16 * pxAdvance

// svgFaces is what an SVG is set in: the theme's font file where it names
// one that reads, then Go Mono, which every family a face lacks falls to.
func svgFaces(th *theme.Theme) [][]byte {
	if th != nil {
		if path := fontFile(th.Face()); path != "" {
			if b := readFont(path); b != nil {
				return [][]byte{b, gomono.TTF}
			}
		}
	}
	return [][]byte{gomono.TTF}
}

// CutSVG is Cut for an svg fence: the picture for a block of cells, and
// the cut that says how to draw it again. A picture heavier than MaxPNG
// is cut again fewer columns, as lighten does.
func CutSVG(ctx context.Context, th *theme.Theme, src string, width int, geom term.Geom) ([]byte, Picture, error) {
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
	fs := svgFaces(th)
	w, h, err := svg.Size(ctx, src, fs...)
	if err != nil {
		return nil, Picture{}, err
	}
	cols := min(max(int(math.Ceil(w/cssGlyph)), minCols), width, MaxSide/geom.CellW)
	for {
		c, pw, ph, rows, err := svgBlock(w, h, cols, geom)
		if err != nil {
			return nil, Picture{}, err
		}
		b, err := paintSVG(ctx, src, pw, ph, fs)
		if err != nil {
			return nil, Picture{}, err
		}
		p := Picture{Src: src, Cols: c, Rows: rows, Geom: geom, Tag: TagSVG}
		if len(b) <= MaxPNG {
			return b, p, nil
		}
		cols = min(c-1, int(float64(c)*math.Sqrt(float64(MaxPNG)/float64(len(b)))))
	}
}

// svgBlock is the block a w×h CSS-pixel picture stands in at no more
// than cols columns: the columns, the pixels it is painted at, and the
// rows they take. The width is whole columns; a picture too tall for
// MaxRows or MaxSide at that width is a column narrower, until it fits or
// is under minCols.
func svgBlock(w, h float64, cols int, geom term.Geom) (c, pw, ph, rows int, err error) {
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

// paintSVG is the markup painted at pw×ph and encoded as paintPNG
// encodes: full colour, or paletted where full colour is over MaxPNG.
func paintSVG(ctx context.Context, markup string, pw, ph int, fs [][]byte) ([]byte, error) {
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
