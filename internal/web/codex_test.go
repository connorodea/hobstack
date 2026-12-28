package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"hobstack/internal/store"
)

func TestAgentProviderAPI(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	path := "/api/projects/" + itoa(p.ID) + "/agents"
	code, raw := e.do(t, "POST", path, map[string]any{"name": "Codex", "provider": "codex", "model": "gpt-test"})
	var a store.Agent
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if code != http.StatusCreated || a.Provider != "codex" {
		t.Fatalf("create: %d %s", code, raw)
	}
	code, raw = e.do(t, "PUT", "/api/agents/"+itoa(a.ID), map[string]any{"name": "Codex", "model": "gpt-test"})
	if code != http.StatusOK {
		t.Fatalf("old client update: %d %s", code, raw)
	}
	got, err := e.st.GetAgent(a.ID)
	if err != nil || got.Provider != "codex" {
		t.Fatalf("saved: %+v, %v", got, err)
	}
	if code, raw := e.do(t, "POST", path, map[string]any{"name": "Bad", "provider": "unknown", "model": "sonnet"}); code != http.StatusBadRequest {
		t.Fatalf("unknown provider: %d %s", code, raw)
	}
	if code, raw := e.do(t, "POST", path, map[string]any{"name": "Claude", "model": "sonnet"}); code != http.StatusCreated {
		t.Fatalf("default: %d %s", code, raw)
	}
}

func TestAgentProviderInput(t *testing.T) {
	provider := "codex"
	a := store.Agent{}
	if err := (agentInput{Name: "Coder", Provider: &provider, Model: "gpt-test"}).apply(&a); err != nil {
		t.Fatal(err)
	}
	if a.Provider != "codex" {
		t.Fatal("provider not copied")
	}
	// Older clients omit provider on update; the saved provider must survive.
	if err := (agentInput{Name: "Coder", Model: "gpt-test"}).apply(&a); err != nil {
		t.Fatal(err)
	}
	if a.Provider != "codex" {
		t.Fatal("provider lost")
	}
	bad := "unknown"
	if err := (agentInput{Name: "Coder", Provider: &bad, Model: "sonnet"}).apply(&a); err == nil {
		t.Fatal("unknown provider accepted")
	}
}
