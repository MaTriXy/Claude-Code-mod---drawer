//go:build linux

// watch_test.go — laws for what stands between claude and the window that
// no picture crosses, and who is watching a background job. The processes
// are stood up: their command lines, environments, names and parents.

package term

import (
	"os"
	"testing"
)

// users stands a user's processes up: each one's command line and
// environment, and the parent and name of any process the law names.
func users(t *testing.T, argv map[int][]string, envs map[int]map[string]string, parent map[int]int, comm map[int]string) {
	t.Helper()
	procs(t)
	own, args := ownProcs, procArgv
	t.Cleanup(func() { ownProcs, procArgv = own, args })
	ownProcs = func() ([]int, bool) {
		var pids []int
		for pid := range argv {
			pids = append(pids, pid)
		}
		return pids, true
	}
	procArgv = func(pid int) []string { return argv[pid] }
	procEnv = func(pid int) (map[string]string, bool) {
		e, ok := envs[pid]
		return e, ok
	}
	procParent = func(pid int) int { return parent[pid] }
	procComm = func(pid int) string { return comm[pid] }
}

// mosh is found above claude, where claude runs in the session mosh-server
// started, and above the tmux client the walk reached last, where claude
// runs in a tmux pane: a tmux server is nobody's child.
func TestMoshIsFoundAboveClaudeOrAboveTheClient(t *testing.T) {
	claude := os.Getppid()
	for _, c := range []struct {
		name   string
		parent map[int]int
		comm   map[int]string
		client int
		want   bool
	}{
		{"claude in a mosh session", map[int]int{claude: 500, 500: 501, 501: 1}, map[int]string{500: "bash", 501: "mosh-server"}, 0, true},
		{"claude in a window", map[int]int{claude: 500, 500: 1}, map[int]string{500: "bash"}, 0, false},
		{"claude in tmux, the client in mosh", map[int]int{claude: 600, 600: 1, 700: 701, 701: 702, 702: 1}, map[int]string{600: "tmux: server", 701: "zsh", 702: "mosh-server"}, 700, true},
		{"claude in tmux, the client in a window", map[int]int{claude: 600, 600: 1, 700: 701, 701: 1}, map[int]string{600: "tmux: server", 701: "zsh"}, 700, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			users(t, nil, nil, c.parent, c.comm)
			t.Setenv("TMUX", "/s,1,0")
			t.Setenv("TMUX_PANE", "%0")
			walked.Lock()
			key, f := walked.key, walked.found
			walked.key, walked.found = muxKey(), found{client: c.client}
			walked.Unlock()
			t.Cleanup(func() {
				walked.Lock()
				walked.key, walked.found = key, f
				walked.Unlock()
			})
			if got := Mosh(); got != c.want {
				t.Fatalf("Mosh() = %v, want %v", got, c.want)
			}
		})
	}
}

// A background job's viewers are this user's `claude attach` and `claude
// agents`, under the job's config directory. One behind tmux, screen or
// mosh is enough to make the job's pictures unreachable to somebody.
func TestWatchingIsWhoHasTheJobsOnScreen(t *testing.T) {
	cfg := map[string]string{"CLAUDE_CONFIG_DIR": "/home/r/.cc"}
	with := func(kv ...string) map[string]string {
		e := map[string]string{"CLAUDE_CONFIG_DIR": "/home/r/.cc/"}
		for i := 0; i+1 < len(kv); i += 2 {
			e[kv[i]] = kv[i+1]
		}
		return e
	}
	shell, version := []string{"-zsh"}, "/home/r/.local/share/claude/versions/2.1.293"
	for _, c := range []struct {
		name   string
		argv   map[int][]string
		envs   map[int]map[string]string
		parent map[int]int
		comm   map[int]string
		want   View
	}{
		{"nobody", map[int][]string{10: shell, 11: {"claude", "daemon", "run"}}, map[int]map[string]string{10: cfg, 11: cfg}, nil, nil, ViewNobody},
		{"an attach in a window", map[int][]string{10: shell, 11: {"claude", "attach", "2eea9a83"}}, map[int]map[string]string{11: with()}, nil, nil, ViewDirect},
		{"the agent view, by its version binary", map[int][]string{11: {version, "agents"}}, map[int]map[string]string{11: with()}, nil, nil, ViewDirect},
		{"an attach in a tmux pane", map[int][]string{11: {"claude", "attach", "x"}, 12: {"claude", "attach", "y"}},
			map[int]map[string]string{11: with(), 12: with("TMUX", "/tmp/tmux-1000/default,1,0")}, nil, nil, ViewBehind},
		{"the agent view under screen", map[int][]string{11: {"claude", "agents"}}, map[int]map[string]string{11: with("STY", "1.pts-0.host")}, nil, nil, ViewBehind},
		{"an attach over mosh", map[int][]string{11: {"claude", "attach", "x"}}, map[int]map[string]string{11: with()},
			map[int]int{11: 20, 20: 21, 21: 1}, map[int]string{20: "bash", 21: "mosh-server"}, ViewBehind},
		{"another config's attach", map[int][]string{11: {"claude", "attach", "x"}}, map[int]map[string]string{11: {"TMUX": "/t,1,0"}}, nil, nil, ViewNobody},
		{"a list that prints and exits", map[int][]string{11: {"claude", "agents", "--json"}}, map[int]map[string]string{11: with("TMUX", "/t,1,0")}, nil, nil, ViewNobody},
		{"a session resumed by a name that says attach", map[int][]string{11: {"claude", "--resume", "attach"}}, map[int]map[string]string{11: with("TMUX", "/t,1,0")}, nil, nil, ViewNobody},
	} {
		t.Run(c.name, func(t *testing.T) {
			users(t, c.argv, c.envs, c.parent, c.comm)
			standParent(t, "", "", "CLAUDE_CODE_SESSION_KIND=bg\x00CLAUDE_CONFIG_DIR=/home/r/.cc\x00")
			if got := Watching(); got != c.want {
				t.Fatalf("Watching() = %v, want %v", got, c.want)
			}
		})
	}
	users(t, nil, nil, nil, nil)
	ownProcs = func() ([]int, bool) { return nil, false }
	if got := Watching(); got != ViewUnknown {
		t.Errorf("with no processes to read, Watching() = %v", got)
	}
}
