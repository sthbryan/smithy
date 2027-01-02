package speech

import (
	"context"
	"errors"
	"hash/fnv"
	"strings"
	"testing"
)

// The sound is the one its makers publish for these sentences (test/expected.txt of their version 1.0.4).
func TestItSoundsAsItsMakersMeant(t *testing.T) {
	var v Voice
	defer v.Close()
	for _, c := range []struct {
		text    string
		samples int
		sum     uint32
	}{
		{"Does anyone have a feel for how much of it is still relevant?", 74112, 1799406698},
		{"I do the visual design, my partner does the technical design.", 91776, 3000714060},
	} {
		b, err := v.Say(t.Context(), c.text)
		if err != nil {
			t.Fatal(err)
		}
		h := fnv.New32a()
		_, _ = h.Write(b)
		if len(b) != 2*c.samples || h.Sum32() != c.sum {
			t.Errorf("%q: %d samples, %d", c.text, len(b)/2, h.Sum32())
		}
	}
}

func TestWhatItCannotSay(t *testing.T) {
	var v Voice
	defer v.Close()
	for _, s := range []string{"", " \n", "日本語だけ", "\x00"} {
		if _, err := v.Say(t.Context(), s); !errors.Is(err, ErrNothing) {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := v.Say(t.Context(), strings.Repeat("a", MaxText+1)); err == nil || errors.Is(err, ErrNothing) {
		t.Errorf("too long: %v", err)
	}
	// What it cannot say in the middle does not take the rest with it, nor do numbers that are long as words.
	if b, err := v.Say(t.Context(), "The title is 日本語 and it is fine."); err != nil || len(b) < Rate {
		t.Errorf("%d bytes, %v", len(b), err)
	}
	if b, err := v.Say(t.Context(), strings.Repeat("777,777,777 ", MaxText/12)); err != nil || len(b) < 2*Rate*100 {
		t.Errorf("%d bytes of numbers, %v", len(b), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.Say(ctx, "Hello."); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
	if b, err := v.Say(t.Context(), "Hello again."); err != nil || len(b) == 0 {
		t.Errorf("after that: %v", err)
	}
	if n := v.mod.Memory().Size(); n > 4<<20 {
		t.Errorf("it takes %d bytes", n)
	}
}
