// cli.go — the offline doors. Every one of them works with no account, no
// pty and no live session, which is deliberate: this feature cost a lot of
// live calls to debug before they existed.

package drawer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sureffi/drawer/internal/pixel"
	"github.com/sureffi/drawer/internal/term"
	"github.com/sureffi/drawer/internal/theme"
)

// runPNG draws a DOT file the way the hook would (runFilePNG).
func (r run) runPNG(ctx context.Context, dotPath, pngPath string, width int, geom term.Geom) int {
	return r.runFilePNG(ctx, "dot", dotPath, pngPath, width, geom)
}

// runFilePNG draws a DOT or SVG file, as tag says, the way the
// hook would for a terminal `width` cells wide with cells of `geom`
// pixels, and writes the picture to a file: a theme, or a picture, looked
// at without a session. Nonzero when there is no picture, with the reason
// on stderr.
func (r run) runFilePNG(ctx context.Context, tag, path, pngPath string, width int, geom term.Geom) int {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "drawer:", err)
		return 1
	}
	r.geom = geom
	png, p, err := r.cut(ctx, tag, string(src), width)
	if err != nil {
		fmt.Fprintln(os.Stderr, "drawer:", err)
		return 1
	}
	if err := os.WriteFile(pngPath, png, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "drawer:", err)
		return 1
	}
	how := ""
	if p.Rankdir != "" {
		how = ", laid out top-down to fit"
	}
	fmt.Printf("%s: %d×%d cells%s\n", pngPath, p.Cols, p.Rows, how)
	return 0
}

// runVersion is the -version door: the release this binary was built from,
// on the one line a script greps and a stranger reads. It writes to a
// writer for the same reason the doctor does — a law reads what it wrote,
// with nothing on the terminal in between.
func runVersion(w io.Writer) int {
	fmt.Fprintln(w, "drawer", version)
	return 0
}

// muxLine is the doctor's tmux fact: whether there is one, and whether
// this pane lets a graphics escape past. It is the difference between a
// picture that is missing and a picture that was dropped, which is the one
// question a reader under tmux actually has. Read only — the doctor asks
// what is, and the hook is what sets it.
//
// The pane is the innermost level's, the one claude is in. A tmux inside a
// tmux says how many levels there are; the outer ones are read by Through,
// and a closed one shows on the hook line.
//
// Where the value in force is not already all, the pane's own value is
// read too, because that is the answer the hook would act on: a pane that
// set itself anything but on is one drawer will not write to, and a line
// saying it would is a line that is not true.
//
// Every string on this line that came from outside goes through
// term.Printable first, the reason the tee's note does: the option's value
// is whatever somebody set it to, and an error from a failed exec carries
// the PATH entry it was looking in. Measured on the rig: a directory named
// with an OSC title and a clear-screen put two ESC and a live BEL onto the
// terminal of the reader who ran -doctor to find out what was wrong.
func (r run) muxLine(ctx context.Context) string {
	if r.mux == nil {
		return "no"
	}
	yes := "yes"
	if n := r.mux.Depth(); n > 1 {
		yes = fmt.Sprintf("yes, %d levels", n)
	}
	if r.mux.Pane == "" {
		// Nothing is asked and nothing is written: a pane nobody named is a
		// pane this binary will not set an option on, so the answer is the
		// same one the hook would reach without running tmux at all.
		return yes + ", and neither TMUX_PANE nor claude's tty names a pane: nothing can be asked or set here" +
			" — no picture can cross this wire"
	}
	pane := "pane " + r.mux.Pane
	was, err := r.mux.Passthrough(ctx)
	switch {
	case err != nil && pixel.NoOption(err):
		return yes + ": " + pane + ", a tmux before 3.3, with no allow-passthrough: it passes a picture unasked"
	case err != nil:
		// Not "unknown": a tmux that cannot be asked is a tmux that cannot
		// be told either, and a picture down this wire is a picture gone.
		return yes + ": " + pane + ", allow-passthrough could not be asked about: " +
			term.Printable(err.Error()) + " — no picture can cross this wire"
	case was == "all":
		return yes + ": " + pane + ", allow-passthrough all"
	}
	own, err := r.mux.PaneOption(ctx)
	switch {
	case err != nil:
		return yes + ": " + pane + ", allow-passthrough " + pixel.Quoted(was) +
			", and this pane's own value could not be read: " + term.Printable(err.Error()) +
			" — no picture can cross this wire"
	case own != "" && own != "on":
		return yes + ": " + pane + ", allow-passthrough " + own + ", set on the pane itself" +
			": drawer leaves that alone, and a graph is a notice over its source"
	default:
		return yes + ": " + pane + ", allow-passthrough " + pixel.Quoted(was) +
			": drawer sets it all (on, in a tmux with no all) for this pane, and this pane only, when it draws a picture"
	}
}

