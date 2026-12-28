// Package codexcli builds non-interactive Codex CLI invocations.
package codexcli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"hobstack/internal/models"
)

// Options are Codex-only settings. Empty Model and Effort use Codex's configured defaults.
type Options struct {
	Model       string
	Effort      string
	TeamURL     string      // HobStack's per-run MCP endpoint; empty for a standalone run
	TeamName    string      // unique per run, so inherited settings cannot change our server
	DisabledMCP []MCPServer // inherited servers to disable for this invocation only
}

// MCPServer retains only the transport kind, never configured commands or secrets.
type MCPServer struct {
	Name string
	HTTP bool
}

// Args reads the prompt from stdin and writes the final answer to output.
// Every run is ephemeral: its thread id must never be used with Claude's --resume.
func (o Options) Args(dir, output string) ([]string, error) {
	if !models.ValidForProvider("codex", o.Model) || !models.ValidEffortForProvider("codex", o.Effort) {
		return nil, fmt.Errorf("invalid Codex model or effort")
	}
	args := []string{"exec", "--sandbox", "danger-full-access", "--ephemeral", "-C", dir, "-o", output,
		"--json", "--color", "never", "--skip-git-repo-check", "-c", `approval_policy="never"`}
	// Codex merges MCP tables, so an empty table alone does not isolate a run.
	var servers []string
	for _, server := range o.DisabledMCP {
		transport := `command="__hobstack_disabled__"`
		if server.HTTP {
			transport = `url="http://127.0.0.1:1/disabled"`
		}
		servers = append(servers, strconv.Quote(server.Name)+"={enabled=false,"+transport+"}")
	}
	if o.TeamURL != "" {
		name := o.TeamName
		if name == "" {
			name = "team"
		}
		for _, server := range o.DisabledMCP {
			if server.Name == name {
				return nil, fmt.Errorf("Codex team MCP name conflicts with an inherited server")
			}
		}
		servers = append(servers, strconv.Quote(name)+"={url="+strconv.Quote(o.TeamURL)+",required=true}")
	}
	args = append(args, "-c", "mcp_servers={"+strings.Join(servers, ",")+"}")
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	if o.Effort != "" {
		args = append(args, "-c", "model_reasoning_effort="+strconv.Quote(o.Effort))
	}
	return append(args, "-"), nil
}

// MCPServers reads local configuration only; it never starts servers or a model.
// Use the same folder and environment as exec, including project configuration.
func MCPServers(ctx context.Context, bin, dir string, env []string) ([]MCPServer, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp", "list", "--json")
	cmd.Dir, cmd.Env = dir, env
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot read Codex MCP configuration: %w", err)
	}
	return parseMCPServers(data)
}

func parseMCPServers(data []byte) ([]MCPServer, error) {
	var servers []struct {
		Name      string `json:"name"`
		Transport struct {
			Type string `json:"type"`
		} `json:"transport"`
	}
	if err := json.Unmarshal(data, &servers); err != nil {
		return nil, fmt.Errorf("invalid Codex MCP list: %w", err)
	}
	names := make([]MCPServer, 0, len(servers))
	for _, server := range servers {
		if server.Name == "" {
			return nil, fmt.Errorf("Codex MCP server has no name")
		}
		switch server.Transport.Type {
		case "stdio":
			names = append(names, MCPServer{Name: server.Name})
		case "streamable_http":
			names = append(names, MCPServer{Name: server.Name, HTTP: true})
		default:
			return nil, fmt.Errorf("unsupported Codex MCP transport: %s", server.Transport.Type)
		}
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	return names, nil
}

// Find follows the same PATH and desktop-launch conventions as claudecli.Find.
func Find(home string) string {
	if p, err := exec.LookPath("codex"); err == nil {
		return p
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidates := []string{filepath.Join(home, ".local", "bin", name)}
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			candidates = append(candidates, filepath.Join(appdata, "npm", "codex.cmd"))
		}
	} else {
		candidates = append(candidates, "/opt/homebrew/bin/codex", "/usr/local/bin/codex", filepath.Join(home, ".npm-global", "bin", "codex"))
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}
