//go:build darwin

package term

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// macOS has no /proc. What it has is ps, which names the parent's terminal
// as `ttys003`, a device under /dev that is both where the size is read and
// where a picture goes. Empty when the parent has none, which is every
// oracle and every headless session.
//
// Written blind: nothing in the fleet runs macOS. The width falling to
// COLUMNS and then 100 is the failure if this is wrong, not a crash.
func parentTTY() string {
	out, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(os.Getppid())).Output()
	t := strings.TrimSpace(string(out))
	if err != nil || t == "" || t == "??" {
		return ""
	}
	return "/dev/" + t
}

// TTYOut is where a picture is written: the parent's terminal device,
// which is the same device its size was read from.
func TTYOut() string { return parentTTY() }

// ToTerminal says the parent's stdout is the terminal. ps names the
// parent's controlling terminal, which `claude -p > file` still has, so
// the question is asked of lsof instead: one line per open file, `f` the
// descriptor and `n` its name, and the answer is yes only where fd 1 is
// the device ps named. lsof ships with macOS; where it does not answer the
// answer is no, and a no is the fence left as it arrived, never an escape
// in somebody's file.
//
// Written blind, to the contract Linux measured. lsof's -F lines are the
// same on Linux, measured there 2026-10-08: for a shell on a pty this
// command gives p<pid>, f1, n/dev/pts/12, one to a line.
func ToTerminal() bool {
	tty := parentTTY()
	if tty == "" {
		return false
	}
	// Bounded as a tmux question is: every hook process asks this, in
	// front of CC's own painting, and an lsof that has stopped answering is
	// a no.
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-w", "-n", "-P", "-a", "-p", strconv.Itoa(os.Getppid()), "-d", "1", "-F", "fn")
	cmd.WaitDelay = lsofTimeout / 4
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	names := map[string]string{}
	var fd string
	for _, l := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(l, "f"):
			fd = l[1:]
		case strings.HasPrefix(l, "n") && fd != "":
			names[fd] = l[1:]
		}
	}
	return names["1"] == tty
}

// lsofTimeout bounds the one lsof ToTerminal runs.
const lsofTimeout = 2 * time.Second

// parentEnv is one variable of the parent's environment, from the
// kernel's copy of what it was started with: what CC scrubs out of a
// hook's own environment, `claude` still carries.
func parentEnv(key string) string {
	env, _ := procEnvOf(os.Getppid())
	return env[key]
}

// procArgsOf is a process's command line and environment as it was at
// exec: sysctl kern.procargs2, which answers for this user's processes.
func procArgsOf(pid int) ([]string, map[string]string, bool) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, nil, false
	}
	return procArgs2(b)
}

// procEnvOf is a process's environment as it was at exec.
func procEnvOf(pid int) (map[string]string, bool) {
	_, env, ok := procArgsOf(pid)
	return env, ok
}

// procArgvOf is a process's command line. Nil where it cannot be read.
func procArgvOf(pid int) []string {
	argv, _, _ := procArgsOf(pid)
	return argv
}

// procParentOf is a process's parent, from sysctl kern.proc.pid. Zero
// where it cannot be read.
func procParentOf(pid int) int {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0
	}
	return int(k.Eproc.Ppid)
}

// procCommOf is a process's command name, from the same answer: the
// executable's name, cut to sixteen bytes.
func procCommOf(pid int) string {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	return unix.ByteSliceToString(k.Proc.P_comm[:])
}

// ownProcsOf is every process this user owns: sysctl kern.proc.uid.
func ownProcsOf() ([]int, bool) {
	ks, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil, false
	}
	pids := make([]int, 0, len(ks))
	for _, k := range ks {
		pids = append(pids, int(k.Proc.P_pid))
	}
	return pids, true
}
