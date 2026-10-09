// send_test.go — laws for the picture's own bytes: the escape it travels
// in, the chunks kitty takes it in, and the wrap a tmux needs. The one
// write that puts it on the tty is send_linux_test.go's.

package pixel

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sent is what Send put on a tty that is an ordinary file, which is the
// whole of what Send needs of one.
func sent(t *testing.T, png []byte, mux *Tmux) string {
	t.Helper()
	tty := filepath.Join(t.TempDir(), "tty")
	if err := os.WriteFile(tty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !Send(t.Context(), tty, png, 0x0100_0042, 12, 3, mux) {
		t.Fatal("Send would not write")
	}
	b, err := os.ReadFile(tty)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// apcs cuts what was sent into its escapes, and each into keys and data.
func apcs(t *testing.T, s string) (keys, data []string) {
	t.Helper()
	for s != "" {
		if !strings.HasPrefix(s, "\x1b_G") {
			t.Fatalf("not a graphics escape: %.40q", s)
		}
		end := strings.Index(s, "\x1b\\")
		if end < 0 {
			t.Fatalf("an escape with no end: %.40q", s)
		}
		k, d, _ := strings.Cut(s[3:end], ";")
		keys, data = append(keys, k), append(data, d)
		s = s[end+2:]
	}
	return keys, data
}

// pseudoPNG is n bytes nobody would mistake for one another.
func pseudoPNG(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31 + i>>8)
	}
	return b
}

// The bytes travel in the escape, not in a file the escape names: a
// terminal on the far side of ssh cannot see a file on this side, and
// measured 2026-10-08, kitty 0.48.2, t=t there was a blank box and t=d drew.
// A picture that fits one chunk is one escape with no m, which is what CC
// sends for its own Image that small.
func TestASmallPictureIsOneEscapeOfItsOwnBytes(t *testing.T) {
	png := pseudoPNG(1000)
	keys, data := apcs(t, sent(t, png, nil))
	if len(keys) != 1 {
		t.Fatalf("%d escapes for a picture that fits in one", len(keys))
	}
	if keys[0] != "a=T,U=1,q=2,f=100,t=d,i=16777282,c=12,r=3" {
		t.Errorf("the keys are %q", keys[0])
	}
	if got, _ := base64.StdEncoding.DecodeString(data[0]); !bytes.Equal(got, png) {
		t.Error("the escape does not carry the picture's bytes")
	}
}

// kitty's chunking: 4096 base64 characters a chunk, m=1 on every chunk but
// the last and m=0 on that, the keys on the first chunk alone and only m
// and q after it — the shape CC sends its own Image in, read from the
// 2.1.293 binary. Every chunk but the last is a multiple of four, so each
// decodes on its own, and the chunks together are the picture.
func TestABigPictureIsChunkedAsKittySaysAndCCSends(t *testing.T) {
	png := pseudoPNG(600 << 10)
	keys, data := apcs(t, sent(t, png, nil))
	want := (base64.StdEncoding.EncodedLen(len(png)) + chunk - 1) / chunk
	if len(keys) != want {
		t.Fatalf("%d chunks, want %d", len(keys), want)
	}
	for i, k := range keys {
		switch {
		case i == 0:
			if k != "a=T,U=1,q=2,f=100,t=d,i=16777282,c=12,r=3,m=1" {
				t.Errorf("the first chunk's keys are %q", k)
			}
		case i == len(keys)-1:
			if k != "m=0,q=2" {
				t.Errorf("the last chunk's keys are %q", k)
			}
		default:
			if k != "m=1,q=2" {
				t.Errorf("chunk %d's keys are %q", i, k)
			}
		}
		if i < len(keys)-1 && len(data[i]) != chunk {
			t.Errorf("chunk %d carries %d characters, want %d", i, len(data[i]), chunk)
		}
	}
	got, err := base64.StdEncoding.DecodeString(strings.Join(data, ""))
	if err != nil || !bytes.Equal(got, png) {
		t.Errorf("the chunks together are not the picture: %v", err)
	}
}

// Under tmux every chunk is its own passthrough, at every level: tmux
// forwards one DCS whole, and a chunk is what kitty takes as one escape.
// Unwrapped level by level, the chunks are the escapes Send writes with no
// tmux in the way, byte for byte.
func TestEveryChunkIsWrappedAtEveryLevel(t *testing.T) {
	png := pseudoPNG(20 << 10)
	bare := sent(t, png, nil)
	for _, c := range []struct {
		name string
		mux  *Tmux
		deep int
	}{
		{"one tmux", &Tmux{Socket: "/in", Pane: "%0"}, 1},
		{"a tmux in a tmux", &Tmux{Socket: "/in", Pane: "%0", outer: &Tmux{Socket: "/out", Pane: "%9"}}, 2},
	} {
		got := sent(t, png, c.mux)
		open := "\x1bPtmux;"
		for i := 1; i < c.deep; i++ {
			open = "\x1bPtmux;" + strings.ReplaceAll(open, "\x1b", "\x1b\x1b")
		}
		_, data := apcs(t, bare)
		if n := strings.Count(got, open+strings.Repeat("\x1b", 1<<c.deep)+"_G"); n != len(data) {
			t.Errorf("%s: %d chunks open inside the passthrough, want %d", c.name, n, len(data))
		}
		back := got
		for i := 0; i < c.deep; i++ {
			back = unwrapAll(t, back)
		}
		if back != bare {
			t.Errorf("%s: unwrapped %d times, the bytes are not the bare escapes", c.name, c.deep)
		}
	}
}

// unwrapAll takes one level of passthrough off every DCS in s, in order.
func unwrapAll(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	for s != "" {
		if !strings.HasPrefix(s, "\x1bPtmux;") {
			t.Fatalf("not a passthrough: %.40q", s)
		}
		s = s[len("\x1bPtmux;"):]
		// the passthrough ends at the first ESC that is not doubled
		i := 0
		for {
			j := strings.IndexByte(s[i:], 0x1b)
			if j < 0 {
				t.Fatalf("a passthrough with no end")
			}
			i += j
			if i+1 < len(s) && s[i+1] == 0x1b {
				i += 2
				continue
			}
			break
		}
		b.WriteString(strings.ReplaceAll(s[:i], "\x1b\x1b", "\x1b"))
		s = s[i+2:]
	}
	return b.String()
}

// A deadline that has passed sends nothing, and so does a picture with no
// bytes: the cells that would name either are not going out.
func TestNothingIsSentOutOfTime(t *testing.T) {
	tty := filepath.Join(t.TempDir(), "tty")
	os.WriteFile(tty, nil, 0o600)
	over, stop := context.WithCancel(t.Context())
	stop()
	if Send(over, tty, pseudoPNG(10), 1<<24|1, 4, 1, nil) {
		t.Error("Send reported a picture sent after its deadline")
	}
	if Send(t.Context(), tty, nil, 1<<24|1, 4, 1, nil) {
		t.Error("Send reported an empty picture sent")
	}
	if b, _ := os.ReadFile(tty); len(b) != 0 {
		t.Errorf("%d bytes reached the tty", len(b))
	}
	if Send(t.Context(), filepath.Join(t.TempDir(), "no", "tty"), pseudoPNG(10), 1<<24|1, 4, 1, nil) {
		t.Error("Send reported a picture sent to a tty that is not there")
	}
}
