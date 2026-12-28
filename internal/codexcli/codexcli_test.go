package codexcli

import (
	"reflect"
	"strings"
	"testing"
)

func TestArgs(t *testing.T) {
	args, err := (Options{}).Args("/work tree", "/private/result")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "--sandbox", "danger-full-access", "--ephemeral", "-C", "/work tree", "-o", "/private/result", "--json", "--color", "never", "--skip-git-repo-check", "-c", `approval_policy="never"`, "-c", "mcp_servers={}", "-"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestArgsOptions(t *testing.T) {
	args, err := (Options{Model: "gpt-test", Effort: "high", TeamURL: "http://127.0.0.1/mcp/token"}).Args("/work", "/result")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--model gpt-test", `model_reasoning_effort="high"`, `mcp_servers={"team"={url="http://127.0.0.1/mcp/token",required=true}}`} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s in %v", want, args)
		}
	}
	if args[len(args)-1] != "-" {
		t.Fatal("prompt must come from stdin")
	}
	if _, err := (Options{Effort: "max"}).Args("/work", "/result"); err == nil {
		t.Fatal("Claude-only effort accepted")
	}
}

func TestArgsDisableInheritedMCP(t *testing.T) {
	args, err := (Options{TeamURL: "http://localhost/mcp", TeamName: "hobstack_unique", DisabledMCP: []MCPServer{{Name: "team"}, {Name: "ambient.server", HTTP: true}}}).Args("/work", "/result")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{`"team"={enabled=false,command="__hobstack_disabled__"}`, `"ambient.server"={enabled=false,url="http://127.0.0.1:1/disabled"}`, `"hobstack_unique"={`} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s in %v", want, args)
		}
	}
}

func TestParseMCPServers(t *testing.T) {
	servers, err := parseMCPServers([]byte(`[{"name":"z","transport":{"type":"stdio","command":"secret"}},{"name":"a","transport":{"type":"streamable_http","url":"secret"}}]`))
	if err != nil || len(servers) != 2 || servers[0].Name != "a" || !servers[0].HTTP || servers[1].HTTP {
		t.Fatalf("servers = %+v, %v", servers, err)
	}
	for _, data := range []string{`not-json`, `[{"name":"x","transport":{"type":"unknown"}}]`, `[{"transport":{"type":"stdio"}}]`} {
		if _, err := parseMCPServers([]byte(data)); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}
