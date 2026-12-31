package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

// An answer comes in pieces cut anywhere: it is one row, and the final message does not repeat it.
func TestAStreamedAnswerIsOneRow(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"s1", "other"} {
		m := newChatTest(0)
		m.current = open
		for i, piece := range []string{"Un café", "\n\nét", "é ", "in Paris."} {
			m = chatStep(m, sev(int64(i+1), daemon.KindSessionText, "s1", map[string]string{"text": piece}))
		}
		m = chatStep(m, sev(5, daemon.KindSessionMessage, "s1", map[string]string{"role": "agent", "text": "Un café\n\nété in Paris."}))
		msgs := m.convs["s1"]
		if open == "s1" {
			msgs = m.msgs
		}
		if len(msgs) != 1 || msgs[0].who != "agent" || strings.TrimSpace(msgs[0].text) != "Un café\n\nété in Paris." {
			t.Fatalf("open %s: %d rows, first %+v", open, len(msgs), msgs[0])
		}
	}
}

// Text that grows below does not move what a person reads further up.
func TestAGrowingAnswerKeepsTheReadersPlace(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.current = "s1"
	m = chatStep(m, sev(1, daemon.KindSessionText, "s1", map[string]string{"text": strings.Repeat("line\n\n", 40)}))
	m.offset = 10
	before := len(m.wrap(0))
	m = chatStep(m, sev(2, daemon.KindSessionText, "s1", map[string]string{"text": strings.Repeat("more\n\n", 5)}))
	if grew := len(m.wrap(0)) - before; grew <= 0 || m.offset != 10+grew {
		t.Fatalf("grew %d, offset %d", grew, m.offset)
	}
}
