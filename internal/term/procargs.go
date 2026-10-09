// procargs.go — a process's command line and environment as macOS hands
// them over. Here and not in the darwin file so that a law on any machine
// can read a buffer laid out the way the kernel lays it.

package term

import (
	"encoding/binary"
	"strings"
)

// procArgs2 reads the argument area sysctl kern.procargs2 answers with:
// argc as a 32-bit integer in the machine's order, little-endian on every
// Mac Go builds for; the executable's path; NULs up to the arguments; argc
// arguments; then the environment, each string NUL-ended, ending at an
// empty one. What follows that is the kernel's own strings and is not the
// environment. Written blind, no Mac being on the rig, to the layout
// psutil reads the same buffer by.
func procArgs2(b []byte) (argv []string, env map[string]string, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	argc := int(binary.LittleEndian.Uint32(b))
	rest := b[4:]
	i := strings.IndexByte(string(rest), 0)
	if i < 0 {
		return nil, nil, false
	}
	rest = rest[i:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	next := func() (string, bool) {
		i := strings.IndexByte(string(rest), 0)
		if i < 0 {
			return "", false
		}
		s := string(rest[:i])
		rest = rest[i+1:]
		return s, true
	}
	for range argc {
		s, ok := next()
		if !ok {
			return nil, nil, false
		}
		argv = append(argv, s)
	}
	env = map[string]string{}
	for {
		s, ok := next()
		if !ok || s == "" {
			break
		}
		if k, v, found := strings.Cut(s, "="); found {
			env[k] = v
		}
	}
	return argv, env, true
}