// runDoctor is the -doctor door: what this binary sees, one fact per line.
// Every answer is read out of the same run a hook is built from, so what it
// prints is what a hook process would have decided — which is the point.
// Nearly every question this tool gets asked is "why that drawing", and the
// facts around the hook and module lines are the ones the answer is made
// of.
//
// The window arrives as a call rather than being asked for inside: term.Size
// in the binary, and in a law a window nobody has, because go test runs
// under the go command and the go command's stdin is a terminal at home and
// a pipe on CI.
func (r run) runDoctor(ctx context.Context, w io.Writer, probe func() (int, term.Geom, term.WidthFrom)) int {
	cols, g, from := probe()
	r.geom = g
	r.doctor(ctx, w, cols, from)
	return 0
}

// doctor writes the facts. The window is handed in rather than asked
// for here: asking is the door's job, and a law can then stand this binary
// in a terminal that is not there. The theme is the one exception: it is
// derived here, the way the first picture of a session derives it, because
// a line that only read the flags would name a theme this run may never
// get.
//
// Run from a shell, the place is the shell's, where a hook's is claude's:
// the output line, the job and the forcing are read off the parent either
// way. The module's mark is read as a hook reads it (markLine).
func (r run) doctor(ctx context.Context, w io.Writer, cols int, from term.WidthFrom) {
	if term.ModuleMark() != "" {
		r.at.module = true
	}
	name := r.term
	if name == "" {
		name = "unknown"
	}
	fmt.Fprintln(w, "drawer:", version)
	fmt.Fprintln(w, "terminal:", name)
	fmt.Fprintln(w, "output:", yesNo(r.at.tty, "the terminal", "not the terminal (a file or a pipe)"))
	fmt.Fprintln(w, "tmux:", r.muxLine(ctx))
	fmt.Fprintln(w, "screen:", yesNo(r.at.screen, "yes", "no"))
	fmt.Fprintln(w, "mosh:", yesNo(r.at.mosh, "yes: it passes no picture", "no"))
	fmt.Fprintln(w, "job:", yesNo(r.at.bg, "background (CLAUDE_CODE_SESSION_KIND=bg), watched from "+r.at.watch.String(), "foreground"))
	fmt.Fprintln(w, "images forced:", forcedLine(r.at.forced, settingsEnv(settingsFiles(), forceKey)))
	fmt.Fprintln(w, "mark:", markLine(term.ModuleMark()))
	fmt.Fprintf(w, "columns: %d (from %s)\n", cols, from)
	if r.geom.OK() {
		fmt.Fprintf(w, "cell: %dx%d px\n", r.geom.CellW, r.geom.CellH)
	} else {
		fmt.Fprintf(w, "cell: unknown: the terminal did not say; a picture is cut for %dx%d\n",
			pixel.AssumedCell.CellW, pixel.AssumedCell.CellH)
	}
	fmt.Fprintln(w, "hook:", r.hookLine(ctx))
	fmt.Fprintln(w, "module:", r.moduleLine())
	r.theme.get(ctx) // the answer is in the run afterwards, not in the value
	switch {
	case r.theme.file != "" && r.theme.readErr != nil:
		fmt.Fprintf(w, "theme: file %s (would not read: %s)\n", term.Printable(r.theme.file), term.Printable(firstLine(r.theme.readErr.Error())))
	case r.theme.file != "":
		fmt.Fprintln(w, "theme: file", term.Printable(r.theme.file))
	case r.theme.deriveErr != nil:
		fmt.Fprintf(w, "theme: graphviz's defaults (Claude Code's theme would not derive: %s)\n",
			term.Printable(firstLine(r.theme.deriveErr.Error())))
	default:
		fmt.Fprintln(w, "theme: Claude Code's", theme.ClaudeName())
	}
	dir := stateDir()
	writable := "writable"
	if f, err := os.CreateTemp(dir, "doctor-*"); err != nil {
		// Answered by writing one: the directory existing and the mode bits
		// reading right are both things that have been true of a directory
		// the hook could not use.
		writable = "NOT writable"
	} else {
		f.Close()
		os.Remove(f.Name())
	}
	fmt.Fprintf(w, "state: %s (%s)\n", dir, writable)
	tee := r.tee
	if tee == "" {
		tee = "none"
	}
	fmt.Fprintln(w, "tee:", tee)
}

