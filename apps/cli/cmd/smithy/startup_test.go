package main

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
)

// TestStartupAllocatesLittle keeps package initialization cheap: it runs before every command, the
// hooks agents call on each tool use included. Regular expressions compiled there took it past 4 MB,
// where the first garbage collection adds itself to the start; lazyre.Lazy compiles them when used.
func TestStartupAllocatesLittle(t *testing.T) {
	const limit = 768 << 10
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "GODEBUG=inittrace=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	total, most, who := 0, 0, ""
	for _, m := range regexp.MustCompile(`(?m)^init (\S*/smithy/\S+) @.* clock, (\d+) bytes`).FindAllSubmatch(out, -1) {
		n, _ := strconv.Atoi(string(m[2]))
		if total += n; n > most {
			most, who = n, string(m[1])
		}
	}
	if total == 0 {
		t.Fatalf("no init trace:\n%s", out)
	}
	if total > limit {
		t.Errorf("smithy's packages allocate %d bytes before main (limit %d), most of it %s (%d): use lazyre.Lazy or build it on first use", total, limit, who, most)
	}
	t.Logf("%d bytes, most in %s (%d)", total, who, most)
}
