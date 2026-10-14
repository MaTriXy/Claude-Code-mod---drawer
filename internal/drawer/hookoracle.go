package drawer

// The oracle for the hook wire. Not a golden file: the laws below are
// checked against the input the fixture carries, so a fixture cannot bless
// whatever the code happens to do today.
//
// Four laws, and they are the ones that would actually hurt:
//
//  1. Prose is not ours. Strip every fence from the input and from what
//     was displayed, and the remainder must be byte-identical. That
//     catches a lost delta, a doubled one, reordering, and any damage to
//     a sentence that merely mentions a fence.
//  2. A fence is replaced or returned, never eaten. Each fence in the
//     input maps in order to exactly one fence in the output, and that
//     output is either the same bytes or the drawn block for the same
//     source.
//  3. The block is well formed: a text fence that fits its width with a
//     drawing in it, or the notice that says why not with the source
//     under it, and no fence marker on any row between its own two.
//     checkDrawn is that law.
//  4. Where the deltas fell is not the reader's business. The whole input
//     handed over as one final delta displays what the stream did, byte
//     for byte but for the name of each picture (sameCut), and paints the
//     same pictures, byte for byte (samePictures). That catches a fence
//     closed in the wrong place, which the other three can miss when the
//     misplaced text comes back intact, and a fence drawn from the wrong
//     source at the right size.
//
// The replay draws what the hook draws: the picture, cut for
// pixel.AssumedCell, sent down a pipe standing in for the terminal,
// through no tmux.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sureffi/drawer/internal/fence"
	"github.com/sureffi/drawer/internal/grid"
	"github.com/sureffi/drawer/internal/pixel"
)

