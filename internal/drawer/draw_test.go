// draw_test.go — laws for what a fence becomes: which form the place
// gives it, and what the hook hands back in its place.

package drawer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sureffi/drawer/internal/grid"
	"github.com/sureffi/drawer/internal/pixel"
	"github.com/sureffi/drawer/internal/term"
	"golang.org/x/sys/unix"
)

// TestMain stands every law in no place at all: claude's stdout not the
// terminal, no tmux, no screen, no job, nothing forced. go test runs under
// the go command, whose stdout is a terminal at home and a pipe on CI, and
// a law that read it would send pictures down the developer's own tty. A
// law that wants a place names it, with standAt or in a run literal.
func TestMain(m *testing.M) {
	readPlace = func() place { return place{} }
	os.Exit(m.Run())
}

// standAt stands the runs one law builds through newRun in the place it
// names.
func standAt(t *testing.T, at place) {
	t.Helper()
	was := readPlace
	readPlace = func() place { return at }
	t.Cleanup(func() { readPlace = was })
}

// pictureAt is a run that draws the picture: in a window, its escapes
// sent to a file standing in for the terminal, its theme derived from a
// home with no settings in it, and its cell the assumed one. It returns
// the run and the stand-in.
func pictureAt(t *testing.T) (run, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	tty := filepath.Join(t.TempDir(), "tty")
	if err := os.WriteFile(tty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return run{at: place{tty: true}, tty: tty, geom: pixel.AssumedCell, theme: &inForce{}}, tty
}

// hookForm is the whole of the display hook's judgement, and every branch
// of it is a fact about where claude is drawing. A stdout that is not the
// terminal is the source. Screen and mosh are glyphs. A background job
// forced to draw Images leaves the fence to the module, whoever watches;
// one not forced, watched from behind any of them or tmux or by nobody, is
// glyphs. On the main thread a module that left its mark draws, outside
// tmux; behind tmux, or with no mark, the hook draws.
// Everything else is a picture: the terminal's name and its cell size are
// not asked, and tmux in front of claude is the wire's question, not this
// one.
func TestTheHooksFormReadsThePlace(t *testing.T) {
	for _, c := range []struct {
		name  string
		at    place
		draws form
	}{
		{"a window", place{tty: true}, formPicture},
		{"a tmux pane", place{tty: true, tmux: true}, formPicture},
		{"a tmux pane, forced", place{tty: true, tmux: true, forced: true}, formPicture},
		{"forced, in the foreground", place{tty: true, forced: true}, formPicture},
		{"a window, the module's mark", place{tty: true, module: true}, formModule},
		{"a window, the module's mark, forced", place{tty: true, module: true, forced: true}, formModule},
		{"a tmux pane, the module's mark", place{tty: true, tmux: true, module: true}, formPicture},
		{"screen, the module's mark", place{tty: true, screen: true, module: true}, formGlyphs},
		{"mosh, the module's mark", place{tty: true, mosh: true, module: true}, formGlyphs},
		{"claude -p > file, the module's mark", place{module: true}, formSource},
		{"a background job, the module's mark", place{tty: true, bg: true, module: true}, formPicture},
		{"claude -p > file", place{}, formSource},
		{"claude -p > file, under screen", place{screen: true}, formSource},
		{"screen", place{tty: true, screen: true}, formGlyphs},
		{"mosh", place{tty: true, mosh: true}, formGlyphs},
		{"a background job", place{tty: true, bg: true}, formPicture},
		{"a background job, forced", place{tty: true, bg: true, forced: true}, formModule},
		{"a background job in tmux, forced", place{tty: true, tmux: true, bg: true, forced: true}, formModule},
		{"a background job watched from a window", place{tty: true, bg: true, watch: term.ViewDirect}, formPicture},
		{"a background job nobody watches", place{tty: true, bg: true, watch: term.ViewNobody}, formGlyphs},
		{"a background job watched from behind tmux", place{tty: true, bg: true, watch: term.ViewBehind}, formGlyphs},
		{"a forced background job watched from a window", place{tty: true, bg: true, forced: true, watch: term.ViewDirect}, formModule},
		{"a forced background job nobody watches", place{tty: true, bg: true, forced: true, watch: term.ViewNobody}, formModule},
		{"a forced background job watched from behind tmux", place{tty: true, bg: true, forced: true, watch: term.ViewBehind}, formModule},
	} {
		if got := hookForm(c.at); got != c.draws {
			t.Errorf("%s: draws %s, want %s", c.name, got, c.draws)
		}
	}
}

// `claude -p > file` and `claude -p | cat` have no screen: the escape and a
// block of U+10EEEE would land in the file where the source was, and box
// drawing is text a program did not ask for. The fence stays as the model
// wrote it.
func TestAPipeKeepsItsSource(t *testing.T) {
	r := run{theme: &inForce{}}
	if rows := r.drawBlock(t.Context(), "digraph { a -> b }", 60); rows != nil {
		t.Errorf("a stdout that is not the terminal drew the fence:\n%s", strings.Join(rows, "\n"))
	}
}

// Where the hook leaves the fence to the module, drawBlock leaves it:
// nil, the fence as it arrived, and no notice in its place.
func TestABackgroundJobForcedLeavesTheFence(t *testing.T) {
	r := run{at: place{tty: true, bg: true, forced: true}, theme: &inForce{}}
	if rows := r.drawBlock(t.Context(), "digraph { a -> b }", 60); rows != nil {
		t.Errorf("a forced background job drew the fence:\n%s", strings.Join(rows, "\n"))
	}
}

// Draw hands CC a text fence — draw.go says why that label and no other —
// holding the picture's placeholder cells, every row within the width it
// was drawn for, and the picture itself goes down the tty. Nothing but the
// fence comes back: no caption, no source.
func TestAPictureIsATextFenceOfPlaceholders(t *testing.T) {
	r, tty := pictureAt(t)
	src := "digraph { rankdir=LR; parse -> check -> emit; check -> warn }\n"
	rows := r.drawBlock(t.Context(), src, 90)
	if rows == nil {
		t.Fatal("nothing drawn")
	}
	if rows[0] != fenceOpen || rows[len(rows)-1] != fenceTick {
		t.Fatalf("not a text fence:\n%s", strings.Join(rows, "\n"))
	}
	for _, row := range rows[1 : len(rows)-1] {
		plain := grid.StripSGR(row)
		if n := grid.Cells(plain); n > 90 {
			t.Errorf("row is %d cells in 90 columns: %q", n, row)
		}
		if !strings.ContainsRune(plain, pixel.PlaceholderRune) || strings.Contains(row, "digraph") {
			t.Errorf("a row that is not the picture's: %q", row)
		}
	}
	sent, err := os.ReadFile(tty)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(sent), "\x1b_Ga=T,") {
		t.Errorf("no picture went down the tty: %.40q", sent)
	}
}

