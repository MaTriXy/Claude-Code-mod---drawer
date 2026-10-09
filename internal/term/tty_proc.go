//go:build !darwin

package term

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// parentProc is the parent's directory under /proc. Every question this
// file answers is asked of what is under it, and a law stands a directory
// of its own up in its place.
var parentProc = func() string { return "/proc/" + strconv.Itoa(os.Getppid()) }

// The parent's terminal, through /proc: its stdout is where a picture goes
// and where the size is read, its stdin where the size is read when stdout
// is not a terminal. Both are the same tty in an interactive session and
// neither exists in an oracle.
func parentTTY() string { return parentProc() + "/fd/0" }

// TTYOut is where a picture is written: the parent's stdout, which is the
// terminal itself in an interactive session and nothing in an oracle.
func TTYOut() string { return parentProc() + "/fd/1" }

// ToTerminal says the parent's stdout is a terminal, which is what a
// picture and its placeholders are written to: the escape down it, the
// cells through CC onto it. `claude -p > file` and `claude -p | cat` have
// no terminal there, and a picture written to TTYOut is an escape and a
// box of placeholders in the file or the pipe where the source was.
// Measured 2026-10-08, CC 2.1.293: a hook under an interactive claude,
// under `claude -p` on a pty, and under a bg worker on its bg-pty-host
// pty answers true; under `claude -p > file` and `claude -p | cat` from
// that same pty, false. stdin is not asked: `echo … | claude -p` writes
// its reply to the window as any other does.
//
// Stat follows /proc's link to the open file itself, so a pipe, a socket
// or a regular file is not a character device and stops here. /dev/null is
// one, and is what fd 1 is under a daemon; it is not a terminal, which the
// termios ioctl says and the device number does not.
func ToTerminal() bool {
	var out unix.Stat_t
	if unix.Stat(TTYOut(), &out) != nil || out.Mode&unix.S_IFMT != unix.S_IFCHR {
		return false
	}
	f, err := os.OpenFile(TTYOut(), os.O_WRONLY|unix.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

// parentEnv is one variable of the parent's environment, read the same
// way. What CC scrubs out of a hook's own environment, `claude` still
// carries.
func parentEnv(key string) string {
	b, err := os.ReadFile(parentProc() + "/environ")
	if err != nil {
		return ""
	}
	for _, kv := range strings.Split(string(b), "\x00") {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

// procEnvOf is a process's environment as it was at exec, from /proc.
func procEnvOf(pid int) (map[string]string, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return nil, false
	}
	env := map[string]string{}
	for _, kv := range strings.Split(string(b), "\x00") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env, true
}

// procParentOf is a process's parent, from /proc/<pid>/stat: the field
// after the command name, which is in parentheses and may hold anything,
// so the fields are read from the last ")" on. Zero where it cannot be
// read.
func procParentOf(pid int) int {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 2 {
		return 0
	}
	ppid, _ := strconv.Atoi(f[1])
	return ppid
}

// procCommOf is a process's command name, from /proc/<pid>/comm.
func procCommOf(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// procArgvOf is a process's command line, from /proc/<pid>/cmdline. Nil
// where it cannot be read.
func procArgvOf(pid int) []string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

// ownProcsOf is every process this user owns, by the owner of its /proc
// directory. False where /proc cannot be listed.
func ownProcsOf() ([]int, bool) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	uid := uint32(os.Getuid())
	var pids []int
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		var st unix.Stat_t
		if unix.Stat("/proc/"+e.Name(), &st) == nil && st.Uid == uid {
			pids = append(pids, pid)
		}
	}
	return pids, true
}