// runDeltas replays a recorded delta stream through the transducer and
// checks what a reader would have seen against the text CC handed us.
//
//	drawer -deltas testdata/deltas-split-a.jsonl -width 100
func (r run) runDeltas(ctx context.Context, path string, w int) int {
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "-deltas:", err)
		return 1
	}
	defer f.Close()

	// A replay draws the picture, as the hook does in a window, for no
	// window: its stdout is a report, and a picture sent down the tty of
	// whoever ran it is not what is being checked. The escapes go down a
	// pipe instead (painted), a pipe because a device is not one poll(2)
	// answers for on every system and a file is left behind by a replay
	// that is killed; no tmux is asked or set, whatever the replay runs
	// under; no ledger is written; and the cell is the one a terminal that
	// named none is cut for.
	r.at, r.mux, r.sess, r.geom = place{tty: true}, nil, "", pixel.AssumedCell
	var in, shown strings.Builder
	var st, whole fence.State
	emitFor := func(st *fence.State) func(string, int) []string {
		return func(src string, indent int) []string { return r.drawFence(ctx, st.Fence.Tag(), src, w-indent) }
	}
	emit := emitFor(&st)
	// A recording is in the order the hook processes wrote it, which is the
	// order Claude Code started them and not the order of the deltas —
	// testdata/deltas-race.jsonl has the second before the first. The hook
	// takes its turn by index, so the transducer sees a message's deltas in
	// index order, and the replay does the same.
	var deltas []hookIn
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<20)
	line := 0
	for sc.Scan() {
		raw := strings.TrimSpace(sc.Text())
		line++
		if raw == "" {
			continue
		}
		var p hookIn
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			fmt.Fprintf(os.Stderr, "-deltas: %s:%d: %v\n", path, line, err)
			return 1
		}
		deltas = append(deltas, p)
	}
	first := map[string]int{}
	for i, p := range deltas {
		if _, ok := first[p.MessageID]; !ok {
			first[p.MessageID] = i
		}
	}
	sort.SliceStable(deltas, func(i, j int) bool {
		a, b := deltas[i], deltas[j]
		if a.MessageID != b.MessageID {
			return first[a.MessageID] < first[b.MessageID]
		}
		return a.Index < b.Index
	})
	streamed, err := r.painted(func() {
		for _, p := range deltas {
			in.WriteString(p.Delta)
			shown.WriteString(fence.Stream(ctx, p.Delta, p.Final, &st, emit))
		}
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "-deltas: %s: %v\n", path, err)
		return 1
	}
	if st.InFence {
		fmt.Fprintf(os.Stderr, "-deltas: %s: stream ended with a fence still held — "+
			"its text was suppressed and never given back\n", path)
		return 1
	}

	var one string
	once, err := r.painted(func() { one = fence.Stream(ctx, in.String(), true, &whole, emitFor(&whole)) })
	if err != nil {
		fmt.Fprintf(os.Stderr, "-deltas: %s: %v\n", path, err)
		return 1
	}
	if !sameCut(one, shown.String()) {
		fmt.Fprintf(os.Stderr, "-deltas: %s: the display depends on where the deltas fell\n", path)
		fmt.Fprintf(os.Stderr, "  in one delta: %q\n", clip(one))
		fmt.Fprintf(os.Stderr, "  as streamed:  %q\n", clip(shown.String()))
		return 1
	}
	if i, same := samePictures(once, streamed); !same {
		fmt.Fprintf(os.Stderr, "-deltas: %s: the pictures depend on where the deltas fell: "+
			"%d painted in one delta, %d as streamed, and picture %d differs\n", path, len(once), len(streamed), i+1)
		return 1
	}

	srcFences, srcProse := splitFences(in.String())
	outFences, outProse := splitFences(shown.String())

	if srcProse != outProse {
		fmt.Fprintf(os.Stderr, "-deltas: %s: prose outside fences was altered\n", path)
		fmt.Fprintf(os.Stderr, "  handed to us: %q\n", clip(srcProse))
		fmt.Fprintf(os.Stderr, "  displayed:    %q\n", clip(outProse))
		return 1
	}
	if len(srcFences) != len(outFences) {
		fmt.Fprintf(os.Stderr, "-deltas: %s: %d fences in, %d out\n",
			path, len(srcFences), len(outFences))
		return 1
	}

	drawn := 0
	for i, sf := range srcFences {
		of := outFences[i]
		if sf == of {
			continue // returned untouched: the honest failure
		}
		f, _ := fence.OpenerOf(strings.SplitN(sf, "\n", 2)[0])
		if err := checkDrawn(of, fence.Body(sf, f), w); err != nil {
			fmt.Fprintf(os.Stderr, "-deltas: %s: fence %d: %v\n", path, i+1, err)
			return 1
		}
		drawn++
	}
	fmt.Printf("%d fences, %d replaced, %d returned whole\n",
		len(srcFences), drawn, len(srcFences)-drawn)
	return 0
}

// splitFences pulls every fence out of text — as the transducer reads
// one, whatever it is labelled, so a fence quoted inside another is the
// content it is — and returns them in order alongside the text that
// remains, each block replaced by one NUL so the prose comparison stays
// positional.
func splitFences(text string) ([]string, string) {
	var fences []string
	var prose strings.Builder
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		f, ok := fence.OpenerOf(lines[i])
		end := -1
		if ok {
			for j := i + 1; j < len(lines); j++ {
				if f.Closes(lines[j]) {
					end = j
					break
				}
			}
		}
		if end < 0 {
			prose.WriteString(lines[i])
			prose.WriteString("\n")
			continue
		}
		fences = append(fences, strings.Join(lines[i:end+1], "\n"))
		prose.WriteString("\x00\n")
		i = end
	}
	return fences, prose.String()
}

// sameCut is law 4's comparison of the text: the same bytes once each
// picture's name is set aside. A picture's id is derived from the source
// it was cut from (pixel.ImageID), and a stream draws a fence on the
// fewest whole lines that lay out, before its closer arrives
// (fence.Stream), where the whole input hands over every line up to the
// closer: a comment or a blank line after the closing brace, and anything
// else graphviz never reads past the first graph. The picture is the same
// and its name is not. Normalising the source before it is hashed would
// cover the comment and the blank, and fail on the next thing graphviz
// ignores; what a reader is shown is the block of cells and what is
// painted in it, so that is what is compared: here every placeholder row
// with its id taken out, which leaves the cut — columns, rows, and where
// each cell stands in them — and in samePictures what is painted.
func sameCut(a, b string) bool {
	return unnamed(a) == unnamed(b)
}

