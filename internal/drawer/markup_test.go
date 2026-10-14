package drawer

import (
	"strings"
	"testing"

	"github.com/sureffi/drawer/internal/pixel"
)

// In a window a pikchr and an svg are pictures, from the hook and the
// module alike.
func TestMarkupIsAPictureInAWindow(t *testing.T) {
	r, _ := pictureAt(t)
	for tag, src := range map[string]string{
		"pikchr": `box "a"; arrow; box "b"`,
		"svg":    `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="40"><rect width="200" height="40" fill="#264"/></svg>`,
	} {
		if rows := r.drawFence(t.Context(), tag, src, 100); !drawn(strings.Join(rows, "\n")) {
			t.Errorf("%s: the hook drew no picture:\n%s", tag, strings.Join(rows, "\n"))
		}
		if el := r.elementOf(t.Context(), tag, src, 100); el.Kind != "image" {
			t.Errorf("%s: the module drew %s", tag, el.Kind)
		}
	}
}

// Markup has no box drawing. Behind the wall a pikchr or an svg is a
// notice saying so, over its source, in the hook's fence and the module's
// text alike.
func TestMarkupBehindTheWallIsANotice(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\"/>"
	hook := run{at: place{tty: true, screen: true}, theme: &inForce{}}
	rows := strings.Join(hook.drawFence(t.Context(), pixel.TagSVG, src, 80), "\n")
	if !strings.Contains(rows, "svg has no box drawing") || !strings.Contains(rows, src) || drawn(rows) {
		t.Errorf("the hook behind screen:\n%s", rows)
	}
	mod := run{at: place{tty: true, tmux: true}, theme: &inForce{}}
	el := mod.elementOf(t.Context(), pixel.TagPikchr, `box "a"`, 80)
	var text strings.Builder
	for _, line := range el.Lines {
		for _, s := range line {
			text.WriteString(s.Text)
		}
	}
	if el.Kind != "text" || !el.Notice || !strings.Contains(text.String(), "pikchr has no box drawing") {
		t.Errorf("the module behind tmux: %+v", el)
	}
}
