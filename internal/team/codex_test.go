package team

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

func TestCodexTeamRun(t *testing.T) {
	f := setup(t)
	acct := useAccount(t, f)
	f.rook.Provider, f.rook.Model, f.rook.Effort = "codex", "gpt-test", "high"
	if err := CheckAgentFields(&f.rook); err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpdateAgent(f.rook); err != nil {
		t.Fatal(err)
	}
	saved, err := f.st.GetAgent(f.rook.ID)
	if err != nil || saved.Provider != "codex" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	f.task(t, "Codex task", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	spec := f.fs.last(t, f.rook)
	if spec.Provider != "codex" || spec.Codex.Model != "gpt-test" || spec.Codex.Effort != "high" || spec.Codex.TeamURL == "" {
		t.Fatalf("spec = %+v", spec)
	}
	if len(spec.Args) != 0 || len(spec.Env) != 0 || len(spec.HookEnv) != 0 || !strings.Contains(spec.Prompt, "Codex task") || !strings.Contains(spec.Prompt, f.rook.Name) {
		t.Fatalf("Claude arguments/account leaked or instructions missing: %+v", spec)
	}
	f.fs.finish(spec.ID, runner.Outcome{Status: "failed", Error: "Not logged in /login"})
	got, _ := f.st.Account(acct.ID)
	if got.LastError != "" {
		t.Fatalf("Codex failure marked Claude account: %s", got.LastError)
	}
}

func TestClaudeTeamDefault(t *testing.T) {
	f := setup(t)
	f.task(t, "Claude task", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	spec := f.fs.last(t, f.rook)
	if spec.Provider != "" || !hasFlag(spec.Args, "--output-format") {
		t.Fatalf("default changed: %+v", spec)
	}
}