// A picture that fails for a reason a picture cannot fix is a notice over
// the source, in one fence — one fence in, one fence out is what the
// oracle holds the wire to — and never box drawing: a source graphviz will
// not read, a deadline already spent, a terminal that would not take the
// picture. The rows are the notice, a blank, and the source, and nothing
// else.
func TestAFailedPictureIsANoticeOverTheSource(t *testing.T) {
	spent, cancel := context.WithCancel(t.Context())
	cancel()
	for _, c := range []struct {
		name, src, why string
		ctx            context.Context
		tty            func(string) string
	}{
		{"a typo", "digraph {\n  a -> \n}", "graphviz could not read this", t.Context(), nil},
		{"the deadline", "digraph { a -> b }", "ran out of time", spent, nil},
		{"a terminal that is not there", "digraph { a -> b }", "did not take the picture", t.Context(),
			func(string) string { return "/nonexistent/tty" }},
	} {
		r, _ := pictureAt(t)
		r.theme.get(t.Context()) // derived on a live clock: the theme is not what is spent
		if c.tty != nil {
			r.tty = c.tty(r.tty)
		}
		rows := r.drawBlock(c.ctx, c.src, 60)
		if rows == nil {
			t.Fatalf("%s: nothing came back, not even a reason", c.name)
		}
		joined := strings.Join(rows, "\n")
		if strings.Count(joined, fenceOpen+"\n") != 1 || !strings.HasSuffix(joined, "\n"+fenceTick) {
			t.Fatalf("%s: notice and source are not one fence:\n%s", c.name, joined)
		}
		if !strings.Contains(joined, "no diagram") || !strings.Contains(strings.Join(strings.Fields(joined), " "), c.why) {
			t.Errorf("%s: the notice does not say %q:\n%s", c.name, c.why, joined)
		}
		body := rows[1 : len(rows)-1]
		src := strings.Split(c.src, "\n")
		if tail := body[len(body)-len(src):]; !slices.Equal(tail, src) || body[len(body)-len(src)-1] != "" {
			t.Errorf("%s: the source is not under the notice, whole:\n%s", c.name, joined)
		}
		if strings.ContainsAny(joined, "▶◀▲▼") || strings.ContainsRune(joined, pixel.PlaceholderRune) {
			t.Errorf("%s: a drawing came back with the notice:\n%s", c.name, joined)
		}
	}
}

