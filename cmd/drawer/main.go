// drawer — a ```dot fence in Claude Code becomes a drawing, in place.
//
// One binary, nothing else running. Claude Code hands a MessageDisplay hook
// each piece of an assistant message before it is laid out and takes back
// a replacement; this hook finds a DOT fence, lays it out with graphviz
// (compiled in — no `dot` on the PATH), and hands back a real image in
// kitty's placeholder cells, which kitty and ghostty draw — through tmux
// too, where the pane's passthrough is allowed. Where no picture can reach
// the screen it hands back box drawing, which CC renders verbatim; where
// there is no screen it hands back the fence as it came. The plugin in this
// repo is how it is installed; the hook entry points are what the plugin's
// script execs.
//
//	drawer -hook                 # what CC runs: payload on stdin, JSON out
//	drawer -element              # what the hooks module runs: one fence on stdin, its drawing as JSON
//	drawer -rail                 # the paint of a list's rail: the theme's user-message background
//	drawer -list                 # what the hooks module runs: one list block on stdin, its rows as JSON
//	drawer -context              # what a model should know, for a SessionStart hook to hand it
//	drawer -show-theme           # the theme in force, as DOT: a theme file starts here
//	drawer -dot FILE -png OUT    # the picture, to a file
//	drawer -deltas FILE          # replay a recorded turn; nonzero if damaged
//	drawer -doctor               # what this terminal gets, and why
//	drawer -version              # the release this binary was built from
package main

import (
	"os"

	"github.com/sureffi/drawer/internal/drawer"
)

func main() { os.Exit(drawer.Main(os.Args[1:])) }
