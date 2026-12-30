package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

const aiDir = "daemon-smithy-ai-"

// The API roles call the model through the smithy-ai helper (provider.New). Tests build it once
// for the package and point SMITHY_AI at it, so a role's call reaches the httptest server the way
// it does in a release, where smithy-ai ships beside smithy. A test that runs this binary again as
// its child (and may kill it) shares the parent's.
func TestMain(m *testing.M) {
	if strings.Contains(os.Getenv("SMITHY_AI"), aiDir) {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp(layout.TestDir(), aiDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon tests:", err)
		os.Exit(1)
	}
	bin := filepath.Join(dir, "smithy-ai")
	if out, err := exec.Command("go", "build", "-o", bin, "../../../cmd/smithy-ai").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "daemon tests: build smithy-ai: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	os.Setenv("SMITHY_AI", bin)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
