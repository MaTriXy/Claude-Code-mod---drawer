// procargs_test.go — the macOS argument area, read off a buffer laid out
// the way the kernel lays it, on any machine.

package term

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestTheArgumentAreaIsArgvThenTheEnvironment(t *testing.T) {
	area := func(argc uint32, s string) []byte {
		b := binary.LittleEndian.AppendUint32(nil, argc)
		return append(b, s...)
	}
	b := area(2, "/usr/local/bin/claude\x00\x00\x00\x00claude\x00attach\x00TMUX=/tmp/t,1,0\x00TERM=xterm-kitty\x00A=b=c\x00\x00ptr_munge=\x00executable_path=/x\x00")
	argv, env, ok := procArgs2(b)
	if !ok || !slices.Equal(argv, []string{"claude", "attach"}) {
		t.Fatalf("argv %q, %v", argv, ok)
	}
	if len(env) != 3 || env["TMUX"] != "/tmp/t,1,0" || env["TERM"] != "xterm-kitty" || env["A"] != "b=c" {
		t.Errorf("env %v; want three variables and none of the kernel's own strings", env)
	}
	for _, short := range [][]byte{nil, {1, 0}, area(3, "/bin/sh\x00\x00sh\x00-c\x00")} {
		if _, _, ok := procArgs2(short); ok {
			t.Errorf("%q read as a whole argument area", short)
		}
	}
}
