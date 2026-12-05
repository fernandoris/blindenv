package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/fernandoris/blindenv/pkg/crypto"
	"github.com/fernandoris/blindenv/pkg/db"
)

func newEmptyTestServer(t *testing.T) (*Server, *db.Store) {
	t.Helper()
	key, err := crypto.NewSalt(crypto.KeySize)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	store, err := db.Open(filepath.Join(t.TempDir(), "vault.db"), key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return New(Config{Store: store}), store
}

func TestListProjectsSortedNamesOnly(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	if _, err := store.CreateProject(ctx, "beta"); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	res, err := srv.handleListProjects(ctx, call("list_projects", nil))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	var payload struct {
		Projects []string `json:"projects"`
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), &payload); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if len(payload.Projects) != 2 || payload.Projects[0] != "beta" || payload.Projects[1] != "my-api" {
		t.Fatalf("projects = %v", payload.Projects)
	}
	if strings.Contains(resultText(t, res), "sk-abcdef123456") {
		t.Fatal("value leaked")
	}
}

func TestListProjectsEmptyVault(t *testing.T) {
	srv, _ := newEmptyTestServer(t)
	res, err := srv.handleListProjects(context.Background(), call("list_projects", nil))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	var payload struct {
		Projects []string `json:"projects"`
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), &payload); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if payload.Projects == nil || len(payload.Projects) != 0 {
		t.Fatalf("projects = %#v, want empty list", payload.Projects)
	}
}

func TestListProjectsSurvivesKeyMismatch(t *testing.T) {
	srv, _ := newTestServer(t)
	srv.cfg.VaultErr = db.ErrMasterKeyMismatch
	res, err := srv.handleListProjects(context.Background(), call("list_projects", nil))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	if !strings.Contains(resultText(t, res), "my-api") {
		t.Fatalf("names missing: %s", resultText(t, res))
	}
}

func TestListEnvironmentsSortedNamesOnly(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	if _, err := store.CreateEnvironment(ctx, "my-api", "dev"); err != nil {
		t.Fatalf("CreateEnvironment: %v", err)
	}
	res, err := srv.handleListEnvironments(ctx, call("list_environments", map[string]any{"project": "my-api"}))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	var payload struct {
		Project      string   `json:"project"`
		Environments []string `json:"environments"`
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), &payload); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if payload.Project != "my-api" || len(payload.Environments) != 2 || payload.Environments[0] != "dev" || payload.Environments[1] != "staging" {
		t.Fatalf("payload = %+v", payload)
	}
	if strings.Contains(resultText(t, res), "sk-abcdef123456") {
		t.Fatal("value leaked")
	}
}

func TestListEnvironmentsUnknownProject(t *testing.T) {
	srv, _ := newTestServer(t)
	res, err := srv.handleListEnvironments(context.Background(), call("list_environments", map[string]any{"project": "gone"}))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected an error, got %s", resultText(t, res))
	}
	if !strings.Contains(resultText(t, res), "gone") {
		t.Fatalf("error does not name the project: %s", resultText(t, res))
	}
}

func TestListEnvironmentsSurvivesKeyMismatch(t *testing.T) {
	srv, _ := newTestServer(t)
	srv.cfg.VaultErr = db.ErrMasterKeyMismatch
	res, err := srv.handleListEnvironments(context.Background(), call("list_environments", map[string]any{"project": "my-api"}))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	if !strings.Contains(resultText(t, res), "staging") {
		t.Fatalf("names missing: %s", resultText(t, res))
	}
}

func TestInstructionsAdvertiseProjectDiscovery(t *testing.T) {
	project := strings.Index(instructions, "list_projects")
	environments := strings.Index(instructions, "list_environments")
	discover := strings.Index(instructions, "discover_secrets")
	if project < 0 || environments < 0 || discover < 0 {
		t.Fatalf("instructions missing a discovery tool: %s", instructions)
	}
	if !(project < discover && environments < discover) {
		t.Fatalf("project discovery not before discover_secrets: %s", instructions)
	}
	if !strings.Contains(instructions, "environment") {
		t.Fatalf("instructions do not state the environment requirement: %s", instructions)
	}
}

func TestInProcessHandshakeExposesEightTools(t *testing.T) {
	srv, _ := newTestServer(t)
	mcpServer := srv.MCP()
	c, err := client.NewInProcessClient(mcpServer)
	if err != nil {
		t.Fatalf("NewInProcessClient: %v", err)
	}
	defer c.Close()
	ctx := context.Background()
	request := mcp.InitializeRequest{}
	request.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	request.Params.ClientInfo = mcp.Implementation{Name: "blindenv-test", Version: "1"}
	if _, err := c.Initialize(ctx, request); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	tools, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools.Tools) != 8 {
		t.Fatalf("tools = %d, want 8", len(tools.Tools))
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	for _, tool := range tools.Tools {
		if !strings.Contains(string(readme), "`"+tool.Name+"`") {
			t.Errorf("README does not document tool %q", tool.Name)
		}
	}
}

func BenchmarkMCPInitializeAndListTools(b *testing.B) {
	key, err := crypto.NewSalt(crypto.KeySize)
	if err != nil {
		b.Fatalf("key: %v", err)
	}
	store, err := db.Open(filepath.Join(b.TempDir(), "vault.db"), key)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if _, err := store.CreateProject(ctx, "my-api"); err != nil {
		b.Fatalf("CreateProject: %v", err)
	}
	srv := New(Config{Store: store})
	mcpServer := srv.MCP()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := client.NewInProcessClient(mcpServer)
		if err != nil {
			b.Fatalf("NewInProcessClient: %v", err)
		}
		request := mcp.InitializeRequest{}
		request.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
		request.Params.ClientInfo = mcp.Implementation{Name: "blindenv-bench", Version: "1"}
		if _, err := c.Initialize(ctx, request); err != nil {
			b.Fatalf("Initialize: %v", err)
		}
		if _, err := c.ListTools(ctx, mcp.ListToolsRequest{}); err != nil {
			b.Fatalf("ListTools: %v", err)
		}
		_ = c.Close()
	}
}
