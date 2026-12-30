package chat

import (
	"testing"
	"unsafe"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// TestChatViewStaysSmall keeps big values out of the model: hundreds of methods take it by value,
// so each byte here is copied on every call and mapped in every frame's stack maps.
func TestChatViewStaysSmall(t *testing.T) {
	const limit = 5 << 10
	if n := unsafe.Sizeof(chatView{}); n > limit {
		t.Fatalf("chatView is %d bytes (limit %d): keep a widget boxed (boxed.go) or behind a pointer", n, limit)
	}
}

func TestBoxedInputsAreValues(t *testing.T) {
	a := newComposer(kit.Theme{})
	a.SetValue("one")
	b := a
	b.SetValue("two")
	b.Blur()
	if a.Value() != "one" || !a.Focused() || b.Value() != "two" || b.Focused() {
		t.Fatalf("a copy's change reached the original: %q %v, %q %v", a.Value(), a.Focused(), b.Value(), b.Focused())
	}
	var l inputLine
	l.SetValue("x")
	k := l
	k.SetValue("y")
	if l.Value() != "x" || k.Value() != "y" {
		t.Fatalf("a copy's change reached the original: %q %q", l.Value(), k.Value())
	}
}
