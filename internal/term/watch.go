// watch.go — what is between claude and the window that a picture cannot
// cross, and who is watching a background job.
//
// A picture needs the escape to reach the terminal. tmux passes one it is
// asked to (mux.go); screen and mosh pass none. A background job has no
// window of its own: whoever runs `claude attach` sees it, from wherever
// that is, and the worker's environment says nothing about it — CC scrubs
// TMUX, TMUX_PANE and STY from the bg-pty-host and the worker (measured
// 2026-10-08, CC 2.1.293, a daemon started inside tmux carried TMUX and
// its bg-pty-host and worker did not). So the viewers are found as
// processes, by what they were started as.

package term

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxClimb bounds a climb from a process to its ancestors: deeper than any
// chain of shells, wrappers and multiplexers anybody runs claude under.
const maxClimb = 32

// moshAbove says mosh-server is pid or one of its ancestors.
func moshAbove(pid int) bool {
	for hop := 0; hop < maxClimb && pid > 1; hop++ {
		if procComm(pid) == "mosh-server" {
			return true
		}
		pid = procParent(pid)
	}
	return false
}

// Mosh says mosh carries the screen claude draws on. mosh-server runs a
// terminal of its own and sends the client what is on its screen, not the
// bytes, and its parser drops an APC: the escape never reaches the
// terminal, the placeholder cells do, and the picture is a block of empty
// cells. Measured 2026-10-08, mosh 1.4.0, kitty 0.48.2: the hook drew
// pixels under mosh-server and the box stayed empty.
//
// mosh-server is an ancestor of claude where claude runs in the session
// mosh started. Under tmux it is not — a tmux server is nobody's child —
// so the client the walk reached last is climbed from as well: it is the
// one on the terminal's side of every tmux.
func Mosh() bool {
	if moshAbove(os.Getppid()) {
		return true
	}
	walked.Lock()
	client := 0
	if walked.key == muxKey() {
		client = walked.client
	}
	walked.Unlock()
	return client > 0 && moshAbove(client)
}

// View is who has a background job on screen, as far as a picture is
// concerned.
type View uint8

const (
	ViewUnknown View = iota // the processes could not be read
	ViewNobody              // nobody: no attach and no agent view is open
	ViewDirect              // every viewer is a window a picture reaches
	ViewBehind              // a viewer is behind tmux, screen or mosh
)

func (v View) String() string {
	switch v {
	case ViewNobody:
		return "nobody"
	case ViewDirect:
		return "a window"
	case ViewBehind:
		return "behind tmux, screen or mosh"
	}
	return "unknown"
}

// Watching is who has this user's background jobs on screen: every
// `claude attach` and `claude agents` running under the config directory
// the worker runs under. A viewer is behind something where its
// environment carries TMUX or STY, or mosh-server is above it.
//
// Not this job's viewers but the daemon's: an attach is started with an
// id or a name, part of a name will do, and its help says ← returns to
// the agent view, which lists every job, so what it was started with does
// not say what it shows. Measured 2026-10-08, CC 2.1.293: the client is a
// process whose command line is `claude attach <id>`, connected to the
// daemon's control socket and not to the job's pty, and /bg leaves no
// process behind in the window it was typed in.
//
// One behind is enough to make it ViewBehind: a picture goes to every
// window attached at the time, and the one it cannot reach shows a blank
// box where the others show the graph.
func Watching() View {
	pids, ok := ownProcs()
	if !ok {
		return ViewUnknown
	}
	dir := configDir(parentEnv("CLAUDE_CONFIG_DIR"))
	seen := ViewNobody
	for _, pid := range pids {
		if !viewer(procArgv(pid)) {
			continue
		}
		env, ok := procEnv(pid)
		if !ok || configDir(env["CLAUDE_CONFIG_DIR"]) != dir {
			continue
		}
		if env["TMUX"] != "" || env["STY"] != "" || moshAbove(pid) {
			return ViewBehind
		}
		seen = ViewDirect
	}
	return seen
}

// viewer says a command line is claude showing jobs: `claude attach …` or
// `claude agents`, by the name claude was started as or the version
// binary it runs, and not `claude agents --json`, which prints and exits.
func viewer(argv []string) bool {
	if len(argv) < 2 {
		return false
	}
	if filepath.Base(argv[0]) != "claude" && !strings.Contains(argv[0], "/claude/versions/") {
		return false
	}
	switch argv[1] {
	case "attach":
		return true
	case "agents":
		return !slices.Contains(argv[2:], "--json")
	}
	return false
}

// configDir is a CLAUDE_CONFIG_DIR as the daemon it names is told apart
// by: unset is the default, and a path is the same path cleaned.
func configDir(v string) string {
	if v == "" {
		return ""
	}
	return filepath.Clean(v)
}

// The process readers Watching runs on, as variables so a law can stand a
// user's processes up.
var (
	ownProcs = ownProcsOf
	procArgv = procArgvOf
)