// The layout done, a deadline that passes while the picture is on its way
// is the terminal's, and the notice says so: a reader told the layout ran
// out of time goes looking at the graph. The stand-in is a pipe filled
// until it takes nothing more, and never read.
func TestATransferPastTheDeadlineIsSaidAsTheTerminals(t *testing.T) {
	p := make([]int, 2)
	if err := unix.Pipe(p); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(p[0])
	defer unix.Close(p[1])
	if err := unix.SetNonblock(p[1], true); err != nil {
		t.Fatal(err)
	}
	for junk := make([]byte, 4<<10); ; {
		if _, err := unix.Write(p[1], junk); err != nil {
			break
		}
	}
	for {
		if _, err := unix.Write(p[1], []byte{0}); err != nil {
			break
		}
	}
	r, _ := pictureAt(t)
	r.theme.get(t.Context())
	r.tty = "/dev/fd/" + strconv.Itoa(p[1])
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	said := strings.Join(strings.Fields(strings.Join(r.drawBlock(ctx, "digraph { a -> b }", 60), "\n")), " ")
	if !strings.Contains(said, "the terminal did not take the picture in time") || strings.Contains(said, "layout") {
		t.Errorf("a picture the terminal did not take by the deadline says:\n%s", said)
	}
}

// Behind the wall the graph is box drawing: lines and arrowheads in a text
// fence, no picture sent, and where box drawing cannot hold it, a notice
// over the source, as it always was there.
func TestBehindTheWallTheGraphIsBoxDrawing(t *testing.T) {
	r := run{at: place{tty: true, mosh: true}, theme: &inForce{}}
	rows := r.drawBlock(t.Context(), "digraph { rankdir=LR; a -> b -> c }", 90)
	joined := strings.Join(rows, "\n")
	if rows == nil || !strings.Contains(joined, "▶") || strings.ContainsRune(joined, pixel.PlaceholderRune) {
		t.Fatalf("mosh did not get box drawing:\n%s", joined)
	}
	src := "digraph { rankdir=LR; alpha -> \"a label far wider than thirty columns of window\" }"
	rows = r.drawBlock(t.Context(), src, 30)
	joined = strings.Join(rows, "\n")
	if !strings.Contains(joined, "no diagram") || !strings.Contains(joined, "alpha ->") {
		t.Fatalf("a graph box drawing cannot hold came back without its notice or its source:\n%s", joined)
	}
}
