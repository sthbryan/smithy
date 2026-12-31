//go:build !windows

package dictation

import (
	"context"
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

// ownMemory has the module's memory come from the system and go back to it: what Go frees itself still counts as the
// daemon's on a Mac, some 400 MB after one use, and a growing memory is copied each time. Pages nobody touched cost
// nothing.
func ownMemory(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(func(_, most uint64) experimental.LinearMemory {
		b, err := syscall.Mmap(-1, 0, int(most), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE) // #nosec G115 -- at most maxMemory
		if err != nil {
			panic(err) // guard gives it
		}
		return &mapped{b}
	}))
}

type mapped struct{ all []byte }

func (m *mapped) Reallocate(size uint64) []byte {
	if size > uint64(len(m.all)) {
		return nil
	}
	return m.all[:size]
}

func (m *mapped) Free() {
	if m.all != nil {
		_ = syscall.Munmap(m.all)
		m.all = nil
	}
}
