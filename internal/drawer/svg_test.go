package drawer

import (
	"strings"
	"testing"

	"github.com/sureffi/drawer/internal/pixel"
)

// In a window an svg is a picture, from the hook and the module alike.
func TestAnSVGIsAPictureInAWindow(t *testing.T) {
	r, _ := pictureAt(t)
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="40"><rect width="200" height="40" fill="#264"/></svg>`
	if rows := r.drawFence(t.Context(), pixel.TagSVG, src, 100); !drawn(strings.Join(rows, "\n")) {
		t.Errorf("the hook drew no picture:\n%s", strings.Join(rows, "\n"))
	}
	if el := r.elementOf(t.Context(), pixel.TagSVG, src, 100); el.Kind != "image" {
		t.Errorf("the module drew %s", el.Kind)
	}
}

// SVG has no box drawing. Behind the wall an svg is a notice saying so,
// over its source, in the hook's fence and the module's text alike.
func TestAnSVGBehindTheWallIsANotice(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\"/>"
	hook := run{at: place{tty: true, screen: true}, theme: &inForce{}}
	rows := strings.Join(hook.drawFence(t.Context(), pixel.TagSVG, src, 80), "\n")
	if !strings.Contains(rows, "svg has no box drawing") || !strings.Contains(rows, src) || drawn(rows) {
		t.Errorf("the hook behind screen:\n%s", rows)
	}
	mod := run{at: place{tty: true, tmux: true}, theme: &inForce{}}
	el := mod.elementOf(t.Context(), pixel.TagSVG, src, 80)
	var text strings.Builder
	for _, line := range el.Lines {
		for _, s := range line {
			text.WriteString(s.Text)
		}
	}
	if el.Kind != "text" || !el.Notice || !strings.Contains(text.String(), "svg has no box drawing") {
		t.Errorf("the module behind tmux: %+v", el)
	}
}
