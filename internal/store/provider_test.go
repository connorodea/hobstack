package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

func TestProviderChangeClearsSession(t *testing.T) {
	s := newStore(t)
	_, lead := newProject(t, s)
	if err := s.SetSession(lead.ID, "old-claude", "old-hash"); err != nil {
		t.Fatal(err)
	}
	lead.Provider, lead.Model = "codex", ""
	if err := s.UpdateAgent(lead); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetAgent(lead.ID)
	if err != nil || got.SessionID != "" || got.PromptHash != "" {
		t.Fatalf("stale session: %+v, %v", got, err)
	}
}

func TestProviderMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := migrations.ReadDir("migrations")
	for i, entry := range entries[:70] {
		body, _ := migrations.ReadFile("migrations/" + entry.Name())
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO projects (id,name,workdir,created_at) VALUES (1,'P','/tmp/p','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO agents (id,project_id,name,position,model,created_at) VALUES (1,1,'Old','worker','sonnet','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old, err := s.GetAgent(1)
	if err != nil || old.Provider != "" || old.Model != "sonnet" {
		t.Fatalf("old agent: %+v, %v", old, err)
	}
	a := Agent{ProjectID: 1, Name: "Codex", Provider: "codex", Model: "gpt-test"}
	if err := s.CreateAgent(&a); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetAgent(a.ID)
	if err != nil || got.Provider != "codex" {
		t.Fatalf("new agent: %+v, %v", got, err)
	}
}
