package team

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

func TestCodexChatReplaysDeliveredMessages(t *testing.T) {
	f := setup(t)
	f.lead.Provider, f.lead.Model = "codex", ""
	if err := f.st.UpdateAgent(f.lead); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tm.UserMessage(f.lead.ID, "Remember the value 42", nil); err != nil {
		t.Fatal(err)
	}
	mustReconcile(t, f)
	first := f.fs.last(t, f.lead)
	f.fs.finish(first.ID, runner.Outcome{Status: "done", Result: "I saved value 42"})
	if _, err := f.tm.UserMessage(f.lead.ID, "What value?", nil); err != nil {
		t.Fatal(err)
	}
	mustReconcile(t, f)
	next := f.fs.last(t, f.lead)
	for _, want := range []string{"Remember the value 42", "I saved value 42", "What value?"} {
		if !strings.Contains(next.Prompt, want) {
			t.Errorf("follow-up missing %q", want)
		}
	}
}

func TestLateClaudeResultDoesNotRestoreSession(t *testing.T) {
	f := setup(t)
	f.task(t, "A", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	spec := f.fs.last(t, f.rook)
	f.rook.Provider, f.rook.Model = "codex", ""
	if err := f.st.UpdateAgent(f.rook); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(spec.ID, runner.Outcome{Status: "done", SessionID: "stale-claude", ContextTokens: 100, ContextWindow: 1000})
	got, err := f.st.GetAgent(f.rook.ID)
	if err != nil || got.SessionID != "" || got.ContextTokens != 0 {
		t.Fatalf("late session: %+v, %v", got, err)
	}
}
