// svg.go — SVG markup in, its pixels out, or what resvg said.
//
// resvg is Rust, and the blob is a shim over it (blobs/resvg/lib.rs)
// built for wasm32-unknown-unknown (scripts/blobs.sh; SOURCE says which
// release). Size reads markup and says how big it is; Paint reads it and
// renders it at a size. A module has no file system, so it finds no fonts
// of its own: the faces it sets type in are the ones it is handed, and the first of them is what every
// family resolves to — serif, sans-serif, monospace, a name it does not
// have — so a picture's text is in the face the caller chose.

package svg

import (
	"context"
	_ "embed"
	"errors"
	"image"
	"math"
	"sync"

	"github.com/sureffi/drawer/internal/wasm"
)

//go:embed resvg.wasm
var blob []byte

// The module keeps one tree, so one caller at a time reads into it and
// paints from it.
var mu sync.Mutex

// fontsIn says which module instance was handed its faces: they are kept
// for as long as it lives, so handing them again would add them twice.
var fontsIn *wasm.Module

// Size is the markup's size in CSS pixels, or why it will not read.
// fonts are the faces type is set in, the first the default; the module
// takes them the first time it reads anything and keeps them.
func Size(ctx context.Context, src string, fonts ...[]byte) (w, h float64, err error) {
	mu.Lock()
	defer mu.Unlock()
	m, err := read(ctx, src, fonts)
	if err != nil {
		return 0, 0, err
	}
	return size(ctx, m)
}

// Paint is the markup rendered into w×h pixels, scaled to fit them and
// keeping its aspect, on a clear ground. The pixels are premultiplied,
// which is what an image.RGBA holds.
func Paint(ctx context.Context, src string, w, h int, fonts ...[]byte) (*image.RGBA, error) {
	if w < 1 || h < 1 {
		return nil, errors.New("a picture of no pixels")
	}
	mu.Lock()
	defer mu.Unlock()
	m, err := read(ctx, src, fonts)
	if err != nil {
		return nil, err
	}
	res, err := m.Call(ctx, "render", uint64(w), uint64(h))
	if err != nil {
		return nil, err
	}
	if res[0] == 0 {
		return nil, errors.New("resvg painted nothing: " + lastError(ctx, m))
	}
	pix, err := m.Read(uint32(res[0]), uint32(w*h*4))
	if err != nil {
		return nil, err
	}
	return &image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
}

// read parses markup into the module, its faces handed over first where
// this instance has none yet.
func read(ctx context.Context, src string, fonts [][]byte) (*wasm.Module, error) {
	m, err := wasm.Load(ctx, "resvg", blob)
	if err != nil {
		return nil, err
	}
	if fontsIn != m {
		for _, f := range fonts {
			if _, err := withBytes(ctx, m, f, "font"); err != nil {
				return nil, err
			}
		}
		fontsIn = m
	}
	ok, err := withBytes(ctx, m, []byte(src), "parse")
	if err != nil {
		return nil, err
	}
	if ok == 0 {
		return nil, errors.New("the SVG could not be read: " + lastError(ctx, m))
	}
	return m, nil
}

// size is the parsed tree's width and height.
func size(ctx context.Context, m *wasm.Module) (float64, float64, error) {
	w, err := m.Call(ctx, "width")
	if err != nil {
		return 0, 0, err
	}
	h, err := m.Call(ctx, "height")
	if err != nil {
		return 0, 0, err
	}
	fw, fh := float64(math.Float32frombits(uint32(w[0]))), float64(math.Float32frombits(uint32(h[0])))
	if !(fw > 0 && fh > 0) || math.IsInf(fw, 0) || math.IsInf(fh, 0) {
		return 0, 0, errors.New("the SVG has no size")
	}
	return fw, fh, nil
}

// withBytes copies b into the module and calls fn on it.
func withBytes(ctx context.Context, m *wasm.Module, b []byte, fn string) (uint64, error) {
	res, err := m.Call(ctx, "alloc", uint64(len(b)))
	if err != nil {
		return 0, err
	}
	ptr := uint32(res[0])
	defer m.Call(ctx, "dealloc", uint64(ptr), uint64(len(b)))
	if err := m.Write(ptr, b); err != nil {
		return 0, err
	}
	res, err = m.Call(ctx, fn, uint64(ptr), uint64(len(b)))
	if err != nil {
		return 0, err
	}
	return res[0], nil
}

// lastError is the module's words for what went wrong last.
func lastError(ctx context.Context, m *wasm.Module) string {
	p, err1 := m.Call(ctx, "error_ptr")
	n, err2 := m.Call(ctx, "error_len")
	if err1 != nil || err2 != nil {
		return "no reason given"
	}
	b, err := m.Read(uint32(p[0]), uint32(n[0]))
	if err != nil || len(b) == 0 {
		return "no reason given"
	}
	return string(b)
}
