//go:build !windows

package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hobstack/internal/codexcli"
)

func codexManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "mcp" ]; then
  if [ "$FAKE_CODEX_MODE" = "bad_config" ]; then echo not-json; else echo '[{"name":"ambient","transport":{"type":"stdio"}}]'; fi
  exit 0
fi
out=
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then shift; out=$1; fi
  shift
done
prompt=$(cat)
echo 'codex diagnostic' >&2
case "$FAKE_CODEX_MODE" in
  crash) echo 'login failed' >&2; exit 7;;
  empty) exit 0;;
  malformed) printf 'bad json\n'; exit 0;;
  failed) printf '{"type":"turn.failed","error":{"message":"Codex quota reached"}}\n'; exit 0;;
  slow) exec sleep 20;;
esac
printf '{"type":"thread.started","thread_id":"not-resumable"}\n'
printf '{"type":"item.completed","item":{"type":"agent_message","text":"progress, not the final file"}}\n'
printf '{"type":"item.completed","item":{"type":"command_execution","command":"go test ./...","exit_code":0,"status":"completed"}}\n'
case "$FAKE_CODEX_MODE" in
  nofile) :;;
  blank) printf '  \n' > "$out";;
  *) printf 'final: %s' "$prompt" > "$out";;
esac
printf '{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":4,"output_tokens":3}}\n'
if [ "$FAKE_CODEX_MODE" = "exit_after_result" ]; then exit 9; fi
if [ "$FAKE_CODEX_MODE" = "hang_after_result" ]; then exec sleep 20; fi
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_CODEX_MODE", "")
	m := NewManager("", t.TempDir())
	m.findCodex = func() string { return filepath.Join(dir, "codex") }
	t.Cleanup(m.Shutdown)
	return m
}

func TestCodexRun(t *testing.T) {
	m := codexManager(t)
	run, done := start(t, m, Spec{Key: "codex", Provider: "codex", Dir: t.TempDir(), Prompt: "hello\nworld", Codex: codexcli.Options{}})
	o := wait(t, done)
	if o.Status != "done" || o.Result != "final: hello\nworld" || o.SessionID != "" || o.Tokens != 13 || o.Error != "" {
		t.Fatalf("outcome = %+v", o)
	}
	if len(o.Commands) != 1 || !o.Commands[0].OK {
		t.Fatalf("commands = %+v", o.Commands)
	}
	history, _, _ := run.Subscribe()
	all := string(joinLines(history))
	for _, want := range []string{`"type":"app_start"`, `"type":"assistant"`, `"type":"result"`, `"type":"app_done"`, "codex diagnostic"} {
		if !strings.Contains(all, want) {
			t.Errorf("history missing %s", want)
		}
	}
	entries, err := os.ReadDir(m.logDir)
	if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".jsonl" {
		t.Fatalf("temporary output not removed: %v, %v", entries, err)
	}
	if n, ok := LogTokens(filepath.Join(m.logDir, run.ID+".jsonl")); !ok || n != 13 {
		t.Fatalf("log tokens = %d, %v", n, ok)
	}
}

func TestCodexErrorsAndSlotRelease(t *testing.T) {
	for _, mode := range []string{"crash", "empty", "malformed", "failed", "nofile", "blank", "exit_after_result"} {
		t.Run(mode, func(t *testing.T) {
			m := codexManager(t)
			t.Setenv("FAKE_CODEX_MODE", mode)
			o := wait(t, second(start(t, m, Spec{Key: "a", Provider: "codex", Dir: t.TempDir(), Prompt: "hello"})))
			if o.Status != "failed" || o.Error == "" {
				t.Fatalf("outcome = %+v", o)
			}
			if mode == "failed" && !strings.Contains(o.Error, "Codex quota reached") {
				t.Fatalf("error = %q", o.Error)
			}
			if m.ActiveCount() != 0 {
				t.Fatal("slot still busy")
			}
		})
	}
}

func TestProviderDefaultsAndErrors(t *testing.T) {
	m := codexManager(t)
	if _, err := m.Start(Spec{Key: "a"}, nil); !errors.Is(err, ErrNoClaude) {
		t.Fatalf("default must be Claude: %v", err)
	}
	if _, err := m.Start(Spec{Key: "a", Provider: "unknown"}, nil); err == nil {
		t.Fatal("unknown provider accepted")
	}
	if m.ActiveCount() != 0 {
		t.Fatal("slot leaked")
	}
	m.findCodex = func() string { return "" }
	if _, err := m.Start(Spec{Key: "a", Provider: "codex", Dir: t.TempDir()}, nil); !errors.Is(err, ErrNoCodex) {
		t.Fatalf("missing Codex: %v", err)
	}
}

func TestCodexBusyAndStop(t *testing.T) {
	m := codexManager(t)
	t.Setenv("FAKE_CODEX_MODE", "slow")
	run, done := start(t, m, Spec{Key: "a", Provider: "codex", Dir: t.TempDir()})
	if _, err := m.Start(Spec{Key: "a", Provider: "codex"}, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy = %v", err)
	}
	if err := m.Stop(run.ID); err != nil {
		t.Fatal(err)
	}
	if o := wait(t, done); o.Status != "stopped" {
		t.Fatalf("outcome = %+v", o)
	}
}

func TestCodexReapsAfterResult(t *testing.T) {
	old := AfterResultGrace
	AfterResultGrace = 30 * time.Millisecond
	t.Cleanup(func() { AfterResultGrace = old })
	m := codexManager(t)
	t.Setenv("FAKE_CODEX_MODE", "hang_after_result")
	o := wait(t, second(start(t, m, Spec{Key: "a", Provider: "codex", Dir: t.TempDir(), Prompt: "hello"})))
	if o.Status != "done" || o.Result != "final: hello" {
		t.Fatalf("reaped outcome: %+v", o)
	}
}

func TestCodexConfigErrorReleasesKey(t *testing.T) {
	m := codexManager(t)
	t.Setenv("FAKE_CODEX_MODE", "bad_config")
	if _, err := m.Start(Spec{Key: "a", Provider: "codex", Dir: t.TempDir()}, nil); err == nil {
		t.Fatal("bad MCP configuration accepted")
	}
	if m.ActiveCount() != 0 {
		t.Fatal("key leaked")
	}
}

func TestCodexMCPToolPrefix(t *testing.T) {
	m := codexManager(t)
	o := wait(t, second(start(t, m, Spec{Key: "a", Provider: "codex", Dir: t.TempDir(), Prompt: "Use mcp__team__report_done", Codex: codexcli.Options{TeamURL: "http://localhost/mcp/token"}})))
	if o.Status != "done" || strings.Contains(o.Result, "mcp__team__") || !strings.Contains(o.Result, "mcp__hobstack_") {
		t.Fatalf("tool prefix: %+v", o)
	}
}
