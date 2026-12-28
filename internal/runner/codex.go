package runner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// observeCodex translates Codex's JSONL items into the existing log/outcome contract.
// Thread ids are deliberately ignored: --ephemeral threads cannot be resumed.
func (t *tracker) observeCodex(run *Run, line []byte, dir string) (terminal bool, err error) {
	var ev struct {
		Type string `json:"type"`
		Item struct {
			Type     string                        `json:"type"`
			Text     string                        `json:"text"`
			Command  string                        `json:"command"`
			ExitCode *int                          `json:"exit_code"`
			Status   string                        `json:"status"`
			Server   string                        `json:"server"`
			Tool     string                        `json:"tool"`
			Changes  []struct{ Path, Kind string } `json:"changes"`
		} `json:"item"`
		Usage struct {
			Input  int64 `json:"input_tokens"`
			Output int64 `json:"output_tokens"`
		} `json:"usage"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(line, &ev); err != nil {
		return false, fmt.Errorf("invalid Codex JSON output: %w", err)
	}
	switch ev.Type {
	case "item.completed":
		switch ev.Item.Type {
		case "agent_message":
			run.publish(mustJSON(map[string]any{"type": "assistant", "message": map[string]any{
				"content": []map[string]string{{"type": "text", "text": ev.Item.Text}},
			}}))
		case "command_execution":
			t.commands = append(t.commands, Command{Text: ev.Item.Command, OK: ev.Item.ExitCode != nil && *ev.Item.ExitCode == 0})
			t.toolUses = append(t.toolUses, "Bash")
			if t.onBash != nil {
				t.onBash(ev.Item.Command)
			}
		case "file_change":
			if ev.Item.Status == "completed" {
				for _, change := range ev.Item.Changes {
					path := change.Path
					if !filepath.IsAbs(path) {
						path = filepath.Join(dir, path)
					}
					t.changes = append(t.changes, FileChange{Tool: "Codex", Path: path, Kind: change.Kind})
				}
			}
		case "mcp_tool_call":
			t.toolUses = append(t.toolUses, "mcp__"+ev.Item.Server+"__"+ev.Item.Tool)
		}
	case "turn.completed":
		t.hasResult = true
		t.tokens = ev.Usage.Input + ev.Usage.Output // cached_input_tokens is already part of input_tokens
		return true, nil
	case "turn.failed", "error":
		msg := ev.Error.Message
		if msg == "" {
			msg = ev.Message
		}
		if msg == "" {
			msg = "Codex run failed"
		}
		return true, fmt.Errorf("%s", msg)
	}
	return false, nil
}

func (m *Manager) pumpCodex(run *Run, cmd *exec.Cmd, stdout, stderr io.Reader, output string, cleanup func(), onDone func(Outcome)) {
	tr := tracker{onBash: run.onBash}
	var wg sync.WaitGroup
	var outputErr error
	var diagnostic string
	var stderrErr error
	var grace *time.Timer
	exited := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			line := append([]byte(nil), sc.Bytes()...)
			run.publish(line)
			terminal, err := tr.observeCodex(run, line, cmd.Dir)
			if err != nil && outputErr == nil {
				outputErr = err
			}
			run.activity.Store(int64(len(tr.changes) + len(tr.commands)))
			run.changedMu.Lock()
			for _, change := range tr.changes[len(run.changed):] {
				run.changed = append(run.changed, change.Path)
			}
			run.changedMu.Unlock()
			if terminal && grace == nil {
				grace = time.AfterFunc(AfterResultGrace, func() {
					select {
					case <-exited:
						return
					default:
						run.mu.Lock()
						run.reaped = true
						run.mu.Unlock()
						endAfterResult(cmd)
					}
				})
			}
		}
		if err := sc.Err(); err != nil {
			outputErr = fmt.Errorf("cannot read Codex output: %w", err)
			endAfterResult(cmd)
		}
	}()
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			line := sc.Text()
			diagnostic += line + "\n"
			if len(diagnostic) > 16<<10 {
				diagnostic = diagnostic[len(diagnostic)-(16<<10):]
			}
			run.publish(mustJSON(map[string]any{"type": "app_stderr", "text": line}))
		}
		if err := sc.Err(); err != nil {
			stderrErr = fmt.Errorf("cannot read Codex diagnostics: %w", err)
			endAfterResult(cmd)
		}
	}()
	wg.Wait()
	waitErr := cmd.Wait()
	close(exited)
	if grace != nil {
		grace.Stop()
	}
	run.mu.Lock()
	stopped, reaped := run.stopped, run.reaped
	run.mu.Unlock()
	if reaped && tr.hasResult && !stopped {
		waitErr = nil
	}
	if outputErr == nil {
		outputErr = stderrErr
	}
	if outputErr == nil && waitErr != nil {
		outputErr = fmt.Errorf("codex exited: %w", waitErr)
		if text := strings.TrimSpace(diagnostic); text != "" {
			outputErr = fmt.Errorf("%w: %s", outputErr, text)
		}
	}
	if outputErr == nil && !tr.hasResult {
		outputErr = fmt.Errorf("codex exited without a completed turn")
	}
	if outputErr == nil {
		data, err := os.ReadFile(output)
		if err != nil {
			outputErr = fmt.Errorf("cannot read Codex final answer: %w", err)
		} else if strings.TrimSpace(string(data)) == "" {
			outputErr = fmt.Errorf("codex exited without a final answer")
		} else {
			tr.result = string(data)
		}
	}
	cleanup() // remove the private result before releasing the key or invoking onDone
	if outputErr != nil {
		tr.isError, tr.errText = true, outputErr.Error()
	}
	out := tr.outcome(run.ID, nil, stopped)
	run.publish(mustJSON(map[string]any{"type": "result", "result": out.Result, "is_error": out.Status != "done",
		"errors": []string{out.Error}, "usage": map[string]int64{"input_tokens": tr.tokens}}))
	m.complete(run, out, onDone)
}
