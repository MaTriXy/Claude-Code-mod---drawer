// host.go — one wazero runtime for the blobs drawer carries.
//
// graphviz runs on wazero already, inside goccy/go-graphviz, which builds
// its own runtime when the binary starts. pikchr and resvg are blobs of
// this repo's own (scripts/blobs.sh) and run on this one, which is built
// the first time a fence asks for either: a ```dot fence never compiles
// them, so the doors that draw graphs start as they did.
//
// Compiling is most of what a picture costs. Measured on archbox, a
// Ryzen 7 5800X: a process that draws one svg fence took 668 ms when it
// compiled resvg's 2.1 MB to machine code, and the paint after it 15. So
// the machine code is kept on disk (cacheDir), in the file cache wazero
// writes a file at a time and renames into place, safe for every hook
// process at once, and a process after the first loads it instead. wazero
// fails a compile whose cache it cannot write — measured, a cache
// directory removed under a running process — so a compile that fails
// there is made again on a runtime that keeps nothing: a full disk or a
// home nobody may write to costs the time, and not the picture.
//
// A call is cut off at its context's deadline: the runtime closes a
// module whose call outlives the context, and the call returns an error.
// graphviz's cannot be (layout.Door); these can, so a picture that will
// not finish is a notice at the deadline and not a process left running.

package wasm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

var (
	hostOnce sync.Once
	host     wazero.Runtime
	hostErr  error
	cached   bool

	plainOnce sync.Once
	plain     wazero.Runtime
	plainErr  error

	loadMu sync.Mutex
	loaded = map[string]*Module{}
)

// runtime is the one runtime, its machine code kept on disk where there
// is a place for it, with WASI in it for a blob built against wasi-libc.
func runtime() (wazero.Runtime, error) {
	hostOnce.Do(func() {
		cfg := wazero.NewRuntimeConfig().WithCloseOnContextDone(true)
		if dir := cacheDir(); dir != "" {
			if cache, err := wazero.NewCompilationCacheWithDir(dir); err == nil {
				cfg, cached = cfg.WithCompilationCache(cache), true
			}
		}
		host, hostErr = newRuntime(cfg)
	})
	return host, hostErr
}

// uncached is the runtime a compile the cache failed is made again on.
func uncached() (wazero.Runtime, error) {
	plainOnce.Do(func() {
		plain, plainErr = newRuntime(wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	})
	return plain, plainErr
}

func newRuntime(cfg wazero.RuntimeConfig) (wazero.Runtime, error) {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	_, err := wasi_snapshot_preview1.Instantiate(ctx, rt)
	return rt, err
}

// cacheDir is where the machine code is kept: drawer/wasm in the user's
// cache directory, ~/.cache/drawer/wasm on Linux and
// ~/Library/Caches/drawer/wasm on macOS. wazero keeps a directory a
// version of itself inside it and names an entry for the blob's hash, so
// two drawer versions share it without a clash. Not the temporary
// directory goccy/go-graphviz keeps graphviz's in: on a box whose /tmp is
// memory, that is compiled again after every boot. Empty where there is
// no such directory, and then nothing is kept.
func cacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "drawer", "wasm")
}

// Load is the blob's module, compiled and instantiated the first time it
// is asked for and the same module after that. start names the functions
// run once at instantiation: a WASI reactor's _initialize.
func Load(ctx context.Context, name string, blob []byte, start ...string) (*Module, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loadMu.Lock()
	defer loadMu.Unlock()
	if m, ok := loaded[name]; ok && !m.m.IsClosed() {
		return m, nil
	}
	rt, err := runtime()
	if err != nil {
		return nil, err
	}
	compiled, err := rt.CompileModule(ctx, blob)
	if err != nil && cached && ctx.Err() == nil {
		if rt, err = uncached(); err == nil {
			compiled, err = rt.CompileModule(ctx, blob)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	cfg := wazero.NewModuleConfig().WithName("").WithStartFunctions(start...)
	m, err := rt.InstantiateModule(ctx, compiled, cfg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	loaded[name] = &Module{m}
	return loaded[name], nil
}

// Module is one instantiated blob, and the few things a door does to it:
// call an export, and move bytes in and out of its memory.
type Module struct{ m api.Module }

// Call calls an export and hands back its results.
func (m *Module) Call(ctx context.Context, fn string, args ...uint64) ([]uint64, error) {
	f := m.m.ExportedFunction(fn)
	if f == nil {
		return nil, fmt.Errorf("the blob exports no %s", fn)
	}
	return f.Call(ctx, args...)
}

// Read is a copy of n bytes at ptr.
func (m *Module) Read(ptr, n uint32) ([]byte, error) {
	b, ok := m.m.Memory().Read(ptr, n)
	if !ok {
		return nil, errOutside
	}
	return append([]byte(nil), b...), nil
}

// CString is the NUL-terminated string at ptr.
func (m *Module) CString(ptr uint32) (string, error) {
	mem := m.m.Memory()
	if ptr >= mem.Size() {
		return "", errOutside
	}
	b, _ := mem.Read(ptr, mem.Size()-ptr)
	for i, c := range b {
		if c == 0 {
			return string(b[:i]), nil
		}
	}
	return "", errOutside
}

// Write puts b at ptr.
func (m *Module) Write(ptr uint32, b []byte) error {
	if !m.m.Memory().Write(ptr, b) {
		return errOutside
	}
	return nil
}

// Uint32 is the little-endian word at ptr.
func (m *Module) Uint32(ptr uint32) (uint32, error) {
	v, ok := m.m.Memory().ReadUint32Le(ptr)
	if !ok {
		return 0, errOutside
	}
	return v, nil
}

var errOutside = errors.New("the blob answered outside its memory")