// unnamed is text with each picture's id taken out of its placeholder
// rows: the 256-colour foreground that carries the low byte, and the third
// diacritic on each cell that carries the high one (pixel.PlaceholderRows).
func unnamed(s string) string {
	s = idColour.ReplaceAllString(s, "\x1b[38;5;0m$1")
	return idMark.ReplaceAllString(s, "$1")
}

var (
	idColour = regexp.MustCompile(`\x1b\[38;5;[0-9]+m(\x{10EEEE})`)
	idMark   = regexp.MustCompile(`(\x{10EEEE}\p{Mn}\p{Mn})\p{Mn}`)
)

// painted runs pass with a pipe standing in for the terminal, and returns
// the pictures sent down it, in the order they went.
func (r *run) painted(pass func()) ([][]byte, error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	got := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(pr)
		pr.Close()
		got <- b
	}()
	was := r.tty
	r.tty = "/dev/fd/" + strconv.Itoa(int(pw.Fd()))
	pass()
	r.tty = was
	pw.Close()
	return pictures(<-got)
}

// pictures reads kitty graphics escapes back into the PNGs they carry:
// the base64 of every chunk of a transfer, up to the one without m=1
// (pixel.Send).
func pictures(b []byte) ([][]byte, error) {
	var out [][]byte
	var data strings.Builder
	s := string(b)
	for {
		i := strings.Index(s, "\x1b_G")
		if i < 0 {
			return out, nil
		}
		s = s[i+3:]
		j := strings.Index(s, "\x1b\\")
		if j < 0 {
			return nil, fmt.Errorf("a picture's escape that does not end")
		}
		keys, payload, _ := strings.Cut(s[:j], ";")
		s = s[j+2:]
		data.WriteString(payload)
		if slices.Contains(strings.Split(keys, ","), "m=1") {
			continue
		}
		png, err := base64.StdEncoding.DecodeString(data.String())
		if err != nil {
			return nil, fmt.Errorf("a picture that is not base64: %v", err)
		}
		out = append(out, png)
		data.Reset()
	}
}

// samePictures is law 4's comparison of what is painted: the same
// pictures, byte for byte, in the same order. Where they are not, the
// index of the first that differs.
func samePictures(a, b [][]byte) (int, bool) {
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || !bytes.Equal(a[i], b[i]) {
			return i, false
		}
	}
	return 0, true
}

// checkDrawn is law 3: the fence is text's, every row fits the width it was
// drawn for, no row inside it is a fence marker — the stray of a fence the
// transducer closed in the wrong place — and something was actually drawn:
// a picture's placeholders, or the notice that says why not, with the
// source under it.
func checkDrawn(block, src string, w int) error {
	lines := strings.Split(block, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != fenceOpen ||
		strings.TrimSpace(lines[len(lines)-1]) != fenceTick {
		return fmt.Errorf("drawn block is not a text fence")
	}
	body := lines[1 : len(lines)-1]
	drawn := false
	for _, row := range body {
		plain := grid.StripSGR(row)
		if _, ok := fence.OpenerOf(plain); ok {
			return fmt.Errorf("a fence marker inside the drawn block: %q", plain)
		}
		if n := grid.Cells(plain); n > w {
			return fmt.Errorf("row is %d cells in %d columns: %q", n, w, plain)
		}
		if strings.ContainsRune(plain, pixel.PlaceholderRune) || strings.Contains(plain, "no diagram") {
			drawn = true
		}
	}
	if !drawn {
		return fmt.Errorf("fence was replaced and nothing was drawn in its place")
	}
	if strings.Contains(block, "no diagram") && !strings.Contains(block, strings.TrimSpace(strings.Split(src, "\n")[0])) {
		return fmt.Errorf("a notice without the source it is about")
	}
	return nil
}

func clip(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
