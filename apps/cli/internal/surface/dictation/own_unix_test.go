//go:build !windows

package dictation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAProgramThatHangsGoesWithItsChildren(t *testing.T) {
	bin, _ := program(t, `sleep 60 & echo $! >"$D/child"; wait`)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	begun := time.Now()
	_, err := desk(noHex, none, none).Hear(ctx, Sound{1}, Ask{Engine: Command, Lang: Auto, Line: `"` + bin + `" {file}`})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(begun) > 10*time.Second {
		t.Errorf("%v after %v", err, time.Since(begun))
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(bin), "child"))
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("its child goes on")
}
