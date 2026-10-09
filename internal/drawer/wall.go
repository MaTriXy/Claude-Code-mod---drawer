// wall.go — box drawing, where no picture reaches.
//
// A picture reaches the screen two ways: the hook's escape down claude's
// tty with placeholder cells through the display wire, and the module's
// Image, which Claude Code writes itself. Claude Code 2.1.293 draws no
// Image behind tmux or screen, and forced to, writes it bare, which tmux
// eats into its status line (measured, tmux 3.7c); a module's Text cannot
// carry the hook's placeholders instead, because Claude Code refuses them
// there. mosh drops the escape whoever writes it (term.Mosh). drawer has
// no wrap for screen's passthrough. A background job's worker cannot see
// the tmux, screen or mosh its viewer is behind, and an unforced job's
// module draws no Image at all. Those are the wall:
//
//	the module's screens behind tmux or screen    elementForm
//	the module's screens in an unforced job       elementForm
//	the hook behind screen                        hookForm
//	anything behind mosh                          hookForm, elementForm
//	a job watched from behind tmux, screen, mosh  hookForm, elementForm
//	an unforced job nobody watches, the hook's    hookForm
//
// There a graph is box drawing, which every terminal draws with its own
// hand, and nowhere else: this is the one file that imports internal/cells,
// and scripts/check.sh holds it to that.

package drawer

import (
	"context"
	"fmt"

	"github.com/sureffi/drawer/internal/cells"
	"github.com/sureffi/drawer/internal/grid"
	"github.com/sureffi/drawer/internal/layout"
	"github.com/sureffi/drawer/internal/notice"
)

// glyphRows is the graph in box drawing, or a notice with the source under
// it — which the second answer says — or nil where not even a notice fits.
// Both doors draw the wall this way: the display hook in a fence, the
// element door as runs.
func glyphRows(ctx context.Context, src string, width int) (rows []string, isNotice bool) {
	g, err := layout.Read(ctx, src)
	if err == nil {
		if rows := cells.Draw(g, width, grid.MaxRows); rows != nil {
			return grid.TrimBlank(rows), false
		}
		err = fmt.Errorf("box drawing will not hold this in %d columns and %d rows", width, grid.MaxRows)
	}
	rows = noticeOver(notice.Reason(err), src, width)
	return rows, rows != nil
}