// hookLine is the doctor's line for the display hook: what it makes of a
// fence here (hookForm), and why where that is not a picture. It is what
// will be drawn, not what the terminal could show: a picture down a tmux
// wire that is closed is a notice over the source, and the line says so.
func (r run) hookLine(ctx context.Context) string {
	switch f := r.hookForm(); {
	case f == formPicture && !r.mux.Through(ctx):
		return "picture, but the tmux wire is closed: a graph is a notice over its source"
	case f == formPicture:
		return "picture"
	case f == formModule && !r.at.bg:
		return "module: a hooks module left its mark, so the fence goes to it as it arrived and it draws the live turn as Claude Code's Image"
	case f == formModule:
		return "module: a background job with images forced, so the fence goes to the module as it arrived"
	case f == formSource:
		return "source: claude's output is not a terminal, so the fence stays as it arrived"
	case r.at.mosh:
		return "glyphs: mosh passes no picture"
	case r.at.screen:
		return "glyphs: drawer has no way for a picture through screen"
	}
	return "glyphs: " + unwatched(r.at.watch)
}

// markLine is the doctor's line for the module's mark (term.Module), as
// this process holds it. Run from a shell the parent is the shell and not
// the claude the mark names, so the doctor reads a mark as a hook does, as
// naming its parent, and the hook line is the hook's own view.
func markLine(mark string) string {
	if mark == "" {
		return "none: no hooks module draws this claude's live turn, and the hook draws it"
	}
	return "DRAWER_MODULE=" + term.Printable(mark) + ": the hooks module of claude " + term.Printable(mark) +
		" draws its live turn outside tmux; the hook line is the hook's own view"
}

// moduleLine is the doctor's line for the hooks module's screens: what
// the element door draws here, and where it is glyphs, which rule of
// Claude Code's says so (elementForm).
func (r run) moduleLine() string {
	switch {
	case r.elementForm() == formPicture:
		return "picture, as Claude Code's Image"
	case r.at.tmux:
		return "glyphs: Claude Code draws no Image under tmux"
	case r.at.screen:
		return "glyphs: Claude Code draws no Image under screen"
	case r.at.mosh:
		return "glyphs: mosh passes no picture"
	case r.at.forced:
		return "glyphs: " + unwatched(r.at.watch)
	}
	return "glyphs: Claude Code draws no Image in a background job unless CLAUDE_CODE_FORCE_TERMINAL_IMAGES is set"
}

// unwatched says why a background job's fence is glyphs where a picture
// could have gone: who is watching it.
func unwatched(v term.View) string {
	if v == term.ViewBehind {
		return "a window watching this job is behind tmux, screen or mosh, which no picture from it crosses"
	}
	return "nobody is watching this job, and a picture drawn now is a blank box in any window that attaches"
}

// forceKey is Claude Code's variable that makes it draw an Image where it
// would not.
const forceKey = "CLAUDE_CODE_FORCE_TERMINAL_IMAGES"

// forcedLine is the doctor's line for the forcing: the place's, and where
// the place says no, the settings that say yes. Run from a shell, the
// doctor's place is the shell's, and settings.json's env reaches claude
// and what claude starts — its hooks, its module's doors — and not the
// shell, so a reader who set it for claude in settings.json's env read
// "no" here while every hook saw it set.
func forcedLine(forced bool, inSettings string) string {
	switch {
	case forced:
		return "yes (" + forceKey + ")"
	case inSettings != "":
		return "not in this shell; set in " + term.Printable(inSettings) + ", which claude and its hooks get"
	}
	return "no"
}

// settingsFiles are the settings Claude Code reads an env block from, as
// far as a shell can name them: the user's, in CLAUDE_CONFIG_DIR or
// ~/.claude, and the project's in the directory the doctor was run in.
func settingsFiles() []string {
	var files []string
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".claude")
		}
	}
	if dir != "" {
		files = append(files, filepath.Join(dir, "settings.json"))
	}
	return append(files, filepath.Join(".claude", "settings.json"), filepath.Join(".claude", "settings.local.json"))
}

// settingsEnv is the first of the files whose env block sets key to
// something, or empty.
func settingsEnv(files []string, key string) string {
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var s struct {
			Env map[string]any `json:"env"`
		}
		if json.Unmarshal(b, &s) != nil {
			continue
		}
		if v, ok := s.Env[key]; ok && v != nil && fmt.Sprint(v) != "" {
			return f
		}
	}
	return ""
}

// yesNo is one of two words, as the condition says.
func yesNo(c bool, yes, no string) string {
	if c {
		return yes
	}
	return no
}
